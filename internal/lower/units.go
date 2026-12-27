package lower

import (
	"fmt"
	"maps"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/units"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// The engine imports all declarations before executing any initialization
// block. Keep those phases distinct even when a global initializer calls a
// routine in another unit. The registry orders and deduplicates dependencies.
func (b *body) loadUnits(registry *units.UnitRegistry) {
	if registry == nil {
		return
	}
	order, err := registry.ComputeInitializationOrder()
	if err != nil {
		b.err = fmt.Errorf("lower: unit order: %w", err)
		return
	}
	var initializers []*ir.Function
	for _, name := range order {
		unit, _ := registry.GetUnit(name)
		if unit.Implicit {
			b.exports[unit.NormalizedName()] = nil
			continue
		}
		decl := unit.Declaration
		scope := b.body(b.module.AddFunction("$declare_"+name, ir.Void), nil)
		scope.unitDeclarations(decl)
		scope.finish()
		if b.err != nil {
			return
		}
		b.emit.Call(scope.fn)
		if decl.InitSection != nil {
			init := b.body(b.module.AddFunction("$init_"+name, ir.Void), scope)
			init.statements(decl.InitSection.Statements)
			init.finish()
			if b.err != nil {
				return
			}
			initializers = append(initializers, init.fn)
		}
	}
	for _, init := range initializers {
		b.emit.Call(init)
	}
}

func (b *body) unitDeclarations(unit *ast.UnitDeclaration) {
	if unit.FinalSection != nil {
		b.unsupported(unit.FinalSection, "unit finalization")
		return
	}
	key := ident.Normalize(unit.Name.Value)
	for _, section := range []*ast.BlockStatement{unit.InterfaceSection, unit.ImplementationSection} {
		if section == nil {
			continue
		}
		statements := make([]ast.Statement, 0, len(section.Statements))
		var routines []*ast.FunctionDecl
		for _, stmt := range section.Statements {
			if d, ok := stmt.(*ast.FunctionDecl); ok {
				// Interface signatures are linked to concrete declarations
				// by the semantic analyzer. Only a body generates code.
				if section.Token.Type == token.INTERFACE && d.Body == nil && !d.IsExternal {
					continue
				}
				b.signature(d)
				routines = append(routines, d)
				continue
			}
			statements = append(statements, stmt)
		}
		// Sectionless units carry their public declarations in a synthetic
		// implementation block. Explicit implementations are private.
		public := section.Token.Type != token.IMPLEMENTATION
		if public {
			// Initializers may read exports declared earlier in this section.
			b.exports[key] = b.vars
		}
		b.statements(statements)
		if public {
			b.exports[key] = maps.Clone(b.vars)
		}
		// Deferred bodies can refer to storage declared later in this
		// section. Keep initializer execution in its original order.
		for _, d := range routines {
			if b.err != nil {
				return
			}
			b.routine(d)
		}
	}
	if _, ok := b.exports[key]; !ok {
		b.exports[key] = nil
	}
}

func (b *body) useUnits(clause *ast.UsesClause) {
	for _, ref := range clause.Units {
		if _, ok := b.exports[ident.Normalize(ref.Value)]; !ok {
			b.unsupported(ref, "unavailable unit dependency")
			return
		}
	}
}

func (b *body) lookup(id *ast.Identifier) (storage, bool) {
	key := ident.Normalize(id.Value)
	if unit := b.info.UnitStorage(id); unit != "" {
		s, ok := b.exports[ident.Normalize(unit)][key]
		if !ok {
			b.unsupported(id, "unit storage")
		}
		return s, ok
	}
	s, ok := b.vars[key]
	return s, ok
}

func (b *body) unitStorage(member *ast.MemberAccessExpression) (storage, bool) {
	unit := b.info.UnitReceiver(member.Object)
	s, ok := b.exports[ident.Normalize(unit)][ident.Normalize(member.Member.Value)]
	return s, ok
}

// Qualified calls must never fall back to a same-named local or builtin.
func (b *body) unitCall(site, object ast.Expression, member *ast.Identifier, args []ast.Expression) *ir.Value {
	decl, bound := b.info.UnitRoutine(member)
	if b.info.UnitReceiver(object) == "" || !bound || decl == nil {
		return b.unsupported(site, "")
	}
	return b.call(site, member, args)
}
