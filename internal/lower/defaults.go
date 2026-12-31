package lower

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// defaultArgument restores defaults from a matching forward or unit interface.
// Keep the implementation pointer intact for routine and overload lookup.
func (b *body) defaultArgument(decl *ast.FunctionDecl, i int) ast.Expression {
	if signature, ok := b.info.GetResolvedType(decl).(*types.FunctionType); ok && i < len(signature.DefaultValues) {
		if value, ok := signature.DefaultValues[i].(ast.Expression); ok {
			return b.info.ParameterDefault(value)
		}
	}
	return b.info.ParameterDefault(decl.Parameters[i].DefaultValue)
}
