package evaluator

import (
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// ============================================================================
// Member Assignment Operations
// ============================================================================
//
// Handles member assignment: obj.field := value, TClass.Variable := value
//
// Evaluator-owned handling:
// - Record field assignment via RecordFieldSetter interface
// - Record property assignment via executeRecordPropertyWrite
// - Interface unwrapping and routing to underlying object
// - Object field assignment via ObjectFieldSetter interface
// - Object property assignment via WriteProperty callback pattern
// - Class/metaclass assignment via ClassMetaValue interface (class vars & properties)
// - Nil value auto-initialization
// ============================================================================

// evalMemberAssignmentDirect attempts to handle member assignment directly.
//
// Handles directly:
// - Record field assignment via RecordFieldSetter interface
// - Record property assignment via executeRecordPropertyWrite
// - Interface unwrapping and routing to underlying object
// - Object field assignment via ObjectFieldSetter interface
// - Object property assignment via WriteProperty callback
// - Class/metaclass assignment via ClassMetaValue interface (class vars & properties)
// - Nil value auto-initialization
func (e *Evaluator) evalMemberAssignmentDirect(
	target *ast.MemberAccessExpression,
	value Value,
	stmt *ast.AssignmentStatement,
	ctx *ExecutionContext,
) Value {
	value = e.coerceTypedStorageValue(value, e.resolvedExpressionType(target, ctx), ctx)
	if isError(value) || (ctx != nil && ctx.Exception() != nil) {
		return value
	}
	// Snapshot record values before receiver evaluation, which may change the
	// source record through a side effect.
	if record, ok := value.(*runtime.RecordValue); ok {
		value = record.Copy()
	}
	objVal, objSetter, err := e.evaluateMemberAssignmentContainer(target.Object, ctx)
	if err != nil {
		return e.newError(stmt, "%s", err.Error())
	}
	if isError(objVal) {
		return objVal
	}

	// Check for exception during evaluation
	if ctx.Exception() != nil {
		return &runtime.NilValue{}
	}

	// Dereference ReferenceValue (e.g. function name alias to Result, so
	// `GetValue.N := 70` writes through to Result) and invoke a parameterless
	// callable receiver, as the read and compound-assignment paths do.
	objVal = e.normalizeMemberReceiver(objVal, target.Object, stmt, ctx)
	if isError(objVal) {
		return objVal
	}
	if ctx.Exception() != nil {
		return &runtime.NilValue{}
	}
	return e.assignResolvedMember(target, value, stmt, objVal, objSetter, ctx)
}

// assignResolvedMember writes into the captured receiver while retaining the
// original target's static type and any setter needed to initialize its storage.
//
//nolint:gocyclo // Existing member-write dispatch, shared without changing its cases.
func (e *Evaluator) assignResolvedMember(
	target *ast.MemberAccessExpression,
	value Value,
	stmt *ast.AssignmentStatement,
	objVal Value,
	objSetter AssignFunc,
	ctx *ExecutionContext,
) Value {
	// JSON member write: v.field := value. The JSON tree is shared by reference,
	// so mutating it in place is visible through the variable.
	if isJSONBoxed(objVal) {
		return e.assignJSONMember(jsonValueOf(objVal), target.Member.Value, value, stmt, ctx)
	}

	// NATIVE: Nil value handling (auto-initialization)
	if objVal == nil || runtime.KindOf(objVal) == runtime.KindNil {
		// Only attempt auto-initialization if we have a setter (LValue)
		if objSetter != nil {
			// Case: Array element initialization (arr[i].Member := val)
			if indexExpr, ok := target.Object.(*ast.IndexExpression); ok {
				// We need the array type to know what to create
				// Re-evaluate array base to get type info (safe for identifiers)
				arrayVal := e.Eval(indexExpr.Left, ctx)
				if isError(arrayVal) {
					return arrayVal
				}

				if arrVal, ok := arrayVal.(*runtime.ArrayValue); ok {
					if arrVal.ArrayType != nil && arrVal.ArrayType.ElementType != nil {
						// Check if element type is a record
						if recordType, ok := arrVal.ArrayType.ElementType.(*types.RecordType); ok {
							// Create new empty record
							newRecord := runtime.NewRecordValue(recordType, nil)

							// Assign new record to array index using the setter from EvaluateLValue
							if err := objSetter(newRecord); err != nil {
								return e.newError(stmt, "failed to auto-initialize record: %s", err.Error())
							}

							// Update objVal to the new record and proceed with member assignment
							objVal = newRecord
						}
					}
				}
			}
		}

		// Still nil after any auto-initialization: assigning to an instance
		// member of a nil reference raises "Object not instantiated" at the
		// member's position (catchable with try/except).
		if objVal == nil || runtime.KindOf(objVal) == runtime.KindNil {
			return e.newError(target.Member, "Object not instantiated")
		}
	}

	fieldName := target.Member.Value
	value = e.prepareMemberStorage(value, e.memberStorageReference(objVal, target, ctx), ctx)
	if statementStopped(value, ctx) {
		return value
	}

	// NATIVE: Record field/property assignment
	if recInst, ok := objVal.(RecordInstanceValue); ok {
		// Check if record has a property with this name
		if recInst.HasRecordProperty(fieldName) {
			// Get property info and dispatch to record property write handler
			if recVal, ok := objVal.(*runtime.RecordValue); ok {
				propInfo := recVal.LookupProperty(fieldName)
				if propInfo != nil && propInfo.Impl != nil {
					if recordPropInfo, ok := propInfo.Impl.(*types.RecordPropertyInfo); ok {
						return e.executeRecordPropertyWrite(objVal, recordPropInfo, value, stmt, ctx)
					}
				}
			}
			// Fallback if property lookup failed
			return e.newError(stmt, "property '%s' not found in record", fieldName)
		}
		// A class var is shared storage on the record type, not per-instance state
		// (the object path below has the same rule for classes).
		if e.setRecordClassVar(objVal, fieldName, value, ctx) {
			return value
		}

		// Properties contributed by a record helper. Like the object path below,
		// this must precede the field setter, which would otherwise create a field
		// of that name and swallow the write.
		if helper, propInfo := e.FindHelperProperty(ctx, objVal, fieldName); propInfo != nil {
			return e.executeHelperPropertyWrite(helper, propInfo, objVal, value, stmt, ctx)
		}

		// Simple field assignment - use RecordFieldSetter if available
		if setter, ok := objVal.(RecordFieldSetter); ok {
			setter.SetRecordField(fieldName, value)
			return value
		}
		// Record doesn't support field assignment directly
		return e.newError(stmt, "record does not support field assignment")
	}

	// NATIVE: Interface unwrapping - get underlying object
	if intfInst, ok := objVal.(InterfaceInstanceValue); ok {
		if accessor, ok := objVal.(PropertyAccessor); ok {
			if propDesc := accessor.LookupProperty(fieldName); propDesc != nil {
				underlying := intfInst.GetUnderlyingObjectValue()
				if underlying == nil {
					return e.newError(stmt, "cannot assign to member of nil interface")
				}
				return e.executePropertyWrite(underlying, propDesc.Impl, value, stmt, ctx)
			}
		}

		underlying := intfInst.GetUnderlyingObjectValue()
		if underlying == nil {
			return e.newError(stmt, "cannot assign to member of nil interface")
		}
		// Route to underlying object
		objVal = underlying
	}

	// Static class of the object expression, for shadowed-field resolution.
	staticClassName := e.staticClassNameOf(target.Object, ctx)

	// NATIVE: Type cast unwrapping - get wrapped value
	var staticCast TypeCastAccessor
	if typeCastVal, ok := objVal.(TypeCastAccessor); ok {
		wrapped := typeCastVal.GetWrappedValue()
		if wrapped == nil {
			return e.newError(stmt, "cannot assign to member of nil cast value")
		}
		// Route to wrapped object; field writes resolve against the cast's
		// static type (TBase(child).Field := ... writes TBase's slot).
		staticClassName = typeCastVal.GetStaticTypeName()
		staticCast = typeCastVal
		objVal = wrapped
	}

	// NATIVE: Object field/property assignment
	if objValIface, ok := objVal.(ObjectValue); ok {
		// Class properties are statically bound, like the field writes below:
		// TBase(child).ClassProp := v writes TBase's declaration even when
		// child's dynamic class redeclares the same name.
		if pInfo := e.staticClassPropertyOf(objValIface, fieldName, staticClassName); pInfo != nil {
			return e.executePropertyWrite(objVal, pInfo, value, stmt, ctx)
		}

		// Check if this is a property (has priority over fields)
		if objValIface.HasProperty(fieldName) {
			// Property assignment via callback pattern
			return objValIface.WriteProperty(fieldName, value, func(propInfo any, val Value) Value {
				return e.executePropertyWrite(objVal, propInfo, val, stmt, ctx)
			})
		}

		// A class var is shared storage on the class, not per-instance state.
		// Reaching it through an instance (`obj.ClassVar := v`) must write that
		// shared slot; the field assignment below would instead create an
		// instance field shadowing it, silently losing the write.
		if classInfo := e.classInfoForMethodSelf(objVal); classInfo != nil {
			if _, owner := classInfo.LookupClassVar(fieldName); owner != nil {
				if e.setClassVarValue(classInfo, fieldName, value) {
					return value
				}
			}
		}

		// A class property contributed by a helper binds to the cast's static class,
		// mirroring staticClassPropertyOf above: TBase(child).HelperClassProp := v
		// writes through TBase's helper, not the dynamic class's.
		if staticCast != nil {
			if staticMeta := e.staticClassMetaOf(staticCast); staticMeta != nil {
				if helper, propInfo := e.FindHelperProperty(ctx, staticMeta, fieldName); propInfo != nil && propInfo.IsClassProperty {
					return e.executeHelperPropertyWrite(helper, propInfo, staticMeta, value, stmt, ctx)
				}
			}
		}

		// Properties contributed by a helper. This must precede the field
		// assignment below: that fallback creates an instance field on the fly, so
		// an unrecognized helper property would be silently swallowed rather than
		// written or diagnosed.
		if helper, propInfo := e.FindHelperProperty(ctx, objVal, fieldName); propInfo != nil {
			return e.executeHelperPropertyWrite(helper, propInfo, objVal, value, stmt, ctx)
		}

		// Direct field assignment (resolved against the static class of the
		// object expression, which matters for shadowed fields)
		if objInst, ok := objVal.(*runtime.ObjectInstance); ok {
			objInst.SetFieldFromClass(fieldName, value, staticClassName)
			return value
		}
		if setter, ok := objVal.(ObjectFieldSetter); ok {
			setter.SetField(fieldName, value)
			return value
		}

		return e.newError(stmt, "object does not support field assignment")
	}

	// NATIVE: Class/metaclass assignment
	objType := runtime.KindOf(objVal)
	if objType == runtime.KindRecordType {
		recordType, ok := objVal.(*RecordTypeValue)
		if !ok {
			return e.newError(stmt, "internal error: RECORD_TYPE value is not *RecordTypeValue")
		}
		key := ident.Normalize(fieldName)
		if _, found := recordType.ClassVars[key]; found {
			e.storeStaticField(recordType.ClassVars, key, value)
			return value
		}
		if recordType.RecordType != nil && recordType.RecordType.Properties != nil {
			if propInfo, found := recordType.RecordType.Properties[key]; found {
				return e.recordMetaPropertyWrite(recordType, propInfo, nil, value, stmt, ctx)
			}
		}
		if helper, prop := e.FindHelperProperty(ctx, objVal, fieldName); prop != nil {
			return e.executeHelperPropertyWrite(helper, prop, objVal, value, stmt, ctx)
		}
		return e.newError(stmt, "record class member '%s' not found in record '%s'", fieldName, recordType.GetRecordTypeName())
	}
	if objType == runtime.KindClass || objType == runtime.KindClassInfo {
		if classMeta, ok := objVal.(ClassMetaValue); ok {
			// Check for Class Variable
			if classMeta.HasClassVar(fieldName) {
				if e.setClassVarValue(classMeta.GetClassInfo(), fieldName, value) {
					return value
				}
				// Variable exists but SetClassVar failed
				return e.newError(stmt, "failed to set class variable '%s' in class '%s'", fieldName, classMeta.GetClassName())
			}

			// Check for Class Property
			result, ok := classMeta.WriteClassProperty(fieldName, value, func(propInfo any, val Value) Value {
				classInfo := classMeta.GetClassInfo()
				if classInfo == nil {
					return e.newError(stmt, "class metadata unavailable for class property write")
				}
				typedPropInfo, ok := propInfo.(*types.PropertyInfo)
				if !ok {
					return e.newError(stmt, "invalid property info type for class property write")
				}
				return e.evalClassPropertyWrite(classInfo, typedPropInfo, val, stmt, ctx)
			})
			if ok {
				return result
			}

			// Class properties contributed by a class helper. As on the read side,
			// only class properties are reachable through a class name.
			if helper, propInfo := e.FindHelperProperty(ctx, objVal, fieldName); propInfo != nil && propInfo.IsClassProperty {
				return e.executeHelperPropertyWrite(helper, propInfo, objVal, value, stmt, ctx)
			}

			// Neither class variable nor class property found
			return e.newError(stmt, "class member '%s' not found in class '%s'", fieldName, classMeta.GetClassName())
		}
		// Not a ClassMetaValue, but has CLASS type
		return e.newError(stmt, "cannot assign to member of class type value")
	}

	if helper, propInfo := e.FindHelperProperty(ctx, objVal, fieldName); propInfo != nil {
		return e.executeHelperPropertyWrite(helper, propInfo, objVal, value, stmt, ctx)
	}
	helpers := e.orderedHelpersForLookup(ctx, e.getHelpersForValue(objVal))
	for _, helper := range helpers {
		for name := range helper.GetClassVars() {
			if ident.Equal(name, fieldName) {
				e.storeStaticField(helper.GetClassVars(), name, value)
				return value
			}
		}
	}

	// Unknown type or unsupported member assignment
	return e.newError(stmt, "member assignment not supported for type %s", objVal.Type())
}

// evaluateMemberAssignmentContainer retains storage setters for nested writes,
// but allows class-member reads to produce temporary instances. In particular,
// T.Create in T.Create.Field := v invokes the constructor once; it is not itself
// a writable field or a var-parameter binding.
func (e *Evaluator) evaluateMemberAssignmentContainer(target ast.Expression, ctx *ExecutionContext) (Value, AssignFunc, error) {
	if member, ok := target.(*ast.MemberAccessExpression); ok {
		return e.evaluateMemberTarget(member, ctx, true)
	}
	// In obj.Items[i].Field := v the indexed getter supplies the receiver.
	// Check the declaration without executing obj or i. Ordinary array slots
	// still need the lvalue path below for writeback and auto-initialization.
	if index, ok := target.(*ast.IndexExpression); ok {
		if member, ok := index.Left.(*ast.MemberAccessExpression); ok {
			class := e.indexedPropertyReceiverClass(member.Object, ctx)
			if prop, found := class.GetProperty(member.Member.Value); found && prop.IsIndexed {
				return e.Eval(index, ctx), nil, nil
			}
		}
	}
	if identifier, ok := target.(*ast.Identifier); ok {
		// A bare function name is a computed receiver, not writable storage.
		// Existing variables (including the function-name alias for Result)
		// retain their storage path. Ordinary evaluation also preserves implicit
		// Self lookup and local-function dispatch without retrying a failed read.
		if _, exists := ctx.Env().Get(identifier.Value); !exists {
			return e.Eval(identifier, ctx), nil, nil
		}
	}
	if IsVarTarget(target) {
		return e.EvaluateLValue(target, ctx)
	}
	return e.Eval(target, ctx), nil, nil
}

// scalarSetter identifies a method-backed property without executing the
// receiver. Only class setters need a descriptor for dispatch on nil Self.
func (e *Evaluator) scalarSetter(target *ast.MemberAccessExpression, ctx *ExecutionContext) (*types.PropertyInfo, bool) {
	name := target.Member.Value
	var prop *types.PropertyInfo
	if class := e.indexedPropertyReceiverClass(target.Object, ctx); class != nil {
		prop, _ = class.GetProperty(name)
	} else if iface := e.interfacePropertyReceiver(target.Object, ctx); iface != nil {
		prop = iface.GetProperty(name)
	} else if record, ok := types.GetUnderlyingType(e.resolvedExpressionType(target.Object, ctx)).(*types.RecordType); ok {
		field := record.GetProperty(name)
		return nil, isRecordSetter(field, record.HasMethod)
	} else if e.SemanticInfo() == nil {
		receiver := e.peekSetterReceiver(target.Object, ctx)
		if record, ok := receiver.(*runtime.RecordValue); ok && record.RecordType != nil {
			field := record.RecordType.GetProperty(name)
			return nil, isRecordSetter(field, record.HasRecordMethod)
		}
		if descriptor := lookupPropertyDescriptor(receiver, name); descriptor != nil {
			prop, _ = unwrapPropertyInfo(descriptor)
		}
	}
	return prop, prop != nil && !prop.IsIndexed && prop.WriteKind == types.PropAccessMethod && !prop.IsClassProperty
}

// A record's WriteField can name either storage or a setter method.
func isRecordSetter(field *types.RecordPropertyInfo, hasMethod func(string) bool) bool {
	return field != nil && !field.IsClassProperty && !field.IsIndexed && hasMethod(field.WriteField)
}

// In unchecked code inspect only plain storage, including through a class
// cast. Running a getter or function to probe its type would evaluate it twice.
func (e *Evaluator) peekSetterReceiver(expr ast.Expression, ctx *ExecutionContext) Value {
	if call, ok := expr.(*ast.CallExpression); ok && len(call.Arguments) == 1 && e.typeSystem != nil {
		if id, ok := call.Function.(*ast.Identifier); ok && e.typeSystem.HasClass(id.Value) {
			expr = call.Arguments[0]
		}
	}
	receiver, _ := e.peekClassReceiver(expr, ctx)
	return receiver
}

// evalClassSetterAssignment captures the receiver before the setter argument.
// Calling a class setter through nil fails before the RHS can have effects.
func (e *Evaluator) evalClassSetterAssignment(target *ast.MemberAccessExpression, stmt *ast.AssignmentStatement, ctx *ExecutionContext) (Value, bool) {
	if target.Member == nil {
		return nil, false
	}
	prop, ok := e.scalarSetter(target, ctx)
	if !ok {
		return nil, false
	}
	receiver := e.Eval(target.Object, ctx)
	if isError(receiver) || ctx.Exception() != nil {
		return receiver, true
	}
	receiver = e.normalizeMemberReceiver(receiver, target.Object, stmt, ctx)
	if isError(receiver) || ctx.Exception() != nil {
		return receiver, true
	}
	nilReceiver := receiver == nil || runtime.KindOf(receiver) == runtime.KindNil
	if nilReceiver && (prop == nil || prop.ClassWriter) {
		return e.newError(target.Member, "Object not instantiated"), true
	}
	ctx.HoldTemporary(receiver)
	value := e.Eval(stmt.Value, ctx)
	if isError(value) || ctx.Exception() != nil {
		return value, true
	}
	if nilReceiver {
		owner := e.typeSystem.LookupClass(prop.WriteOwner)
		return e.writeNilProperty(receiver, target.Object, owner, prop, nil, value, target.Member, ctx), true
	}
	return e.assignResolvedMember(target, value, stmt, receiver, nil, ctx), true
}
