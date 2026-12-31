package semantic

import (
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

type parameterDefaults map[ast.Expression]any

func parameterDefaultMismatchMessage(index int, name string) string {
	return fmt.Sprintf("Parameter %d (%s) - default value at implementation does not match declaration or forward", index, name)
}

// Capture data while the declaring unit and owner are in scope. A missing
// entry means not foldable, distinct from a successfully folded nil.
func (a *Analyzer) captureDefault(value ast.Expression) {
	if data, err := a.evaluateConstant(value); err == nil {
		if a.defaultConstants == nil {
			a.defaultConstants = make(map[ast.Expression]any)
		}
		a.defaultConstants[value] = data
	}
}

// mismatch mirrors CheckParams. A body can omit a default.
// A repeated expression must produce the same data in its own scope.
func (values parameterDefaults) mismatch(declared *types.FunctionType, value any, index int) bool {
	if value == nil {
		return false
	}
	if index >= len(declared.DefaultValues) || declared.DefaultValues[index] == nil {
		return true
	}
	x, xok := values.constant(declared.DefaultValues[index])
	y, yok := values.constant(value)
	if !xok || !yok {
		return true
	}
	// TParamSymbolWithDefaultValue.SameParam permits distinct storage for
	// dynamic-array parameters. The declaration still supplies the value.
	typ := declared.Parameters[index]
	if array, ok := types.GetUnderlyingType(typ).(*types.ArrayType); ok && array.IsDynamic() {
		return false
	}
	return !sameDefaultData(x, y, typ)
}

func (values parameterDefaults) constant(value any) (any, bool) {
	// Public unit headers can hold a detached scalar snapshot.
	switch v := value.(type) {
	case *ast.IntegerLiteral:
		return v.Value, true
	case *ast.BooleanLiteral:
		return v.Value, true
	case *ast.StringLiteral:
		return v.Value, true
	case *ast.FloatLiteral:
		return v.Value, true
	case ast.Expression:
		data, known := values[v]
		return data, known
	default:
		return value, true
	}
}

// Walk the declared type so nested aliases and integer-to-float promotions
// follow assignment rules. An omitted record field has its zero value.
func sameDefaultData(x, y any, typ types.Type) bool {
	if x == nil && y == nil {
		return true
	}
	typ = types.GetUnderlyingType(typ)
	switch t := typ.(type) {
	case *types.ArrayType:
		return sameArrayData(x, y, t)
	case *types.RecordType:
		a, aok := defaultRecordFields(x)
		b, bok := defaultRecordFields(y)
		if !aok || !bok {
			return false
		}
		for name, field := range t.Fields {
			if !sameDefaultData(a[name], b[name], field) {
				return false
			}
		}
		return true
	case *types.SetType:
		a, aok := defaultSetRanges(x)
		b, bok := defaultSetRanges(y)
		return aok && bok && slices.Equal(a, b)
	}
	a, aok := defaultScalar(x, typ)
	b, bok := defaultScalar(y, typ)
	return aok && bok && a == b
}

func sameArrayData(x, y any, t *types.ArrayType) bool {
	a, aok := x.([]any)
	b, bok := y.([]any)
	if (!aok && x != nil) || (!bok && y != nil) {
		return false
	}
	if t.IsStatic() && (len(a) == 0 || len(b) == 0) {
		// An omitted field or [] initializes every slot to zero.
		if len(a) == len(b) {
			return true
		}
		values := a
		if len(a) == 0 {
			values = b
		}
		for _, v := range values {
			if !sameDefaultData(nil, v, t.ElementType) {
				return false
			}
		}
		return len(values) == t.Size()
	}
	return slices.EqualFunc(a, b, func(i, j any) bool { return sameDefaultData(i, j, t.ElementType) })
}

func defaultScalar(value any, typ types.Type) (any, bool) {
	switch v := canonicalConstant(value).(type) {
	case nil:
		switch typ {
		case types.INTEGER:
			return int64(0), true
		case types.FLOAT:
			return float64(0), true
		case types.BOOLEAN:
			return false, true
		case types.STRING:
			return "", true
		}
		return nil, true
	case int64:
		if typ == types.FLOAT {
			return float64(v), true
		}
		return v, true
	case float64, string, bool:
		return v, true
	}
	return nil, false
}

func defaultRecordFields(value any) (map[string]any, bool) {
	if value == nil {
		return nil, true
	}
	fields, ok := value.(map[string]any)
	if !ok {
		return nil, false
	}
	out := make(map[string]any, len(fields))
	for k, v := range fields {
		out[ident.Normalize(k)] = v
	}
	return out, true
}

func defaultSetRanges(value any) ([]types.OrdinalRange, bool) {
	if value == nil {
		return nil, true
	}
	members, ok := value.([]any)
	if !ok {
		return nil, false
	}
	ranges := make([]types.OrdinalRange, len(members))
	for i, member := range members {
		bounds, ok := member.([2]any)
		if !ok {
			bounds = [2]any{member, member}
		}
		lo, lok := defaultOrdinal(bounds[0])
		hi, hok := defaultOrdinal(bounds[1])
		if !lok || !hok {
			return nil, false
		}
		ranges[i] = types.OrdinalRange{Start: lo, End: hi}
	}
	return types.MergeOrdinalRanges(ranges), true
}

func defaultOrdinal(value any) (int64, bool) {
	switch v := canonicalConstant(value).(type) {
	case int64:
		return v, true
	case bool:
		if v {
			return 1, true
		}
		return 0, true
	case string:
		r, n := utf8.DecodeRuneInString(v)
		return int64(r), n > 0 && n == len(v)
	}
	return 0, false
}

func (a *Analyzer) checkImplementationDefaults(method *ast.FunctionDecl, declared *types.FunctionType) {
	pos := method.HeaderEndPos
	if method.ClassName == nil && method.AfterSignaturePos.IsValid() {
		pos = method.AfterSignaturePos
	}
	for i, param := range method.Parameters {
		if a.defaultConstants.mismatch(declared, a.checkedParamGroups[param.Type], i) {
			name := functionParameterName(declared, i)
			a.addStructuredError(NewGenericError(pos, parameterDefaultMismatchMessage(i, name)))
		}
	}
}
