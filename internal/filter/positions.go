package filter

import (
	"reflect"

	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

// The evaluator takes runtime positions directly from AST tokens. Restore
// those positions once, after analysis has finished using generated offsets
// for ordering. Preserve node identity for the checker's binding tables.
func (f *files) restorePositions(r *frontend.Result, source Source, synthetic []ast.Statement) {
	seen := make(map[ast.Node]bool)
	for _, stmt := range synthetic {
		seen[stmt] = true
	}
	source.restore(r.Program, seen)
	if r.UnitRegistry == nil {
		return
	}
	for _, name := range r.UnitRegistry.ListUnits() {
		u, ok := r.UnitRegistry.GetUnit(name)
		if !ok || u.Declaration == nil {
			continue
		}
		if mapped, ok := f.sources[u.FilePath]; ok {
			mapped.restore(u.Declaration, seen)
		}
	}
}

// The generated walker owns traversal. Inspect only the current node's
// position fields, including direct token fields on nodes without BaseNode.
// A declaration or a shared subexpression may be reachable more than once.
func (s Source) restore(root ast.Node, seen map[ast.Node]bool) {
	if len(s.spans) == 0 {
		return
	}
	ast.Inspect(root, func(n ast.Node) bool {
		if n == nil || seen[n] {
			return false
		}
		seen[n] = true
		v := reflect.Indirect(reflect.ValueOf(n))
		if v.Kind() != reflect.Struct {
			return false
		}
		for i := 0; i < v.NumField(); i++ {
			field := v.Field(i)
			if !field.CanSet() {
				continue
			}
			switch a := field.Addr().Interface().(type) {
			case *ast.BaseNode:
				s.restoreToken(&a.Token)
				s.restorePosition(&a.EndPos)
			case *token.Token:
				s.restoreToken(a)
			case *token.Position:
				s.restorePosition(a)
			case **token.Position:
				if *a != nil {
					p := **a
					s.restorePosition(&p)
					*a = &p
				}
			}
		}
		return true
	})
}

func (s Source) restoreToken(t *token.Token) {
	s.restorePosition(&t.Pos)
	s.restorePosition(&t.EndPos)
}

func (s Source) restorePosition(p *token.Position) {
	if !p.IsValid() || p.Offset < 0 || p.Offset > len(s.Text) {
		return
	}
	a := s.at(p.Offset)
	pos := a.doc.Position(a.origin)
	pos.Hints = p.Hints
	*p = pos
}
