package generics

import (
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

func typeConstraintsOf(stmt ast.Statement) []ast.GenericConstraint {
	switch d := stmt.(type) {
	case *ast.ArrayDecl:
		return d.TypeConstraints
	case *ast.ClassDecl:
		return d.TypeConstraints
	case *ast.RecordDecl:
		return d.TypeConstraints
	case *ast.InterfaceDecl:
		return d.TypeConstraints
	case *ast.TypeDeclaration:
		return d.TypeConstraints
	}
	return nil
}

// Preserve checks that must run even for an unused template. Parameter
// references in the element type are bound by the template itself.
func (m *monomorphizer) checkDeclaration(stmt ast.Statement) {
	constraints := typeConstraintsOf(stmt)
	if d, ok := stmt.(*ast.ArrayDecl); ok && d.ArrayType != nil {
		element, named := d.ArrayType.ElementType.(*ast.TypeAnnotation)
		if named && element != nil && element.InlineType != nil {
			element, named = element.InlineType.(*ast.TypeAnnotation)
		}
		if named && element != nil && element.InlineType == nil && len(element.TypeArgs) == 0 && !ident.Contains(d.TypeParams, element.Name) {
			constraints = append(constraints, ast.GenericConstraint{Name: element.Name, Pos: element.Pos(), Parameter: -1})
		}
	}
	if len(constraints) > 0 {
		m.emitCheck(stmt.Pos(), &ast.GenericCheck{Constraints: constraints})
	}
}

// A check has a source position and scope but no executable body.
func (m *monomorphizer) emitCheck(pos token.Position, check *ast.GenericCheck) {
	m.output.out = append(m.output.out, &ast.EmptyStatement{BaseNode: ast.BaseNode{Token: token.Token{Pos: pos}}, GenericCheck: check})
}
