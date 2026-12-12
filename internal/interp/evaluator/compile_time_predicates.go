package evaluator

import (
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// builtinCompileTimePredicate uses the compiler's answer for constant names.
// Dynamic conditional names are evaluated once, against the same final set.
func (e *Evaluator) builtinCompileTimePredicate(funcName *ast.Identifier, node *ast.CallExpression, ctx *ExecutionContext) Value {
	info := e.SemanticInfo()
	if info != nil {
		if folded, ok := info.FoldedPredicate(funcName); ok {
			return &runtime.BooleanValue{Value: folded}
		}
	}
	if info != nil && ident.Equal(funcName.Value, "ConditionalDefined") && len(node.Arguments) == 1 {
		arg := e.Eval(node.Arguments[0], ctx)
		if isError(arg) || ctx.Exception() != nil {
			return arg
		}
		if name, ok := arg.(*runtime.StringValue); ok {
			return &runtime.BooleanValue{Value: info.ConditionalDefined(name.Value)}
		}
		return e.newError(node, "String expected")
	}
	return e.newError(node, "%s is a compile-time function and requires semantic analysis", funcName.Value)
}
