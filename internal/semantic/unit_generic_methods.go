package semantic

import (
	"maps"
	"slices"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// ShareUnitGenericScopes allows a concrete class emitted beside a caller's
// local type argument to resolve method names in the template's source unit.
func (a *Analyzer) ShareUnitGenericScopes(main *Analyzer) {
	if main.unitMethodScopes == nil {
		main.unitMethodScopes = make(map[*ast.BlockStatement]unitMethodScope)
	}
	if main.unitConstraints == nil {
		main.unitConstraints = make(map[string]map[ast.GenericConstraint]types.Type)
	}
	if main.typeRegistry.specializations == nil {
		main.typeRegistry.specializations = make(map[string]*TypeDescriptor)
	}
	a.typeRegistry.specializations = main.typeRegistry.specializations
	a.unitMethodScopes = main.unitMethodScopes
	a.unitConstraints = main.unitConstraints
}

type unitMethodScope struct {
	symbols   *SymbolTable
	registry  *TypeRegistry
	arguments []ast.TypeExpression
}

// The implementation may be emitted later than the written method. Preserve
// the declarations and imports visible at the original header so a later
// private routine cannot intercept a call that resolved to an import.
func (a *Analyzer) captureUnitMethodScope(methods []ast.GenericUnitMethod) {
	if a.unitMethodScopes == nil {
		a.unitMethodScopes = make(map[*ast.BlockStatement]unitMethodScope)
	}
	scope := *a.symbols
	scope.symbols = a.symbols.symbols.Clone()
	scope.declarations = a.symbols.declarations.snapshot()
	scope.importedParents = slices.Clone(a.symbols.importedParents)
	for _, binding := range methods {
		if body := binding.Method.Body; body != nil {
			a.unitMethodScopes[body] = unitMethodScope{symbols: &scope, registry: a.typeRegistry, arguments: binding.Arguments}
		}
	}
}

// A caller-specific class may live outside its source unit. Its body sees
// the lexical unit's types, the concrete class and the supplied arguments.
// Keep the original registry live until analysis so generated private
// dependencies emitted after the source header have already been registered.
func (a *Analyzer) enterUnitMethodScope(scope unitMethodScope, decl *ast.FunctionDecl) func() {
	caller, registry := a.symbols, a.typeRegistry
	a.symbols = scope.symbols
	if registry != scope.registry {
		local := NewTypeRegistry()
		local.types = scope.registry.types.Clone()
		local.activeImports = maps.Clone(scope.registry.activeImports)
		provide := func(name string) {
			if descriptor, ok := registry.ResolveDescriptor(name); ok {
				concrete := *descriptor
				concrete.importedFrom = ""
				local.types.Set(name, &concrete)
			}
		}
		provide(decl.ClassName.Value)
		for _, arg := range scope.arguments {
			ast.Inspect(arg, func(node ast.Node) bool {
				switch n := node.(type) {
				case *ast.TypeAnnotation:
					provide(n.Name)
				case *ast.Identifier:
					provide(n.Value)
				}
				return true
			})
		}
		local.specializations = registry.specializations
		a.typeRegistry = local
	}
	return func() {
		a.symbols, a.typeRegistry = caller, registry
	}
}
