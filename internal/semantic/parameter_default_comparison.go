package semantic

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func parameterDefaultMismatchMessage(index int, name string) string {
	return fmt.Sprintf("Parameter %d (%s) - default value at implementation does not match declaration or forward", index, name)
}

// parameterDefaultMismatch mirrors CheckParams. Implementations may omit a
// declared default, but cannot add one or change its value. Compare scalar
// data after folding, so two different expressions can supply the same value.
func (a *Analyzer) parameterDefaultMismatch(declared, impl *types.FunctionType, index int) bool {
	if index >= len(impl.DefaultValues) || impl.DefaultValues[index] == nil {
		return false
	}
	if index >= len(declared.DefaultValues) || declared.DefaultValues[index] == nil {
		return true
	}

	typ := types.GetUnderlyingType(declared.Parameters[index])
	expected, known := a.scalarParameterDefault(declared.DefaultValues[index], typ)
	if !known {
		return false
	}
	actual, known := a.scalarParameterDefault(impl.DefaultValues[index], typ)
	return known && expected != actual
}

// Unknown values and composite constants have no comparable scalar form.
// Only promote integers for Float parameters to retain full integer precision.
func (a *Analyzer) scalarParameterDefault(value any, typ types.Type) (any, bool) {
	if expr, ok := value.(ast.Expression); ok {
		var err error
		value, err = a.evaluateConstant(expr)
		if err != nil {
			return nil, false
		}
	}
	switch v := canonicalConstant(value).(type) {
	case int64:
		if typ == types.FLOAT {
			return float64(v), true
		}
		return v, true
	case float64, string, bool:
		return v, true
	default:
		return nil, false
	}
}

func (a *Analyzer) checkMethodDefaults(method *ast.FunctionDecl, declared, impl *types.FunctionType) {
	for index := range impl.Parameters {
		if a.parameterDefaultMismatch(declared, impl, index) {
			name := functionParameterName(declared, index)
			a.addStructuredError(NewGenericError(method.HeaderEndPos, parameterDefaultMismatchMessage(index, name)))
			// A rejected default cannot make a required argument optional.
			impl.DefaultValues[index] = nil
		}
	}
}
