package semantic

import (
	"slices"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

// SetJSONQueries enables missing-source diagnostics for an unresolved from.
func (a *Analyzer) SetJSONQueries(enabled bool) { a.jsonQueries = enabled }

func (a *Analyzer) analyzeJSONQuery(q *ast.JSONQueryExpression) types.Type {
	source := a.analyzeJSONValue(q.Source)
	if source == nil {
		return nil
	}
	if !types.IsJSONVariant(source) || a.queryTypeName(q.Source) {
		a.addCompilerStop(NewTypeExpectedError(q.Source.Pos(), "JSONVariant"))
	}
	if q.Where != nil {
		a.analyzeJSONCondition(q.Where)
	}
	for _, key := range q.OrderBy {
		a.semanticInfo.SetResolvedType(key.Field, types.JSON_VARIANT)
	}
	for _, fields := range [][]*ast.Identifier{q.GroupBy, q.Select} {
		for _, field := range fields {
			a.semanticInfo.SetResolvedType(field, types.JSON_VARIANT)
		}
	}
	if q.Into == nil {
		return types.JSON_VARIANT
	}
	return a.analyzeJSONInto(q)
}

// Builtin and aliased type names can resolve to JSONVariant in expression
// position. A variable with the same spelling still takes precedence.
func (a *Analyzer) queryTypeName(expr ast.Expression) bool {
	id, ok := expr.(*ast.Identifier)
	if !ok {
		return false
	}
	if _, value := a.symbols.Resolve(id.Value); value {
		return false
	}
	_, err := a.resolveType(id.Value)
	return err == nil
}

func (a *Analyzer) analyzeJSONCondition(expr ast.Expression) {
	switch cond := expr.(type) {
	case *ast.GroupedExpression:
		a.analyzeJSONCondition(cond.Expression)
	case *ast.BinaryExpression:
		switch cond.Operator {
		case "and", "or":
			a.analyzeJSONCondition(cond.Left)
			a.analyzeJSONCondition(cond.Right)
		case "=", "<>", "<", "<=", ">", ">=":
			a.analyzeJSONOperand(cond.Left, true)
			a.analyzeJSONOperand(cond.Right, false)
		default:
			a.addCompilerStop(NewGenericError(cond.Token.Pos, "Comparison expected"))
		}
	default:
		a.addCompilerStop(NewGenericError(expr.Pos(), "Comparison expected"))
	}
	a.semanticInfo.SetResolvedType(expr, types.BOOLEAN)
}

// A bare name on the left always denotes a row field. On the right a
// declared threshold wins over a second field. Binding each use directly
// avoids inserting row names into lexical scopes or capturing them in calls.
func (a *Analyzer) analyzeJSONOperand(expr ast.Expression, left bool) {
	id, ok := ungroupOperand(expr).(*ast.Identifier)
	if ok && id.Token.Type != token.NULL && id.Token.Type != token.UNASSIGNED &&
		(left || !a.specialFunctionHasShadow(id.Value)) {
		a.semanticInfo.SetJSONQueryField(expr, id)
		a.semanticInfo.SetResolvedType(id, types.JSON_VARIANT)
		a.semanticInfo.SetResolvedType(expr, types.JSON_VARIANT)
		return
	}
	if a.analyzeJSONValue(expr) == types.VOID {
		a.addCompilerStop(NewGenericError(ungroupOperand(expr).Pos(), "Value expected in JSON comparison"))
	}
}

// Query sources and non-field comparison operands are value contexts.
// Resolve implicit calls before checking their result type so procedures
// and missing arguments receive the same checks as explicit calls.
func (a *Analyzer) analyzeJSONValue(expr ast.Expression) types.Type {
	mark := len(a.errors)
	actual := a.analyzeExpression(expr)
	if actual == nil || a.errorsSince(mark) {
		return nil
	}
	value := a.readGroupedValueOperand(expr, actual, ungroupOperand(expr).Pos())
	if a.errorsSince(mark) {
		return nil
	}
	return value
}

// This private signature marks the context where the argument type is
// known but the result must be inferred from the selected routine. Ordinary
// delegate contexts retain their usual signature compatibility rules.
var jsonIntoTarget = types.NewFunctionPointerType([]types.Type{types.JSON_VARIANT}, types.VARIANT)

func validJSONProcessor(ptr *types.FunctionPointerType) bool {
	return ptr != nil && ptr.IsFunction() && ptr.ReturnType != types.VOID && !ptr.IsConstructor && !ptr.IsDestructor &&
		len(ptr.Parameters) == 1 && types.IsJSONVariant(ptr.Parameters[0]) &&
		!slices.Contains(ptr.VarParams, true) && !slices.Contains(ptr.LazyParams, true)
}

// The query supplies one materialized JSONVariant. Use the normal address
// resolver for lexical scope and overloads, then retain the selected
// function's exact result type, including typed dynamic arrays.
func (a *Analyzer) analyzeJSONInto(q *ast.JSONQueryExpression) types.Type {
	if _, invalid := q.Into.Operator.(*ast.InvalidExpression); invalid {
		return nil
	}
	target := a.analyzeAddressOfExpression(q.Into, jsonIntoTarget)
	if target == nil {
		return nil
	}
	ptr, _ := implicitSignature(target)
	if !validJSONProcessor(ptr) {
		a.addCompilerStop(NewGenericError(q.Into.Pos(), "into requires a function with one JSONVariant parameter passed by value or const"))
	}
	a.semanticInfo.SetResolvedType(q.Into, target)
	a.bindCallback(q, ptr, 1)
	return ptr.ReturnType
}
