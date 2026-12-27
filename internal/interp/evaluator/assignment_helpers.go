package evaluator

import (
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// ============================================================================
// Assignment Helpers
// ============================================================================

// ReferenceValueAccessor allows dereferencing and assignment to var parameters.
type ReferenceValueAccessor interface {
	Dereference() (Value, error)
	Assign(value Value) error
}

// SubrangeValueAccessor validates and assigns subrange values.
type SubrangeValueAccessor interface {
	ValidateAndSet(intValue int) error
	GetValue() int
	GetTypeName() string
}

// cloneIfCopyable returns a defensive copy for static arrays (value semantics).
// Dynamic arrays keep reference semantics.
func cloneIfCopyable(val Value) Value {
	if val == nil {
		return nil
	}

	// Dynamic arrays keep reference semantics
	if arr, ok := val.(*runtime.ArrayValue); ok {
		if arr.ArrayType == nil || arr.ArrayType.IsDynamic() {
			return val
		}
	}

	// Clone copyable values (static arrays)
	if copyable, ok := val.(runtime.CopyableValue); ok {
		if copied := copyable.Copy(); copied != nil {
			if v, ok := copied.(Value); ok {
				return v
			}
		}
	}

	return val
}

// evalSimpleAssignmentDirect handles simple variable assignment: x := value
// Handles regular variables, var parameters, subranges, interface/object ref counting.
func (e *Evaluator) evalSimpleAssignmentDirect(
	slot variableSlot,
	value Value,
	stmt *ast.AssignmentStatement,
	ctx *ExecutionContext,
) Value {
	target := slot.id
	targetName := target.Value

	// A checked setter takes precedence over an outer variable or a
	// reference exposing the property's read field inside the method.
	if info := e.SemanticInfo(); info != nil {
		if prop := info.ImplicitRecordWriter(target); prop != nil {
			self, _ := ctx.Env().Get("Self")
			return e.executeRecordPropertyWrite(self, prop, value, stmt, ctx)
		}
	}

	existingValRaw, exists := slot.get()
	if !exists {
		return e.assignToImplicitTarget(target, targetName, value, ctx)
	}

	existingVal, ok := existingValRaw.(Value)
	if !ok {
		return e.newError(target, "variable '%s' has invalid type (not a Value)", targetName)
	}

	// Dispatch to specialized handlers for special value types
	if refVal, isRef := existingVal.(ReferenceValueAccessor); isRef {
		return e.evalReferenceAssignment(refVal, value, target, ctx)
	}
	if runtime.KindOf(existingVal) == runtime.KindExternalVar {
		return e.errorForExternalVar(existingVal, target)
	}
	if subrangeVal, isSubrange := existingVal.(SubrangeValueAccessor); isSubrange {
		return e.evalSubrangeAssignment(subrangeVal, value, target)
	}
	if ifaceInst, isIface := existingVal.(*runtime.InterfaceInstance); isIface {
		e.retainInterfaceSource(stmt.Value, value, ctx)
		return e.assignToInterfaceVar(ifaceInst, value, slot, ctx)
	}
	if _, isSrcIface := value.(*runtime.InterfaceInstance); isSrcIface {
		// Assigning interface to non-interface variable
		if err := slot.set(value); err != nil {
			return e.newError(slot.id, "%s", err)
		}
		return value
	}

	if nilVal, ok := value.(*runtime.NilValue); ok && nilVal.ClassType == "" {
		// nil assigned to a dynamic array clears the variable to a fresh empty
		// array (other holders of the old array keep their elements).
		if arrVal, isArr := existingVal.(*runtime.ArrayValue); isArr &&
			(arrVal.ArrayType == nil || arrVal.ArrayType.IsDynamic()) {
			empty := &runtime.ArrayValue{ArrayType: arrVal.ArrayType, Elements: []runtime.Value{}}
			if slot.set(empty) == nil {
				return empty
			}
			return e.newError(target, "undefined variable: %s", targetName)
		}
		// nil assigned to an associative array rebinds to a fresh empty map.
		if assocVal, isAssoc := existingVal.(*runtime.AssociativeArrayValue); isAssoc {
			empty := runtime.NewAssociativeArrayValue(assocVal.AssocType)
			if slot.set(empty) == nil {
				return empty
			}
			return e.newError(target, "undefined variable: %s", targetName)
		}
		if className := e.resolveClassTypeForAssignment(target, existingVal, ctx); className != "" {
			value = &runtime.NilValue{ClassType: className}
		}
	}

	if objInst, isObj := existingVal.(*runtime.ObjectInstance); isObj {
		return e.assignToObjectVar(objInst, value, slot, ctx)
	}

	// Regular variable assignment with type conversion and cloning
	value = e.prepareValueForAssignment(existingVal, value, stmt, ctx)

	if slot.set(value) == nil {
		return value
	}
	return e.newError(target, "undefined variable: %s", targetName)
}

func (e *Evaluator) expectedTypeKindForIdentifier(target *ast.Identifier, ctx *ExecutionContext) string {
	if target == nil || e.SemanticInfo() == nil {
		return ""
	}

	return e.resolvedExpressionTypeKind(target, ctx)
}

func (e *Evaluator) buildMethodPointerFromMemberAccess(expr *ast.MemberAccessExpression, ctx *ExecutionContext) Value {
	if expr == nil || expr.Object == nil || expr.Member == nil {
		return nil
	}

	if e.isDefaultNamespaceObject(expr.Object, ctx) {
		return e.defaultNamespacePointer(expr.Member, expr)
	}

	objVal := e.Eval(expr.Object, ctx)
	if isError(objVal) {
		return objVal
	}
	if ctx.Exception() != nil {
		return &runtime.NilValue{}
	}

	memberName := expr.Member.Value

	switch runtime.KindOf(objVal) {
	case runtime.KindObject:
		if obj, ok := objVal.(ObjectValue); ok {
			if obj.HasMethod(memberName) {
				if methodDecl := obj.GetMethodDecl(memberName); methodDecl != nil {
					return e.createFunctionPointerFromDecl(methodDecl, objVal, ctx)
				}
			}
			// A class method reached through an instance (o.ClassProc) also yields
			// a bound pointer, but the class method runs in metaclass context rather
			// than with the object instance as Self.
			if methodDecl := obj.GetClassMethodDecl(memberName); methodDecl != nil {
				if classVal, err := e.typeSystem.CreateClassValue(obj.ClassName()); err == nil && classVal != nil {
					if classMeta, ok := classVal.(Value); ok {
						return e.createFunctionPointerFromDecl(methodDecl, classMeta, ctx)
					}
				}
				return e.newError(expr, "class method '%s' could not bind class context", memberName)
			}
			// TObject's intrinsic parameterless members are captured as pointers
			// here too, so `var p: function : String := obj.ClassName` stores a
			// callable rather than failing (func_ptr_classname).
			if isIntrinsicClassMemberName(memberName) {
				return e.newIntrinsicClassMemberPointer(objVal, memberName, expr, ctx)
			}
		}
		return e.newError(expr, "method '%s' not found", memberName)
	case runtime.KindTypeCast:
		// A method pointer from a cast (TBase(child).Event) binds the underlying
		// runtime object, so a virtual method still dispatches to the most-derived
		// override at call time (event_virtual).
		if castVal, ok := objVal.(TypeCastAccessor); ok {
			if obj, ok := castVal.GetWrappedValue().(ObjectValue); ok && obj.HasMethod(memberName) {
				if methodDecl := obj.GetMethodDecl(memberName); methodDecl != nil {
					return e.createFunctionPointerFromDecl(methodDecl, obj, ctx)
				}
			}
		}
		return e.newError(expr, "method '%s' not found", memberName)
	case runtime.KindInterface:
		if ifaceVal, ok := objVal.(InterfaceInstanceValue); ok {
			if !ifaceVal.HasInterfaceMethod(memberName) {
				return e.newError(expr, "method '%s' not found", memberName)
			}
			underlying := ifaceVal.GetUnderlyingObjectValue()
			if underlying == nil {
				return e.newError(expr, "Interface is nil")
			}
			if obj, ok := underlying.(ObjectValue); ok {
				if methodDecl := obj.GetMethodDecl(memberName); methodDecl != nil {
					return e.createFunctionPointerFromDecl(methodDecl, underlying, ctx)
				}
			}
		}
		return e.newError(expr, "method '%s' not found", memberName)
	default:
		// A proc-typed record field read as a value (var f := rec.P). A named
		// record reports its type name (not "RECORD"), so match by interface.
		if recVal, ok := objVal.(RecordInstanceValue); ok {
			if fieldVal, found := recVal.GetRecordField(memberName); found {
				return fieldVal
			}
		}
		// Class-method pointer via a metaclass value: p := TClass.ClassProc.
		// The class-meta is captured as the receiver so ClassName resolves.
		if classMetaVal, ok := objVal.(ClassMetaValue); ok {
			if result, created := e.bindClassMethodPointer(classMetaVal, memberName, objVal, ctx); created {
				return result
			}
			// `var p: function : String := TObject.ClassName` captures the
			// intrinsic member the analyzer resolved to a pointer.
			if isIntrinsicClassMemberName(memberName) {
				return e.newIntrinsicClassMemberPointer(objVal, memberName, expr, ctx)
			}
		}
		return e.newError(expr, "method '%s' not found", memberName)
	}
}

// assignToImplicitTarget handles assignment when the target is not in the environment.
// Checks Self context (fields/properties/class vars) and __CurrentClass__ context.
func (e *Evaluator) assignToImplicitTarget(
	target *ast.Identifier,
	targetName string,
	value Value,
	ctx *ExecutionContext,
) Value {
	// Check Self context for fields, class vars, properties
	if selfRaw, ok := ctx.Env().Get("Self"); ok {
		// A nonvirtual accessor may enter with nil Self. As for an implicit
		// read, report the dereference at the member inside the body.
		if runtime.KindOf(selfRaw) == runtime.KindNil && e.identifierIsInstanceMember(targetName, ctx) {
			return e.newError(target, "Object not instantiated")
		}
		if selfVal := selfRaw; runtime.KindOf(selfVal) == runtime.KindObject {
			if result := e.assignToSelfMember(target, targetName, value, selfVal, ctx); result != nil {
				return result
			}
		}
	}

	// Check __CurrentClass__ for class variables in class methods
	if classValue, _, ok := currentClassMetaValue(ctx); ok {
		if result := e.assignToCurrentClassVar(target, targetName, value, classValue); result != nil {
			return result
		}
	}

	return e.newError(target, "undefined variable '%s'", targetName)
}

// assignToSelfMember tries to assign to a field, class var, or property of Self.
// Returns nil if targetName is not a member of Self.
func (e *Evaluator) assignToSelfMember(
	target *ast.Identifier,
	targetName string,
	value Value,
	selfVal Value,
	ctx *ExecutionContext,
) Value {
	objVal, ok := selfVal.(ObjectValue)
	if !ok {
		return nil
	}

	// Try instance field. Bare identifiers resolve in the static scope of the
	// declaring method's class, which matters for shadowed fields.
	methodClass := currentMethodClassName(ctx)
	if getFieldWithStaticClass(objVal, targetName, methodClass) != nil {
		if objInst, ok := selfVal.(*runtime.ObjectInstance); ok {
			objInst.SetFieldFromClass(targetName, value, methodClass)
			return value
		}
		return e.newError(target, "cannot assign to field '%s': invalid object type", targetName)
	}

	// Try class variable
	if _, found := objVal.GetClassVar(targetName); found {
		return e.assignToClassVarViaSelf(target, targetName, value, selfVal)
	}

	// Try property
	if objVal.HasProperty(targetName) {
		return objVal.WriteProperty(targetName, value, func(propInfo any, val Value) Value {
			return e.executePropertyWrite(selfVal, propInfo, val, target, ctx)
		})
	}

	return nil
}

// assignToClassVarViaSelf assigns to a class variable accessed through Self.
func (e *Evaluator) assignToClassVarViaSelf(
	target *ast.Identifier,
	targetName string,
	value Value,
	selfVal Value,
) Value {
	objInst, ok := selfVal.(*runtime.ObjectInstance)
	if !ok || objInst.Class == nil {
		return e.newError(target, "cannot assign to class variable '%s': class does not support SetClassVar", targetName)
	}

	className := objInst.Class.GetName()
	if className == "" {
		return e.newError(target, "cannot assign to class variable '%s': class does not support SetClassVar", targetName)
	}

	cv, err := e.typeSystem.CreateClassValue(className)
	if err != nil || cv == nil {
		return e.newError(target, "cannot assign to class variable '%s': class does not support SetClassVar", targetName)
	}
	classMetaVal, ok := cv.(ClassMetaValue)
	if !ok {
		return e.newError(target, "cannot assign to class variable '%s': class does not support SetClassVar", targetName)
	}

	if classMetaVal.SetClassVar(targetName, value) {
		return value
	}
	return e.newError(target, "failed to set class variable '%s'", targetName)
}

// assignToCurrentClassVar assigns to a class variable in __CurrentClass__ context.
// Returns nil if targetName is not a class variable.
func (e *Evaluator) assignToCurrentClassVar(
	target *ast.Identifier,
	targetName string,
	value Value,
	classInfoVal Value,
) Value {
	classMetaVal, ok := classInfoVal.(ClassMetaValue)
	if !ok {
		return nil
	}

	if _, found := classMetaVal.GetClassVar(targetName); !found {
		return nil
	}

	if classMetaVal.SetClassVar(targetName, value) {
		return value
	}
	return e.newError(target, "failed to set class variable '%s'", targetName)
}

// errorForExternalVar returns an error for unsupported external variable assignment.
func (e *Evaluator) errorForExternalVar(existingVal Value, target *ast.Identifier) Value {
	if extVar, ok := existingVal.(ExternalVarAccessor); ok {
		return e.newError(target, "Unsupported external variable assignment: %s", extVar.ExternalVarName())
	}
	return e.newError(target, "Unsupported external variable assignment")
}

// retainInterfaceSource takes a reference for a copy of a named interface
// before releasing the destination. A call transfers its existing reference.
func (e *Evaluator) retainInterfaceSource(source ast.Expression, value Value, ctx *ExecutionContext) {
	intf, ok := value.(*runtime.InterfaceInstance)
	if !ok {
		return
	}
	for {
		group, grouped := source.(*ast.GroupedExpression)
		if !grouped {
			break
		}
		source = group.Expression
	}
	if slot, ok := e.variableSlot(source, ctx); ok {
		if bound, found := slot.get(); found && bound == intf {
			ctx.RefCountManager().IncrementRef(intf)
		}
	}
}

// assignToInterfaceVar handles assignment to an interface variable with ref counting.
func (e *Evaluator) assignToInterfaceVar(
	ifaceInst *runtime.InterfaceInstance,
	value Value,
	slot variableSlot,
	ctx *ExecutionContext,
) Value {
	refMgr := ctx.RefCountManager()
	refMgr.ReleaseInterface(ifaceInst)

	// Wrap new value in interface based on its type
	switch v := value.(type) {
	case *runtime.ObjectInstance:
		value = refMgr.WrapInInterface(ifaceInst.Interface, v)
	case *runtime.InterfaceInstance:
		// The caller supplies one owned reference.
		value = &runtime.InterfaceInstance{
			Interface: ifaceInst.Interface,
			Object:    v.Object,
		}
	case *runtime.NilValue:
		value = &runtime.InterfaceInstance{
			Interface: ifaceInst.Interface,
			Object:    nil,
		}
	}

	if err := slot.set(value); err != nil {
		return e.newError(slot.id, "%s", err)
	}
	return value
}

// assignToObjectVar handles assignment to an object variable with ref counting.
func (e *Evaluator) assignToObjectVar(
	objInst *runtime.ObjectInstance,
	value Value,
	slot variableSlot,
	ctx *ExecutionContext,
) Value {
	refMgr := ctx.RefCountManager()

	switch v := value.(type) {
	case *runtime.NilValue:
		if v.ClassType == "" {
			if className := e.resolveClassTypeForAssignment(slot.id, objInst, ctx); className != "" {
				value = &runtime.NilValue{ClassType: className}
			}
		}
		refMgr.ReleaseObject(objInst)
	case *runtime.ObjectInstance:
		if objInst != v {
			refMgr.ReleaseObject(objInst)
			refMgr.IncrementRef(v)
		}
	default:
		refMgr.ReleaseObject(objInst)
	}

	if err := slot.set(value); err != nil {
		return e.newError(slot.id, "%s", err)
	}
	return value
}

// prepareValueForAssignment applies type conversion, variant boxing, cloning, and ref counting.
func (e *Evaluator) prepareValueForAssignment(
	existingVal Value,
	value Value,
	stmt *ast.AssignmentStatement,
	ctx *ExecutionContext,
) Value {
	if value == nil {
		return value
	}

	targetType := runtime.KindOf(existingVal)
	sourceType := runtime.KindOf(value)

	// Implicit type conversion
	if !types.OperatorTypesEqual(runtime.LanguageType(existingVal), runtime.LanguageType(value)) {
		if converted, ok := e.TryImplicitConversion(value, runtime.LanguageType(existingVal), ctx); ok {
			value = converted
		}
	}

	// Box value if target is Variant
	if targetType == runtime.KindVariant && sourceType != runtime.KindVariant {
		value = runtime.BoxVariant(value)
	}

	// Clone copyable values (static arrays), except indexed expressions
	shouldClone := stmt == nil
	if stmt != nil {
		_, isIndexExpr := stmt.Value.(*ast.IndexExpression)
		shouldClone = !isIndexExpr
	}
	if shouldClone {
		value = cloneIfCopyable(value)
	}

	// Increment ref count for new objects (interfaces handle this separately)
	if newObj, isNewObj := value.(*runtime.ObjectInstance); isNewObj {
		if _, isIface := existingVal.(*runtime.InterfaceInstance); !isIface {
			ctx.RefCountManager().IncrementRef(newObj)
		}
	}

	// Increment ref count for method pointer's SelfObject
	if runtime.KindOf(value) == runtime.KindMethodPointer {
		if funcPtr, ok := functionPointerOf(value); ok && funcPtr.SelfObject != nil {
			ctx.RefCountManager().IncrementRef(funcPtr.SelfObject)
		}
	}

	// An associative array assigned into a second binding is shared, not copied,
	// so the target slot becomes another owner of the map's entries.
	if assoc, isAssoc := value.(*runtime.AssociativeArrayValue); isAssoc && Value(assoc) != existingVal {
		assoc.RetainBinding()
	}

	return value
}

// retainValueForBinding increments ownership for values stored in a named binding.
// This keeps declaration-time bindings aligned with assignment-time lifetime rules.
func (e *Evaluator) retainValueForBinding(value Value, ctx *ExecutionContext) Value {
	if value == nil || ctx == nil || ctx.RefCountManager() == nil {
		return value
	}

	if ifaceInst, ok := value.(*runtime.InterfaceInstance); ok {
		ctx.RefCountManager().IncrementRef(ifaceInst)
		return value
	}

	if objInst, ok := value.(*runtime.ObjectInstance); ok {
		ctx.RefCountManager().IncrementRef(objInst)
		return value
	}

	// Associative arrays are reference types: the entries they retain belong to
	// the map, not to whichever binding dies first. Count the bindings so the
	// contents are released only when the last one disappears.
	if assoc, ok := value.(*runtime.AssociativeArrayValue); ok {
		assoc.RetainBinding()
		return value
	}

	if funcPtr, ok := functionPointerOf(value); ok && funcPtr.SelfObject != nil {
		ctx.RefCountManager().IncrementRef(funcPtr.SelfObject)
	}

	return value
}

func (e *Evaluator) releaseValueForBinding(value Value) {
	if value == nil || e == nil || e.engineState == nil || e.engineState.RefCountManager == nil {
		return
	}

	if intfInst, ok := value.(*runtime.InterfaceInstance); ok {
		e.engineState.RefCountManager.ReleaseInterface(intfInst)
		return
	}

	if objInst, ok := value.(*runtime.ObjectInstance); ok {
		e.engineState.RefCountManager.ReleaseObject(objInst)
		return
	}

	if assoc, ok := value.(*runtime.AssociativeArrayValue); ok {
		if assoc.ReleaseBinding() {
			e.releaseAssociativeContents(assoc)
		}
		return
	}

	if funcPtr, ok := functionPointerOf(value); ok {
		if objInst, isObj := funcPtr.SelfObject.(*runtime.ObjectInstance); isObj {
			e.engineState.RefCountManager.ReleaseObject(objInst)
		}
	}
}

// evalReferenceAssignment handles assignment through a var parameter.
func (e *Evaluator) evalReferenceAssignment(
	refVal ReferenceValueAccessor,
	value Value,
	target *ast.Identifier,
	ctx *ExecutionContext,
) Value {
	currentVal, err := refVal.Dereference()
	if err != nil {
		if raised, handled := e.raiseBoundExceededError(err, ctx); handled {
			return raised
		}
		return e.newError(target, "%s", err.Error())
	}

	// Interface/object var parameter - ref counting
	if runtime.KindOf(currentVal) == runtime.KindInterface || runtime.KindOf(currentVal) == runtime.KindObject {
		refMgr := ctx.RefCountManager()

		// Release old reference
		if oldIntf, isOldIntf := currentVal.(*runtime.InterfaceInstance); isOldIntf {
			refMgr.ReleaseInterface(oldIntf)
		} else if oldObj, isOldObj := currentVal.(*runtime.ObjectInstance); isOldObj {
			refMgr.ReleaseObject(oldObj)
		}

		// Increment new reference
		if value != nil {
			refMgr.IncrementRef(value)
		}

		if err := refVal.Assign(value); err != nil {
			return e.newError(target, "%s", err.Error())
		}

		return value
	}

	// Implicit type conversion
	targetType := runtime.KindOf(currentVal)
	sourceType := runtime.KindOf(value)
	if !types.OperatorTypesEqual(runtime.LanguageType(currentVal), runtime.LanguageType(value)) {
		if converted, ok := e.TryImplicitConversion(value, runtime.LanguageType(currentVal), ctx); ok {
			value = converted
		}
	}

	// Box value if target is Variant
	if targetType == runtime.KindVariant && sourceType != runtime.KindVariant {
		value = runtime.BoxVariant(value)
	}

	// Clone copyable values
	value = cloneIfCopyable(value)

	// The first assignment through a function-name alias or var parameter
	// can replace a typed nil. Later replacements take the object path above.
	if obj, ok := value.(*runtime.ObjectInstance); ok && runtime.KindOf(currentVal) == runtime.KindNil {
		ctx.RefCountManager().IncrementRef(obj)
	}

	// A map stored through a var parameter escapes the callee's scope, so the
	// caller's slot becomes another owner of its entries.
	if assoc, isAssoc := value.(*runtime.AssociativeArrayValue); isAssoc && Value(assoc) != currentVal {
		assoc.RetainBinding()
	}

	if err := refVal.Assign(value); err != nil {
		return e.newError(target, "%s", err.Error())
	}

	return value
}

// evalSubrangeAssignment validates and assigns to a subrange variable.
func (e *Evaluator) evalSubrangeAssignment(
	subrangeVal SubrangeValueAccessor,
	value Value,
	target *ast.Identifier,
) Value {
	// Extract integer value from source
	var intValue int
	switch v := value.(type) {
	case *runtime.IntegerValue:
		intValue = int(v.Value)
	case SubrangeValueAccessor:
		intValue = v.GetValue()
	default:
		return e.newError(target, "cannot assign %s to subrange type %s", value.Type(), subrangeVal.GetTypeName())
	}

	// Validate the value is in range
	if err := subrangeVal.ValidateAndSet(intValue); err != nil {
		return e.newError(target, "%s", err.Error())
	}

	// Return the subrange value (modified in place)
	return value
}

// evalCompoundIdentifierAssignment handles compound assignment (+=, -=, *=, /=).
// Read current value, evaluate RHS, apply operation, write result back.
func (e *Evaluator) evalCompoundIdentifierAssignment(
	slot variableSlot,
	stmt *ast.AssignmentStatement,
	ctx *ExecutionContext,
) Value {
	target := slot.id
	targetName := target.Value

	currentValRaw, exists := slot.get()
	if !exists {
		return e.compoundAssignToImplicitTarget(target, targetName, stmt, ctx)
	}

	currentVal, ok := currentValRaw.(Value)
	if !ok {
		return e.newError(target, "variable '%s' has invalid type (not a Value)", targetName)
	}

	// Var parameter - read-modify-write through reference
	if refVal, isRef := currentVal.(ReferenceValueAccessor); isRef {
		return e.compoundAssignToReference(refVal, target, stmt, ctx)
	}

	// Regular variable - read-modify-write
	rightVal := e.Eval(stmt.Value, ctx)
	if isError(rightVal) {
		return rightVal
	}
	if ctx.Exception() != nil {
		return &runtime.NilValue{}
	}

	result := e.applyCompoundOperation(stmt.Operator, currentVal, rightVal, stmt, ctx)
	if isError(result) || ctx.Exception() != nil {
		return result
	}

	if slot.set(result) == nil {
		return result
	}
	return e.newError(target, "undefined variable: %s", targetName)
}

// compoundAssignToImplicitTarget handles compound assignment when target is not in environment.
func (e *Evaluator) compoundAssignToImplicitTarget(
	target *ast.Identifier,
	targetName string,
	stmt *ast.AssignmentStatement,
	ctx *ExecutionContext,
) Value {
	// Check Self context
	if selfRaw, ok := ctx.Env().Get("Self"); ok {
		if selfVal := selfRaw; runtime.KindOf(selfVal) == runtime.KindObject {
			if result := e.compoundAssignToSelfMember(target, targetName, stmt, selfVal, ctx); result != nil {
				return result
			}
		}
	}

	// Check __CurrentClass__ context
	if classValue, _, ok := currentClassMetaValue(ctx); ok {
		if result := e.compoundAssignToCurrentClassVar(target, targetName, stmt, classValue, ctx); result != nil {
			return result
		}
	}

	return e.newError(target, "undefined variable '%s'", targetName)
}

// compoundAssignToSelfMember handles compound assignment to Self's field, class var, or property.
func (e *Evaluator) compoundAssignToSelfMember(
	target *ast.Identifier,
	targetName string,
	stmt *ast.AssignmentStatement,
	selfVal Value,
	ctx *ExecutionContext,
) Value {
	objVal, ok := selfVal.(ObjectValue)
	if !ok {
		return nil
	}

	// Try instance field (static scope of the declaring method's class,
	// which matters for shadowed fields)
	if fieldValue := getFieldWithStaticClass(objVal, targetName, currentMethodClassName(ctx)); fieldValue != nil {
		return e.compoundAssignToField(target, targetName, stmt, fieldValue, selfVal, ctx)
	}

	// Try class variable
	if classVarValue, found := objVal.GetClassVar(targetName); found {
		return e.compoundAssignToClassVarViaSelf(target, targetName, stmt, classVarValue, selfVal, ctx)
	}

	// Try property
	if objVal.HasProperty(targetName) {
		return e.compoundAssignToProperty(target, targetName, stmt, objVal, selfVal, ctx)
	}

	return nil
}

// compoundAssignToField handles compound assignment to an object field.
func (e *Evaluator) compoundAssignToField(
	target *ast.Identifier,
	targetName string,
	stmt *ast.AssignmentStatement,
	fieldValue Value,
	selfVal Value,
	ctx *ExecutionContext,
) Value {
	rightVal := e.Eval(stmt.Value, ctx)
	if isError(rightVal) {
		return rightVal
	}
	if ctx.Exception() != nil {
		return &runtime.NilValue{}
	}

	result := e.applyCompoundOperation(stmt.Operator, fieldValue, rightVal, target, ctx)
	if isError(result) || ctx.Exception() != nil {
		return result
	}

	if objInst, ok := selfVal.(*runtime.ObjectInstance); ok {
		objInst.SetFieldFromClass(targetName, result, currentMethodClassName(ctx))
		return result
	}
	return e.newError(target, "cannot assign to field '%s': invalid object type", targetName)
}

// compoundAssignToClassVarViaSelf handles compound assignment to a class variable via Self.
func (e *Evaluator) compoundAssignToClassVarViaSelf(
	target *ast.Identifier,
	targetName string,
	stmt *ast.AssignmentStatement,
	classVarValue Value,
	selfVal Value,
	ctx *ExecutionContext,
) Value {
	rightVal := e.Eval(stmt.Value, ctx)
	if isError(rightVal) {
		return rightVal
	}
	if ctx.Exception() != nil {
		return &runtime.NilValue{}
	}

	result := e.applyCompoundOperation(stmt.Operator, classVarValue, rightVal, target, ctx)
	if isError(result) || ctx.Exception() != nil {
		return result
	}

	objInst, ok := selfVal.(*runtime.ObjectInstance)
	if !ok {
		return e.newError(target, "cannot assign to class variable '%s': class does not support SetClassVar", targetName)
	}

	classInfo, ok := objInst.Class.(*runtime.ClassInfo)
	if !ok {
		return e.newError(target, "cannot assign to class variable '%s': class does not support SetClassVar", targetName)
	}

	if (&runtime.ClassValue{ClassInfo: classInfo}).SetClassVar(targetName, result) {
		return result
	}
	return e.newError(target, "failed to set class variable '%s'", targetName)
}

// compoundAssignToProperty handles compound assignment to a property (read-modify-write).
func (e *Evaluator) compoundAssignToProperty(
	target *ast.Identifier,
	targetName string,
	stmt *ast.AssignmentStatement,
	objVal ObjectValue,
	selfVal Value,
	ctx *ExecutionContext,
) Value {
	currentPropValue := objVal.ReadProperty(targetName, func(propInfo any) Value {
		return e.executePropertyRead(selfVal, propInfo, target, ctx)
	})
	if isError(currentPropValue) || ctx.Exception() != nil {
		return currentPropValue
	}

	rightVal := e.Eval(stmt.Value, ctx)
	if isError(rightVal) {
		return rightVal
	}
	if ctx.Exception() != nil {
		return &runtime.NilValue{}
	}

	result := e.applyCompoundOperation(stmt.Operator, currentPropValue, rightVal, target, ctx)
	if isError(result) || ctx.Exception() != nil {
		return result
	}

	return objVal.WriteProperty(targetName, result, func(propInfo any, val Value) Value {
		return e.executePropertyWrite(selfVal, propInfo, val, target, ctx)
	})
}

// compoundAssignToCurrentClassVar handles compound assignment in __CurrentClass__ context.
func (e *Evaluator) compoundAssignToCurrentClassVar(
	target *ast.Identifier,
	targetName string,
	stmt *ast.AssignmentStatement,
	classInfoVal Value,
	ctx *ExecutionContext,
) Value {
	classMetaVal, ok := classInfoVal.(ClassMetaValue)
	if !ok {
		return nil
	}

	classVarValue, found := classMetaVal.GetClassVar(targetName)
	if !found {
		return nil
	}

	rightVal := e.Eval(stmt.Value, ctx) // Note: ctx not needed for class var eval
	if isError(rightVal) {
		return rightVal
	}
	if ctx.Exception() != nil {
		return &runtime.NilValue{}
	}

	result := e.applyCompoundOperation(stmt.Operator, classVarValue, rightVal, target, ctx)
	if isError(result) || ctx.Exception() != nil {
		return result
	}

	if classMetaVal.SetClassVar(targetName, result) {
		return result
	}
	return e.newError(target, "failed to set class variable '%s'", targetName)
}

// compoundAssignToReference handles compound assignment through a var parameter.
func (e *Evaluator) compoundAssignToReference(
	refVal ReferenceValueAccessor,
	target *ast.Identifier,
	stmt *ast.AssignmentStatement,
	ctx *ExecutionContext,
) Value {
	derefVal, err := refVal.Dereference()
	if err != nil {
		return e.newError(target, "%s", err.Error())
	}

	rightVal := e.Eval(stmt.Value, ctx)
	if isError(rightVal) {
		return rightVal
	}
	if ctx.Exception() != nil {
		return &runtime.NilValue{}
	}

	result := e.applyCompoundOperation(stmt.Operator, derefVal, rightVal, stmt, ctx)
	if isError(result) || ctx.Exception() != nil {
		return result
	}

	if err := refVal.Assign(result); err != nil {
		return e.newError(target, "%s", err.Error())
	}
	return result
}

// ============================================================================
// Context Inference Helpers
// ============================================================================
//
// These enable array and record literals to infer their types from the
// target variable during assignment.
// ============================================================================

// getArrayTypeFromTarget extracts ArrayType from target variable.
// This enables context inference for array literals during assignment:
// var arr: array of Integer; arr := [1, 2, 3]; // Literal adopts arr's type
//
// Returns nil if:
// - Target variable doesn't exist
// - Target variable is not an ArrayValue
// - Target variable has no type information
func (e *Evaluator) getArrayTypeFromTarget(slot variableSlot, ctx *ExecutionContext) *types.ArrayType {
	target := slot.id
	existingVal, _ := slot.get()

	// Direct ArrayValue check
	if arrVal, ok := existingVal.(*runtime.ArrayValue); ok {
		return arrVal.ArrayType
	}

	// Try evaluator lookup (handles aliases, special contexts, wrappers)
	if arrType := e.resolveArrayTypeFromIdentifier(target, ctx); arrType != nil {
		return arrType
	}

	// Fall back to semantic type information
	return e.resolveArrayTypeFromSemanticInfo(target, ctx)
}

// resolveArrayTypeFromIdentifier resolves array type by evaluating the identifier.
func (e *Evaluator) resolveArrayTypeFromIdentifier(target *ast.Identifier, ctx *ExecutionContext) *types.ArrayType {
	if target == nil {
		return nil
	}

	resolved := e.VisitIdentifier(target, ctx)
	if arrVal, ok := resolved.(*runtime.ArrayValue); ok {
		return arrVal.ArrayType
	}

	return nil
}

// resolveArrayTypeFromSemanticInfo retains the analyzer's array type identity.
func (e *Evaluator) resolveArrayTypeFromSemanticInfo(target *ast.Identifier, ctx *ExecutionContext) *types.ArrayType {
	if e.SemanticInfo() == nil {
		return nil
	}
	resolved := e.SemanticInfo().GetResolvedType(target)
	if resolved == nil {
		if annotation := e.SemanticInfo().GetType(target); annotation != nil {
			var err error
			resolved, err = e.ResolveTypeFromAnnotation(annotation, ctx)
			if err != nil {
				return nil
			}
		}
	}
	if array, ok := types.GetUnderlyingType(resolved).(*types.ArrayType); ok {
		return array
	}
	return nil
}

func (e *Evaluator) resolveClassTypeForAssignment(target *ast.Identifier, existingVal Value, ctx *ExecutionContext) string {
	if target != nil && e.SemanticInfo() != nil {
		if typeAnnot := e.SemanticInfo().GetType(target); typeAnnot != nil && typeAnnot.Name != "" {
			if e.typeSystem.HasClass(typeAnnot.Name) {
				return typeAnnot.Name
			}
			if resolved, err := e.ResolveTypeFromAnnotation(typeAnnot, ctx); err == nil {
				if classType, ok := types.GetUnderlyingType(resolved).(*types.ClassType); ok && classType != nil {
					if classType.Name != "" {
						return classType.Name
					}
				}
			}
		}
	}

	switch existing := existingVal.(type) {
	case *runtime.NilValue:
		if existing.ClassType != "" {
			return existing.ClassType
		}
	case *runtime.ObjectInstance:
		if existing.Class != nil {
			return existing.Class.GetName()
		}
	}

	return ""
}

// getSetTypeFromTarget extracts SetType from the target variable.
// This enables context inference for set literals during assignment:
// var s: set of TEnum; s := []; // Literal adopts s's type
//
// Returns nil if the set type cannot be determined.
func (e *Evaluator) getSetTypeFromTarget(slot variableSlot, ctx *ExecutionContext) *types.SetType {
	target := slot.id
	existingVal, exists := slot.get()
	if exists {
		if setVal, ok := existingVal.(*runtime.SetValue); ok {
			return setVal.SetType
		}
	}

	if target != nil {
		resolved := e.VisitIdentifier(target, ctx)
		if setVal, ok := resolved.(*runtime.SetValue); ok {
			return setVal.SetType
		}
	}

	if e.SemanticInfo() != nil {
		if typeAnnot := e.SemanticInfo().GetType(target); typeAnnot != nil && typeAnnot.Name != "" {
			if resolved, err := e.ResolveTypeFromAnnotation(typeAnnot, ctx); err == nil {
				if setType, ok := types.GetUnderlyingType(resolved).(*types.SetType); ok {
					return setType
				}
			}
		}
	}

	return nil
}

// getRecordTypeFromTarget retains named and inline record identity for assignment.
func (e *Evaluator) getRecordTypeFromTarget(slot variableSlot) *types.RecordType {
	target := slot.id
	if resolved, ok := types.GetUnderlyingType(e.resolvedSemanticType(target)).(*types.RecordType); ok {
		return resolved
	}
	value, _ := slot.get()
	if record, ok := value.(*runtime.RecordValue); ok {
		return record.RecordType
	}
	if reference, ok := value.(interface{ Dereference() (runtime.Value, error) }); ok {
		if resolved, err := reference.Dereference(); err == nil {
			if record, ok := resolved.(*runtime.RecordValue); ok {
				return record.RecordType
			}
		}
	}
	return nil
}
