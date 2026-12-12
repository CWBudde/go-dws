package semantic

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

func (a *Analyzer) addOverloadDeclarationError(pos token.Position, message string) {
	a.addStructuredError(&SemanticError{Type: ErrorOverloadDeclaration, Pos: pos, Message: message, Severity: SeverityError})
}

func isOverloadedMethodSet(methods []*types.MethodInfo) bool {
	return len(methods) != 0 && methods[len(methods)-1].HasOverloadDirective
}

// selectMethodImplementation mirrors ReadMethodImpl. A failed exact lookup keeps
// the most recent local method as the recovery target. Its body counts toward
// completion, but its declared signature must remain unchanged.
func (a *Analyzer) selectMethodImplementation(decl *ast.FunctionDecl, signature *types.FunctionType, methods []*types.MethodInfo) (*types.MethodInfo, bool) {
	for _, candidate := range methods {
		if candidate.IsClassMethod == decl.IsClassMethod && types.SignaturesEqual(candidate.Signature, signature) &&
			candidate.Signature.ReturnType.Equals(signature.ReturnType) {
			return candidate, true
		}
	}
	pos := decl.Name.Pos()
	a.addOverloadDeclarationError(pos, fmt.Sprintf(`There is no overloaded version of "%s" declared with these arguments`, decl.Name.Value))
	target := methods[len(methods)-1]
	if target.IsClassMethod && !decl.IsClassMethod {
		a.addOverloadDeclarationError(pos, `Declaration should start with "class"`)
	} else if !target.IsClassMethod && decl.IsClassMethod {
		a.addOverloadDeclarationError(pos, `Declaration shouldn't start with "class"`)
	}
	if !target.IsForwarded {
		a.addOverloadDeclarationError(decl.HeaderEndPos, errMethodAlreadyExists(decl.Name.Value).Error())
	}
	target.IsForwarded = false
	return target, false
}
