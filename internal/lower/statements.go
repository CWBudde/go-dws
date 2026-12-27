package lower

import (
	"math"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

func (b *body) statements(stmts []ast.Statement) {
	for _, stmt := range stmts {
		if b.err != nil {
			return
		}
		if b.block.Term != nil {
			b.unsupported(stmt, "statement after unconditional transfer")
			return
		}
		b.statement(stmt)
	}
}

func (b *body) statement(stmt ast.Statement) {
	switch s := stmt.(type) {
	case nil, *ast.EmptyStatement:
		return
	case *ast.UsesClause:
		b.useUnits(s)
	case *ast.UnitDeclaration:
		b.unitDeclarations(s)
		if s.InitSection != nil {
			b.statements(s.InitSection.Statements)
		}
	case *ast.ExpressionStatement:
		b.expr(s.Expression)
	case *ast.BlockStatement:
		if !sharedScope(s) {
			defer b.scope()()
		}
		b.statements(s.Statements)
	case *ast.VarDeclStatement:
		b.variables(s)
	case *ast.ConstDecl:
		b.declare(s.Name.Value, b.initial(s.Type, s.Value))
	case *ast.TypeDeclaration:
		// A scalar alias has no runtime representation.
		if !s.IsAlias {
			b.unsupported(s, "")
			return
		}
		b.aliases[ident.Normalize(s.Name.Value)] = b.resolved(s)
	case *ast.FunctionDecl:
		b.routine(s)
	case *ast.AssignmentStatement:
		b.assign(s)
	default:
		b.control(stmt)
	}
}

func (b *body) variables(s *ast.VarDeclStatement) {
	if s.IsExternal {
		b.unsupported(s, "external variable")
		return
	}
	for _, name := range s.Names {
		b.declare(name.Value, b.initial(s.Type, s.Value))
	}
}

func sharedScope(s *ast.BlockStatement) bool {
	switch s.Token.Type {
	case token.VAR, token.CONST, token.RESOURCESTRING, token.TYPE:
		return true
	}
	return s.SharesEnclosingScope
}

func (b *body) control(stmt ast.Statement) {
	switch s := stmt.(type) {
	case *ast.CaseStatement:
		b.caseStatement(s)
	case *ast.IfStatement:
		b.ifStatement(s)
	case *ast.WhileStatement:
		b.whileStatement(s)
	case *ast.RepeatStatement:
		b.repeatStatement(s)
	case *ast.ForStatement:
		b.forStatement(s)
	case *ast.BreakStatement:
		if b.loop == nil {
			b.unsupported(s, "")
			return
		}
		b.jump(&b.loop.done, "loop.exit")
	case *ast.ContinueStatement:
		if b.loop == nil {
			b.unsupported(s, "")
			return
		}
		b.jump(&b.loop.next, "loop.next")
	case *ast.ExitStatement:
		b.ret(s.ReturnValue)
	case *ast.ReturnStatement:
		b.ret(s.ReturnValue)
	default:
		b.unsupported(stmt, "")
	}
}

var compound = map[token.TokenType]ir.Op{
	token.PLUS_ASSIGN: ir.OpAdd, token.MINUS_ASSIGN: ir.OpSub, token.TIMES_ASSIGN: ir.OpMul, token.DIVIDE_ASSIGN: ir.OpCheckedDiv,
}

func (b *body) assign(s *ast.AssignmentStatement) {
	addr, t := b.target(s.Target)
	var v *ir.Value
	if op, ok := compound[s.Operator]; ok {
		old := b.emit.Emit(ir.OpLoad, t, addr)
		right := b.expr(s.Value)
		if op == ir.OpCheckedDiv && t == ir.Int && right.Type == ir.Int {
			op = ir.OpIntDiv
		}
		v = b.operation(s, op, old, right)
	} else if s.Operator == token.ASSIGN || s.Operator == 0 {
		v = b.expr(s.Value)
	} else {
		b.unsupported(s, "compound assignment")
		return
	}
	b.emit.Effect(ir.OpStore, addr, b.convert(s, v, t))
}

// Allocate joins and loop latches only when a predecessor reaches them.
// An arm ending with Exit, Break or Continue has no fallthrough edge.
func (b *body) jump(target **ir.Block, name string) {
	if b.block.Term != nil {
		return
	}
	if *target == nil {
		*target = b.fn.AddBlock(name)
	}
	b.emit.Jump(*target)
}

func (b *body) condition(expr ast.Expression) *ir.Value {
	v := b.expr(expr)
	if v.Type == ir.Variant {
		// In a condition any nonempty string is true. An explicit Boolean
		// cast instead parses a small set of true spellings.
		args := []*ir.Value{v}
		return b.invoke(expr, b.intrinsic("variant.truthy", ir.Bool, args), args)
	}
	return b.convert(expr, v, ir.Bool)
}

// An unscoped declaration in a conditional arm can be read after the
// join, even along paths that skipped its initializer. Until such storage
// can be hoisted, reject the declaration before it escapes the branch.
func (b *body) branch(stmt ast.Statement) {
	switch s := stmt.(type) {
	case *ast.VarDeclStatement, *ast.ConstDecl, *ast.TypeDeclaration:
		b.unsupported(stmt, "conditional declaration")
		return
	case *ast.BlockStatement:
		if sharedScope(s) {
			for _, nested := range s.Statements {
				if b.err != nil || b.block.Term != nil {
					return
				}
				b.branch(nested)
			}
			return
		}
	}
	b.statement(stmt)
}

func (b *body) ifStatement(s *ast.IfStatement) {
	cond := b.condition(s.Condition)
	yes, no := b.fn.AddBlock("then"), b.fn.AddBlock("else")
	b.emit.Branch(cond, yes, no)
	var join *ir.Block
	b.enter(yes)
	b.branch(s.Consequence)
	b.jump(&join, "if.end")
	b.enter(no)
	b.branch(s.Alternative)
	b.jump(&join, "if.end")
	if join != nil {
		b.enter(join)
	}
}

type loop struct{ next, done *ir.Block }

func (b *body) loopBody(stmt ast.Statement, l *loop) {
	outer := b.loop
	b.loop = l
	b.branch(stmt)
	b.loop = outer
	b.jump(&l.next, "loop.next")
}

func (b *body) whileStatement(s *ast.WhileStatement) {
	l := &loop{next: b.fn.AddBlock("while.test"), done: b.fn.AddBlock("loop.exit")}
	work := b.fn.AddBlock("while.body")
	b.emit.Jump(l.next)
	b.enter(l.next)
	cond := b.condition(s.Condition)
	b.emit.Branch(cond, work, l.done)
	b.enter(work)
	b.loopBody(s.Body, l)
	b.enter(l.done)
}

func (b *body) repeatStatement(s *ast.RepeatStatement) {
	work := b.fn.AddBlock("repeat.body")
	b.emit.Jump(work)
	b.enter(work)
	l := new(loop)
	b.loopBody(s.Body, l)
	if l.next != nil {
		b.enter(l.next)
		if l.done == nil {
			l.done = b.fn.AddBlock("loop.exit")
		}
		cond := b.condition(s.Condition)
		b.emit.Branch(cond, l.done, work)
	}
	if l.done != nil {
		b.enter(l.done)
	}
}

func (b *body) forStatement(s *ast.ForStatement) {
	defer b.scope()()
	// Both forms bind a loop-local index before evaluating the limit.
	start := b.expr(s.Start)
	addr := b.declare(s.Variable.Value, start)
	limit := b.expr(s.EndValue)
	if start.Type != ir.Int || limit.Type != ir.Int {
		b.unsupported(s, "non-integer for loop")
		return
	}
	stride := int64(1)
	if s.Step != nil {
		lit, ok := s.Step.(*ast.IntegerLiteral)
		if !ok || lit.Value <= 0 {
			b.unsupported(s.Step, "dynamic for step")
			return
		}
		stride = lit.Value
	}
	compare := ir.OpLe
	if s.Direction == ast.ForDownto {
		compare = ir.OpGe
	}
	l := &loop{done: b.fn.AddBlock("loop.exit")}
	head := b.fn.AddBlock("for.body")
	first := ir.Input{From: b.block, Value: start}
	b.emit.Branch(b.emit.Emit(compare, ir.Bool, start, limit), head, l.done)
	b.enter(head)
	index := b.emit.Phi(ir.Int, first)
	b.emit.Effect(ir.OpStore, addr, index.Result)
	b.loopBody(s.Body, l)
	if l.next != nil {
		b.enter(l.next)
		b.advance(head, l.done, index, limit, compare, stride)
	}
	b.enter(l.done)
}

// Check the arithmetic bound before stepping and the inclusive source
// bound afterwards. Neither i+step nor i-step can wrap at an int64 limit.
func (b *body) advance(head, done *ir.Block, index *ir.Phi, limit *ir.Value, compare ir.Op, stride int64) {
	update, bound := ir.OpAdd, math.MaxInt64-stride
	if compare == ir.OpGe {
		update, bound = ir.OpSub, math.MinInt64+stride
	}
	step := b.fn.AddBlock("for.step")
	safe := b.emit.Emit(compare, ir.Bool, index.Result, b.emit.Const(ir.Int, bound))
	b.emit.Branch(safe, step, done)
	b.enter(step)
	next := b.emit.Emit(update, ir.Int, index.Result, b.emit.Const(ir.Int, stride))
	index.AddInput(step, next)
	b.emit.Branch(b.emit.Emit(compare, ir.Bool, next, limit), head, done)
}
