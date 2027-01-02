package evaluator

import (
	"slices"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/jsonvalue"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// VisitJSONQueryExpression evaluates the source once, materializes a detached
// tree and passes that tree to the optional callback exactly once.
func (e *Evaluator) VisitJSONQueryExpression(q *ast.JSONQueryExpression, ctx *ExecutionContext) Value {
	source := e.Eval(q.Source, ctx)
	if isError(source) || ctx.Exception() != nil {
		return source
	}
	data := jsonValueOf(source)
	if data == nil {
		return e.newError(q.Source, "JSONVariant expected")
	}
	result := e.materializeJSONQuery(q, data, ctx)
	if q.Into == nil || isError(result) || ctx.Exception() != nil {
		return result
	}
	callback := e.Eval(q.Into, ctx)
	if isError(callback) || ctx.Exception() != nil {
		return callback
	}
	if runtime.KindOf(callback) == runtime.KindNil {
		return e.raiseNilCallback(q, ctx)
	}
	return e.executeFunctionPointerDirect(callback, []Value{result}, q, ctx)
}

func (e *Evaluator) materializeJSONQuery(q *ast.JSONQueryExpression, data *jsonvalue.Value, ctx *ExecutionContext) Value {
	hasRowClauses := len(q.OrderBy)+len(q.GroupBy)+len(q.Select) > 0
	if q.Where == nil && (data.Kind() != jsonvalue.KindArray || !hasRowClauses) {
		return boxJSON(data.Clone())
	}
	rows := queryRows(data)
	if q.Where != nil {
		kept := rows[:0]
		for _, row := range rows {
			match := e.matchJSONRow(q.Where, row, ctx)
			if isError(match) || ctx.Exception() != nil {
				return match
			}
			if VariantToBool(match) {
				kept = append(kept, row)
			}
		}
		rows = kept
	}
	if len(q.OrderBy) != 0 {
		slices.SortStableFunc(rows, func(a, b *jsonvalue.Value) int {
			return compareJSONRows(a, b, q.OrderBy)
		})
	}
	return e.collectJSONRows(q, rows)
}

// Snapshot every row before evaluating any script operand. A call in a
// predicate can mutate the source. The detached roots can be sorted and
// adopted directly, without repeatedly removing children from the input.
func queryRows(data *jsonvalue.Value) []*jsonvalue.Value {
	if data.Kind() == jsonvalue.KindObject {
		keys := data.ObjectKeys()
		rows := make([]*jsonvalue.Value, len(keys))
		for i, key := range keys {
			rows[i] = data.ObjectGet(key).Clone()
		}
		return rows
	}
	rows := data.ArrayElements()
	for i, row := range rows {
		rows[i] = row.Clone()
	}
	return rows
}

func (e *Evaluator) matchJSONRow(expr ast.Expression, row *jsonvalue.Value, ctx *ExecutionContext) Value {
	if group, ok := expr.(*ast.GroupedExpression); ok {
		return e.matchJSONRow(group.Expression, row, ctx)
	}
	cond, ok := expr.(*ast.BinaryExpression)
	if !ok {
		return e.newError(expr, "Comparison expected")
	}
	if cond.Operator == "and" || cond.Operator == "or" {
		left := e.matchJSONRow(cond.Left, row, ctx)
		if isError(left) || ctx.Exception() != nil || VariantToBool(left) == (cond.Operator == "or") {
			return left
		}
		return e.matchJSONRow(cond.Right, row, ctx)
	}
	left := e.jsonQueryOperand(cond.Left, row, ctx)
	if isError(left) || ctx.Exception() != nil {
		return left
	}
	right := e.jsonQueryOperand(cond.Right, row, ctx)
	if isError(right) || ctx.Exception() != nil {
		return right
	}

	return e.compareJSONOperands(cond, left, right)
}

func (e *Evaluator) compareJSONOperands(cond *ast.BinaryExpression, left, right Value) Value {
	// Ordinary Variant equality equates an unassigned value with falsey
	// scalars. A query must distinguish absent fields, null and zero.
	l, r := strictComparisonScalar(left), strictComparisonScalar(right)
	if runtime.IsNullish(l) || runtime.IsNullish(r) {
		equal := runtime.KindOf(l) == runtime.KindOf(r)
		return &runtime.BooleanValue{Value: cond.Operator == "=" && equal || cond.Operator == "<>" && !equal}
	}
	if a, ok := l.(*runtime.BooleanValue); ok {
		if b, ok := r.(*runtime.BooleanValue); ok {
			return comparisonResult(cond.Operator, compareBool(a.Value, b.Value), true)
		}
	}
	if order, ordered, handled := runtime.CompareVariantScalars(l, r); handled {
		return comparisonResult(cond.Operator, order, ordered)
	}
	return e.evalVariantBinaryOp(cond.Operator, left, right, cond)
}

func (e *Evaluator) jsonQueryOperand(expr ast.Expression, row *jsonvalue.Value, ctx *ExecutionContext) Value {
	if field := e.engineState.SemanticInfo.JSONQueryField(expr); field != nil {
		return boxJSON(row.ObjectGet(field.Value))
	}
	return e.Eval(expr, ctx)
}
