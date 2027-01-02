package evaluator

import (
	"errors"
	"fmt"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

func (e *Evaluator) overloadBinding(node ast.Node) (ast.OverloadBinding, bool) {
	if e.engineState == nil || e.SemanticInfo() == nil || node == nil {
		return ast.OverloadBinding{}, false
	}
	return e.SemanticInfo().GetOverload(node)
}

// prepareRoutineCall uses the registered declaration so a forward's defaults,
// a unit's implementation and a nested routine's activation remain intact.
// Selection precedes evaluation: even looking at an argument's value can
// violate a lazy parameter or lose the storage needed by a var parameter.
func (e *Evaluator) prepareRoutineCall(name string, candidates []*ast.FunctionDecl, args []ast.Expression, node ast.Node, ctx *ExecutionContext) (*ast.FunctionDecl, []Value, error) {
	var fn *ast.FunctionDecl
	var cached []Value
	var err error
	switch binding, bound := e.overloadBinding(node); {
	case len(candidates) == 1:
		fn = candidates[0]
	case bound:
		fn = e.boundRoutine(binding, candidates, ctx)
		if fn == nil {
			return nil, nil, fmt.Errorf("selected overload of %q is unavailable", name)
		}
	default:
		fn, cached, err = e.ResolveOverloadMultiple(name, candidates, args, ctx)
	}
	if err == nil && cached == nil {
		cached, err = e.ResolveOverloadFast(fn, args, ctx)
	}
	if err != nil {
		return nil, nil, err
	}
	prepared, err := e.PrepareUserFunctionArgs(fn, args, cached, ctx, node)
	if err == nil && len(prepared) < len(fn.Parameters) {
		prepared, err = e.virtualOverloadDefaults(node, prepared, ctx)
	}
	return fn, prepared, err
}

// callPreparationError reports a failed argument with its own message and
// position. Errors about the call itself belong to the call site.
func (e *Evaluator) callPreparationError(node ast.Node, err error) Value {
	var argument *argumentValueError
	if errors.As(err, &argument) {
		return argument.value
	}
	return e.newError(node, "%s", err)
}

func (e *Evaluator) boundRoutine(binding ast.OverloadBinding, candidates []*ast.FunctionDecl, ctx *ExecutionContext) *ast.FunctionDecl {
	// Registration copies out-of-line implementations to merge prototype
	// defaults. The copied declaration retains the original executable body.
	if decl := binding.Declaration; decl != nil {
		for _, candidate := range candidates {
			if candidate == decl || decl.Body != nil && candidate.Body == decl.Body {
				return candidate
			}
		}
	}
	for _, candidate := range candidates {
		if signature := e.extractFunctionType(candidate, ctx); signature != nil && types.SignaturesEqual(signature, binding.Signature) {
			return candidate
		}
	}
	return nil
}

// captureOverload binds a checked reference once. A qualified unit name
// identifies a declaration scope and has no receiver value to evaluate.
func (e *Evaluator) captureOverload(id *ast.Identifier, receiver ast.Expression, binding ast.OverloadBinding, ctx *ExecutionContext) Value {
	if binding.Builtin {
		pointer, ok := e.resolvedSemanticType(id).(*types.FunctionPointerType)
		if !ok {
			return e.newError(id, "missing checked signature for builtin %q", id.Value)
		}
		return &runtime.FunctionPointerValue{BuiltinName: id.Value, PointerType: pointer}
	}
	if binding.Method != nil {
		return e.captureMethodOverload(id, receiver, ctx)
	}
	var candidates []*ast.FunctionDecl
	if receiver != nil {
		candidates = e.visibleFunctions(e.unitReceiver(receiver, ctx), id)
	} else if set := visibleLocalFunctions(ctx.Env(), id.Value, true); set != nil {
		if fn := e.boundRoutine(binding, set.Decls, ctx); fn != nil {
			selected := *set
			selected.Decls = []*ast.FunctionDecl{fn}
			return e.localRoutinePointer(&selected, nil, ctx)
		}
	} else {
		candidates = e.unqualifiedFunctions(id, ctx)
	}
	fn := e.boundRoutine(binding, candidates, ctx)
	if fn == nil {
		return e.newError(id, "selected overload of %q is unavailable", id.Value)
	}
	return &runtime.FunctionPointerValue{
		Function: fn, Closure: ctx.Env(), PointerType: e.buildFunctionPointerType(fn, ctx),
	}
}

func (e *Evaluator) captureMethodOverload(id *ast.Identifier, receiver ast.Expression, ctx *ExecutionContext) Value {
	var self Value
	if receiver != nil {
		self = e.normalizeMemberReceiver(e.Eval(receiver, ctx), receiver, id, ctx)
		if isError(self) || ctx.Exception() != nil {
			return self
		}
	} else if value, ok := ctx.Env().Get("Self"); ok {
		self = value
	} else {
		self, _, _ = currentClassMetaValue(ctx)
	}
	method := e.checkedReceiverMethod(e.helperReceiverClassInfo(self), id.Value, id, ctx)
	if method == nil {
		return e.newError(id, "selected method overload of %q is unavailable", id.Value)
	}
	if obj, ok := self.(ObjectValue); ok && method.IsClassMethod {
		self = e.classSelfForInstance(obj, self)
	}
	return e.createFunctionPointerFromDecl(method, self, ctx)
}

// boundClassMethod finds the selected signature on its declaring class, then
// follows only overrides of that slot. Runtime method lists are derived-first.
// The VMT's name/arity key alone cannot distinguish same-arity overloads.
func (e *Evaluator) boundClassMethod(node ast.Node, methods []*runtime.MethodMetadata, ctx *ExecutionContext) *runtime.MethodMetadata {
	binding, ok := e.overloadBinding(node)
	if !ok || binding.Method == nil {
		return nil
	}
	owner, classOwner := binding.Owner.(*types.ClassType)
	return selectMethodSlot(methods, usesVirtualDispatch(binding.Method), func(method *runtime.MethodMetadata) (matches, declared bool) {
		if !e.matchesBoundMethod(binding, method, ctx) {
			return false, false
		}
		return true, !classOwner || method.Owner == nil || ident.Equal(method.Owner.GetName(), owner.Name)
	})
}

// virtualMethodSlot starts at a known runtime declaration. The name/arity
// table can also contain a different overload introduced by a subclass.
func (e *Evaluator) virtualMethodSlot(dynamic runtime.IClassInfo, declared *runtime.MethodMetadata, ctx *ExecutionContext) *runtime.MethodMetadata {
	var methods []*runtime.MethodMetadata
	if declared.IsClassMethod {
		methods = dynamic.GetClassMethodOverloads(declared.Name)
	} else {
		methods = dynamic.GetMethodOverloads(declared.Name)
	}
	return selectMethodSlot(methods, true, func(method *runtime.MethodMetadata) (bool, bool) {
		if method == declared {
			return true, true
		}
		return e.sameOverrideSignature(declared, method, ctx), false
	})
}

// selectMethodSlot follows one signature from the most derived method to
// the declaration selected by the caller. A new virtual chain hides all
// overrides found below it. A different overload leaves the chain intact.
func selectMethodSlot(methods []*runtime.MethodMetadata, isVirtual bool, match func(*runtime.MethodMetadata) (matches, declared bool)) *runtime.MethodMetadata {
	var override *runtime.MethodMetadata
	for _, method := range methods {
		matches, declared := match(method)
		if !matches {
			continue
		}
		if declared {
			if override != nil {
				return override
			}
			return method
		}
		if !isVirtual {
			continue
		}
		if method.IsReintroduce || !method.IsOverride {
			override = nil
		} else if override == nil {
			override = method
		}
	}
	return nil
}

func (e *Evaluator) matchesBoundMethod(binding ast.OverloadBinding, method *runtime.MethodMetadata, ctx *ExecutionContext) bool {
	if method == nil || binding.Method.IsConstructor != method.IsConstructor || binding.Method.IsClassMethod != method.IsClassMethod {
		return false
	}
	if decl := binding.Declaration; decl != nil && (decl == method.Declaration || decl == method.SourceDeclaration) {
		return true
	}
	signature := e.callableFunctionType(method, ctx)
	return signature != nil && types.SignaturesEqual(signature, binding.Signature)
}

// checkedReceiverMethod keeps the selected nonvirtual declaration even when the
// runtime receiver hides it. In particular implicit Self calls have no explicit
// receiver expression from which to recover the declaring class.
func (e *Evaluator) checkedReceiverMethod(class runtime.IClassInfo, name string, node ast.Node, ctx *ExecutionContext) *runtime.MethodMetadata {
	binding, ok := e.overloadBinding(node)
	if !ok || binding.Method == nil || class == nil {
		return nil
	}
	if binding.Method.IsClassMethod {
		return e.boundClassMethod(node, class.GetClassMethodOverloads(name), ctx)
	}
	return e.boundClassMethod(node, class.GetMethodOverloads(name), ctx)
}

// A virtual override can omit or redeclare defaults. The selected signature
// supplies them at the call site before dispatch to the overriding body.
func (e *Evaluator) virtualOverloadDefaults(node ast.Node, args []Value, ctx *ExecutionContext) ([]Value, error) {
	binding, ok := e.overloadBinding(node)
	if !ok || binding.Method == nil || binding.Declaration == nil || len(args) >= len(binding.Signature.Parameters) {
		return args, nil
	}
	if !usesVirtualDispatch(binding.Method) {
		return args, nil
	}
	decl := declarationWithDefaults(binding.Declaration, binding.Signature)
	return e.evaluateDefaultsInEnv(ctx.UnitEnv(decl.Body), decl, args, ctx)
}

func usesVirtualDispatch(method *types.MethodInfo) bool {
	return method.IsVirtual || method.IsOverride || method.IsAbstract
}
