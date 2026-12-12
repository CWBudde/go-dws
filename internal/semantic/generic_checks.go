package semantic

import (
	"fmt"
	"strings"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

func (a *Analyzer) checkGeneric(pos token.Position, check *ast.GenericCheck) {
	if check == nil {
		return
	}
	if check.Method != nil {
		a.checkGenericMethodHeader(check.Method)
		return
	}
	if check.Expected != len(check.Arguments) {
		a.addStructuredError(NewGenericError(pos, fmt.Sprintf("Expected %d parameters (instead of %d)", check.Expected, len(check.Arguments))))
		return
	}
	for _, constraint := range check.Constraints {
		if len(check.Arguments) == 0 {
			a.checkGenericDeclaration(constraint)
			continue
		}
		actual := check.Arguments[constraint.Parameter]
		typ, err := a.resolveTypeExpression(actual)
		if err != nil || typ == nil {
			continue
		}
		if !a.matchesGenericConstraint(constraint.Name, typ) {
			pos := actual.Pos()
			if ref, ok := actual.(*ast.TypeAnnotation); ok && ref.ArgumentSeparator.IsValid() {
				pos = ref.ArgumentSeparator
			}
			a.addStructuredError(NewGenericError(pos, fmt.Sprintf(`Incompatible parameter types - "%s" expected (instead of "%s")`, constraint.Name, semanticTypeNameForDiagnostic(typ))))
		}
	}
}

func (a *Analyzer) checkGenericDeclaration(constraint ast.GenericConstraint) {
	if ident.Equal(constraint.Name, "record") {
		return
	}
	if _, err := a.resolveType(constraint.Name); err != nil {
		if strings.HasSuffix(err.Error(), " is not a Type") {
			a.addStructuredError(NewGenericError(constraint.Pos, err.Error()))
		} else {
			a.addStructuredError(NewUnknownNameError(constraint.Pos, constraint.Name))
		}
	}
}

func (a *Analyzer) matchesGenericConstraint(name string, actual types.Type) bool {
	actual = types.GetUnderlyingType(actual)
	if ident.Equal(name, "record") {
		_, ok := actual.(*types.RecordType)
		return ok
	}
	expected, err := a.resolveType(name)
	if err != nil {
		return true // Already reported at the declaration.
	}
	expected = types.GetUnderlyingType(expected)
	if parent, ok := expected.(*types.ClassType); ok {
		child, isClass := actual.(*types.ClassType)
		return isClass && types.IsSubclassOf(child, parent)
	}
	return types.IsAssignableFrom(expected, actual)
}
