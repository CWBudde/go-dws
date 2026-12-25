package generics

import (
	"maps"
	"slices"
	"strings"

	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// A unit owns two declaration lists. Keep their output open until every
// importer has requested its specializations, including the main program.
type unitScopes struct {
	decl            *ast.UnitDeclaration
	public, private *templateScope
}

func (m *monomorphizer) collectUnit(decl *ast.UnitDeclaration) *unitScopes {
	u := &unitScopes{decl: decl}
	u.public = &templateScope{unit: u, section: decl.InterfaceSection}
	u.private = u.public
	if impl := decl.ImplementationSection; impl != nil {
		if impl.Token.Type == token.IMPLEMENTATION {
			u.private = &templateScope{unit: u, section: impl, parent: u.public, enclosing: u.public}
		} else {
			// Sectionless declarations are public. A synthetic interface,
			// when present, contains only their leading uses clause.
			u.public.section = impl
		}
	}
	collect := func(scope *templateScope, section *ast.BlockStatement) {
		if section != nil {
			ast.Walk(&templateCollector{m: m, scope: scope}, &ast.Program{Statements: section.Statements})
		}
	}
	collect(u.public, decl.InterfaceSection)
	collect(u.private, decl.ImplementationSection)
	for _, block := range []*ast.BlockStatement{decl.InitSection, decl.FinalSection} {
		if block != nil {
			ast.Walk(&templateCollector{m: m, scope: u.private}, block)
		}
	}
	if dup, ok := m.err.(*DuplicateError); ok {
		dup.Unit = decl
	}
	return u
}

func (m *monomorphizer) rewriteGraph(prog *ast.Program, graph []*unitScopes) {
	main := m.templateScope
	// Match the analyzer's publication order: an earlier implementation
	// may need the same concrete type as a later unit's interface.
	var pending []*unitScopes
	for _, u := range graph {
		m.enterSection(u.public)
		if section := u.decl.InterfaceSection; section != nil && section != u.public.section {
			section.Statements = m.rewriteStatements(section.Statements)
		}
		if u.public.section != nil {
			u.public.out = m.rewriteStatements(u.public.section.Statements)
		}
		if m.waitsForInterface(u) {
			pending = append(pending, u)
		} else {
			m.rewriteImplementation(u)
		}
	}
	for _, u := range pending {
		m.rewriteImplementation(u)
	}
	m.enterSection(main)
	prog.Statements = m.rewriteStatements(prog.Statements)
	// A public specialization can be requested before its private method
	// dependencies have been declared. Finish these bodies after collecting
	// implementation imports and helpers. A body can request further bodies.
	for len(m.unitMethods) > 0 && m.err == nil {
		emit := m.unitMethods[0]
		m.unitMethods = m.unitMethods[1:]
		emit()
	}
	prog.Statements = m.keepDeclarations(main, prog.Statements)
	for _, u := range graph {
		for _, s := range []*templateScope{u.public, u.private} {
			if s.section != nil {
				s.out = slices.DeleteFunc(m.keepDeclarations(s, s.out), unusedUnitAnchor)
				s.section.Statements = s.out
			}
		}
	}
}

// Implementation cycles may refer to a peer later in the unit order.
func (m *monomorphizer) waitsForInterface(u *unitScopes) bool {
	if u.private == u.public {
		return false
	}
	for _, stmt := range u.private.section.Statements {
		if uses, ok := stmt.(*ast.UsesClause); ok {
			for _, ref := range uses.Units {
				if dep := m.units[ident.Normalize(ref.Value)]; dep != nil && dep.public.order == 0 {
					return true
				}
			}
		}
	}
	return false
}

func (m *monomorphizer) rewriteImplementation(u *unitScopes) {
	m.enterSection(u.private)
	if u.private != u.public {
		u.private.out = m.rewriteStatements(u.private.section.Statements)
	}
	for _, block := range []*ast.BlockStatement{u.decl.InitSection, u.decl.FinalSection} {
		if block != nil {
			m.rewriteBlock(block)
		}
	}
}

// Activate only a directly used unit's public templates. Namespace units
// additionally re-export their interface imports, never private dependencies.
func (m *monomorphizer) importTemplates(uses *ast.UsesClause) {
	if m.imports == nil {
		m.imports = make(map[string]*templateScope)
	}
	for _, ref := range uses.Units {
		key := ident.Normalize(ref.Value)
		u := m.units[key]
		if u == nil {
			continue
		}
		if u.decl.IsNamespace {
			maps.Copy(m.imports, u.public.imports)
			for _, dep := range u.public.importedUnits {
				m.importUnit(dep)
			}
		}
		m.importUnit(u.public)
		for name := range u.public.templates {
			m.imports[name] = u.public
			m.imports[key+"."+name] = u.public
		}
	}
}

func (s *templateScope) importUnit(scope *templateScope) {
	if i := slices.Index(s.importedUnits, scope); i >= 0 {
		s.importedUnits = slices.Delete(s.importedUnits, i, i+1)
	}
	s.importedUnits = append(s.importedUnits, scope)
}

func (s *templateScope) sourceUnit() *ast.UnitDeclaration {
	for ; s != nil; s = s.parent {
		if s.unit != nil {
			return s.unit.decl
		}
	}
	return nil
}

// A type argument is bound by the declaration supplying its name, even
// when two different units import that declaration independently.
func (s *templateScope) argumentSource(key string) *templateScope {
	if s.locals[key] {
		return s
	}
	for _, src := range slices.Backward(s.importedUnits) {
		unit := ident.Normalize(src.unit.decl.Name.Value)
		if src.locals[key] || src.locals[strings.TrimPrefix(key, unit+".")] {
			return src
		}
	}
	return nil
}

func (s *templateScope) seesArgument(key string, src *templateScope) bool {
	for ; s != nil; s = s.parent {
		if found := s.argumentSource(key); found != nil {
			return found == src
		}
	}
	return false
}

// Retain the source position of a unit template or method so the names
// written there can bind before a caller evaluates its specialization.
func (m *monomorphizer) unitAnchor(impl ast.Statement) *ast.GenericCheck {
	if m.unitAnchors == nil {
		m.unitAnchors = make(map[ast.Statement]*ast.GenericCheck)
	}
	if m.unitAnchors[impl] == nil {
		m.unitAnchors[impl] = &ast.GenericCheck{}
	}
	return m.unitAnchors[impl]
}

// implementation returns the section in which a unit can use another unit's
// private declarations. In a cycle, those follow both of the interfaces.
func (s *templateScope) implementation() *templateScope {
	if s.unit != nil && s == s.unit.public {
		return s.unit.private
	}
	return s
}

func (m *monomorphizer) emitUnitMethods(owner *templateScope, base, mangled string, args []ast.TypeExpression, decl ast.Statement) {
	for scope := owner; ; scope = owner.unit.private {
		if len(scope.methods[ident.Normalize(base)]) > 0 {
			output := m.output.implementation()
			if m.output == owner {
				output = scope
			}
			if output != m.output || m.output == owner {
				// The method's source, including private dependencies, can
				// come after the first instantiation of its class.
				depth, source := m.depth, scope
				m.unitMethods = append(m.unitMethods, func() {
					m.templateScope, m.output, m.depth = source, output, depth
					m.emitMethodBodies(base, mangled, args, decl)
				})
			} else {
				// A local argument requires the method in the same live list
				// as the class. Resolve dependencies in its source scope.
				m.templateScope = scope
				m.emitMethodBodies(base, mangled, args, decl)
			}
		}
		if scope == owner.unit.private {
			return
		}
	}
}
