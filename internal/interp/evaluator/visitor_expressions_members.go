package evaluator

import (
	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Member access visitor methods for field, property, and method references.

// VisitMemberAccessExpression evaluates member access (obj.field, obj.method).
//
// 11 ACCESS MODES (evaluated in order):
//  1. UNIT-QUALIFIED: Math.PI, System.Print
//  2. STATIC CLASS: TMyClass.ClassVar, TMyClass.Create
//  3. ENUM TYPE: TColor.Red, TColor.Low/High
//  4. RECORD TYPE STATIC: TPoint.cOrigin
//  5. RECORD INSTANCE: point.X, point.GetLength()
//  6. CLASS/METACLASS: classVar.Create()
//  7. INTERFACE: intf.Method, intf.Property
//  8. TYPE CAST: TBase(child).ClassVar
//  9. NIL OBJECT: nil.ClassVar (allowed), nil.Field (error)
//
// 10. ENUM VALUE: enumVal.Value
// 11. OBJECT INSTANCE: obj.Field, obj.Property, obj.Method
//
// Key behaviors:
// - Parameterless methods auto-invoke without ()
// - All lookups are case-insensitive
// - Inheritance chain searched for class vars/consts/methods
// - Type helpers can extend any type with properties/methods
func (e *Evaluator) VisitMemberAccessExpression(node *ast.MemberAccessExpression, ctx *ExecutionContext) (result Value) {
	if value, bound := e.evalBoundPropertyRead(node, ctx); bound {
		return value
	}
	if binding, bound := e.overloadBinding(node); bound && binding.Reference {
		return e.captureOverload(node.Member, node.Object, binding, ctx)
	} else if bound && binding.Method != nil {
		return e.VisitMethodCallExpression(&ast.MethodCallExpression{
			BaseNode: node.BaseNode, Object: node.Object, Method: node.Member,
		}, ctx)
	}
	if e.SemanticInfo() != nil && e.SemanticInfo().IsImplicitCall(node) {
		defer func() { result = e.finishImplicitCallableRead(result, node, ctx, true) }()
	}
	if value, handled := e.captureHelperMember(node, ctx); handled {
		return value
	}
	obj, handled := e.captureMemberReceiver(node, ctx)
	if handled {
		return obj
	}
	return e.readResolvedMember(node, obj, ctx)
}

// captureMemberReceiver resolves namespace/helper reads directly, or captures
// the normalized receiver once for ordinary member and indexed-property reads.
func (e *Evaluator) captureMemberReceiver(node *ast.MemberAccessExpression, ctx *ExecutionContext) (Value, bool) {
	if e.engineState != nil && e.engineState.SemanticInfo != nil {
		if binding, ok := e.engineState.SemanticInfo.EnumElementBinding(node); ok {
			return &runtime.EnumValue{EnumType: binding.EnumType, TypeName: binding.EnumType.Name, OrdinalValue: binding.Ordinal, ValueName: binding.Name}, true
		}
	}

	if node.Object == nil {
		return e.newError(node, "member access missing object"), true
	}
	if node.Member == nil {
		return e.newError(node, "member access missing member"), true
	}
	if helper := e.namedHelperReceiver(node.Object, ctx); helper != nil {
		if result, handled := e.evalExplicitHelperCall(helper, node.Member, nil, node, ctx); handled {
			return result, true
		}
		return e.readExplicitHelperMember(helper, node.Member, node, ctx), true
	}

	// JSON namespace bare access (JSON.NewObject / JSON.NewArray, invoked without
	// parentheses) must be handled before `JSON` is evaluated as an identifier.
	if e.isJSONNamespaceObject(node.Object, ctx) {
		return e.evalJSONNamespaceCall(node.Member.Value, nil, node, ctx), true
	}
	if unit := e.builtinNamespace(node.Object, ctx); unit != "" {
		if info := e.SemanticInfo(); info == nil || info.BuiltinNamespace(node.Object) == "" {
			if sig, ok := builtins.DefaultRegistry.GetSignature(node.Member.Value); ok && sig.AcceptsArgCount(0) && !e.memberWantsMethodPointer(node, ctx) {
				return e.evalUnitBuiltinCall(unit, node.Member, nil, node, ctx), true
			}
		}
		return e.unitBuiltinPointer(unit, node.Member, node), true
	}

	if value, handled := e.readUnitQualifiedMember(node, ctx); handled {
		return value, true
	}

	obj := e.normalizeMemberReceiver(e.Eval(node.Object, ctx), node.Object, node, ctx)
	if isError(obj) {
		return obj, true
	}
	if ctx.Exception() != nil {
		return &runtime.NilValue{}, true
	}
	return obj, false
}

func (e *Evaluator) readUnitQualifiedMember(node *ast.MemberAccessExpression, ctx *ExecutionContext) (Value, bool) {
	wantMethodPointer := e.memberWantsMethodPointer(node, ctx)
	// An assignment-selected call is performed by the member visitor's tail.
	// Return the original routine here, even when its result is a scalar.
	if e.SemanticInfo() != nil && e.SemanticInfo().IsImplicitCall(node) {
		wantMethodPointer = true
	}
	unit := e.unitReceiver(node.Object, ctx)
	if unit == "" {
		return nil, false
	}
	if info := e.SemanticInfo(); info != nil {
		if class, ok := info.GetResolvedType(node.Member).(*types.ClassType); ok {
			value, err := e.typeSystem.CreateClassValue(class.Name)
			if err != nil {
				return e.newError(node, "%s", err.Error()), true
			}
			return value, true
		}
	}
	if overloads := e.visibleFunctions(unit, node.Member); len(overloads) > 0 {
		if !wantMethodPointer {
			for _, function := range overloads {
				if allParametersHaveDefaults(function) {
					return e.executeQualifiedFunctionCall(unit, node.Member, nil, node, ctx), true
				}
			}
		}
		return createFunctionPointerFromDecl(overloads[0], ctx.Env()), true
	}
	if value, ok := e.qualifiedSlot(unit, node.Member, ctx).get(); ok && value != nil {
		return value, true
	}
	return e.newError(node, "qualified name '%s.%s' cannot be used as a value (functions must be called)", unit, node.Member.Value), true
}

// unitReceiver consumes the analyzer's lexical binding. A dotted name must
// have been selected during analysis, since loaded units may be private to
// other units and the caller's environment can shadow an imported prefix.
func (e *Evaluator) unitReceiver(object ast.Expression, ctx *ExecutionContext) string {
	if e.UnitRegistry() == nil {
		return ""
	}
	if info := e.SemanticInfo(); info != nil {
		if unit := info.UnitReceiver(object); unit != "" {
			return unit
		}
		if info.GetResolvedType(object) != nil {
			return ""
		}
	}
	// Direct evaluator callers may supply unannotated single-name receivers.
	if name, ok := object.(*ast.Identifier); ok && !e.hasValueReceiver(name.Value, ctx) {
		if _, exists := e.UnitRegistry().GetUnit(name.Value); exists {
			return name.Value
		}
	}
	return ""
}

// Unchecked code can reach an implicit Self field or property before a
// unit of the same name. Probe the declaration without executing a getter.
func (e *Evaluator) hasValueReceiver(name string, ctx *ExecutionContext) bool {
	if _, exists := ctx.Env().Get(name); exists {
		return true
	}
	return e.identifierIsInstanceMember(name, ctx)
}

// normalizeMemberReceiver dereferences storage and invokes an implicit callable
// once, before a member read or a read-modify-write captures the receiver.
func (e *Evaluator) normalizeMemberReceiver(obj Value, expression ast.Expression, node ast.Node, ctx *ExecutionContext) Value {
	if isError(obj) {
		return obj
	}
	if ctx.Exception() != nil {
		return &runtime.NilValue{}
	}
	if refVal, isRef := obj.(ReferenceAccessor); isRef {
		deref, err := refVal.Dereference()
		if err != nil {
			if raised, handled := e.raiseBoundExceededError(err, ctx); handled {
				return raised
			}
			return e.newError(node, "failed to dereference: %s", err.Error())
		}
		obj = deref
	}

	// A parameterless callable in the receiver position is invoked before the
	// member is looked up, mirroring the analyzer: `proc.ClassName` reads the
	// member of what `proc` returns (func_ptr_symbol_field). A nil pointer is
	// left alone so member access on it keeps its existing diagnostic.
	if callable, isCallable := obj.(FunctionPointerCallable); isCallable && !callable.IsNil() {
		invoked := e.autoInvokeValueContext(obj, expression, ctx)
		if isError(invoked) {
			return invoked
		}
		if ctx.Exception() != nil {
			return &runtime.NilValue{}
		}
		obj = invoked
	}
	return obj
}

// Dispatch on the captured receiver so bare calls use ordinary overloads
// and defaults without evaluating the receiver expression twice.
func (e *Evaluator) dispatchBareRecordMethod(obj Value, node *ast.MemberAccessExpression, ctx *ExecutionContext) Value {
	call := &ast.MethodCallExpression{BaseNode: node.BaseNode, Object: node.Object, Method: node.Member}
	return e.DispatchMethodCall(obj, node.Member.Value, nil, call, ctx)
}

// readResolvedMember preserves the original expression's static dispatch and
// source positions while reading from an already evaluated receiver.
//
//nolint:gocyclo // Existing member-read dispatch, shared without changing its cases.
func (e *Evaluator) readResolvedMember(node *ast.MemberAccessExpression, obj Value, ctx *ExecutionContext) Value {
	wantMethodPointer := e.memberWantsMethodPointer(node, ctx)
	memberName := node.Member.Value

	// Member access on a JSON value (v.foo, v.length) yields another JSON value.
	if isJSONBoxed(obj) {
		return e.evalJSONValueMember(jsonValueOf(obj), memberName)
	}

	// ByteBuffer members double as parameterless calls (b.Length, b.ToJSON,
	// b.GetByte), so route them through the same intrinsic dispatcher.
	if _, isBuffer := obj.(*runtime.ByteBufferValue); isBuffer {
		return e.DispatchByteBufferMethod(obj, memberName, nil, node, ctx)
	}

	// Associative array parameterless members (a.Keys, a.Length, a.Count, a.Clear).
	if assoc, ok := obj.(*runtime.AssociativeArrayValue); ok {
		if result, handled := e.evalAssociativeArrayMethod(assoc, memberName, nil, node, ctx); handled {
			return result
		}
	}

	// Alias/static-type helper binding: the analyzer records the receiver's
	// static type when a helper resolved against it (strict helper semantics
	// dispatch on the declared type, not the dynamic one).
	if !isCurrentHelperMethod(ctx, memberName) {
		for _, helper := range e.staticReceiverHelpers(node.Member, ctx) {
			if result := e.findHelperMethodInHelper(helper, memberName); result != nil {
				if zeroArg := zeroArgHelperOverload(result); zeroArg != nil && result.BuiltinSpec == "" {
					callResult := *result
					callResult.Method = zeroArg
					return e.CallHelperMethod(&callResult, obj, nil, node, ctx)
				}
			}
		}
	}

	// Record instance check via type assertion (RecordValue.Type() returns specific names like "TPoint")
	if recVal, ok := obj.(RecordInstanceValue); ok {
		// Direct field access
		if fieldVal, found := recVal.GetRecordField(memberName); found {
			return fieldVal
		}

		if recVal.HasRecordMethod(memberName) {
			if result, handled := e.tryMixedRecordCall(obj, memberName, nil, node, ctx); handled {
				return result
			}
			return e.dispatchBareRecordMethod(obj, node, ctx)
		}

		if rec, ok := obj.(*runtime.RecordValue); ok && rec.RecordType != nil {
			recordType := e.typeSystem.LookupRecord(rec.RecordType.Name)
			if recordType != nil {
				normalizedMember := ident.Normalize(memberName)
				if val, found := recordType.Constants[normalizedMember]; found {
					return val
				}
				if val, found := recordType.ClassVars[normalizedMember]; found {
					return val
				}
				if recordType.HasStaticMethod(memberName) {
					return e.dispatchBareRecordMethod(obj, node, ctx)
				}
			}
		}

		if recVal.HasRecordProperty(memberName) {
			if rec, ok := obj.(*runtime.RecordValue); ok {
				propDesc := rec.LookupProperty(memberName)
				if propDesc != nil {
					if propInfo, ok := propDesc.Impl.(*types.RecordPropertyInfo); ok {
						return e.executeRecordPropertyRead(obj, propInfo, node, ctx)
					}
				}
			}
			return e.newError(node, "property '%s' not found in record '%s'", memberName, recVal.GetRecordTypeName())
		}

		// Helper properties
		if helper, propInfo := e.FindHelperProperty(ctx, obj, memberName); propInfo != nil {
			return e.executeHelperPropertyRead(helper, propInfo, obj, node, ctx)
		}

		// Helper methods (parameterless auto-invoke)
		if !isCurrentHelperMethod(ctx, memberName) {
			helperResult := e.FindHelperMethod(ctx, obj, memberName)
			if helperResult != nil {
				if helperResult.Method != nil && helperASTMethodEffectiveParamCount(helperResult.Method) == 0 {
					return e.CallHelperMethod(helperResult, obj, []Value{}, node, ctx)
				}
				if helperResult.BuiltinSpec != "" {
					return e.CallHelperMethod(helperResult, obj, []Value{}, node, ctx)
				}
			}
		}

		// Helper class consts/vars accessed through a record instance
		if val, found := e.findHelperClassMember(ctx, obj, memberName); found {
			return val
		}

		return e.newError(node, "field '%s' not found in record '%s'", memberName, recVal.GetRecordTypeName())
	}

	// Route based on object type
	switch runtime.KindOf(obj) {
	case runtime.KindObject:
		// Object instance. Helpers are checked before TObject built-ins so user
		// helpers can deliberately override members such as ClassName.
		objVal, ok := obj.(ObjectValue)
		if !ok {
			return e.newError(node, "internal error: OBJECT value does not implement ObjectValue interface")
		}

		// Accessing members of an explicitly freed object is a catchable runtime
		// error, reported at the member's position. Objects reclaimed by the
		// reference counter are exempt: go-dws releases eagerly in places where
		// DWScript keeps objects alive, so only explicit Free/Destroy is enforced.
		if objInst, ok := obj.(*runtime.ObjectInstance); ok && objInst.ExplicitlyFreed {
			return e.newError(node.Member, "Object already destroyed")
		}

		helpers := e.orderedHelpersForLookup(ctx, e.getHelpersForValue(obj))
		for _, helper := range helpers {
			for name, value := range helper.GetClassConsts() {
				if ident.Equal(name, memberName) {
					return value
				}
			}
			for name, value := range helper.GetClassVars() {
				if ident.Equal(name, memberName) {
					return value
				}
			}
			if propInfo, ownerHelperAny, found := helper.GetProperty(memberName); found && propInfo != nil {
				ownerHelper := ownerHelperAny
				return e.executeHelperPropertyRead(ownerHelper, propInfo, obj, node, ctx)
			}
			if !isCurrentHelperMethod(ctx, memberName) {
				helperResult := e.findHelperMethodInHelper(helper, memberName)
				if helperResult != nil {
					if helperResult.Method != nil && helperASTMethodEffectiveParamCount(helperResult.Method) == 0 {
						return e.CallHelperMethod(helperResult, obj, []Value{}, node, ctx)
					}
					if helperResult.BuiltinSpec != "" {
						return e.CallHelperMethod(helperResult, obj, []Value{}, node, ctx)
					}
				}
			}
		}

		// In a function-pointer context the intrinsic members are captured
		// rather than read, so `a.Add(obj.ClassName)` stores a callable into an
		// `array of function : String` (func_ptr_classname). A user-declared
		// method of the same name still owns the reference.
		if isIntrinsicClassMemberName(memberName) && wantMethodPointer {
			return e.instanceMemberPointer(objVal, obj, memberName, node, ctx)
		}

		// Built-in TObject properties (ClassName, ClassType).
		// A user-declared ClassName method callable with zero arguments hides
		// the builtin (falls through to the method auto-invoke below).
		if ident.Equal(memberName, "ClassName") && !e.userMethodHidesBuiltin(obj, memberName) {
			return classNameValue(objVal.ClassName())
		}
		if ident.Equal(memberName, "ClassType") {
			// GetClassType() returns classTypeProxy, convert to proper ClassValue
			className := objVal.ClassName()
			classVal, err := e.typeSystem.CreateClassValue(className)
			if err != nil {
				return e.newError(node, "%s", err.Error())
			}
			if val, ok := classVal.(Value); ok {
				return val
			}
			return e.newError(node, "internal error: ClassValue conversion failed")
		}
		if ident.Equal(memberName, "ClassParent") {
			// ClassParent is callable on an instance too; return the parent class
			// reference, or nil for a root class (TObject).
			if meta := e.getClassMetadataFromValue(obj); meta != nil && meta.Parent != nil {
				return e.makeClassValue(node, meta.Parent.Name)
			}
			return &runtime.NilValue{}
		}

		// Property access (with recursion protection)
		propCtx := ctx.PropContext()
		if propCtx == nil || (!propCtx.InPropertyGetter && !propCtx.InPropertySetter) {
			if objVal.HasProperty(memberName) && !e.memberSelectsMethod(node) {
				propValue := objVal.ReadProperty(memberName, func(propInfo any) Value {
					return e.executePropertyRead(obj, propInfo, node, ctx)
				})
				if propValue != nil {
					return propValue
				}
			}
		}

		// Field access (resolved against the static class of the object
		// expression, which matters for shadowed fields)
		if fieldValue := getFieldWithStaticClass(objVal, memberName, e.staticClassNameOf(node.Object, ctx)); fieldValue != nil {
			return fieldValue
		}

		// Class variable access
		if classVarValue, found := objVal.GetClassVar(memberName); found {
			return classVarValue
		}

		// Class constant access
		if classMetaVal, ok := obj.(ClassMetaProvider); ok {
			if constValue, found := classMetaVal.GetClassConstantBySpec(memberName); found {
				return constValue
			}
		}

		if result, found := e.readObjectMethod(objVal, node, wantMethodPointer, ctx); found {
			return result
		}

		// Helper methods (parameterless auto-invoke)
		if !isCurrentHelperMethod(ctx, memberName) {
			helperResult := e.FindHelperMethod(ctx, obj, memberName)
			if helperResult != nil {
				if helperResult.Method != nil && helperASTMethodEffectiveParamCount(helperResult.Method) == 0 {
					return e.CallHelperMethod(helperResult, obj, []Value{}, node, ctx)
				}
				if helperResult.BuiltinSpec != "" {
					return e.CallHelperMethod(helperResult, obj, []Value{}, node, ctx)
				}
			}
		}

		return e.newError(node, "field '%s' not found in class '%s'", memberName, objVal.ClassName())

	case runtime.KindInterface:
		// Interface instance: verify member exists, access underlying object
		ifaceVal, ok := obj.(InterfaceInstanceValue)
		if !ok {
			return e.newError(node, "internal error: INTERFACE value does not implement InterfaceInstanceValue interface")
		}

		underlying := ifaceVal.GetUnderlyingObjectValue()
		if underlying == nil {
			return e.newError(node.Member, "Interface is nil")
		}

		// Property access via interface metadata
		if accessor, ok := obj.(PropertyAccessor); ok {
			if propDesc := accessor.LookupProperty(memberName); propDesc != nil {
				if objVal, ok := underlying.(ObjectValue); ok {
					return e.executePropertyRead(objVal, propDesc.Impl, node, ctx)
				}
				return e.newError(node, "internal error: interface underlying value does not implement ObjectValue")
			}
		}

		// Method access via underlying object
		if ifaceVal.HasInterfaceMethod(memberName) {
			if objVal, ok := underlying.(ObjectValue); ok {
				if wantMethodPointer {
					if methodDecl := objVal.GetMethodDecl(memberName); methodDecl != nil {
						return e.createFunctionPointerFromDecl(methodDecl, underlying, ctx)
					}
					return e.newError(node, "method '%s' not found", memberName)
				}

				// The interface decides which arguments may be omitted. Dispatch
				// on the captured receiver so its expression runs only once.
				if instance, ok := obj.(*runtime.InterfaceInstance); ok {
					if method, ok := instance.Interface.GetMethod(memberName).(*ast.FunctionDecl); ok && method != nil && allParametersHaveDefaults(method) {
						return e.dispatchInterfaceMethodDirect(instance, memberName, nil, node, ctx)
					}
				}

				// Return function pointer for methods with parameters
				result, created := objVal.CreateMethodPointer(memberName, func(methodDecl *runtime.MethodMetadata) Value {
					return e.createFunctionPointerFromDecl(methodDecl, underlying, ctx)
				})
				if created {
					return result
				}
			}
			return e.newError(node, "internal error: interface underlying value does not implement ObjectValue")
		}

		return e.newError(node, "member '%s' not found on interface '%s'", memberName, ifaceVal.InterfaceName())

	case runtime.KindClass:
		// CLASS and CLASSINFO both implement ClassMetaValue
		fallthrough

	case runtime.KindClassInfo:
		// Metaclass access: ClassName, ClassParent, ClassType, class vars/consts
		classMetaVal, ok := obj.(ClassMetaValue)
		if !ok {
			return e.newError(node, "internal error: %s value does not implement ClassMetaValue interface", obj.Type())
		}
		return e.resolveClassMetaMember(obj, classMetaVal, memberName, node, ctx)

	case runtime.KindRecordType:
		// Static record access: constants, class vars, static methods
		recTypeVal, ok := obj.(*RecordTypeValue)
		if !ok {
			return e.newError(node, "internal error: RECORD_TYPE value is not *RecordTypeValue")
		}

		normalizedMember := ident.Normalize(memberName)

		// Constants
		if val, found := recTypeVal.Constants[normalizedMember]; found {
			return val
		}

		// Class variables
		if val, found := recTypeVal.ClassVars[normalizedMember]; found {
			return val
		}

		if recTypeVal.RecordType != nil && recTypeVal.RecordType.Properties != nil {
			if propInfo, found := recTypeVal.RecordType.Properties[normalizedMember]; found {
				return e.recordMetaPropertyRead(recTypeVal, propInfo, nil, node, ctx)
			}
		}

		// Static methods (Class Methods)
		if recTypeVal.HasStaticMethod(memberName) {
			return e.dispatchBareRecordMethod(obj, node, ctx)
		}

		// Helper class consts/vars/methods declared for the record type
		if helpersAny := e.getHelpersForValue(obj); helpersAny != nil {
			for _, helper := range e.orderedHelpersForLookup(ctx, helpersAny) {
				for name, v := range helper.GetClassConsts() {
					if ident.Equal(name, memberName) {
						return v
					}
				}
				for name, v := range helper.GetClassVars() {
					if ident.Equal(name, memberName) {
						return v
					}
				}
				if helperResult := e.findHelperMethodInHelper(helper, memberName); helperResult != nil {
					if zeroArg := zeroArgHelperOverload(helperResult); zeroArg != nil && zeroArg.IsClassMethod && helperResult.BuiltinSpec == "" {
						callResult := *helperResult
						callResult.Method = zeroArg
						return e.CallHelperMethod(&callResult, obj, []Value{}, node, ctx)
					}
				}
			}
		}

		if helper, prop := e.FindHelperProperty(ctx, obj, memberName); prop != nil {
			return e.executeHelperPropertyRead(helper, prop, obj, node, ctx)
		}
		return e.newError(node, "member '%s' not found in record type '%s'", memberName, recTypeVal.GetRecordTypeName())

	case runtime.KindTypeCast:
		// Type cast: use static type for class var lookup (TBase(child).ClassVar)
		typeCastVal, ok := obj.(TypeCastAccessor)
		if !ok {
			return e.newError(node, "internal error: TYPE_CAST value does not implement TypeCastAccessor interface")
		}

		// Static class variable lookup (key behavior of type casts)
		if classVarValue, found := typeCastVal.GetStaticClassVar(memberName); found {
			return classVarValue
		}

		// The cast selects the constant's declaring hierarchy even when a
		// derived instance shadows the name with a different value.
		if static, ok := e.lookupVisibleClass(typeCastVal.GetStaticTypeName(), ctx).(runtime.ClassConstantProvider); ok {
			if v, found := static.GetClassConstant(memberName); found {
				return v
			}
		}

		// Field and property access on wrapped object
		wrappedValue := castReceiver(typeCastVal)
		if _, nilObject := wrappedValue.(*runtime.NilValue); nilObject {
			return e.readResolvedMember(node, wrappedValue, ctx)
		}
		if objVal, ok := wrappedValue.(ObjectValue); ok {
			if ident.Equal(memberName, "ClassName") {
				return classNameValue(objVal.ClassName())
			}
			if ident.Equal(memberName, "ClassType") {
				className := objVal.ClassName()
				classVal, err := e.typeSystem.CreateClassValue(className)
				if err != nil {
					return e.newError(node, "%s", err.Error())
				}
				if val, ok := classVal.(Value); ok {
					return val
				}
				return e.newError(node, "internal error: ClassValue conversion failed")
			}

			// Field access uses the cast's static type, which matters for
			// shadowed fields (TBase(child).Field reads TBase's slot).
			if fieldValue := getFieldWithStaticClass(objVal, memberName, typeCastVal.GetStaticTypeName()); fieldValue != nil {
				return fieldValue
			}
			// Class properties are statically bound, like the fields above:
			// TBase(child).ClassProp reads TBase's declaration even when child's
			// dynamic class redeclares the same name.
			if pInfo := e.staticClassPropertyOf(objVal, memberName, typeCastVal.GetStaticTypeName()); pInfo != nil && !e.memberSelectsMethod(node) {
				// A field-backed class property resolves its read specifier against
				// the cast's static class too. Going through executePropertyRead
				// with the wrapped receiver would hit the child's GetClassVar and
				// make TBase(child).ClassProp disagree with TBase(child).ClassVar.
				if pInfo.ReadKind == types.PropAccessField {
					if classVarValue, found := typeCastVal.GetStaticClassVar(pInfo.ReadSpec); found {
						return classVarValue
					}
				}
				return e.executePropertyRead(wrappedValue, pInfo, node, ctx)
			}
			if objVal.HasProperty(memberName) && !e.memberSelectsMethod(node) {
				propValue := objVal.ReadProperty(memberName, func(propInfo any) Value {
					return e.executePropertyRead(wrappedValue, propInfo, node, ctx)
				})
				if propValue != nil && runtime.KindOf(propValue) != runtime.KindError {
					return propValue
				}
			}

			if result, found := e.readObjectMethod(objVal, node, wantMethodPointer, ctx); found {
				return result
			}
		}

		// Helper methods on wrapped value
		if wrappedValue != nil {
			helperResult := e.FindHelperMethod(ctx, wrappedValue, memberName)
			if helperResult != nil {
				if helperResult.Method != nil && helperASTMethodEffectiveParamCount(helperResult.Method) == 0 {
					return e.CallHelperMethod(helperResult, wrappedValue, []Value{}, node, ctx)
				}
				if helperResult.BuiltinSpec != "" {
					return e.CallHelperMethod(helperResult, wrappedValue, []Value{}, node, ctx)
				}
			}
		}

		// A class property contributed by a helper binds to the cast's static class,
		// like the class properties above: TBase(child).HelperClassProp must read the
		// helper declared for TBase even when child's own helper redeclares the name.
		if staticMeta := e.staticClassMetaOf(typeCastVal); staticMeta != nil {
			if helper, pInfo := e.FindHelperProperty(ctx, staticMeta, memberName); pInfo != nil && pInfo.IsClassProperty {
				return e.executeHelperPropertyRead(helper, pInfo, staticMeta, node, ctx)
			}
		}

		// Instance helper properties still take the wrapped receiver.
		if wrappedValue != nil {
			if helper, pInfo := e.FindHelperProperty(ctx, wrappedValue, memberName); pInfo != nil && !pInfo.IsClassProperty {
				return e.executeHelperPropertyRead(helper, pInfo, wrappedValue, node, ctx)
			}
		}

		return e.newError(node, "member '%s' not found", memberName)

	case runtime.KindTypeMeta:
		// Enum type meta access (TColor.Red, TColor.Low/High)
		enumMeta, ok := obj.(EnumTypeMetaDispatcher)
		if !ok {
			return e.newError(node, "internal error: TYPE_META value does not implement EnumTypeMetaDispatcher")
		}

		// Non-enum type meta: check helpers
		if !enumMeta.IsEnumTypeMeta() {
			// Metaclass reference (e.g. `TClass = class of TObject`): a class-of type
			// used as a value. Resolve class members (ClassName, ClassParent, ClassType,
			// class methods/consts) against the referenced class.
			if tmv, ok := obj.(*runtime.TypeMetaValue); ok {
				// An alias for a class (`type TMyControl = TObject;`) reaches
				// here as a type meta over the class itself rather than over a
				// `class of`; both name the same class members.
				className := ""
				switch underlying := types.GetUnderlyingType(tmv.TypeInfo).(type) {
				case *types.ClassOfType:
					if underlying.ClassType != nil {
						className = underlying.ClassType.Name
					}
				case *types.ClassType:
					className = underlying.Name
				}
				if className != "" {
					classVal := e.makeClassValue(node, className)
					if !isError(classVal) {
						if classMetaVal, ok := classVal.(ClassMetaValue); ok {
							return e.resolveClassMetaMember(classVal, classMetaVal, memberName, node, ctx)
						}
					}
				}
			}
			if helper, propInfo := e.FindHelperProperty(ctx, obj, memberName); propInfo != nil {
				return e.executeHelperPropertyRead(helper, propInfo, obj, node, ctx)
			}
			// Helper class consts and class vars accessed through a type's metaclass
			// (e.g. `String.Hello`, `TMyArray.ByeBye`).
			if val, found := e.findHelperClassMember(ctx, obj, memberName); found {
				return val
			}
			// Helper class methods reachable through the target type's meta
			// value (e.g. `IMy.SayHello`, `TObject.ClassName`).
			for _, helper := range e.orderedHelpersForLookup(ctx, e.getHelpersForValue(obj)) {
				if !isCurrentHelperMethod(ctx, memberName) {
					helperResult := e.findHelperMethodInHelper(helper, memberName)
					if helperResult != nil {
						if helperResult.Method != nil && helperASTMethodEffectiveParamCount(helperResult.Method) == 0 {
							return e.CallHelperMethod(helperResult, obj, []Value{}, node, ctx)
						}
						if helperResult.Method == nil && helperResult.BuiltinSpec != "" {
							return e.CallHelperMethod(helperResult, obj, []Value{}, node, ctx)
						}
					}
				}
			}
			// Helper type referenced by name (e.g. TStringHelper.CountIt):
			// resolve class members against the helper itself. The type-meta
			// resolves to the helper's target type, so prefer the source
			// identifier for the helper name.
			helperName := ""
			if objIdent, ok := node.Object.(*ast.Identifier); ok {
				helperName = objIdent.Value
			} else if tmv, ok := obj.(*runtime.TypeMetaValue); ok {
				helperName = tmv.TypeName
			}
			if helperName != "" {
				if h := e.lookupMutableHelper(helperName); h != nil {
					if helperResult := e.findHelperMethodInHelper(h, memberName); helperResult != nil {
						if (helperResult.Method != nil && helperASTMethodEffectiveParamCount(helperResult.Method) == 0) ||
							(helperResult.Method == nil && helperResult.BuiltinSpec != "") {
							return e.CallHelperMethod(helperResult, obj, []Value{}, node, ctx)
						}
					}
					for name, v := range h.GetClassConsts() {
						if ident.Equal(name, memberName) {
							return v
						}
					}
					for name, v := range h.GetClassVars() {
						if ident.Equal(name, memberName) {
							return v
						}
					}
				}
			}
			return e.newError(node, "member '%s' not found on value of type '%s'", memberName, obj.Type())
		}

		// Low/High properties
		normalizedMember := ident.Normalize(memberName)
		if normalizedMember == "low" {
			return &runtime.IntegerValue{Value: enumMeta.EnumLow()}
		}
		if normalizedMember == "high" {
			return &runtime.IntegerValue{Value: enumMeta.EnumHigh()}
		}

		// Enum value by name
		if enumVal := enumMeta.GetEnumValue(memberName); enumVal != nil {
			return enumVal
		}

		return e.newError(node, "enum value '%s' not found in enum type", memberName)

	case runtime.KindNil:
		// nil.Free is allowed (no-op)
		if ident.Equal(memberName, "Free") {
			return &runtime.NilValue{}
		}

		// Typed nil can access class vars, but not instance members
		if nilVal, ok := obj.(NilAccessor); ok {
			if typedClassName := nilVal.GetTypedClassName(); typedClassName != "" {
				// Look up class and access class variable
				if cv, err := e.typeSystem.CreateClassValue(typedClassName); err == nil && cv != nil {
					if classMetaVal, ok := cv.(ClassMetaValue); ok {
						if classVarValue, found := classMetaVal.GetClassVar(memberName); found {
							return classVarValue
						}
					}
				}
			}
		}

		// DWScript statically dispatches non-virtual instance methods, so a
		// parameterless one can be auto-invoked on a nil receiver (the error
		// only surfaces if the body dereferences Self).
		if classInfo := e.staticClassInfoForNilReceiver(obj, node.Object); classInfo != nil {
			if method := classInfo.LookupMethod(memberName); method != nil &&
				isNonVirtualInstanceMethod(classInfo, method) && len(method.Parameters) == 0 {
				return e.executeMethodWithClassInfo(obj, classInfo, method, nil, ctx)
			}
		}

		// Exception.StackTrace is a magic getter in DWScript, not a field
		// dereference, so it answers '' on a nil reference. That is what makes
		// `PrintLn(ExceptObject.StackTrace)` outside an except block legal.
		if ident.Equal(memberName, "StackTrace") && isExceptionClassInfo(e.staticClassInfoForNilReceiver(obj, node.Object)) {
			return &runtime.StringValue{Value: ""}
		}

		// Instance member access on nil is an error, reported at the member's
		// position. A nil metaclass gets its own message (see nilReceiverMessage).
		return e.newError(node.Member, "%s", e.nilReceiverMessage(obj, node.Object, ctx))

	case runtime.KindEnum:
		// Enum value properties (.Value, helpers)
		enumVal, ok := obj.(EnumAccessor)
		if !ok {
			return e.newError(node, "internal error: ENUM value does not implement EnumAccessor interface")
		}

		// Built-in .Value property
		if ident.Equal(memberName, "Value") {
			return &runtime.IntegerValue{Value: enumVal.GetOrdinal()}
		}

		// Helper methods (.Name, .ToString, etc.)
		if !isCurrentHelperMethod(ctx, memberName) {
			helperResult := e.FindHelperMethod(ctx, obj, memberName)
			if helperResult != nil {
				if helperResult.Method != nil && helperASTMethodEffectiveParamCount(helperResult.Method) == 0 {
					return e.CallHelperMethod(helperResult, obj, []Value{}, node, ctx)
				}
				if helperResult.BuiltinSpec != "" {
					return e.CallHelperMethod(helperResult, obj, []Value{}, node, ctx)
				}
			}
		}

		// Helper properties
		helpers := e.getHelpersForValue(obj)
		for idx := len(helpers) - 1; idx >= 0; idx-- {
			helper := helpers[idx]
			if propInfo, ownerHelperAny, found := helper.GetProperty(memberName); found && propInfo != nil {
				return e.executeHelperPropertyRead(ownerHelperAny, propInfo, obj, node, ctx)
			}
		}

		return e.newError(node, "member '%s' not found on enum value", memberName)

	default:
		// Other types (STRING, INTEGER, FLOAT, BOOLEAN, ARRAY): check helpers

		helpers := e.getHelpersForValue(obj)
		if info := e.SemanticInfo(); info != nil {
			if alias, ok := info.GetResolvedType(node.Object).(*types.TypeAlias); ok {
				// Scalar values retain their representation, while strict helpers
				// bind to the receiver's declared alias identity.
				helpers = append(e.typeSystem.LookupHelpers(alias.Name), helpers...)
			}
		}
		helpers = e.orderedHelpersForLookup(ctx, helpers)
		for _, helper := range helpers {
			for name, value := range helper.GetClassConsts() {
				if ident.Equal(name, memberName) {
					return value
				}
			}
			for name, value := range helper.GetClassVars() {
				if ident.Equal(name, memberName) {
					return value
				}
			}
			if propInfo, ownerHelperAny, found := helper.GetProperty(memberName); found && propInfo != nil {
				return e.executeHelperPropertyRead(ownerHelperAny, propInfo, obj, node, ctx)
			}
			if !isCurrentHelperMethod(ctx, memberName) {
				helperResult := e.findHelperMethodInHelper(helper, memberName)
				if helperResult != nil {
					if zeroArg := zeroArgHelperOverload(helperResult); zeroArg != nil && helperResult.BuiltinSpec == "" {
						callResult := *helperResult
						callResult.Method = zeroArg
						return e.CallHelperMethod(&callResult, obj, []Value{}, node, ctx)
					}
					if helperResult.BuiltinSpec != "" {
						return e.CallHelperMethod(helperResult, obj, []Value{}, node, ctx)
					}
				}
			}
		}

		return e.newError(node, "member '%s' not found on value of type '%s'", memberName, obj.Type())
	}
}

// makeClassValue builds a class (metaclass) reference value for the named class,
// returning an error value if the class cannot be resolved.
func (e *Evaluator) makeClassValue(node ast.Node, className string) Value {
	classValAny, err := e.typeSystem.CreateClassValue(className)
	if err != nil {
		return e.newError(node, "%s", err.Error())
	}
	if cv, ok := classValAny.(Value); ok && cv != nil {
		return cv
	}
	return e.newError(node, "internal error: class value factory returned non-Value type for '%s'", className)
}

// memberWantsMethodPointer reports whether the analyzer annotated this member
// access with a function/method pointer type — i.e. a method reference should
// become a bound method pointer instead of being auto-invoked.
func (e *Evaluator) memberWantsMethodPointer(node *ast.MemberAccessExpression, ctx *ExecutionContext) bool {
	if e.SemanticInfo() == nil {
		return false
	}
	kind := e.resolvedExpressionTypeKind(node, ctx)
	return kind == "FUNCTION_POINTER" || kind == "METHOD_POINTER"
}

// resolveClassMetaMember resolves a member access against a class/metaclass value
// (built-in properties, class vars/consts/properties, constructors, class methods,
// nested classes, and helpers). It is shared by the CLASS/CLASSINFO member path and
// by the metaclass (`class of X`) member path.
func (e *Evaluator) resolveClassMetaMember(obj Value, classMetaVal ClassMetaValue, memberName string, node *ast.MemberAccessExpression, ctx *ExecutionContext) Value {
	// Built-in properties. In a function-pointer context they are captured
	// rather than read, so `a.Add(TObject.ClassName)` stores a pointer into an
	// `array of function : String` (func_ptr_classname).
	if isIntrinsicClassMemberName(memberName) && node != nil && e.memberWantsMethodPointer(node, ctx) {
		// A class method of the same name owns the reference; the intrinsic is
		// only the fallback, matching how the analyzer resolved the node.
		return e.classMetaMemberPointer(classMetaVal, memberName, obj, node, ctx)
	}
	if ident.Equal(memberName, "ClassName") {
		return classNameValue(classMetaVal.GetClassName())
	}
	if ident.Equal(memberName, "ClassType") {
		return obj
	}
	if ident.Equal(memberName, "ClassParent") {
		if classInfo := classMetaVal.GetClassInfo(); classInfo != nil {
			if parent := classInfo.GetParent(); parent != nil {
				return e.makeClassValue(node, parent.GetName())
			}
		}
		// Root class (TObject): ClassParent is nil.
		return &runtime.NilValue{}
	}

	// Class variables and constants
	if val, found := classMetaVal.GetClassVar(memberName); found {
		return val
	}
	if val, found := classMetaVal.GetClassConstant(memberName); found {
		return val
	}

	if !e.memberSelectsMethod(node) {
		// Class properties (class property Counter: Integer read FCounter)
		if result, found := classMetaVal.ReadClassProperty(memberName, func(propInfo any) Value {
			classInfo := classMetaVal.GetClassInfo()
			if classInfo == nil {
				return e.newError(node, "class metadata unavailable for class property read")
			}
			typedPropInfo, ok := propInfo.(*types.PropertyInfo)
			if !ok {
				return e.newError(node, "invalid property info type for class property read")
			}
			return e.evalClassPropertyRead(classInfo, typedPropInfo, node, ctx)
		}); found {
			return result
		}

		// Instance properties backed by class vars/consts accessed via class name
		if classInfo := classMetaVal.GetClassInfo(); classInfo != nil {
			if propDesc := classInfo.LookupProperty(memberName); propDesc != nil {
				if propInfo, ok := propDesc.Impl.(*types.PropertyInfo); ok && !propInfo.IsClassProperty && propInfo.ReadKind == types.PropAccessField {
					if val, found := classMetaVal.GetClassVar(propInfo.ReadSpec); found {
						return val
					}
					if val, found := classMetaVal.GetClassConstant(propInfo.ReadSpec); found {
						return val
					}
				}
			}
		}
	}

	// Constructors: auto-invoke without parentheses. Construct directly from the
	// resolved metaclass value rather than re-evaluating node.Object — when this helper
	// is reached via the `class of X` (TYPE_META) delegation, node.Object evaluates to a
	// TypeMetaValue, not the class reference, which would break construction.
	if classMetaVal.HasConstructor(memberName) {
		result, invoked := classMetaVal.InvokeConstructor(memberName, func(_ *runtime.MethodMetadata) Value {
			return e.callClassConstructor(classMetaVal, memberName, []Value{}, node, ctx)
		})
		if invoked {
			return result
		}
	}
	if ident.Equal(memberName, "Create") && classMetaVal.GetClassInfo() != nil {
		return e.callClassConstructor(classMetaVal, memberName, []Value{}, node, ctx)
	}

	// Class methods: auto-invoke if parameterless, else return function pointer
	if classMetaVal.HasClassMethod(memberName) {
		// In a function-pointer context, bind a class-method pointer (carrying the
		// class-meta as receiver so ClassName resolves) instead of auto-invoking.
		if e.memberWantsMethodPointer(node, ctx) {
			if result, created := classMetaVal.CreateClassMethodPointer(memberName, func(methodDecl *runtime.MethodMetadata) Value {
				return e.createFunctionPointerFromDecl(methodDecl, obj, ctx)
			}); created {
				return result
			}
		}

		// Try parameterless auto-invoke
		result, invoked := classMetaVal.InvokeParameterlessClassMethod(memberName, func(methodDecl *runtime.MethodMetadata) Value {
			return e.executeClassMethodDirect(classMetaVal, methodDecl, nil, node, ctx)
		})
		if invoked {
			return result
		}

		// Return function pointer for class methods with parameters. Bind the
		// class-meta as receiver so ClassName resolves inside the pointed-to
		// class method (func_ptr5).
		result, created := classMetaVal.CreateClassMethodPointer(memberName, func(methodDecl *runtime.MethodMetadata) Value {
			return e.createFunctionPointerFromDecl(methodDecl, obj, ctx)
		})
		if created {
			return result
		}
	}

	// Nested class access
	if nestedClass := classMetaVal.GetNestedClass(memberName); nestedClass != nil {
		return nestedClass
	}

	if !isCurrentHelperMethod(ctx, memberName) {
		if helperResult := e.FindHelperMethod(ctx, obj, memberName); helperResult != nil {
			if helperResult.Method != nil && helperASTMethodEffectiveParamCount(helperResult.Method) == 0 {
				return e.CallHelperMethod(helperResult, obj, []Value{}, node, ctx)
			}
			if helperResult.BuiltinSpec != "" {
				return e.CallHelperMethod(helperResult, obj, []Value{}, node, ctx)
			}
		}
	}

	// Class properties contributed by a class helper. Only class properties are
	// reachable this way: an instance property declared in a helper still needs an
	// instance receiver, so it falls through to the not-found error below.
	if helper, propInfo := e.FindHelperProperty(ctx, obj, memberName); propInfo != nil && propInfo.IsClassProperty {
		return e.executeHelperPropertyRead(helper, propInfo, obj, node, ctx)
	}

	return e.newError(node, "member '%s' not found in class '%s'", memberName, classMetaVal.GetClassName())
}

// staticClassMetaOf resolves the metaclass value named by a type cast's static type,
// so members that bind statically (class vars, class properties) can be looked up
// against the cast rather than the wrapped value's dynamic class. Returns nil when
// the static type names no class.
func (e *Evaluator) staticClassMetaOf(typeCastVal TypeCastAccessor) Value {
	staticName := typeCastVal.GetStaticTypeName()
	if staticName == "" {
		return nil
	}
	classVal, err := e.typeSystem.CreateClassValue(staticName)
	if err != nil {
		return nil
	}
	return classVal
}

// classSelfForInstance resolves the class (metaclass) value for an instance, so a class
// method reached through that instance binds Self to the class rather than the object.
// If the class value cannot be resolved it falls back to the instance, preserving the
// previous behavior instead of failing the member access.
func (e *Evaluator) classSelfForInstance(objVal ObjectValue, obj Value) Value {
	if classValAny, err := e.typeSystem.CreateClassValue(objVal.ClassName()); err == nil {
		if cv, ok := classValAny.(Value); ok && cv != nil {
			return cv
		}
	}
	return obj
}

// executeCapturedParameterlessMember uses ordinary method dispatch on an already
// captured receiver. The callable probe does not select the final overload; the
// dispatch owner retains overload/default/class precedence and lifecycle guards.
// The call node carries source/static-owner information without receiver Eval.
func (e *Evaluator) executeCapturedParameterlessMember(obj Value, member *ast.MemberAccessExpression, ctx *ExecutionContext) Value {
	call := &ast.MethodCallExpression{
		BaseNode: ast.BaseNode{Token: member.Token},
		Object:   member.Object,
		Method:   member.Member,
	}
	return e.DispatchMethodCall(obj, member.Member.Value, nil, call, ctx)
}

// memberSelectsMethod preserves the static receiver's method selection when
// the runtime object also exposes an inherited property of the same name.
func (e *Evaluator) memberSelectsMethod(node *ast.MemberAccessExpression) bool {
	if info := e.SemanticInfo(); info != nil && node != nil {
		return info.IsMethodMember(node.Member)
	}
	return false
}

// readObjectMethod resolves a method on a captured receiver. A cast remains
// in the call AST for static lookup without evaluating the receiver twice.
func (e *Evaluator) readObjectMethod(obj ObjectValue, node *ast.MemberAccessExpression, wantMethodPointer bool, ctx *ExecutionContext) (Value, bool) {
	memberName := node.Member.Value
	// Method access: auto-invoke if parameterless, else return function pointer
	if obj.HasMethod(memberName) {
		if wantMethodPointer {
			if methodDecl := obj.GetMethodDecl(memberName); methodDecl != nil {
				return e.createFunctionPointerFromDecl(methodDecl, obj, ctx), true
			}
			return e.newError(node, "method '%s' not found", memberName), true
		}

		// Try parameterless auto-invoke first
		result, invoked := obj.InvokeParameterlessMethod(memberName, func(_ *runtime.MethodMetadata) Value {
			return e.executeCapturedParameterlessMember(obj, node, ctx)
		})
		if invoked {
			return result, true
		}

		// Return function pointer for methods with parameters
		result, created := obj.CreateMethodPointer(memberName, func(methodDecl *runtime.MethodMetadata) Value {
			return e.createFunctionPointerFromDecl(methodDecl, obj, ctx)
		})
		if created {
			return result, true
		}
	}

	// A class method pointer binds the metaclass as Self. For an implicit
	// call, dispatch on the instance to retain the declared receiver type.
	if method := obj.GetClassMethodDecl(memberName); method != nil {
		if !wantMethodPointer && len(method.Parameters) == 0 {
			return e.executeCapturedParameterlessMember(obj, node, ctx), true
		}
		return e.createFunctionPointerFromDecl(method, e.classSelfForInstance(obj, obj), ctx), true
	}
	return nil, false
}
