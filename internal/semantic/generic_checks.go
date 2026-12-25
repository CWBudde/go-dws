package semantic

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

func (a *Analyzer) checkGeneric(pos token.Position, check *ast.GenericCheck) {
	if check == nil {
		return
	}
	a.bindUnitTemplateTypes(check)
	if check.Method != nil {
		a.checkGenericMethodHeader(check.Method)
		return
	}
	if check.Expected != len(check.Arguments) {
		a.addStructuredError(NewGenericError(pos, fmt.Sprintf("Expected %d parameters (instead of %d)", check.Expected, len(check.Arguments))))
		return
	}
	var arguments []types.Type
	if check.TemplateUnit != "" {
		arguments = a.checkImportedTypeArguments(check.Arguments)
	}
	for _, constraint := range check.Constraints {
		if len(check.Arguments) == 0 {
			a.checkGenericDeclaration(constraint)
			continue
		}
		actual := check.Arguments[constraint.Parameter]
		var typ types.Type
		var err error
		if arguments != nil {
			typ = arguments[constraint.Parameter]
		} else {
			typ, err = a.resolveTypeExpression(actual)
		}
		if err != nil || typ == nil {
			continue
		}
		if !a.matchesGenericConstraint(check.TemplateUnit, constraint, typ) {
			pos := actual.Pos()
			if ref, ok := actual.(*ast.TypeAnnotation); ok && ref.ArgumentSeparator.IsValid() {
				pos = ref.ArgumentSeparator
			}
			a.addStructuredError(NewGenericError(pos, fmt.Sprintf(`Incompatible parameter types - "%s" expected (instead of "%s")`, constraint.Name, semanticTypeNameForDiagnostic(typ))))
		}
	}
}

// Bind references left intact by substitution, before the caller can supply
// another type of the same name. Analyzing the specialization in its source
// scope reports the names that remain unknown.
func (a *Analyzer) bindUnitTemplateTypes(check *ast.GenericCheck) {
	for _, ref := range check.UnitTypes {
		if typ, err := a.resolveType(ref.Name); err == nil {
			a.semanticInfo.SetResolvedType(ref, typ)
		}
	}
	for _, name := range check.UnitNames {
		if typ, ok := a.lookupType(name.Value); ok {
			a.semanticInfo.SetResolvedType(name, typ)
		}
	}
}

// A specialization emitted in its declaring unit can see that unit's imports.
// Resolve each type argument at the call site, even when it has no constraint.
func (a *Analyzer) checkImportedTypeArguments(args []ast.TypeExpression) []types.Type {
	arguments := make([]types.Type, len(args))
	for i, arg := range args {
		typ, err := a.resolveTypeExpression(arg)
		if err == nil {
			arguments[i] = typ
		} else if _, ok := err.(notATypeError); ok {
			a.addStructuredError(NewGenericError(arg.Pos(), err.Error()))
		} else {
			a.addError("unknown type '%s' at %s", getTypeExpressionName(arg), arg.Pos().String())
		}
	}
	return arguments
}

func (a *Analyzer) checkGenericDeclaration(constraint ast.GenericConstraint) {
	if ident.Equal(constraint.Name, "record") {
		return
	}
	typ, err := a.resolveType(constraint.Name)
	if err != nil {
		if _, ok := err.(notATypeError); ok {
			a.addStructuredError(NewGenericError(constraint.Pos, err.Error()))
		} else {
			a.addStructuredError(NewUnknownNameError(constraint.Pos, constraint.Name))
		}
		return
	}
	if unit := a.symbols.unitExport; unit != nil && constraint.Parameter >= 0 {
		if unit.constraints == nil {
			unit.constraints = make(map[ast.GenericConstraint]types.Type)
		}
		unit.constraints[constraint] = typ
	}
}

func (a *Analyzer) matchesGenericConstraint(unit string, constraint ast.GenericConstraint, actual types.Type) bool {
	actual = types.GetUnderlyingType(actual)
	if ident.Equal(constraint.Name, "record") {
		_, ok := actual.(*types.RecordType)
		return ok
	}
	var expected types.Type
	if unit == "" {
		var err error
		expected, err = a.resolveType(constraint.Name)
		if err != nil {
			return true // Already reported at the declaration.
		}
	} else if symbols := a.GetUnitSymbols(unit); symbols != nil && symbols.unitExport != nil {
		expected = symbols.unitExport.constraints[constraint]
	} else {
		expected = a.unitConstraints[ident.Normalize(unit)][constraint]
	}
	if expected == nil {
		return false
	}
	expected = types.GetUnderlyingType(expected)
	if parent, ok := expected.(*types.ClassType); ok {
		child, isClass := actual.(*types.ClassType)
		if !isClass {
			return false
		}
		if unit == "" {
			return types.IsSubclassOf(child, parent)
		}
		// Each analyzer creates its own built-ins. User classes share the
		// declaring unit's descriptor, even through a transitive import.
		if desc, ok := a.typeRegistry.ResolveDescriptor(parent.Name); ok && desc.builtin {
			return types.IsSubclassOf(child, parent)
		}
		for ; child != nil; child = child.Parent {
			if child == parent {
				return true
			}
		}
		return false
	}
	return types.IsAssignableFrom(expected, actual)
}
