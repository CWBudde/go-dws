package generics

import (
	"slices"

	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// A specialization using an imported sibling argument is emitted once, in
// the earliest requesting section. Ordinary local specializations stay put.
type specialization struct {
	parent       *specialization
	name         string
	dependencies []*specialization
	nodes        []ast.Statement
	order        int
	// open lasts until the declaration has been emitted. A dependency that
	// refers back to it meanwhile needs a forward declaration.
	open, forward bool
}

// A generated field type may already have been instantiated before the
// containing declaration, outside the range of nodes captured for it.
func (s *specialization) dependsOn(dep *specialization) {
	if s != nil && len(dep.nodes) > 0 {
		s.dependencies = append(s.dependencies, dep)
	}
}

func (m *monomorphizer) enterSection(scope *templateScope) {
	if scope.order == 0 {
		m.sectionOrder++
		scope.order = m.sectionOrder
	}
	m.templateScope, m.output = scope, scope
}

func (m *monomorphizer) reuse(entry *specialization, owner, target *templateScope) string {
	if owner.unit != nil && target != owner {
		// Nested arguments also need to know where this generated type is
		// visible, even when the first request was a private implementation.
		target.bindType(entry.name)
	}
	if entry.open && entry != m.current {
		entry.forward = true
	}
	m.current.dependsOn(entry)
	m.placeBefore(entry, target)
	return entry.name
}

// A new dependency can also name an unfinished declaration as an argument,
// as TArray<TTree<T>> does inside TTree<T>.
func (m *monomorphizer) announceArguments(args []ast.TypeExpression) {
	for entry := m.current; entry != nil; entry = entry.parent {
		if !entry.open || entry.forward {
			continue
		}
		for _, arg := range args {
			ast.Inspect(arg, func(node ast.Node) bool {
				switch n := node.(type) {
				case *ast.TypeAnnotation:
					entry.forward = entry.forward || ident.Equal(n.Name, entry.name)
				case *ast.Identifier:
					entry.forward = entry.forward || ident.Equal(n.Value, entry.name)
				}
				return !entry.forward
			})
		}
	}
}

// finish closes a declaration whose dependencies start at first. A unit
// section gets a forward declaration in front of them if one refers back.
func (m *monomorphizer) finish(entry *specialization, clone ast.Statement, first int) {
	if entry.forward && m.output.sourceUnit() != nil {
		if forward := forwardDeclaration(clone); forward != nil {
			// Copy the list: finished dependencies still refer to their part of it.
			m.output.out = slices.Concat(m.output.out[:first], []ast.Statement{forward}, m.output.out[first:])
		}
	}
	entry.open = false
	m.output.out = append(m.output.out, clone)
}

// forwardDeclaration announces a class or interface whose dependencies refer
// back to it. Nothing else declares the type before them in a unit section.
func forwardDeclaration(decl ast.Statement) ast.Statement {
	switch d := decl.(type) {
	case *ast.ClassDecl:
		if !d.IsPartial {
			return &ast.ClassDecl{BaseNode: ast.BaseNode{Token: d.Token}, Name: d.Name, IsForward: true, SpecializationPos: d.SpecializationPos}
		}
	case *ast.InterfaceDecl:
		return &ast.InterfaceDecl{BaseNode: ast.BaseNode{Token: d.Token}, Name: d.Name, IsForward: true}
	}
	return nil
}

func (m *monomorphizer) placeBefore(entry *specialization, target *templateScope) {
	if len(entry.nodes) == 0 || target.order == 0 || target.order >= entry.order {
		return
	}
	entry.order = target.order
	for _, dep := range entry.dependencies {
		m.placeBefore(dep, target)
	}
	// A deferred method body can request the type after its importer was
	// rewritten. Move the original nodes (including nested dependencies)
	// ahead of that method, preserving method anchors and the same budget.
	if m.moved == nil {
		m.moved = make(map[ast.Statement]int)
	}
	for _, stmt := range entry.nodes {
		if order := m.moved[stmt]; order == 0 || order > target.order {
			m.moved[stmt] = target.order
			target.out = append(target.out, stmt)
		}
	}
}

func (m *monomorphizer) keepDeclarations(scope *templateScope, stmts []ast.Statement) []ast.Statement {
	if len(m.moved) == 0 {
		return stmts
	}
	return slices.DeleteFunc(stmts, func(stmt ast.Statement) bool {
		if block, ok := stmt.(*ast.BlockStatement); ok && sharedScope(block) {
			block.Statements = m.keepDeclarations(scope, block.Statements)
		}
		order := m.moved[stmt]
		return order != 0 && order != scope.order
	})
}
