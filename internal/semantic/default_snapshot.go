package semantic

import (
	"slices"
	"strconv"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

// captureDefault folds the declaration once, before a caller can shadow its
// constants. Keep the data for comparison and a checked expression for use
// by the evaluator and compiled targets. An absent entry distinguishes a
// failed fold from a successfully folded nil.
func (a *Analyzer) captureDefault(expr ast.Expression) {
	data, err := a.evaluateConstant(expr)
	if err != nil {
		return
	}
	literal := a.defaultLiteral(expr, data)
	if a.defaultConstants == nil {
		a.defaultConstants = make(parameterDefaults)
	}
	entry := defaultConstant{data: data, snapshot: literal}
	a.defaultConstants[expr] = entry
	a.defaultConstants[literal] = entry
}

func (values parameterDefaults) snapshot(expr ast.Expression) ast.Expression {
	if entry, ok := values[expr]; ok {
		return entry.snapshot
	}
	return expr
}

// Keep the declaration signature and its source locations intact. Only
// the bound implementation receives a view with detached defaults.
func (values parameterDefaults) bindForward(signature *types.FunctionType) *types.FunctionType {
	bound := *signature
	bound.DefaultValues = slices.Clone(signature.DefaultValues)
	for i, value := range signature.DefaultValues {
		if expr, ok := value.(ast.Expression); ok {
			bound.DefaultValues[i] = values.snapshot(expr)
		}
	}
	return &bound
}

// Keep the original shape of a named composite, including any omitted
// record fields, unexpanded ranges and enum bindings.
func (a *Analyzer) defaultShape(expr ast.Expression) ast.Expression {
	expr = ungroupOperand(expr)
	if id, ok := expr.(*ast.Identifier); ok {
		if sym, found := a.symbols.Resolve(id.Value); found && sym.constantShape != nil {
			return sym.constantShape
		}
	}
	return expr
}

func (a *Analyzer) defaultLiteral(expr ast.Expression, data any) ast.Expression {
	original := expr
	expr = a.defaultShape(expr)
	if _, enum := a.semanticInfo.EnumElementBinding(expr); enum {
		return expr
	}
	position := expr.Pos()
	var result ast.Expression
	switch value := data.(type) {
	case int64:
		result = &ast.IntegerLiteral{Value: value,
			BaseNode: ast.BaseNode{Token: token.NewToken(token.INT, strconv.FormatInt(value, 10), position)}}
	case bool:
		kind := token.FALSE
		if value {
			kind = token.TRUE
		}
		result = &ast.BooleanLiteral{Value: value,
			BaseNode: ast.BaseNode{Token: token.NewToken(kind, strconv.FormatBool(value), position)}}
	case string:
		result = &ast.StringLiteral{Value: value,
			BaseNode: ast.BaseNode{Token: token.NewToken(token.STRING, value, position)}}
	case float64:
		result = &ast.FloatLiteral{Value: value,
			BaseNode: ast.BaseNode{Token: token.NewToken(token.FLOAT, strconv.FormatFloat(value, 'g', -1, 64), position)}}
	case []any:
		result = a.defaultListLiteral(expr, value)
	case [2]any:
		bounds, ok := expr.(*ast.RangeExpression)
		if !ok {
			return expr
		}
		clone := *bounds
		clone.Start = a.defaultLiteral(bounds.Start, value[0])
		clone.RangeEnd = a.defaultLiteral(bounds.RangeEnd, value[1])
		result = &clone
	case map[string]any:
		record, ok := expr.(*ast.RecordLiteralExpression)
		if !ok {
			return expr
		}
		clone := *record
		clone.Fields = slices.Clone(record.Fields)
		for i, field := range record.Fields {
			f := *field
			f.Value = a.defaultLiteral(field.Value, value[field.Name.Value])
			clone.Fields[i] = &f
		}
		result = &clone
	default:
		return expr
	}
	a.semanticInfo.SetResolvedType(result, a.semanticInfo.GetResolvedType(original))
	return result
}

func (a *Analyzer) defaultListLiteral(expr ast.Expression, data []any) ast.Expression {
	items, positions, ok := ast.BracketElements(expr)
	if !ok || len(items) != len(data) {
		return expr
	}
	items = slices.Clone(items)
	for i, item := range items {
		items[i] = a.defaultLiteral(item, data[i])
	}
	switch list := expr.(type) {
	case *ast.SetLiteral:
		return &ast.SetLiteral{BaseNode: list.BaseNode, Elements: items, ElementPositions: positions}
	case *ast.ArrayLiteralExpression:
		return &ast.ArrayLiteralExpression{BaseNode: list.BaseNode, Elements: items, ElementPositions: positions}
	}
	return expr
}
