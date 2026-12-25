package semantic

import (
	"maps"
	"slices"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// ShareUnitGenericScopes allows a concrete class emitted beside a caller's
// local type argument to resolve method names in the template's source unit.
func (a *Analyzer) ShareUnitGenericScopes(main *Analyzer) {
	if main.unitMethodScopes == nil {
		main.unitMethodScopes = make(map[*ast.BlockStatement]unitMethodScope)
	}
	if main.unitDeclScopes == nil {
		main.unitDeclScopes = make(map[ast.Statement]unitMethodScope)
	}
	if main.unitConstraints == nil {
		main.unitConstraints = make(map[string]map[ast.GenericConstraint]types.Type)
	}
	if main.typeRegistry.specializations == nil {
		main.typeRegistry.specializations = make(map[string]*TypeDescriptor)
	}
	a.typeRegistry.specializations = main.typeRegistry.specializations
	a.unitMethodScopes = main.unitMethodScopes
	a.unitDeclScopes = main.unitDeclScopes
	a.unitConstraints = main.unitConstraints
}

// unitMethodScope is the source scope of a template or one of its methods.
// Its specialization can be analyzed by the analyzer of a different unit.
type unitMethodScope struct {
	owner     *Analyzer
	symbols   *SymbolTable
	registry  *TypeRegistry
	units     map[string]*SymbolTable
	arguments []ast.TypeExpression
}

// lexicalScope holds the analyzer state that resolves names in source code.
// Each unit has its own, apart from the diagnostics and the current position.
type lexicalScope struct {
	symbols              *SymbolTable
	typeRegistry         *TypeRegistry
	unitSymbols          map[string]*SymbolTable
	availableUnitSymbols map[string]*SymbolTable
	helpers              map[string][]*types.HelperType
	helperImports        map[*types.HelperType]string
	conversionRegistry   *types.ConversionRegistry
	subranges            map[string]*types.SubrangeType
	unitClasses          map[*types.ClassType]bool
	nestedTypeAliases    map[string]map[string]string
	helperOrder          []*types.HelperType
	inUnitDecl           bool
}

func (a *Analyzer) lexicalScope() lexicalScope {
	return lexicalScope{
		symbols: a.symbols, typeRegistry: a.typeRegistry,
		unitSymbols: a.unitSymbols, availableUnitSymbols: a.availableUnitSymbols,
		helpers: a.helpers, helperOrder: a.helperOrder, helperImports: a.helperImports,
		conversionRegistry: a.conversionRegistry, subranges: a.subranges,
		unitClasses: a.unitClasses, nestedTypeAliases: a.nestedTypeAliases,
		inUnitDecl: a.inUnitDecl,
	}
}

// enterLexicalScope replaces the current scope until the returned function runs.
func (a *Analyzer) enterLexicalScope(scope lexicalScope) func() {
	caller := a.lexicalScope()
	a.setLexicalScope(scope)
	return func() { a.setLexicalScope(caller) }
}

func (a *Analyzer) setLexicalScope(scope lexicalScope) {
	a.symbols, a.typeRegistry = scope.symbols, scope.typeRegistry
	a.unitSymbols, a.availableUnitSymbols = scope.unitSymbols, scope.availableUnitSymbols
	a.helpers, a.helperOrder, a.helperImports = scope.helpers, scope.helperOrder, scope.helperImports
	a.conversionRegistry, a.subranges = scope.conversionRegistry, scope.subranges
	a.unitClasses, a.nestedTypeAliases = scope.unitClasses, scope.nestedTypeAliases
	a.inUnitDecl = scope.inUnitDecl
}

// The implementation may be emitted later than the written method. Preserve
// the declarations and imports visible at the original header so a later
// private routine cannot intercept a call that resolved to an import.
func (a *Analyzer) captureUnitScopes(check *ast.GenericCheck) {
	if len(check.UnitMethods) == 0 && len(check.UnitDecls) == 0 {
		return
	}
	symbols := *a.symbols
	symbols.symbols = a.symbols.symbols.Clone()
	symbols.declarations = a.symbols.declarations.snapshot()
	symbols.importedParents = slices.Clone(a.symbols.importedParents)
	scope := unitMethodScope{owner: a, symbols: &symbols, registry: a.typeRegistry, units: maps.Clone(a.unitSymbols)}
	for _, binding := range check.UnitMethods {
		if body := binding.Method.Body; body != nil {
			if a.unitMethodScopes == nil {
				a.unitMethodScopes = make(map[*ast.BlockStatement]unitMethodScope)
			}
			scope.arguments = binding.Arguments
			a.unitMethodScopes[body] = scope
		}
	}
	if len(check.UnitDecls) == 0 {
		return
	}
	// Unlike a method, a declaration only sees what precedes it. A later
	// import must not replace a type that its header names.
	scope.registry = a.typeRegistry.snapshot()
	for _, binding := range check.UnitDecls {
		if a.unitDeclScopes == nil {
			a.unitDeclScopes = make(map[ast.Statement]unitMethodScope)
		}
		scope.arguments = binding.Arguments
		a.unitDeclScopes[binding.Decl] = scope
	}
}

// resolveIn gives the caller's analyzer the scope written around a template.
// It adds the supplied type arguments, which only the caller can name.
// Keep the original registry live until analysis so generated private
// dependencies emitted after the source header have already been registered.
func (scope unitMethodScope) resolveIn(a *Analyzer, names []string) lexicalScope {
	owner := scope.owner
	lexical := a.lexicalScope()
	if owner != a {
		if owner.unitClasses == nil {
			owner.unitClasses = make(map[*types.ClassType]bool)
		}
		maps.Copy(a.enumElements, owner.enumElements)
		lexical = owner.lexicalScope()
		lexical.unitSymbols = scope.units
		lexical.inUnitDecl = true
	}
	lexical.symbols, lexical.typeRegistry = scope.symbols, a.typeRegistry
	if a.typeRegistry == scope.registry {
		return lexical
	}
	local := scope.registry.snapshot()
	subranges := maps.Clone(lexical.subranges)
	provide := func(name string) {
		if descriptor, ok := a.typeRegistry.ResolveDescriptor(name); ok {
			concrete := *descriptor
			concrete.importedFrom = ""
			local.types.Set(name, &concrete)
		}
		if subrange := a.subranges[ident.Normalize(name)]; subrange != nil {
			subranges[ident.Normalize(name)] = subrange
		}
	}
	for _, name := range names {
		provide(name)
	}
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
	lexical.typeRegistry, lexical.subranges = local, subranges
	return lexical
}

// A caller-specific class may live outside its source unit. Its body sees
// the lexical unit's types, the concrete class and the supplied arguments.
func (a *Analyzer) enterUnitMethodScope(scope unitMethodScope, decl *ast.FunctionDecl) func() {
	names := []string{decl.ClassName.Value}
	for _, nested := range scope.owner.nestedTypeAliases[ident.Normalize(decl.ClassName.Value)] {
		names = append(names, nested)
	}
	return a.enterLexicalScope(scope.resolveIn(a, names))
}

// A caller-specific type is declared in the caller, but its header, members
// and inline bodies are read in the unit that declares the template.
func (a *Analyzer) enterUnitDeclScope(scope unitMethodScope, decl ast.Statement) func() {
	lexical := scope.resolveIn(a, nil)
	nested := a.currentNestedTypes
	a.currentNestedTypes = nil
	leave := a.enterLexicalScope(lexical)
	return func() {
		leave()
		a.currentNestedTypes = nested
		a.adoptDeclaration(lexical, decl)
	}
}

// adoptDeclaration makes a type and its nested classes visible in the caller.
func (a *Analyzer) adoptDeclaration(from lexicalScope, decl ast.Statement) {
	var name string
	switch d := decl.(type) {
	case *ast.BlockStatement:
		for _, stmt := range d.Statements {
			a.adoptDeclaration(from, stmt)
		}
		return
	case *ast.ClassDecl:
		name = classFullName(d)
		for _, nested := range d.NestedTypes {
			a.adoptDeclaration(from, nested)
		}
	default:
		id := nonClassTypeName(decl)
		if id == nil {
			return
		}
		name = id.Value
	}
	a.typeRegistry.adopt(from.typeRegistry, name)
	if symbol, ok := from.symbols.symbols.Get(name); ok {
		a.symbols.put(name, symbol)
	} else if descriptor, ok := a.typeRegistry.ResolveDescriptor(name); ok {
		a.symbols.registerTypeEntry(name, descriptor.Type, descriptor.Position)
	}
}
