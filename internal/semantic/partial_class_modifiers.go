package semantic

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// ReadClassDecl compares the accumulated flags before and after each part.
// A later part may repeat or omit a modifier. Adding one changes the flags.
func (a *Analyzer) checkPartialClassModifiers(previous *types.ClassType, decl *ast.ClassDecl) {
	if (decl.IsStaticClass && !previous.IsStatic) ||
		(decl.IsSealed && !previous.IsSealed) ||
		(decl.IsAbstract && !previous.IsAbstract) ||
		(decl.IsExternal && !previous.IsExternal) {
		a.addStructuredError(NewGenericError(decl.ModifierEndPos,
			`Modifiers do not match previous "partial" declaration of class`))
	}
}
