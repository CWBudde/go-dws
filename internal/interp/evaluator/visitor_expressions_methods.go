package evaluator

import (
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// This file contains visitor methods for method call and inherited expression AST nodes.
// These handle obj.Method(args) style calls and inherited keyword for parent class access.

// VisitMethodCallExpression evaluates a method call (obj.Method(args)).
//
// **COMPLEXITY**: Very High (1,116 lines in original implementation)
// **STATUS**: Consolidated to use DispatchMethodCall
//
// **15 DISTINCT METHOD CALL MODES** (evaluated in this order):
//
// **1. UNIT-QUALIFIED FUNCTION CALLS** (UnitName.FunctionName())
// **2. STATIC CLASS METHOD CALLS** (TClass.Method())
// **3. RECORD TYPE STATIC METHOD CALLS** (TRecord.Method())
// **4. CLASSINFO VALUE METHOD CALLS** (ClassInfoValue.Method())
// **5. METACLASS CONSTRUCTOR CALLS** (ClassValue.Create())
// **6. SET VALUE BUILT-IN METHODS** (SetValue.Include/Exclude())
// **7. RECORD INSTANCE METHOD CALLS** (RecordValue.Method())
// **8. INTERFACE INSTANCE METHOD CALLS** (InterfaceInstance.Method())
// **9. NIL OBJECT ERROR HANDLING**
// **10. ENUM TYPE META METHODS** (TypeMetaValue.Low/High/ByName())
// **11. HELPER METHOD CALLS** (any_type.HelperMethod())
// **12. OBJECT INSTANCE METHOD CALLS** (ObjectInstance.Method())
// **13. VIRTUAL CONSTRUCTOR DISPATCH** (obj.Create())
// **14. CLASS METHOD EXECUTION** (executeClassMethod)
// **15. OVERLOAD RESOLUTION** (resolveMethodOverload)
//
// See method_dispatch.go for comprehensive documentation of dispatch architecture.
func (e *Evaluator) VisitMethodCallExpression(node *ast.MethodCallExpression, ctx *ExecutionContext) Value {
	if value, bound := e.evalBoundPropertyRead(node, ctx); bound {
		return value
	}
	if node.Truncated {
		return e.newError(node, "incomplete member call")
	}
	if node.Object == nil {
		return e.newError(node, "method call missing object")
	}
	if node.Method == nil {
		return e.newError(node, "method call missing method")
	}
	if helper := e.namedHelperReceiver(node.Object, ctx); helper != nil {
		if result, handled := e.evalExplicitHelperCall(helper, node.Method, node.Arguments, node, ctx); handled {
			return result
		}
		return e.newError(node, "method '%s' not found in helper '%s'", node.Method.Value, helper.Name)
	}

	// JSON namespace method call: JSON.Parse(s), JSON.Stringify(x), ...
	if e.isJSONNamespaceObject(node.Object, ctx) {
		return e.evalJSONNamespaceCall(node.Method.Value, node.Arguments, node, ctx)
	}
	if unit := e.builtinNamespace(node.Object, ctx); unit != "" {
		return e.evalUnitBuiltinCall(unit, node.Method, node.Arguments, node, ctx)
	}

	if unit := e.unitReceiver(node.Object, ctx); unit != "" {
		return e.executeQualifiedFunctionCall(unit, node.Method, node.Arguments, node, ctx)
	}
	if result, handled := e.shiftedHelperCall(node.Object, node.Method, node.Arguments, node, ctx); handled {
		return result
	}
	selected, bound := e.selectedHelperCall(node.Method)
	if selected != nil && !explicitHelperNeedsReceiver(selected.OwnerHelper.TargetType, selected.Method) {
		if binding, _ := e.overloadBinding(node); binding.HelperReceiver != ast.HelperClassArgument {
			result, _ := e.invokeExplicitHelper(selected, node.Arguments, node, ctx)
			return result
		}
	}

	// A function helper's var receiver is its first argument. Capture
	// that slot before evaluating any of the written arguments.
	if selected != nil && selected.Method.HasVarReceiver() {
		ref, err := e.prepareVarHelperReceiver(node.Object, ctx)
		if err != nil {
			return e.callPreparationError(node, err)
		}
		if ctx.Exception() != nil {
			return e.nilValue()
		}
		return e.evalSelectedHelperCall(selected, ref, node.Arguments, node, ctx)
	}

	// Evaluate the object first. A receiver reached through an index is
	// resolved as an lvalue container: a method may mutate it in place
	// (`a['x'].Add(y)`), so a missing associative-array key has to be vivified
	// rather than handing back a throwaway zero value the mutation is lost in.
	obj := e.resolveLValueContainer(node.Object, ctx)
	if isError(obj) {
		return obj
	}
	if ctx.Exception() != nil {
		return e.nilValue()
	}
	if len(node.Arguments) > 0 {
		ctx.HoldTemporary(obj)
	}
	if bound {
		obj = e.normalizeMemberReceiver(obj, node.Object, node, ctx)
		if isError(obj) || ctx.Exception() != nil {
			return obj
		}
		return e.evalSelectedHelperCall(selected, obj, node.Arguments, node, ctx)
	}

	if info := e.SemanticInfo(); info != nil && info.IsStoredMember(node) {
		obj = e.normalizeMemberReceiver(obj, node.Object, node, ctx)
		if isError(obj) || ctx.Exception() != nil {
			return obj
		}
		read := &ast.MemberAccessExpression{BaseNode: node.BaseNode, Object: node.Object, Member: node.Method}
		return e.callStoredPointer(e.readResolvedMember(read, obj, ctx), node.Arguments, node, ctx)
	}

	methodName := node.Method.Value
	if result, handled := e.evalArrayMathCall(obj, node, ctx); handled {
		return result
	}

	// Method call on a JSON value receiver: v.TypeName(), v.Add(x), ...
	if isJSONBoxed(obj) {
		args, failure := e.evalValueArguments(node.Arguments, ctx)
		if failure != nil {
			return failure
		}
		return e.evalJSONMethodCall(obj, methodName, args, node, ctx)
	}

	// Associative array built-in methods (Keys/Length/Count/Clear/Delete).
	if assoc, ok := obj.(*runtime.AssociativeArrayValue); ok {
		args, failure := e.evalValueArguments(node.Arguments, ctx)
		if failure != nil {
			return failure
		}
		if result, handled := e.evalAssociativeArrayMethod(assoc, methodName, args, node, ctx); handled {
			return result
		}
	}

	if result, handled := e.tryMixedRecordCall(obj, methodName, node.Arguments, node, ctx); handled {
		return result
	}

	if selected, args, handled, err := e.prepareMethodArguments(obj, node, ctx); handled {
		if ctx.Exception() != nil {
			return e.nilValue()
		}
		if err != nil {
			return e.callPreparationError(node, err)
		}
		if record, ok := obj.(RecordInstanceValue); ok {
			return e.callRecordMethod(record, selected, args, node, ctx)
		}
		return e.DispatchMethodCall(obj, methodName, args, node, ctx)
	}

	if recordVal, ok := obj.(RecordInstanceValue); ok {
		// Overload-aware: pick the best-matching overload for the provided
		// arguments instead of the first registered one.
		if rec, ok := obj.(*runtime.RecordValue); ok {
			if overloads := rec.GetRecordMethodOverloads(methodName); len(overloads) > 1 {
				argVals, failure := e.evalValueArguments(node.Arguments, ctx)
				if failure != nil {
					return failure
				}
				if selected, err := e.selectOverload(rec.GetRecordTypeName(), methodName, overloads, argVals, ctx); err == nil {
					return e.callRecordMethod(recordVal, selected, argVals, node, ctx)
				}
			}
		}
		if methodDecl, found := recordVal.GetRecordMethod(methodName); found {
			args, err := e.prepareRecordArgs(methodDecl.Parameters, node.Arguments, ctx)
			if err != nil {
				return e.newError(node, "%s", err.Error())
			}
			return e.callRecordMethod(recordVal, methodDecl, args, node, ctx)
		}
	}

	// When the target method is unambiguous and declares var/lazy parameters,
	// wrap the corresponding arguments (by-ref references / lazy thunks) so
	// writes inside the method reach the caller's variable. This covers
	// constructors and methods (e.g. TMyClass.Create(var x); see fixture
	// oop_field). Overloaded methods keep the plain path: their resolution
	// happens later during dispatch.
	decl := lookupUnambiguousMethodDecl(obj, methodName, len(node.Arguments))
	if decl == nil {
		// A nil receiver can still statically dispatch a non-virtual method
		// (see dispatchMethodOnNilObject); resolve the declaration from the
		// receiver's static type so var/lazy arguments keep their by-ref
		// binding on that path too.
		decl = e.lookupNilReceiverMethodDecl(obj, node, len(node.Arguments))
	}
	if decl != nil {
		args, err := e.prepareArgsForParameters(decl.Parameters, node.Arguments, ctx)
		if err != nil {
			return e.newError(node, "%s", err.Error())
		}
		return e.DispatchMethodCall(obj, methodName, args, node, ctx)
	}

	// Unchecked programs can still contain callable fields.
	if instance, ok := obj.(ObjectValue); ok && instance.GetMethodDecl(methodName) == nil {
		if field := instance.GetField(methodName); isCallablePointerValue(field) {
			return e.callStoredPointer(field, node.Arguments, node, ctx)
		}
	}
	if record, ok := obj.(*runtime.RecordValue); ok {
		if field, found := record.GetRecordField(methodName); found && isCallablePointerValue(field) {
			return e.callStoredPointer(field, node.Arguments, node, ctx)
		}
	}

	args, failure := e.evalMethodValues(obj, methodName, node.Arguments, ctx)
	if failure != nil {
		return failure
	}

	// This provides unified error handling and consistent routing for all value types.
	// See method_dispatch.go for full documentation of the dispatch architecture.
	return e.DispatchMethodCall(obj, methodName, args, node, ctx)
}

// readImplicitStoredMember uses the same member read for cb(3), (cb)(3)
// and @cb. A class method of a record has a type receiver and no Self.
func (e *Evaluator) readImplicitStoredMember(member *ast.Identifier, ctx *ExecutionContext) Value {
	self, found := ctx.Env().Get("Self")
	if !found {
		self, found = ctx.Env().Get("__CurrentRecord__")
		if !found {
			return e.newError(member, "missing receiver for callback '%s'", member.Value)
		}
	}
	receiver := &ast.Identifier{BaseNode: member.BaseNode, Value: "Self"}
	read := &ast.MemberAccessExpression{BaseNode: member.BaseNode, Object: receiver, Member: member}
	return e.readResolvedMember(read, self, ctx)
}

// lookupUnambiguousMethodDecl resolves the declaration of a method call target
// when it can be determined statically: the method is not overloaded and its
// parameter count matches the call. Returns nil when the declaration cannot be
// (or does not need to be) resolved; callers then evaluate arguments by value.
// Only declarations that actually use var/lazy parameters are returned, so the
// common case keeps the existing evaluation path.
func lookupUnambiguousMethodDecl(obj Value, methodName string, argCount int) *ast.FunctionDecl {
	var decl *ast.FunctionDecl

	switch o := obj.(type) {
	case ObjectValue:
		if d := o.GetMethodDecl(methodName); d != nil {
			decl = runtime.MethodDeclaration(d)
		} else if d := o.GetClassMethodDecl(methodName); d != nil {
			decl = runtime.MethodDeclaration(d)
		}
	case ClassMetaValue:
		if classInfo := o.GetClassInfo(); classInfo != nil {
			decl = runtime.MethodDeclaration(classInfo.GetConstructor(methodName))
			if decl == nil {
				decl = runtime.MethodDeclaration(classInfo.LookupMethod(methodName))
			}
			if decl == nil {
				decl = runtime.MethodDeclaration(classInfo.LookupClassMethod(methodName))
			}
		}
	}

	if decl == nil || decl.IsOverload || len(decl.Parameters) != argCount {
		return nil
	}
	if hasVarOrLazyParams(decl) {
		return decl
	}
	return nil
}

// lookupNilReceiverMethodDecl resolves the declaration for a method call on a
// nil receiver via the receiver's static type. It mirrors the constraints of
// lookupUnambiguousMethodDecl (not overloaded, matching arity, has var/lazy
// parameters) and only returns declarations that the nil-dispatch path can
// actually execute (non-virtual instance methods).
func (e *Evaluator) lookupNilReceiverMethodDecl(obj Value, node *ast.MethodCallExpression, argCount int) *ast.FunctionDecl {
	if cast, ok := obj.(TypeCastAccessor); ok {
		obj = castReceiver(cast)
	}
	if obj == nil || runtime.KindOf(obj) != runtime.KindNil {
		return nil
	}
	classInfo := e.staticClassInfoForNilReceiver(obj, node.Object)
	if classInfo == nil {
		return nil
	}
	method := classInfo.LookupMethod(node.Method.Value)
	decl := runtime.MethodDeclaration(method)
	if decl == nil || !isNonVirtualInstanceMethod(classInfo, method) {
		return nil
	}
	if decl.IsOverload || len(decl.Parameters) != argCount {
		return nil
	}
	if hasVarOrLazyParams(decl) {
		return decl
	}
	return nil
}

// hasVarOrLazyParams reports whether a declaration has any var (by-ref) or
// lazy parameter, i.e. whether argument preparation needs the declaration.
func hasVarOrLazyParams(decl *ast.FunctionDecl) bool {
	for _, param := range decl.Parameters {
		if param.ByRef || param.IsLazy {
			return true
		}
	}
	return false
}

// VisitInheritedExpression evaluates an 'inherited' expression.
//
// **COMPLEXITY**: High (~176 lines in original implementation)
// **STATUS**: Migrated to use ObjectValue.CallInheritedMethod interface
//
// **SYNTAX FORMS**:
//   - `inherited MethodName(args)` - Explicit method call with arguments
//   - `inherited MethodName` - Explicit method/property/field access without args
//   - `inherited` - Bare inherited (calls same method in parent class)
//
// See comprehensive documentation in visitor_expressions.go for full details.
func (e *Evaluator) VisitInheritedExpression(node *ast.InheritedExpression, ctx *ExecutionContext) Value {
	if value, bound := e.evalBoundPropertyRead(node, ctx); bound {
		return value
	}

	// Get Self from environment - must be in a method context
	selfVal, exists := ctx.Env().Get("Self")
	if !exists {
		return e.newError(node, "inherited can only be used inside a method")
	}

	// Convert to Value type
	self, ok := selfVal.(Value)
	if !ok {
		return e.newError(node, "inherited requires Self to be an object instance")
	}

	// Determine the method name
	var methodName string
	if node.Method != nil {
		// Explicit method name: inherited MethodName(args)
		methodName = node.Method.Value
		if helper, bound := e.boundHelperMethod(node, methodName); bound {
			return e.evalSelectedHelperCall(helper, self, node.Arguments, node, ctx)
		}
		if _, bound := e.overloadBinding(node); bound || len(node.Arguments) > 0 {
			if result, handled := e.evalInheritedMethodCall(self, node, ctx); handled {
				return result
			}
		}
	} else if method, frame := ctx.Env().MethodFrame(); method != nil {
		methodName = method.Name
		if method.IsOverride && !method.IsConstructor && !method.IsDestructor {
			return e.evalBareInherited(self, method, frame, node, ctx)
		}
	} else {
		// Helpers and property accessors supply a name without a method frame.
		currentMethodVal, exists := ctx.Env().Get("__CurrentMethod__")
		if !exists {
			return e.newError(node, "bare 'inherited' requires method context")
		}

		if strVal, ok := currentMethodVal.(*runtime.StringValue); ok {
			methodName = strVal.Value
		} else {
			return e.newError(node, "invalid method context")
		}
	}

	// Evaluate all arguments
	args, failure := e.evalValueArguments(node.Arguments, ctx)
	if failure != nil {
		return failure
	}

	return e.executeInheritedCallDirect(self, methodName, args, node, ctx)
}
