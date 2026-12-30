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

// A unit's interface is available to every implementation, even when two
// implementations depend on one another. Keep declaration execution in the
// registry's initialization order and defer all initialization until every
// declaration has executed.
type unitPlan struct {
	scope           *body
	decl            *ast.UnitDeclaration
	public, private []ast.Statement
}

type unitFinalizer struct {
	fn     *ir.Function
	parent *ir.Region
}

func (b *body) loadUnits(registry *units.UnitRegistry) []unitFinalizer {
	if registry == nil {
		return nil
	}
	order, err := registry.ComputeInitializationOrder()
	if err != nil {
		b.err = fmt.Errorf("lower: unit order: %w", err)
		return nil
	}
	var plans []unitPlan
	for _, name := range order {
		unit, _ := registry.GetUnit(name)
		b.exports[unit.NormalizedName()] = nil
		if unit.Implicit {
			continue
		}
		scope := b.body(b.module.AddFunction("$declare_"+name, ir.Void), nil)
		plans = append(plans, scope.planUnit(unit.Declaration))
		if b.err != nil {
			return nil
		}
	}
	for _, plan := range plans {
		plan.publish()
		if b.err != nil {
			return nil
		}
	}
	for _, plan := range plans {
		plan.scope.unitSection(plan.private)
		plan.scope.finish()
		if b.err != nil {
			return nil
		}
		b.emit.Call(plan.scope.fn)
	}
	var finalizers []unitFinalizer
	for _, plan := range plans {
		if final := b.initializeUnit(plan); final != nil {
			finalizers = append(finalizers, b.protectUnit(final))
		}
		if b.err != nil {
			return nil
		}
	}
	return finalizers
}

// A default argument or a routine body can come from another file than the
// code being lowered. Look the node up by identity once lowering has failed.
func (p *program) unitFile(node ast.Node) string {
	if p.units == nil {
		return ""
	}
	for _, name := range p.units.ListUnits() {
		unit, ok := p.units.GetUnit(name)
		if !ok || unit.Declaration == nil {
			continue
		}
		found := false
		ast.Inspect(unit.Declaration, func(n ast.Node) bool {
			found = found || n == node
			return !found
		})
		if found {
			return unit.FilePath
		}
	}
	return ""
}

func (b *body) planUnit(unit *ast.UnitDeclaration) unitPlan {
	b.fn.Unit = unit.Name.Value
	plan := unitPlan{scope: b, decl: unit}
	for _, section := range []*ast.BlockStatement{unit.InterfaceSection, unit.ImplementationSection} {
		if section == nil {
			continue
		}
		// Sectionless units carry public declarations in a synthetic
		// implementation block. Only explicit implementations are private.
		stmts := &plan.public
		if section.Token.Type == token.IMPLEMENTATION {
			stmts = &plan.private
		}
		*stmts = b.appendUnitDeclarations(*stmts, section.Token.Type, section.Statements)
	}
	b.setHelperUnit(unit.Name.Value, plan.public)
	b.prepare(plan.public)
	b.prepare(plan.private)
	return plan
}

// Grouped type sections share the unit scope. Expose every declaration to
// prepare before matching out-of-line method implementations.
func (b *body) appendUnitDeclarations(dst []ast.Statement, section token.TokenType, stmts []ast.Statement) []ast.Statement {
	for _, stmt := range stmts {
		if block, ok := stmt.(*ast.BlockStatement); ok && block.Token.Type == token.TYPE {
			dst = b.appendUnitDeclarations(dst, section, block.Statements)
		} else if !b.unitHeader(section, stmt) {
			dst = append(dst, stmt)
		}
	}
	return dst
}

// Checked calls already carry their resolved implementations. A bodyless
// interface header has no code, nor does an external class or routine.
// Only explicitly supported external calls can lower at use sites.
func (b *body) unitHeader(section token.TokenType, stmt ast.Statement) bool {
	switch d := stmt.(type) {
	case *ast.FunctionDecl:
		if d.IsExternal {
			return b.browser == nil
		}
		return section == token.INTERFACE && d.Body == nil
	case *ast.ClassDecl:
		return d.IsExternal && b.browser == nil
	}
	return false
}

func (u unitPlan) publish() {
	// A public body may read earlier globals through the same unit's
	// storage binding. Freeze the exports before adding private storage.
	key := ident.Normalize(u.decl.Name.Value)
	u.scope.exports[key] = u.scope.vars
	u.scope.unitSection(u.public)
	u.scope.exports[key] = maps.Clone(u.scope.vars)
}

func (b *body) unitDeclarations(unit *ast.UnitDeclaration) {
	plan := b.planUnit(unit)
	plan.publish()
	b.unitSection(plan.private)
}

// Defer routine bodies until storage declared later in this section exists.
func (b *body) unitSection(section []ast.Statement) {
	var declarations, routines []ast.Statement
	for _, stmt := range section {
		if _, ok := stmt.(*ast.FunctionDecl); ok {
			routines = append(routines, stmt)
		} else {
			declarations = append(declarations, stmt)
		}
	}
	b.statements(declarations)
	b.statements(routines)
}

func (b *body) initializeUnit(plan unitPlan) *ir.Function {
	scope := plan.scope
	// Declaration and initialization share one unit lifetime. Keep them
	// together even though all declarations execute before the first init.
	b.ownedGlobals = append(b.ownedGlobals, scope.ownedGlobals...)
	if init := plan.decl.InitSection; init != nil {
		scope = b.body(b.module.AddFunction("$init_"+plan.decl.Name.Value, ir.Void), scope)
		// Top-level initialization variables survive until finalization. They
		// belong to the unit but are not part of the already published interface.
		scope.globalScope = true
		scope.statements(init.Statements)
		scope.finish()
		if b.err != nil {
			return nil
		}
		b.emit.Call(scope.fn)
		b.ownedGlobals = append(b.ownedGlobals, scope.ownedGlobals...)
	}
	return scope.finalizer(plan.decl)
}

func (b *body) finalizer(decl *ast.UnitDeclaration) *ir.Function {
	if decl.FinalSection == nil || b.browserRelease() {
		return nil
	}
	f := b.body(b.module.AddFunction("$final_"+decl.Name.Value, ir.Void), b)
	f.statements(decl.FinalSection.Statements)
	f.finish()
	if b.err != nil {
		return nil
	}
	return f.fn
}

// Protect the rest of the entry point only once initialization succeeds.
// Nested handlers finalize in reverse order, including on an exception
// from a later initializer or finalizer.
func (b *body) protectUnit(final *ir.Function) unitFinalizer {
	parent := b.region
	handler := b.unwindUnit(final)
	b.region = b.fn.AddRegion(ir.Finally, handler, parent)
	next := b.fn.AddBlock("unit.initialized")
	b.emit.Jump(next)
	b.enter(next)
	return unitFinalizer{fn: final, parent: parent}
}

// Retain the first failure if a second finalizer raises while unwinding.
// The finalizer runs in its own catch region so rethrowing the saved
// exception after the call still reaches all earlier units.
func (b *body) unwindUnit(final *ir.Function) *ir.Block {
	handler := b.fn.AddBlock("unit.unwind")
	handler.Region = b.region
	h := ir.NewBuilder(handler)
	pending := h.Emit(ir.OpException, ir.Exception)

	suppress := b.fn.AddBlock("unit.suppress")
	suppress.Region = b.region
	s := ir.NewBuilder(suppress)
	s.Emit(ir.OpException, ir.Exception)

	call := b.fn.AddBlock("unit.cleanup")
	call.Region = b.fn.AddRegion(ir.Catch, suppress, b.region)
	h.Jump(call)
	c := ir.NewBuilder(call)
	c.Call(final)

	resume := b.fn.AddBlock("unit.resume")
	resume.Region = b.region
	c.Jump(resume)
	s.Jump(resume)
	ir.NewBuilder(resume).Throw(pending)
	return handler
}

// Route all normal entry exits through one cleanup chain. A unit used as
// the driver initializes in the entry itself, so finalize it on success
// before its imported units.
func (b *body) finalizeUnits(finalizers []unitFinalizer, program *ast.Program) {
	if b.err != nil {
		return
	}
	for _, stmt := range program.Statements {
		if unit, ok := stmt.(*ast.UnitDeclaration); ok {
			if f := b.finalizer(unit); f != nil {
				finalizers = append(finalizers, unitFinalizer{fn: f, parent: b.region})
			}
		}
	}
	if b.err != nil || len(finalizers) == 0 {
		return
	}
	var cleanup *ir.Block
	for _, block := range b.fn.Blocks {
		if block.Term == nil || block.Term.Kind != ir.Return {
			continue
		}
		if cleanup == nil {
			cleanup = b.finalizationChain(finalizers)
		}
		block.Term = &ir.Term{Kind: ir.Jump, Targets: []*ir.Block{cleanup}}
	}
}

func (b *body) finalizationChain(finalizers []unitFinalizer) *ir.Block {
	var next *ir.Block
	for _, final := range finalizers {
		block := b.fn.AddBlock("unit.finalize")
		block.Region = final.parent
		emit := ir.NewBuilder(block)
		emit.Call(final.fn)
		if next == nil {
			emit.Return(nil)
		} else {
			emit.Jump(next)
		}
		next = block
	}
	return next
}

func (b *body) useUnits(clause *ast.UsesClause) {
	b.importHelpers(clause)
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
	if !bound && b.info.UnitReceiver(object) != "" {
		if v, ok := b.qualifiedClass(site, member, args); ok {
			return v
		}
	}
	if b.info.UnitReceiver(object) == "" || !bound || decl == nil {
		return b.unsupported(site, "")
	}
	return b.call(site, member, args)
}
