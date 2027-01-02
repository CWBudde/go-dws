package evaluator

import (
	"fmt"
	"slices"

	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// Only source calls have an invocation position. A host invocation or an
// automatic conversion in a Boolean expression has no checked call site.
func (e *Evaluator) raiseNilCallback(node ast.Node, ctx *ExecutionContext) Value {
	var pos token.Position
	switch n := node.(type) {
	case *ast.ExpressionStatement:
		pos = ast.CallbackPosition(n.Expression)
	case *ast.CallExpression, *ast.MethodCallExpression:
		pos = ast.CallbackPosition(node)
	case *ast.JSONQueryExpression:
		if n.Into != nil {
			pos = n.Into.Pos()
		}
	case ast.Expression:
		if info := e.SemanticInfo(); info != nil && info.IsImplicitCall(n) {
			pos = ast.CallbackPosition(n)
		}
	}
	message := "Function pointer is nil"
	var location *token.Position
	if pos.IsValid() {
		message += fmt.Sprintf(" [line: %d, column: %d]", pos.Line, pos.Column)
		location = &pos
	}
	ctx.SetException(e.createException("Exception", message, location, ctx))
	return e.nilValue()
}

func (e *Evaluator) executeFunctionPointerDirect(funcPtr Value, args []Value, node ast.Node, ctx *ExecutionContext) Value {
	// A callback may clear its last external reference during the call.
	// Protect its bound receiver and captures until it returns or raises.
	if mgr := ctx.RefCountManager(); mgr != nil && runtime.HasManagedStorage(funcPtr) {
		defer mgr.DecrementRef(ctx.RetainTemporary(funcPtr))
	}
	if info := e.SemanticInfo(); info != nil {
		for _, missing := range info.CallbackBinding(node).Defaults {
			value := e.evalParameterDefault(missing.Value, missing.Type, ctx)
			if isError(value) || ctx.Exception() != nil {
				return value
			}
			args = append(args, value)
		}
	}
	if pointer, ok := funcPtr.(*helperMethodPointer); ok {
		if pointer.explicit {
			return e.callExplicitHelperMethod(pointer.helper, pointer.method, args, node, ctx)
		}
		receiver := pointer.SelfObject
		if pointer.varReceiver != nil {
			receiver = pointer.varReceiver
		}
		return e.CallASTHelperMethod(pointer.helper, pointer.method, receiver, args, node, ctx)
	}
	callable, ok := funcPtr.(FunctionPointerCallable)
	if !ok {
		return e.newError(node, "invalid function pointer type: got %T", funcPtr)
	}
	if callable.IsNil() {
		return e.raiseNilCallback(node, ctx)
	}

	if callable.IsLambda() {
		lambda, _ := callable.GetLambdaExpr().(*ast.LambdaExpression)
		closureEnv, _ := callable.GetClosure().(*runtime.Environment)
		if lambda == nil || closureEnv == nil {
			return e.newError(node, "invalid lambda function pointer")
		}
		return e.executeLambdaDirect(lambda, closureEnv, args, node, ctx)
	}

	if builtinName := callable.GetBuiltinName(); builtinName != "" {
		fn, ok := builtins.DefaultRegistry.Lookup(builtinName)
		if !ok {
			return e.newError(node, "unknown built-in function '%s'", builtinName)
		}
		return e.callBuiltin(fn, args, ctx)
	}

	if pointer, ok := funcPtr.(*runtime.FunctionPointerValue); ok && pointer.IntrinsicMember != "" {
		return e.invokeIntrinsicClassMember(pointer, args, node)
	}

	fn, _ := callable.GetFunctionDecl().(*ast.FunctionDecl)
	if fn == nil {
		return e.newError(node, "function pointer is nil")
	}

	if pointer, ok := funcPtr.(*runtime.FunctionPointerValue); ok && pointer.Callable != nil && pointer.SelfObject != nil {
		if pointer.Callable.IsClassMethod {
			if classMeta, ok := pointer.SelfObject.(ClassMetaValue); ok {
				return e.executeClassMethodDirect(classMeta, pointer.Callable, args, node, ctx)
			}
		}
		return e.executeObjectMethodDirect(pointer.SelfObject, pointer.Callable, args, node, ctx)
	}

	if selfObj := callable.GetSelfObject(); selfObj != nil {
		if fn, _ := callable.GetFunctionDecl().(*ast.FunctionDecl); fn != nil && fn.IsClassMethod {
			if classMeta, ok := selfObj.(ClassMetaValue); ok {
				return e.executeClassMethodDirect(classMeta, fn, args, node, ctx)
			}
		}
		callCtx := ctx.Clone()
		callCtx.SetEnv(runtime.NewEnclosedEnvironment(ctx.UnitEnv(fn.Body)))
		callCtx.Env().Define("Self", selfObj)
		restore := e.bindCurrentMethodIfNamed(callCtx, fn.Name.Value)
		defer restore()
		return e.callWithParent(fn, args, callCtx, callCtx.Env())
	}
	if closure, ok := callable.GetClosure().(*runtime.Environment); ok {
		return e.callWithParent(fn, args, ctx, ctx.RoutineEnv(fn.Body, closure))
	}
	return e.ExecuteUserFunctionDirect(fn, args, ctx)
}

func (e *Evaluator) evalValueContextExpression(expr ast.Expression, ctx *ExecutionContext) Value {
	val := e.Eval(expr, ctx)
	if isError(val) || ctx.Exception() != nil {
		return val
	}
	return e.autoInvokeValueContext(val, expr, ctx)
}

func (e *Evaluator) autoInvokeValueContext(val Value, node ast.Node, ctx *ExecutionContext) Value {
	funcPtr, ok := val.(FunctionPointerCallable)
	if !ok {
		return val
	}
	if funcPtr.ParamCount() != 0 || funcPtr.GetBuiltinName() != "" {
		return val
	}
	return e.executeFunctionPointerDirect(val, []Value{}, node, ctx)
}

func (e *Evaluator) executeLambdaDirect(
	lambda *ast.LambdaExpression,
	closureEnv *runtime.Environment,
	args []Value,
	node ast.Node,
	ctx *ExecutionContext,
) Value {
	// DWScript lets a lambda / anonymous method declare fewer parameters than
	// its target function type; surplus call arguments are simply ignored. Too
	// few arguments remains an error.
	if len(args) < len(lambda.Parameters) {
		return e.newError(node, "wrong number of arguments for lambda: expected %d, got %d",
			len(lambda.Parameters), len(args))
	}

	lambdaCtx := ctx.Clone()
	lambdaEnv := lambdaCtx.PushEnvWithParent(closureEnv)
	unitName, _ := e.typeSystem.NodeUnit(lambda)
	lambdaCtx.SetCurrentUnit(unitName)

	if lambdaCtx.GetCallStack().WillOverflow() {
		return e.raiseRecursionExceeded(ctx)
	}

	if err := lambdaCtx.GetCallStack().PushWithUnit("<lambda>", e.SourceFile(), nil, unitName); err != nil {
		return e.newError(node, "%s", err.Error())
	}
	defer lambdaCtx.GetCallStack().Pop()
	defer lambdaCtx.PopEnv()

	for idx, param := range lambda.Parameters {
		arg := args[idx]
		if param.ByRef || param.IsLazy {
			lambdaEnv.Define(param.Name.Value, arg)
			continue
		}
		if param.Type != nil {
			paramTypeName := param.Type
			if converted, ok := e.TryImplicitConversionFromAnnotation(arg, paramTypeName, lambdaCtx); ok {
				arg = converted
			}
		}
		lambdaCtx.DefineVariable(param.Name.Value, arg)
	}

	var inferredReturnType types.Type
	if signature, ok := types.GetUnderlyingType(e.resolvedSemanticType(lambda)).(*types.FunctionPointerType); ok {
		inferredReturnType = signature.ReturnType
	}
	if lambda.ReturnType != nil || lambda.IsShorthand || inferredReturnType != nil {
		var resultValue = e.nilValue()
		if lambda.ReturnType != nil {
			returnType, err := e.ResolveTypeFromAnnotation(lambda.ReturnType, ctx)
			if err != nil {
				return e.newError(node, "failed to resolve lambda return type: %v", err)
			}
			if returnType != nil && returnType.TypeKind() == "RECORD" {
				resultValue = e.getZeroValueForType(returnType, ctx)
			} else {
				resultValue = e.GetDefaultValue(returnType, ctx)
			}
		} else if inferredReturnType != nil {
			resultValue = e.GetDefaultValue(inferredReturnType, ctx)
		}
		lambdaCtx.DefineVariable("Result", resultValue)
	}

	bodyResult := e.Eval(lambda.Body, lambdaCtx)
	if failure := finishRoutine(bodyResult, lambdaCtx); failure != nil {
		return failure
	}

	if lambda.ReturnType != nil || lambda.IsShorthand || inferredReturnType != nil {
		if resultVal, ok := lambdaEnv.Get("Result"); ok {
			if value, ok := resultVal.(Value); ok {
				return e.scopedResult(value, ctx)
			}
			return e.newError(node, "lambda Result is not a runtime value")
		}
	}
	return e.nilValue()
}

func (e *Evaluator) executeQualifiedFunctionCall(unitName string, member *ast.Identifier, argsExpr []ast.Expression, node ast.Node, ctx *ExecutionContext) Value {
	if e.UnitRegistry() == nil {
		return e.newError(node, "unit registry not initialized")
	}
	if _, exists := e.UnitRegistry().GetUnit(unitName); !exists {
		return e.newError(node, "unit '%s' not loaded", unitName)
	}

	if info := e.SemanticInfo(); info != nil && len(argsExpr) == 1 {
		if info.GetResolvedType(member) == types.BigInteger {
			return e.castBigInteger(argsExpr[0], ctx)
		}
		if class, ok := info.GetResolvedType(member).(*types.ClassType); ok {
			return e.evalTypeCast(class.Name, argsExpr[0], ctx)
		}
	}
	if val, found := e.qualifiedSlot(unitName, member, ctx).get(); found && isCallablePointerValue(val) {
		return e.callStoredPointer(val, argsExpr, node, ctx)
	}
	overloads := e.visibleFunctions(unitName, member)
	if len(overloads) == 0 {
		return e.newError(node, "function '%s' not found in unit '%s'", member.Value, unitName)
	}

	fn, args, err := e.prepareRoutineCall(unitName+"."+member.Value, overloads, argsExpr, node, ctx)
	if err != nil {
		return e.callPreparationError(node, err)
	}
	return e.ExecuteUserFunctionDirect(fn, args, ctx)
}

func (e *Evaluator) executeImplicitSelfCall(node *ast.CallExpression, funcName *ast.Identifier, ctx *ExecutionContext) Value {
	return e.VisitMethodCallExpression(&ast.MethodCallExpression{
		BaseNode: node.BaseNode,
		Object: &ast.Identifier{
			BaseNode: node.BaseNode,
			Value:    "Self",
		},
		Method:    funcName,
		Arguments: node.Arguments,
	}, ctx)
}

func (e *Evaluator) executeInheritedCallDirect(self Value, methodName string, args []Value, node ast.Node, ctx *ExecutionContext) Value {
	if helperNameRaw, ok := ctx.Env().Get("__CurrentHelperName__"); ok {
		if helperName, ok := helperNameRaw.(*runtime.StringValue); ok {
			if result := e.executeInheritedHelperCallDirect(self, helperName.Value, methodName, args, node, ctx); result != nil {
				return result
			}
		}
	}

	if objVal, ok := self.(ObjectValue); ok {
		if obj, ok := self.(*runtime.ObjectInstance); ok && obj.Class != nil {
			// `inherited` resolves relative to the class that DECLARES the
			// currently-executing method, not the receiver's dynamic class
			// (otherwise a parent method calling `inherited` on a subclass
			// instance would dispatch back to itself).
			if parent, known := e.inheritedBaseClass(ctx); known {
				if parent != nil {
					// Overload-aware inherited dispatch: when the parent's set has
					// several overloads (constructors included), select by argument
					// types instead of taking whatever the name lookup returns first.
					if overloads := parent.GetMethodOverloads(methodName); len(overloads) > 1 {
						if selected, err := e.selectCallableOverload(parent.GetName(), methodName, overloads, args, ctx); err == nil {
							return e.executeObjectMethodDirect(self, selected, args, node, ctx)
						}
					}
					method := parent.LookupMethod(methodName)
					if method == nil {
						method = parent.LookupClassMethod(methodName)
					}
					if method != nil {
						return e.executeObjectMethodDirect(self, method, args, node, ctx)
					}
				}
				// Root class (or member not found up the chain): inherited
				// Create/Destroy/Free resolve to TObject's built-in no-ops.
				if ident.Equal(methodName, "Create") || ident.Equal(methodName, "Destroy") || ident.Equal(methodName, "Free") {
					return &runtime.NilValue{}
				}
				if value := e.inheritedObjectBuiltin(self, methodName, args, node); value != nil {
					return value
				}
				parentName := "TObject"
				if parent != nil {
					parentName = parent.GetName()
				}
				return e.newError(node, "method, property, or field '%s' not found in parent class '%s'", methodName, parentName)
			}
		}
		return objVal.CallInheritedMethod(methodName, args, func(methodDecl *runtime.MethodMetadata, methodArgs []Value) Value {
			return e.executeObjectMethodDirect(self, methodDecl, methodArgs, node, ctx)
		})
	}

	if classMeta, ok := self.(ClassMetaValue); ok {
		// Inherited lookup starts above the declaring class. Keep the
		// original metaclass as Self when invoking the ancestor body.
		parent, known := e.inheritedBaseClass(ctx)
		if !known {
			if classInfo := classMeta.GetClassInfo(); classInfo != nil {
				parent = classInfo.GetParent()
			}
		}
		if parent == nil {
			return e.newError(node, "class '%s' has no parent class", classMeta.GetClassName())
		}
		methodDecl := parent.LookupClassMethod(methodName)
		if methodDecl == nil {
			if value := e.inheritedObjectBuiltin(self, methodName, args, node); value != nil {
				return value
			}
			return e.newError(node, "method, property, or field '%s' not found in parent class '%s'", methodName, parent.GetName())
		}
		return e.executeClassMethodDirect(classMeta, methodDecl, args, node, ctx)
	}

	return e.newError(node, "inherited requires Self to be an object or class instance")
}

// inheritedBaseClass returns the class whose members `inherited` should search:
// the parent of the currently-executing method's defining class (tracked in
// __CurrentMethodClass__). The second result reports whether the defining
// class was known; when false, callers fall back to legacy dynamic-parent
// resolution.
func (e *Evaluator) inheritedBaseClass(ctx *ExecutionContext) (runtime.IClassInfo, bool) {
	if defining := e.declaringClassOfCurrentMethod(ctx); defining != nil {
		return defining.GetParent(), true
	}
	return nil, false
}

func (e *Evaluator) executeInheritedHelperCallDirect(self Value, helperName, methodName string, args []Value, node ast.Node, ctx *ExecutionContext) Value {
	currentHelper := e.lookupMutableHelper(helperName)
	if currentHelper == nil {
		return nil
	}

	candidates := e.inheritedHelperCandidates(ctx, self, currentHelper)
	for _, helper := range candidates {
		if helper == nil {
			continue
		}
		if result := e.findHelperMethodInHelper(helper, methodName); result != nil {
			return e.CallHelperMethod(result, self, args, node, ctx)
		}
		if propInfo, ownerHelperAny, found := helper.GetProperty(methodName); found && propInfo != nil {
			if len(args) > 0 {
				return e.newError(node, "cannot call property '%s' as a method", methodName)
			}
			ownerHelper := ownerHelperAny
			return e.executeHelperPropertyRead(ownerHelper, propInfo, self, node, ctx)
		}
		for name, value := range helper.GetClassConsts() {
			if ident.Equal(name, methodName) {
				return value
			}
		}
		for name, value := range helper.GetClassVars() {
			if ident.Equal(name, methodName) {
				return value
			}
		}
	}

	if value := e.inheritedObjectBuiltin(self, methodName, args, node); value != nil {
		return value
	}
	return e.newError(node, "method, property, or field '%s' not found for inherited helper lookup", methodName)
}

// inheritedObjectBuiltin resolves TObject's class queries against the dynamic
// receiver after inherited method lookup has exhausted the declared members.
func (e *Evaluator) inheritedObjectBuiltin(self Value, methodName string, args []Value, node ast.Node) Value {
	if objVal, ok := self.(ObjectValue); ok {
		if ident.Equal(methodName, "ClassName") && len(args) == 0 {
			return classNameValue(objVal.ClassName())
		}
		if ident.Equal(methodName, "ClassType") && len(args) == 0 {
			classVal, err := e.typeSystem.CreateClassValue(objVal.ClassName())
			if err != nil {
				return e.newError(node, "%s", err.Error())
			}
			if val, ok := classVal.(Value); ok {
				return val
			}
		}
	}

	if classMeta, ok := self.(ClassMetaValue); ok {
		if ident.Equal(methodName, "ClassName") && len(args) == 0 {
			return classNameValue(classMeta.GetClassName())
		}
		if ident.Equal(methodName, "ClassType") && len(args) == 0 {
			return self
		}
	}

	return nil
}

func (e *Evaluator) inheritedHelperCandidates(ctx *ExecutionContext, self Value, currentHelper *runtime.MutableHelperInfo) []HelperInfo {
	seen := make(map[string]bool)
	var candidates []HelperInfo
	add := func(helper HelperInfo) {
		if helper == nil {
			return
		}
		key := ident.Normalize(helper.GetName())
		if seen[key] || ident.Equal(helper.GetName(), currentHelper.Name) {
			return
		}
		seen[key] = true
		candidates = append(candidates, helper)
	}

	if parentAny := currentHelper.GetParentHelper(); parentAny != nil {
		add(parentAny)
	}
	for _, helper := range e.orderedHelpersForLookup(ctx, e.getHelpersForValue(self)) {
		add(helper)
	}
	return candidates
}

func (e *Evaluator) bindCurrentMethodIfNamed(ctx *ExecutionContext, methodName string) func() {
	if methodName == "" || ctx == nil || ctx.Env() == nil {
		return func() {}
	}
	ctx.Env().Define("__CurrentMethod__", &runtime.StringValue{Value: methodName})
	return func() {}
}

// visibleFunctions honors a compile-time selection before consulting the
// runtime registry, which also holds private routines from other units.
func (e *Evaluator) visibleFunctions(unit string, name *ast.Identifier) []*ast.FunctionDecl {
	if info := e.SemanticInfo(); info != nil {
		if body, bound := info.UnitRoutine(name); bound {
			if body == nil {
				// Explicit global overloads can extend builtins. Let the usual
				// resolver compare them, excluding unrelated unit routines.
				var extensions []*ast.FunctionDecl
				for _, candidate := range e.FunctionRegistry().Lookup(name.Value) {
					if owner, _ := e.typeSystem.NodeUnit(candidate); owner == "" && candidate.IsOverload {
						extensions = append(extensions, candidate)
					}
				}
				return extensions
			}
			return []*ast.FunctionDecl{e.typeSystem.UnitImplementation(body)}
		}
	}
	if unit != "" {
		return e.typeSystem.LookupQualifiedFunction(unit, name.Value)
	}
	if candidates := e.typeSystem.UnitMethodRoutines(name); len(candidates) != 0 {
		return candidates
	}
	return e.FunctionRegistry().Lookup(name.Value)
}

func (e *Evaluator) unqualifiedFunctions(name *ast.Identifier, ctx *ExecutionContext) []*ast.FunctionDecl {
	candidates := e.visibleFunctions("", name)
	if len(candidates) < 2 {
		return candidates
	}
	// A main-program routine hides imported names unless it explicitly
	// extends the overload set. Unit bodies have their own source-order
	// lookup rules, including imports visible before a later declaration.
	if owner, _ := e.typeSystem.NodeUnit(name); owner != "" {
		// In an implementation, the complete interface is already in scope.
		// A later private declaration must not participate in this shortcut.
		if fn := e.ordinaryUnitRoutine(name.Value, []string{owner}); fn != nil {
			return []*ast.FunctionDecl{fn}
		}
		return candidates
	}
	imported := func(fn *ast.FunctionDecl) bool {
		from, _ := e.typeSystem.NodeUnit(fn)
		return from != ""
	}
	for _, fn := range candidates {
		if !imported(fn) {
			if fn.IsOverload {
				return candidates
			}
			return slices.DeleteFunc(candidates, imported)
		}
	}
	if fn := e.ordinaryUnitRoutine(name.Value, ctx.ProgramImports()); fn != nil {
		return []*ast.FunctionDecl{fn}
	}
	return candidates
}

// In unchecked programs the registry is in initialization order. Reconstruct
// lexical precedence from the owning unit or direct imports. Overloads use the
// runtime argument resolver.
func (e *Evaluator) ordinaryUnitRoutine(name string, owners []string) *ast.FunctionDecl {
	registry := e.UnitRegistry()
	if registry == nil || e.SemanticInfo() != nil {
		return nil
	}
	for _, owner := range slices.Backward(owners) {
		unit, ok := registry.GetUnit(owner)
		if !ok {
			continue
		}
		if fn, exported := unit.PublicRoutine(name); exported {
			return fn
		}
	}
	return nil
}
