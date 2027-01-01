package units

import (
	"slices"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// RoutineWithDefaults preserves the selected interface defaults on a per-run
// view. Keep the implementation's body, parameter names and source AST intact.
func (u *Unit) RoutineWithDefaults(fn *ast.FunctionDecl, info *ast.SemanticInfo) *ast.FunctionDecl {
	// A host implementation can supply a body in Go for a public
	// forward declaration with default arguments.
	if (fn.Body == nil && (!u.Host || !fn.IsExternal)) || fn.Name == nil || len(fn.Parameters) == 0 {
		return fn
	}
	if info != nil {
		if sig, ok := info.GetResolvedType(fn).(*types.FunctionType); ok && len(sig.DefaultValues) == len(fn.Parameters) {
			return WithParameterDefaults(fn, func(i int) ast.Expression {
				if expr, ok := sig.DefaultValues[i].(ast.Expression); ok {
					return expr
				}
				return nil
			})
		}
		return fn
	}
	// Without semantic checking, the unit's own registry still holds the
	// public header until its matching implementation is installed.
	for _, header := range u.LookupFunction(fn.Name.Value) {
		if header.Body == nil && unitFunctionParametersMatch(header.Parameters, fn.Parameters) {
			return WithParameterDefaults(fn, func(i int) ast.Expression { return header.Parameters[i].DefaultValue })
		}
	}
	return fn
}

// WithParameterDefaults overlays non-nil defaults onto a routine, copying only
// the declaration and changed parameters. The executable body keeps its identity.
func WithParameterDefaults(fn *ast.FunctionDecl, value func(int) ast.Expression) *ast.FunctionDecl {
	view := fn
	for i, param := range fn.Parameters {
		expr := value(i)
		if expr == nil || expr == param.DefaultValue {
			continue
		}
		if view == fn {
			decl := *fn
			decl.Parameters = slices.Clone(fn.Parameters)
			view = &decl
		}
		p := *param
		p.DefaultValue = expr
		view.Parameters[i] = &p
	}
	return view
}
