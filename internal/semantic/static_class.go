package semantic

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// ReadStaticMethod rejects the receiver before GetMethodExpr checks the
// abstract class and the constructor's declaring class. A synthesized or
// inherited TObject.Create has no static declaration of its own.
func (a *Analyzer) rejectStaticConstructor(class *types.ClassType, name string, pos token.Position) {
	a.addStructuredError(NewStaticClassInstantiationError(pos, class.Name))
	a.checkAbstractConstruction(class, pos)
	// Inherited constructor signatures are copied into each descendant.
	// Only the declaring class owns the source position.
	key := ident.Normalize(name)
	for owner := class; owner != nil && owner.IsStatic; owner = owner.Parent {
		if _, local := owner.MethodDeclPositions[key]; !local {
			continue
		}
		for _, ctor := range owner.GetConstructorOverloads(name) {
			if ctor.DeclarationKind == token.CONSTRUCTOR {
				err := NewStaticClassInstantiationError(pos, owner.Name)
				err.PreserveDuplicate = true
				a.addStructuredError(err)
				return
			}
		}
	}
}

// A named class has a known dispatch target. A class-reference variable
// may refer to a concrete descendant at runtime.
func (a *Analyzer) checkAbstractClassCall(receiver ast.Expression, member *ast.Identifier, method *types.MethodInfo) {
	if method != nil && method.IsClassMethod && method.IsAbstract && a.isTypeMetaValueExpression(receiver) {
		a.addStructuredError(&SemanticError{
			Type: ErrorAbstractClass, Message: "Error: Trying to use an abstract class",
			Pos: member.Pos(), Severity: SeverityError,
		})
	}
}
