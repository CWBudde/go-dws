package semantic

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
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
	if !a.parseHadErrors && (q.Where != nil || len(q.GroupBy) > 0 || len(q.OrderBy) > 0 || len(q.Select) > 0 || q.Into != nil) {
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
