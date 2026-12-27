package lower

import (
	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// cleanup retains the lexical state outside a protected block. A transfer
// through finally must see those bindings, even from a nested shadowing scope.
type cleanup struct {
	temporary         *ir.Value
	previousException *ir.Value
	slot              *ir.Value
	parent            *cleanup
	outer             *ir.Region
	block             *ast.BlockStatement
	vars              map[string]storage
	aliases           map[string]ir.Type
	loop              *loop
	caught            *ir.Value
}

// leave emits normal cleanup on Exit, Break and Continue. A transfer from
// cleanup itself supersedes the pending transfer. Exceptional exits unwind
// through the region's handler instead.
func (b *body) leave(stop *cleanup) bool {
	if b.cleanup == stop {
		return true
	}
	saved := *b
	defer func() {
		saved.block, saved.emit = b.block, b.emit
		*b = saved
	}()
	for b.cleanup != stop {
		c := b.cleanup
		b.region, b.cleanup, b.loop, b.caught = c.outer, c.parent, c.loop, c.caught
		b.vars, b.aliases = c.vars, c.aliases
		next := b.fn.AddBlock("finally.transfer")
		b.emit.Jump(next)
		b.enter(next)
		if c.previousException != nil {
			b.emit.Effect(ir.OpStore, b.exceptionSlot(), c.previousException)
			continue
		}
		if c.slot != nil || c.temporary != nil {
			if c.temporary != nil || c.slot != b.result {
				b.releaseReference(c)
			}
			continue
		}
		b.statement(c.block)
		if b.block.Term != nil || b.err != nil {
			return false
		}
	}
	return true
}

func (b *body) tryStatement(s *ast.TryStatement) {
	if s.FinallyClause == nil {
		b.tryExcept(s)
		return
	}
	c := &cleanup{block: s.FinallyClause.Block, parent: b.cleanup, outer: b.region, loop: b.loop, caught: b.caught, vars: b.vars, aliases: b.aliases}
	handler := b.fn.AddBlock("finally.unwind")
	b.region = b.fn.AddRegion(ir.Finally, handler, c.outer)
	b.cleanup = c
	start := b.fn.AddBlock("try")
	b.emit.Jump(start)
	b.enter(start)
	b.tryExcept(s)
	b.region, b.cleanup = c.outer, c.parent
	var join *ir.Block
	if b.block.Term == nil {
		normal := b.fn.AddBlock("finally.normal")
		b.emit.Jump(normal)
		b.enter(normal)
		b.statement(c.block)
		b.jump(&join, "finally.end")
	}
	b.enter(handler)
	pending := b.emit.Emit(ir.OpException, ir.Exception)
	restore := b.exceptionScope(pending)
	b.statement(c.block)
	restore()
	if b.block.Term == nil {
		b.emit.Throw(pending)
	}
	if join != nil {
		b.enter(join)
	}
}

func (b *body) tryExcept(s *ast.TryStatement) {
	clause := s.ExceptClause
	if clause == nil {
		b.statement(s.TryBlock)
		return
	}
	outer := b.region
	handler := b.fn.AddBlock("except")
	b.region = b.fn.AddRegion(ir.Catch, handler, outer)
	start := b.fn.AddBlock("try")
	b.emit.Jump(start)
	b.enter(start)
	b.statement(s.TryBlock)
	b.region = outer
	var join *ir.Block
	b.jump(&join, "except.end")
	b.enter(handler)
	previous := b.caught
	b.caught = b.emit.Emit(ir.OpException, ir.Exception)
	if b.activeException == nil {
		b.handleException(clause, &join)
	} else {
		restore := b.exceptionScope(b.caught)
		var handled *ir.Block
		b.handleException(clause, &handled)
		if handled != nil {
			b.enter(handled)
		}
		restore()
		b.jump(&join, "except.end")
	}
	b.caught = previous
	if join != nil {
		b.enter(join)
	}
}

func (b *body) handleException(clause *ast.ExceptClause, join **ir.Block) {
	for _, h := range clause.Handlers {
		b.catchHandler(h, join)
	}
	if clause.ElseBlock != nil || len(clause.Handlers) == 0 {
		if clause.ElseBlock != nil {
			b.statement(clause.ElseBlock)
		}
		b.jump(join, "except.end")
	} else {
		b.emit.Throw(b.caught)
	}
}

func (b *body) catchHandler(h *ast.ExceptionHandler, join **ir.Block) {
	match := b.emit.Const(ir.Bool, true)
	if h.ExceptionType != nil {
		class, ok := types.GetUnderlyingType(b.info.GetResolvedType(h.ExceptionType)).(*types.ClassType)
		if !ok {
			b.unsupported(h, "exception handler type")
			return
		}
		// Each unit has its own analyzer and built-in type declarations.
		// Only script-defined classes require nominal identity.
		if b.exceptionType(class) {
			name := b.emit.Const(ir.String, ident.Normalize(class.Name))
			match = b.intrinsicCall(h, "exception.is", ir.Bool, b.caught, name)
		} else {
			ref := b.emit.Emit(ir.OpClassRef, b.classRef(b.classType(h, class)))
			match = b.intrinsicCall(h, "exception.is", ir.Bool, ref, b.caught)
		}
	}
	yes, no := b.fn.AddBlock("catch"), b.fn.AddBlock("catch.next")
	b.emit.Branch(match, yes, no)
	b.enter(yes)
	restore := b.scope()
	if h.Variable != nil {
		b.declare(h.Variable.Value, b.caught)
	}
	b.statement(h.Statement)
	restore()
	b.jump(join, "except.end")
	b.enter(no)
}

func (b *body) raise(s *ast.RaiseStatement) {
	ex := b.caught
	if s.Exception != nil {
		ex = b.expr(s.Exception)
	}
	if ex == nil || ex.Type != ir.Exception {
		b.unsupported(s, "exception value")
		return
	}
	if _, created := s.Exception.(*ast.NewExpression); s.Exception != nil && !created {
		args := []*ir.Value{ex}
		ex = b.emit.CallAt(s.ValidationPos, b.intrinsic("exception.raised", ir.Exception, args), args...)
	}
	b.emit.Throw(ex)
}

func (b *body) newException(e *ast.NewExpression) *ir.Value {
	if v, ok := b.helperConstructor(e); ok {
		return v
	}
	if t, ok := b.info.GetResolvedType(e).(*types.RecordType); ok {
		owner := b.recordType(e, t)
		if m := b.findMethod(e, owner, "create"); m != nil {
			return b.methodCall(e, e, b.temporary(b.zero(owner)), m, e.Arguments, false)
		}
	}
	class, ok := b.info.GetResolvedType(e).(*types.ClassType)
	if !ok {
		return b.construct(e, b.resolved(e), "create", e.Arguments)
	}
	for t := class; t != nil; t = t.Parent {
		if ident.Equal(t.Name, "Exception") && len(e.Arguments) <= 1 {
			message := b.zero(ir.String)
			if len(e.Arguments) == 1 {
				message = b.expr(e.Arguments[0])
			}
			pos := e.ConstructorNamePos()
			var kind *ir.Value
			if b.exceptionType(class) {
				kind = b.emit.Const(ir.String, class.Name)
			} else {
				kind = b.emit.Emit(ir.OpClassRef, b.classRef(b.classType(e, class)))
			}
			args := []*ir.Value{kind, message}
			return b.emit.CallAt(pos, b.intrinsic("exception.create", ir.Exception, args), args...)
		}
	}
	return b.construct(e, b.resolved(e), "create", e.Arguments)
}

// Values of the runtime Exception class travel in the same representation as
// the current handler value. User-defined subclasses keep nominal metadata.
func (p *program) exceptionType(t *types.ClassType) bool {
	if t == nil {
		return false
	}
	switch ident.Normalize(t.Name) {
	case "exception", "edelphi", "ehost", "econverterror", "erangeerror", "edivbyzero", "eassertionfailed", "einvalidop":
		return true
	}
	return false
}

// A leading nil has no representation until the other operand is known.
func (b *body) nilExceptionComparison(e *ast.BinaryExpression) (*ir.Value, bool) {
	if _, ok := e.Left.(*ast.NilLiteral); !ok {
		return nil, false
	}
	op := operators[e.Operator]
	t, ok := types.GetUnderlyingType(b.info.GetResolvedType(e.Right)).(*types.ClassType)
	if (op != ir.OpEq && op != ir.OpNe) || !ok || !b.exceptionType(t) {
		return nil, false
	}
	return b.operation(e, op, b.zero(ir.Exception), b.expr(e.Right)), true
}

// ExceptObject has dynamic scope and may be read from a routine called by a
// handler. Reserve a module-local slot only for programs that can observe it.
func (p *program) prepareExceptions(result *frontend.Result) {
	inspect := func(root ast.Node) {
		ast.Inspect(root, func(n ast.Node) bool {
			if id, ok := n.(*ast.Identifier); ok && ident.Equal(id.Value, "ExceptObject") && p.activeException == nil {
				p.activeException = p.module.AddGlobal("$exception", ir.Exception)
			}
			return p.activeException == nil
		})
	}
	inspect(result.Program)
	if result.UnitRegistry != nil && p.activeException == nil {
		for _, name := range result.UnitRegistry.ListUnits() {
			if unit, ok := result.UnitRegistry.GetUnit(name); ok && unit.Declaration != nil {
				inspect(unit.Declaration)
			}
		}
	}
}

func (b *body) exceptionSlot() *ir.Value {
	return b.emit.Global(b.activeException, b.address(ir.Exception))
}

// The current exception must survive nested calls and nested handlers.
// Reuse the normal transfer cleanup for Exit, Break and Continue, and an
// unwind handler to restore the previous object on exceptional exits.
func (b *body) exceptionScope(ex *ir.Value) func() {
	if b.activeException == nil {
		return func() {}
	}
	restore := b.scope()
	addr := b.exceptionSlot()
	previous := b.emit.Emit(ir.OpLoad, ir.Exception, addr)
	b.emit.Effect(ir.OpStore, addr, ex)
	handler := b.fn.AddBlock("except.restore")
	start := b.fn.AddBlock("except.scope")
	b.emit.Jump(start)
	b.enter(handler)
	thrown := b.emit.Emit(ir.OpException, ir.Exception)
	b.emit.Effect(ir.OpStore, addr, previous)
	b.emit.Throw(thrown)
	b.cleanup = &cleanup{previousException: previous, parent: b.cleanup, outer: b.region, vars: b.vars, aliases: b.aliases, loop: b.loop, caught: b.caught}
	b.region = b.fn.AddRegion(ir.Finally, handler, b.region)
	b.enter(start)
	return restore
}
