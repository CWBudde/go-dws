package units

import (
	"fmt"
	"slices"
	"time"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// HostSources supplies immutable source text keyed by normalized unit name.
// Implementations and grants never enter the compiler.
type HostSources struct {
	Sources  map[string]string
	Implicit []string
}

// SetHostSources makes registered units available ahead of file discovery.
func (r *UnitRegistry) SetHostSources(host HostSources) { r.host = host }

// Import adds implicit uses to a script or file unit without moving any
// source positions. Host units declare their own dependencies explicitly.
func (h HostSources) Import(p *ast.Program) {
	if len(h.Implicit) == 0 {
		return
	}
	existing := ProgramImports(p)
	pos := token.Position{Line: 1, Column: 1}
	clause := &ast.UsesClause{BaseNode: ast.BaseNode{Token: token.NewToken(token.USES, "uses", pos)}}
	for _, name := range h.Implicit {
		if hasImport(existing, name) {
			continue
		}
		clause.Units = append(clause.Units, &ast.Identifier{BaseNode: ast.BaseNode{Token: token.NewToken(token.IDENT, name, pos)}, Value: name})
	}
	if len(clause.Units) == 0 {
		return
	}
	if len(p.Statements) > 0 {
		if u, ok := p.Statements[0].(*ast.UnitDeclaration); ok {
			if u.InterfaceSection == nil {
				u.InterfaceSection = &ast.BlockStatement{BaseNode: clause.BaseNode}
			}
			u.InterfaceSection.Statements = append([]ast.Statement{clause}, u.InterfaceSection.Statements...)
			return
		}
	}
	p.Statements = append([]ast.Statement{clause}, p.Statements...)
}

func hasImport(imports []*ast.Identifier, name string) bool {
	for _, ref := range imports {
		if ident.Equal(ref.Value, name) {
			return true
		}
	}
	return false
}

// Host units always see the compiler's built-in namespaces. They are
// already in scope, so remove those redundant imports from the freshly
// parsed sections before building the graph. The script may independently
// import a file of the same name, in either order.
func bindHostImports(section *ast.BlockStatement) {
	if section == nil {
		return
	}
	section.Statements = slices.DeleteFunc(section.Statements, func(stmt ast.Statement) bool {
		uses, ok := stmt.(*ast.UsesClause)
		if !ok {
			return false
		}
		uses.Units = slices.DeleteFunc(uses.Units, func(ref *ast.Identifier) bool {
			return semantic.IsImplicitUnit(ref.Value)
		})
		return len(uses.Units) == 0
	})
}

// A host declaration must mean the same thing at registration and use.
// Ignore caller defines, template grammar, include readers and time macros.
func hostLexer(source string) *lexer.Lexer {
	return lexer.New(source, lexer.WithIncludeResolver(func(name, _ string) (string, string, error) {
		return "", "", fmt.Errorf("host units cannot include %q", name)
	}), lexer.WithMacroClock(func() (time.Time, error) {
		return time.Time{}, fmt.Errorf("host units cannot read the clock at compile time")
	}))
}

// HostUnits lists the registered dependencies in stable load order for
// preflight validation before any initialization can have side effects.
func (r *UnitRegistry) HostUnits() []*Unit {
	var loaded []*Unit
	for _, name := range r.registrationOrder {
		if unit, ok := r.GetUnit(name); ok && unit.Host {
			loaded = append(loaded, unit)
		}
	}
	return loaded
}
