package evaluator

import (
	"strconv"
	"strings"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

func (e *Evaluator) helperClassReceiver(self Value) Value {
	if instance, ok := self.(RecordInstanceValue); ok {
		if record := e.typeSystem.LookupRecord(instance.GetRecordTypeName()); record != nil {
			return record
		}
	}
	if class, ok := e.classInfoForMethodSelf(self).(*runtime.ClassInfo); ok {
		return &runtime.ClassValue{ClassInfo: class}
	}
	return self
}

// resolveHelperOverload is the fallback for callers without semantic bindings.
// Checked calls retain compiler selection and never enter this value-based path.
func (e *Evaluator) resolveHelperOverload(overloads []*ast.FunctionDecl, args []Value, ctx *ExecutionContext) *ast.FunctionDecl {
	argTypes := make([]types.Type, len(args))
	for i, arg := range args {
		argTypes[i] = e.getValueType(arg)
		if argTypes[i] == nil {
			return nil
		}
	}
	signatures := make([]types.Type, len(overloads))
	for i, declaration := range overloads {
		view := boundHelperCallView(declaration)
		signatures[i] = e.extractFunctionType(&view, ctx)
		if signatures[i] == nil {
			return nil
		}
	}
	selected, err := types.ResolveOverloadWithStorage(signatures, argTypes, preparedStorageTypes(args, argTypes, nil))
	if err != nil {
		return nil
	}
	return overloads[selected]
}

func boundHelperCallView(declaration *ast.FunctionDecl) ast.FunctionDecl {
	view := *declaration
	if view.IsHelper && len(view.Parameters) > 0 {
		// Function helpers declare Self in their AST parameter list; bound
		// calls supply it separately from the written arguments.
		view.Parameters = view.Parameters[1:]
		view.IsHelper = false
	}
	return view
}

// selectedHelperCall retrieves the compiler's declaring owner and overload
// slot. Out-of-line implementations replace that slot without changing identity.
// Unchecked calls and builtin helpers retain their existing dispatch paths.
func (e *Evaluator) selectedHelperCall(member *ast.Identifier) (*HelperMethodResult, bool) {
	info := e.SemanticInfo()
	if info == nil {
		return nil, false
	}
	annotation := info.GetType(member)
	if annotation == nil || !strings.HasPrefix(annotation.Name, "__helper_call:") {
		return nil, false
	}
	if method, bound := e.boundHelperMethod(member, member.Value); bound {
		return method, true
	}
	var helper HelperInfo
	if owner, ok := info.GetResolvedType(member).(*types.HelperType); ok && owner.TargetType != nil {
		helper = e.declaringHelper(owner, member.Value)
	} else {
		helper = e.helperAnnotationOwner(annotation.Name, "__helper_call:")
	}
	_, payload, _ := strings.Cut(annotation.Name, ":")
	_, ordinal, _ := strings.Cut(payload, ":")
	index, err := strconv.Atoi(ordinal)
	if err != nil {
		return nil, true
	}
	return e.helperMethodAt(helper, member.Value, index)
}

// A dotted Create can be represented as a NewExpression. Its synthetic
// identifier is not shared with the analyzer, so read the original call.
func (e *Evaluator) boundHelperMethod(node ast.Node, name string) (*HelperMethodResult, bool) {
	binding, ok := e.overloadBinding(node)
	if !ok {
		return nil, false
	}
	owner, ok := binding.Owner.(*types.HelperType)
	if !ok || owner.TargetType == nil {
		return nil, false
	}
	return e.helperMethodAt(e.declaringHelper(owner, name), name, binding.HelperIndex)
}

func (e *Evaluator) declaringHelper(owner *types.HelperType, name string) HelperInfo {
	for _, candidate := range e.typeSystem.LookupHelpers(owner.TargetType.String()) {
		if !ident.Equal(candidate.Name, owner.Name) {
			continue
		}
		// Function helpers can share their synthetic owner name even on
		// the same target. Their source declaration supplies the identity.
		switch declaration := owner.Decl.(type) {
		case *ast.FunctionDecl:
			if candidate.Methods[ident.Normalize(name)] != declaration {
				continue
			}
		case *ast.HelperDecl:
			if candidate.Declaration != declaration {
				continue
			}
		}
		return candidate
	}
	return nil
}

func (e *Evaluator) helperByIdentifier(id *ast.Identifier) HelperInfo {
	if info := e.SemanticInfo(); info != nil {
		if owner, ok := info.GetResolvedType(id).(*types.HelperType); ok && owner.TargetType != nil {
			return e.declaringHelper(owner, "")
		}
	}
	return e.lookupMutableHelper(id.Value)
}

func (e *Evaluator) helperMethodAt(helper HelperInfo, name string, index int) (*HelperMethodResult, bool) {
	method := e.findHelperMethodInHelper(helper, name)
	if method == nil || method.Method == nil || index < 0 || index >= len(method.Overloads) {
		return nil, true
	}
	method.Method = method.Overloads[index]
	method.Overloads = []*ast.FunctionDecl{method.Method}
	return method, true
}

func (e *Evaluator) evalSelectedHelperCall(method *HelperMethodResult, self Value, expressions []ast.Expression, node ast.Node, ctx *ExecutionContext) Value {
	if method == nil {
		return e.newError(node, "selected helper method not implemented")
	}
	view := boundHelperCallView(method.Method)
	binding, _ := e.overloadBinding(node)
	if binding.HelperReceiver == ast.HelperClassArgument {
		view.Parameters = view.Parameters[1:]
	}
	cached, err := e.ResolveOverloadFast(&view, expressions, ctx)
	var args []Value
	if err == nil {
		args, err = e.PrepareUserFunctionArgs(&view, expressions, cached, ctx, node)
	}
	if ctx.Exception() != nil {
		return e.nilValue()
	}
	if err != nil {
		return e.newError(node, "%s", err)
	}
	if binding.HelperReceiver == ast.HelperClassArgument {
		args = append([]Value{e.helperClassReceiver(self)}, args...)
	}
	return e.CallASTHelperMethod(method.OwnerHelper, method.Method, self, args, node, ctx)
}

// Convert a mixed call to the same argument list as an explicit helper
// invocation before reading the receiver. This keeps var and lazy parameters
// attached to their original expressions and avoids evaluating Self twice.
func (e *Evaluator) shiftedHelperCall(receiver ast.Expression, member *ast.Identifier, args []ast.Expression, node ast.Node, ctx *ExecutionContext) (Value, bool) {
	binding, ok := e.overloadBinding(member)
	if !ok {
		return nil, false
	}
	switch binding.HelperReceiver {
	case ast.HelperFirstArgument:
		if receiver == nil {
			receiver = &ast.SelfExpression{BaseNode: ast.BaseNode{Token: member.Token}}
		}
		args = append([]ast.Expression{receiver}, args...)
	case ast.HelperWrittenSelf:
		// The argument list already contains Self.
	default:
		return nil, false
	}
	method, _ := e.selectedHelperCall(member)
	if method == nil {
		return e.newError(node, "selected helper method not implemented"), true
	}
	return e.invokeExplicitHelper(method, args, node, ctx)
}

func (e *Evaluator) evalSelectedBoundHelperCall(member *ast.Identifier, expressions []ast.Expression, node ast.Node, ctx *ExecutionContext) (Value, bool) {
	if result, handled := e.shiftedHelperCall(nil, member, expressions, node, ctx); handled {
		return result, true
	}
	method, bound := e.selectedHelperCall(member)
	if !bound {
		return nil, false
	}
	var self Value
	if value, found := ctx.Env().Get("Self"); found {
		self = value
	}
	if self == nil && method != nil {
		// Static helper bodies have no Self binding, but can call other
		// statically bound methods in the same helper.
		self = &runtime.TypeMetaValue{TypeInfo: method.OwnerHelper.TargetType, TypeName: method.OwnerHelper.TargetType.String()}
	}
	return e.evalSelectedHelperCall(method, self, expressions, node, ctx), true
}
