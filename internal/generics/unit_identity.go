package generics

import (
	"slices"

	"github.com/cwbudde/go-dws/pkg/ast"
)

// A specialization using an imported sibling argument is emitted once, in
// the earliest requesting section. Ordinary local specializations stay put.
type specialization struct {
	name         string
	dependencies []*specialization
	nodes        []ast.Statement
	order        int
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
	m.current.dependsOn(entry)
	m.placeBefore(entry, target)
	return entry.name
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
