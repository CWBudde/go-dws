package evaluator

import "github.com/cwbudde/go-dws/pkg/ast"

// VisitJSONQueryExpression evaluates the source once and returns a detached
// tree. Reparenting a result node must never remove it from the input.
func (e *Evaluator) VisitJSONQueryExpression(q *ast.JSONQueryExpression, ctx *ExecutionContext) Value {
	source := e.Eval(q.Source, ctx)
	if isError(source) || ctx.Exception() != nil {
		return source
	}
	data := jsonValueOf(source)
	if data == nil {
		return e.newError(q.Source, "JSONVariant expected")
	}
	return boxJSON(data.Clone())
}
