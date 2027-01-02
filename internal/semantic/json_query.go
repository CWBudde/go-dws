package semantic

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

// SetJSONQueries enables missing-source diagnostics for an unresolved from.
func (a *Analyzer) SetJSONQueries(enabled bool) { a.jsonQueries = enabled }

func (a *Analyzer) analyzeJSONQuery(q *ast.JSONQueryExpression) types.Type {
	source := a.analyzeExpression(q.Source)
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
	if !a.compileStopped() && q.Into != nil {
		a.addCompilerStop(NewGenericError(q.Pos(), "Unsupported JSON query clause"))
	}
	return types.JSON_VARIANT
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
	if a.analyzeExpression(expr) == types.VOID {
		a.addCompilerStop(NewGenericError(expr.Pos(), "Value expected in JSON comparison"))
	}
}
