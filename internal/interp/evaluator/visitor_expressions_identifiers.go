package evaluator

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// This file contains visitor methods for identifier expression AST nodes.
// Identifiers include variable references, enum literals, and name resolution.

// VisitIdentifier evaluates an identifier (variable reference).
func (e *Evaluator) VisitIdentifier(node *ast.Identifier, ctx *ExecutionContext) Value {
	if value, handled := e.captureHelperIdentifier(node, ctx); handled {
		return value
	}
	if e.engineState != nil && e.engineState.SemanticInfo != nil {
		if binding, ok := e.engineState.SemanticInfo.EnumElementBinding(node); ok {
			return &runtime.EnumValue{EnumType: binding.EnumType, TypeName: binding.EnumType.Name, OrdinalValue: binding.Ordinal, ValueName: binding.Name}
		}
	}

	// Assignment analysis records call intent independently of the result type:
	// a factory may return a pointer that must be stored without another call.
	implicitCall := e.engineState != nil && e.engineState.SemanticInfo != nil && e.engineState.SemanticInfo.IsImplicitCall(node)
	// Self keyword refers to current object instance
	if node.Value == "Self" {
		val, ok := ctx.Env().Get("Self")
		if !ok {
			return e.newError(node, "Self used outside method context")
		}
		// Environment stores interface{}, cast to Value
		if selfVal, ok := val.(Value); ok {
			return selfVal
		}
		return e.newError(node, "Self has invalid type")
	}

	// Nested (scoped) function referenced by bare name: auto-invoke the
	// zero-argument overload (DWScript calls parameterless functions without
	// parentheses).
	if set := e.lookupLocalFunctions(node.Value, ctx); set != nil {
		if implicitCall {
			return e.callLocalFunctionSet(set, nil, node, ctx)
		}
		kind := ""
		if e.engineState != nil {
			kind = e.resolvedExpressionTypeKind(node, ctx)
		}
		if (kind == "FUNCTION_POINTER" || kind == "METHOD_POINTER") && len(set.Decls) > 0 {
			return createFunctionPointerFromDecl(set.Decls[0], set.env)
		}
		return e.callLocalFunctionSet(set, nil, node, ctx)
	}

	// A class method can have the same name as the intrinsic ClassName. Its
	// function Result alias occupies the local environment, but bare ClassName
	// still denotes the current class name inside that method.
	if ident.Equal(node.Value, "ClassName") {
		if self, hasSelf := ctx.Env().Get("Self"); !hasSelf || runtime.KindOf(self) != runtime.KindObject {
			if _, classMeta, ok := currentClassMetaValue(ctx); ok {
				return &runtime.StringValue{Value: classMeta.GetClassName()}
			}
		}
	}

	// Try to find identifier in current environment (variables, parameters, constants)
	if valRaw, ok := e.identifierSlot(node, ctx).get(); ok {
		// Check for nil value (can happen if variable declared but not initialized)
		if valRaw == nil {
			return e.newError(node, "variable '%s' is nil", node.Value)
		}
		val := valRaw
		// Check if this is an external variable (not yet supported)
		if extVar, ok := val.(ExternalVarAccessor); ok {
			return e.newError(node, "Unsupported external variable access: %s", extVar.ExternalVarName())
		}

		// Check if this is a lazy parameter (LazyThunk)
		// If so, force evaluation - each access re-evaluates the expression
		if thunk, ok := val.(LazyEvaluator); ok {
			return e.finishImplicitCallableRead(forceLazyArgument(thunk, ctx), node, ctx, implicitCall)
		}

		// Check if this is a var parameter (ReferenceValue)
		// If so, dereference it to get the actual value
		if refVal, ok := val.(ReferenceAccessor); ok {
			actualVal, err := refVal.Dereference()
			if err != nil {
				if raised, handled := e.raiseBoundExceededError(err, ctx); handled {
					return raised
				}
				return e.newError(node, "%s", err.Error())
			}
			return e.finishImplicitCallableRead(actualVal, node, ctx, implicitCall)
		}

		if meta, ok := val.(*runtime.TypeMetaValue); ok {
			return e.readTypeIdentifier(node, meta)
		}

		// Variable found - return the value directly
		// All value types (primitives, arrays, objects, records) can be returned as-is
		return e.finishImplicitCallableRead(val, node, ctx, implicitCall)
	}

	if implicitCall {
		return e.VisitCallExpression(&ast.CallExpression{
			BaseNode: node.BaseNode,
			Function: node,
		}, ctx)
	}

	// Check if we're in an instance method context (Self is bound)
	// When Self is bound, identifiers can refer to instance fields, class variables,
	// properties, methods (auto-invoked if zero params), or ClassName/ClassType
	if selfRaw, selfOk := ctx.Env().Get("Self"); selfOk {
		// A non-virtual method may execute with Self = nil (DWScript allows calling
		// non-virtual methods on nil references). Implicit-Self member access then
		// raises "Object not instantiated" at the member's position.
		if selfRaw != nil && runtime.KindOf(selfRaw) == runtime.KindNil {
			if e.identifierIsInstanceMember(node.Value, ctx) {
				return e.newError(node, "Object not instantiated")
			}
		}
		if selfVal := selfRaw; selfVal != nil && runtime.KindOf(selfVal) == runtime.KindObject {
			if objVal, ok := selfVal.(ObjectValue); ok {
				// Check for instance field. Bare identifiers resolve in the
				// static scope of the declaring method's class, which matters
				// for shadowed fields.
				if fieldValue := getFieldWithStaticClass(objVal, node.Value, currentMethodClassName(ctx)); fieldValue != nil {
					return fieldValue
				}
				// If the field exists but hasn't been set yet, DWScript semantics treat
				// it as nil (not an undefined identifier).
				if objInst, ok := selfVal.(*runtime.ObjectInstance); ok {
					if objInst.Class != nil && objInst.Class.FieldExists(ident.Normalize(node.Value)) {
						return &runtime.NilValue{}
					}
				}

				// Check for class variable
				if classVarValue, found := objVal.GetClassVar(node.Value); found {
					return classVarValue
				}
			}

			// Check for property - but skip if we're in a property getter/setter to prevent recursion
			propCtx := ctx.PropContext()
			if propCtx == nil || (!propCtx.InPropertyGetter && !propCtx.InPropertySetter) {
				// Use ObjectValue interface for direct property check
				// Use ObjectValue.ReadProperty with callback pattern
				if objVal, ok := selfVal.(ObjectValue); ok && objVal.HasProperty(node.Value) {
					propValue := objVal.ReadProperty(node.Value, func(propInfo any) Value {
						return e.executePropertyRead(selfVal, propInfo, node, ctx)
					})
					return propValue
				}
			}

			// Check for method - auto-invoke if parameterless, or create method pointer
			// Use ObjectValue interface for direct method check
			if objVal, ok := selfVal.(ObjectValue); ok && objVal.HasMethod(node.Value) {
				// A checked delegate context binds Self even when this method
				// takes no arguments. Ordinary value reads still invoke it.
				if e.engineState != nil && e.engineState.SemanticInfo != nil && e.engineState.SemanticInfo.IsMethodReference(node) {
					if method := objVal.GetMethodDecl(node.Value); method != nil {
						return e.createFunctionPointerFromDecl(method, selfVal, ctx)
					}
				}
				// Use InvokeParameterlessMethod with callback pattern
				if result, invoked := objVal.InvokeParameterlessMethod(node.Value, func(methodDecl *runtime.MethodMetadata) Value {
					return e.executeObjectMethodDirect(selfVal, methodDecl, nil, node, ctx)
				}); invoked {
					return result
				}
				// Use CreateMethodPointer with callback pattern
				if methodPtr, created := objVal.CreateMethodPointer(node.Value, func(methodDecl *runtime.MethodMetadata) Value {
					return e.createFunctionPointerFromDecl(methodDecl, selfVal, ctx)
				}); created {
					return methodPtr
				}
				// Method not found (shouldn't reach here due to HasMethod check above)
				return e.newError(node, "method '%s' not found", node.Value)
			}

			// Check for class (static) method invoked by bare name inside an
			// instance method. DWScript allows this; dispatch through the implicit
			// Self call path, which resolves class methods and binds the metaclass.
			if objVal, ok := selfVal.(ObjectValue); ok {
				if classMethodDecl := objVal.GetClassMethodDecl(node.Value); classMethodDecl != nil && len(classMethodDecl.Parameters) == 0 {
					callExpr := &ast.CallExpression{
						BaseNode:  ast.BaseNode{Token: node.Token},
						Function:  node,
						Arguments: nil,
					}
					return e.executeImplicitSelfCall(callExpr, node, ctx)
				}
			}

			// Check for ClassName special identifier (case-insensitive)
			if ident.Equal(node.Value, "ClassName") {
				if objVal, ok := selfVal.(ObjectValue); ok {
					return &runtime.StringValue{Value: objVal.ClassName()}
				}
			}

			// Check for ClassType special identifier (case-insensitive)
			if ident.Equal(node.Value, "ClassType") {
				if objVal, ok := selfVal.(ObjectValue); ok {
					// GetClassType() returns a classTypeProxy placeholder
					// We need to extract the class info and create a proper ClassValue
					// for helper method resolution to work properly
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
			}
		} else if recVal, ok := selfRaw.(*runtime.RecordValue); ok {
			normalized := ident.Normalize(node.Value)

			if fieldVal, exists := recVal.Fields[normalized]; exists {
				return fieldVal
			}

			if recVal.HasRecordMethod(node.Value) {
				callExpr := &ast.CallExpression{
					BaseNode: ast.BaseNode{
						Token: node.Token,
					},
					Function:  node,
					Arguments: nil,
				}
				return e.executeImplicitSelfCall(callExpr, node, ctx)
			}

			// Implicit-Self record property (e.g. inside a property read
			// expression referencing another property). Skip while executing a
			// getter/setter to prevent unbounded recursion.
			propCtx := ctx.PropContext()
			if (propCtx == nil || (!propCtx.InPropertyGetter && !propCtx.InPropertySetter)) &&
				recVal.HasRecordProperty(node.Value) {
				if propDesc := recVal.LookupProperty(node.Value); propDesc != nil {
					if propInfo, ok := propDesc.Impl.(*types.RecordPropertyInfo); ok {
						return e.executeRecordPropertyRead(recVal, propInfo, node, ctx)
					}
				}
			}
		}
	}

	// Check if we're in a class method context (__CurrentClass__ is bound)
	// Identifiers can refer to ClassName, ClassType, or class variables
	if _, classMetaVal, hasCurrentClass := currentClassMetaValue(ctx); hasCurrentClass {
		// Check for ClassName identifier (case-insensitive)
		if ident.Equal(node.Value, "ClassName") {
			return &runtime.StringValue{Value: classMetaVal.GetClassName()}
		}

		// Check for ClassType identifier (case-insensitive)
		if ident.Equal(node.Value, "ClassType") {
			// GetClassType() returns classTypeProxy, convert to ClassValue
			className := classMetaVal.GetClassName()
			classVal, err := e.typeSystem.CreateClassValue(className)
			if err != nil {
				return e.newError(node, "%s", err.Error())
			}
			if val, ok := classVal.(Value); ok {
				return val
			}
			return e.newError(node, "internal error: ClassValue conversion failed")
		}

		// Check for class variable
		if classVarValue, found := classMetaVal.GetClassVar(node.Value); found {
			return classVarValue
		}

		if result, found := classMetaVal.ReadClassProperty(node.Value, func(info any) Value {
			prop, ok := unwrapPropertyInfo(info)
			if !ok {
				return e.newError(node, "invalid class property descriptor")
			}
			return e.evalClassPropertyRead(classMetaVal.GetClassInfo(), prop, node, ctx)
		}); found {
			return result
		}

		// A sibling class method invoked by bare name inside a class method body
		// (`SayHello;` inside `Hello`): auto-invoke if parameterless, else pointer.
		// Dispatch is virtual on the bound class-meta.
		if classMetaVal.HasClassMethod(node.Value) {
			if result, invoked := classMetaVal.InvokeParameterlessClassMethod(node.Value, func(methodDecl *runtime.MethodMetadata) Value {
				return e.executeClassMethodDirect(classMetaVal, methodDecl, nil, node, ctx)
			}); invoked {
				return result
			}
			if result, created := classMetaVal.CreateClassMethodPointer(node.Value, func(methodDecl *runtime.MethodMetadata) Value {
				return e.createFunctionPointerFromDecl(methodDecl, classMetaVal, ctx)
			}); created {
				return result
			}
		}

		// Check for nested class (e.g. `new TInner` inside outer class scope)
		if nested := classMetaVal.GetNestedClass(node.Value); nested != nil {
			return nested
		}
	}

	if selfRaw, selfOk := ctx.Env().Get("Self"); selfOk && !isCurrentHelperMethod(ctx, node.Value) {
		if selfVal, ok := selfRaw.(Value); ok {
			if helperResult := e.FindHelperMethod(ctx, selfVal, node.Value); helperResult != nil {
				if helperResult.Method != nil && helperASTMethodEffectiveParamCount(helperResult.Method) == 0 {
					callExpr := &ast.CallExpression{
						BaseNode:  ast.BaseNode{Token: node.Token},
						Function:  node,
						Arguments: nil,
					}
					return e.executeImplicitSelfCall(callExpr, node, ctx)
				}
				if helperResult.BuiltinSpec != "" {
					callExpr := &ast.CallExpression{
						BaseNode:  ast.BaseNode{Token: node.Token},
						Function:  node,
						Arguments: nil,
					}
					return e.executeImplicitSelfCall(callExpr, node, ctx)
				}
			}
		}
	}

	// Check if this identifier is a user-defined function name
	// Functions are auto-invoked if they have zero parameters, or converted to function pointers if they have parameters

	// Semantic type information can tell us when a function identifier is used
	// in a function-pointer context (e.g., arguments typed as TProc). In that
	// case we should return a function pointer even for parameterless functions
	// instead of auto-invoking them.
	expectedTypeKind := e.resolvedExpressionTypeKind(node, ctx)

	if overloads := e.visibleFunctions("", node); len(overloads) > 0 {
		// Find the appropriate overload
		var fn *ast.FunctionDecl
		if binding, bound := e.overloadBinding(node); bound {
			fn = e.boundRoutine(binding, overloads, ctx)
			if fn == nil {
				return e.newError(node, "selected overload of %q is unavailable", node.Value)
			}
		} else if len(overloads) == 1 {
			fn = overloads[0]
		} else {
			// Multiple overloads - try to find the one with zero parameters
			for _, candidate := range overloads {
				if len(candidate.Parameters) == 0 {
					fn = candidate
					break
				}
			}
			// If no zero-param overload, default to first one (for function pointer use)
			if fn == nil {
				fn = overloads[0]
			}
		}

		// If the semantic type expects a function or method pointer, return a pointer
		if expectedTypeKind == "FUNCTION_POINTER" || expectedTypeKind == "METHOD_POINTER" {
			return createFunctionPointerFromDecl(fn, ctx.Env())
		}

		// Check if function is callable with no arguments (zero parameters or
		// all parameters defaulted) - auto-invoke
		if allParametersHaveDefaults(fn) {
			args, err := e.EvaluateDefaultParameters(fn, []Value{}, ctx)
			if err != nil {
				return e.newError(node, "%s", err.Error())
			}
			// Delegate to adapter for proper exception handling
			return e.ExecuteUserFunctionDirect(fn, args, ctx)
		}

		// Function has parameters - create function pointer
		// Direct function pointer creation without adapter
		return createFunctionPointerFromDecl(fn, ctx.Env())
	}

	// Check if identifier matches the class currently being declared.
	// This enables self-referential access like TMyClass.MyConst within class var initializers,
	// before the class is registered in the type system.
	if classValue, classMetaVal, hasCurrentClass := currentClassMetaValue(ctx); hasCurrentClass {
		if ident.Equal(classMetaVal.GetClassName(), node.Value) {
			return classValue
		}
	}

	if recordRaw, found := ctx.Env().Get("__CurrentRecord__"); found {
		if record, ok := recordRaw.(*runtime.RecordTypeValue); ok && record.HasStaticMethod(node.Value) {
			return e.callRecordStaticMethod(record, node.Value, nil, node, ctx)
		}
	}

	// Check if this identifier is a class name (metaclass reference)
	if e.typeSystem.HasClass(node.Value) {
		classVal, err := e.typeSystem.CreateClassValue(node.Value)
		if err != nil {
			return e.newError(node, "%s", err.Error())
		}
		return classVal
	}

	// Interface type names can be used as type-meta values for helper class members.
	if ifaceAny := e.typeSystem.LookupInterface(node.Value); ifaceAny != nil {
		resolvedType, err := e.resolveTypeReference(node, node.Value, ctx)
		if err != nil {
			return e.newError(node, "unknown interface type '%s': %v", node.Value, err)
		}
		return &runtime.TypeMetaValue{
			TypeInfo: resolvedType,
			TypeName: resolvedType.String(),
		}
	}

	// Only declared type names produce metadata; expression types also describe
	// builtins and values, which must continue through ordinary lookup.
	if resolvedType, err := e.resolveTypeName(node.Value, ctx); err == nil && resolvedType != nil {
		if record, ok := types.GetUnderlyingType(resolvedType).(*types.RecordType); ok {
			if value := e.typeSystem.LookupRecord(record.Name); value != nil {
				aliasValue := *value
				aliasValue.SourceType = resolvedType
				return &aliasValue
			}
		}
		return e.readTypeIdentifier(node, &runtime.TypeMetaValue{
			TypeInfo: resolvedType,
			TypeName: resolvedType.String(),
		})
	}

	// Helper method invoked by bare name on the implicit Self inside a helper
	// method body (e.g. `Print;` calling the zero-arg overload). Checked
	// before builtins so the helper's own methods shadow same-named builtins.
	if _, inHelper := ctx.Env().Get("__CurrentHelperName__"); inHelper {
		if selfVal, ok := ctx.Env().Get("Self"); ok {
			if helperResult := e.FindHelperMethod(ctx, selfVal, node.Value); helperResult != nil {
				if zeroArg := zeroArgHelperOverload(helperResult); zeroArg != nil && helperResult.BuiltinSpec == "" {
					callResult := *helperResult
					callResult.Method = zeroArg
					return e.CallHelperMethod(&callResult, selfVal, []Value{}, node, ctx)
				}
			}
		}
	}

	// Call-stack introspection built-ins depend on where they are written, so
	// they are resolved here rather than through the value-only registry.
	if result, handled := e.evalDebugBuiltin(node.Value, node, ctx); handled {
		return result
	}

	// Final check: check for built-in functions or return undefined error
	if e.FunctionRegistry().IsBuiltin(node.Value) {
		// If the semantic type expects a function/method pointer, return a builtin function pointer
		// This enables passing builtins like IntToStr to higher-order functions like Map
		if expectedTypeKind == "FUNCTION_POINTER" || expectedTypeKind == "METHOD_POINTER" {
			return &runtime.FunctionPointerValue{
				BuiltinName: node.Value,
			}
		}

		// Parameterless built-in functions are auto-invoked
		if fn, ok := builtins.DefaultRegistry.Lookup(node.Value); ok {
			return fn(e.builtinContext(ctx), []Value{}) // Call with empty args (parameterless auto-invoke)
		}
		// Builtin registered but not found in registry - should not happen
		return e.newError(node, "builtin function '%s' registered but not found in registry", node.Value)
	}

	// Still not found - return error
	return e.newError(node, "undefined variable '%s'", node.Value)
}

// VisitEnumLiteral evaluates an enum literal (EnumType.Value).
func (e *Evaluator) VisitEnumLiteral(node *ast.EnumLiteral, ctx *ExecutionContext) Value {
	if node == nil {
		return e.newError(node, "nil enum literal")
	}

	valueName := node.ValueName
	val, ok := ctx.Env().Get(valueName)
	if !ok {
		return e.newError(node, "undefined enum value '%s'", valueName)
	}

	if value, ok := val.(Value); ok {
		return value
	}

	return e.newError(node, "enum value '%s' has invalid type", valueName)
}

// invokeParameterlessUserFunction invokes a parameterless user function.
func (e *Evaluator) invokeParameterlessUserFunction(fn *ast.FunctionDecl, node ast.Node, ctx *ExecutionContext) Value {
	unitName, _ := e.typeSystem.NodeUnit(fn)
	previousUnit := ctx.CurrentUnit()
	ctx.SetCurrentUnit(unitName)
	defer ctx.SetCurrentUnit(previousUnit)

	// 1. Create new enclosed environment (evaluator-native stack pattern)
	ctx.PushEnvWithParent(ctx.UnitEnv(fn.Body))
	defer ctx.PopEnv()

	// 2. Check recursion depth
	if ctx.GetCallStack().WillOverflow() {
		return e.newError(node, "maximum recursion depth exceeded")
	}

	// 3. Push function name onto call stack for stack traces
	funcName := fn.Name.Value
	pos := callSitePos(node)
	if err := ctx.GetCallStack().PushWithUnit(funcName, e.SourceFile(), &pos, unitName); err != nil {
		return e.newError(node, "recursion depth exceeded calling '%s'", funcName)
	}
	defer ctx.GetCallStack().Pop()

	// 4. Initialize Result variable
	var resultValue Value
	if fn.ReturnType != nil {
		// Resolve the return type to a types.Type
		returnType, err := e.ResolveTypeFromAnnotation(fn.ReturnType, ctx)
		if err != nil {
			return e.newError(node, "cannot resolve return type '%s': %v", fn.ReturnType.String(), err)
		}

		// Get proper zero value for the type (handles all types correctly)
		resultValue = e.GetDefaultValue(returnType, ctx)

		e.DefineVar(ctx, "Result", resultValue)

		// Create function name alias to Result
		// DWScript allows `MyFunc := value` as synonym for `Result := value`
		// Implemented using ReferenceValue that points to Result variable
		env := ctx.Env()
		getter := func() (Value, error) {
			val, ok := env.Get("Result")
			if !ok {
				return &runtime.NilValue{}, fmt.Errorf("Result variable not found")
			}
			return val.(Value), nil
		}
		setter := func(val Value) error {
			env.Set("Result", val)
			return nil
		}
		funcNameAlias := runtime.NewReferenceValue("Result", getter, setter)
		e.DefineVar(ctx, funcName, funcNameAlias)
	}

	// 4. Check preconditions before function body, including inherited ones
	contracts := e.contractChain(fn, ctx)
	if preSources := preconditionSources(contracts, fn); len(preSources) > 0 {
		if err := e.checkContractPreconditions(preSources, fn, ctx); err != nil {
			return err
		}
		// If exception was raised during precondition checking, return early
		if ctx.Exception() != nil {
			return &runtime.NilValue{}
		}
	}

	// 4b. Capture old values for postconditions, inherited ones included.
	// This must be called BEFORE the function body executes
	var oldValues map[string]Value
	postSources := postconditionSources(contracts, fn)
	if len(postSources) > 0 {
		oldValues = e.captureOldValuesForSources(postSources, fn, ctx)
		// Convert map[string]Value to map[string]interface{} for ExecutionContext
		oldValuesInterface := make(map[string]interface{}, len(oldValues))
		for k, v := range oldValues {
			oldValuesInterface[k] = v
		}
		ctx.PushOldValues(oldValuesInterface)
		defer ctx.PopOldValues()
	}

	// 5. Execute function body
	if fn.Body == nil {
		if fn.IsExternal {
			return e.newError(node, "%s", externalSymbolMessage(funcName))
		}
		return e.newError(node, "function '%s' has no body", funcName)
	}

	e.Eval(fn.Body, ctx)

	// 6. Handle exceptions during execution
	if ctx.Exception() != nil {
		return &runtime.NilValue{} // Exception active, return value doesn't matter
	}

	// 7. Handle exit statement (clear signal, don't propagate to caller)
	if ctx.ControlFlow().IsExit() {
		ctx.ControlFlow().Clear()
	}

	// 8. Extract return value
	if fn.ReturnType != nil {
		if val, ok := e.GetVar(ctx, "Result"); ok {
			resultValue = val
		} else {
			resultValue = &runtime.NilValue{}
		}

		// Implicit conversion for return type
		if runtime.KindOf(resultValue) != runtime.KindNil {
			returnTypeName := fn.ReturnType
			if converted, ok := e.TryImplicitConversionFromAnnotation(resultValue, returnTypeName, ctx); ok {
				resultValue = converted
			}
		}
	} else {
		// Procedure - no return value
		resultValue = &runtime.NilValue{}
	}

	// 9. Check postconditions after function body, derived before inherited.
	// Old values are available via ctx.GetOldValue() during postcondition evaluation
	if len(postSources) > 0 {
		if err := e.checkContractPostconditions(postSources, fn, ctx); err != nil {
			return err
		}
		// If exception was raised during postcondition checking, return early
		if ctx.Exception() != nil {
			return &runtime.NilValue{}
		}
	}

	// 10. Clean up interface references
	// This releases interface-held and object-held references, decrementing ref counts
	// and calling destructors when reference count reaches zero.
	// Note: Cleanup happens via defer in PushEnv/PopEnv, but for now we call explicitly
	// before PopEnv to ensure cleanup happens even if function returns early.
	e.cleanupInterfaceReferences(ctx.Env())

	return resultValue
}

// allParametersHaveDefaults reports whether a function can be invoked with no
// arguments: it has no parameters, or every parameter has a default value.
func allParametersHaveDefaults(fn *ast.FunctionDecl) bool {
	for _, param := range fn.Parameters {
		if param.DefaultValue == nil {
			return false
		}
	}
	return true
}

// finishImplicitCallableRead invokes the original resolved callable only
// after normal lazy/reference unwrapping. Its returned callable remains a value.
func (e *Evaluator) finishImplicitCallableRead(value Value, node ast.Expression, ctx *ExecutionContext, implicitCall bool) Value {
	if !implicitCall || isError(value) || ctx.Exception() != nil {
		return value
	}
	return e.executeFunctionPointerDirect(value, nil, node, ctx)
}

// readTypeIdentifier mirrors ReadTypeExpr. A named class-of type denotes
// its bound class in a value context. Resolve it on use so forward declarations
// can be completed between the type declaration and its first access.
func (e *Evaluator) readTypeIdentifier(node *ast.Identifier, meta *runtime.TypeMetaValue) Value {
	if ref, ok := types.GetUnderlyingType(meta.TypeInfo).(*types.ClassOfType); ok && ref.ClassType != nil {
		return e.makeClassValue(node, ref.ClassType.Name)
	}
	return meta
}
