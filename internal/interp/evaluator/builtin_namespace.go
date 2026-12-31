package evaluator

import (
	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// A checked receiver retains the binding selected in its declaration
// scope. Only unchecked calls consult the live environment and unit table.
func (e *Evaluator) builtinNamespace(obj ast.Expression, ctx *ExecutionContext) string {
	name, ok := obj.(*ast.Identifier)
	if !ok {
		return ""
	}
	var unit string
	switch ident.Normalize(name.Value) {
	case "internal":
		unit = "Internal"
	case "default":
		unit = "Default"
	case "system":
		unit = "System"
	default:
		return ""
	}
	if info := e.SemanticInfo(); info != nil {
		if selected := info.BuiltinNamespace(obj); selected != "" {
			return selected
		}
		if info.UnitReceiver(obj) != "" || info.GetResolvedType(obj) != nil {
			return ""
		}
	}
	if _, exists := ctx.Env().Get(name.Value); exists || e.unitReceiver(obj, ctx) != "" {
		return ""
	}
	return unit
}

// A qualified builtin bypasses unqualified routine, implicit Self and host
// lookups. Its arguments still use the caller's scope and evaluation rules.
func (e *Evaluator) evalUnitBuiltinCall(unit string, member *ast.Identifier, expressions []ast.Expression, node ast.Node, ctx *ExecutionContext) Value {
	if !builtins.DefaultRegistry.ExportedBy(unit, member.Value) {
		return e.newError(node, `Unknown name "%s.%s"`, unit, member.Value)
	}
	call := &ast.CallExpression{BaseNode: member.BaseNode, Function: member, Arguments: expressions}
	key := ident.Normalize(member.Value)
	if result, handled := e.evalSyntaxBuiltin(call, member, key, ctx); handled {
		return result
	}
	return e.evalRegisteredBuiltin(call, member, key, ctx)
}

func isDefaultOutputMember(name string) bool {
	return ident.Equal(name, "Print") || ident.Equal(name, "PrintLn")
}

func (e *Evaluator) unitBuiltinPointer(unit string, member *ast.Identifier, node ast.Node) Value {
	if !builtins.DefaultRegistry.ExportedBy(unit, member.Value) {
		return e.newError(node, `Unknown name "%s.%s"`, unit, member.Value)
	}
	var pointer *types.FunctionPointerType
	if info := e.SemanticInfo(); info != nil {
		if selected, ok := info.GetResolvedType(member).(*types.FunctionPointerType); ok {
			pointer = selected
		}
	}
	if pointer == nil {
		if unit == "Default" {
			pointer = types.NewProcedurePointerType([]types.Type{types.VARIANT})
		} else if sig, found := builtins.DefaultRegistry.GetSignature(member.Value); found && !sig.HasVarParams() {
			pointer = types.NewFunctionPointerType(sig.ParamTypes, sig.ReturnType)
			pointer.MinArgs = sig.MinArgs
		} else {
			return e.newError(node, "cannot take address of %s.%s", unit, member.Value)
		}
	}
	return &runtime.FunctionPointerValue{BuiltinName: member.Value, PointerType: pointer}
}
