package lower

import (
	"fmt"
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
			// The frontend already checked the unreachable source. Only
			// executable paths belong in the control-flow graph.
			return
		}
		b.statement(stmt)
	}
}

func (b *body) statement(stmt ast.Statement) {
	switch s := stmt.(type) {
	case *ast.JavaScriptStatement:
		b.inlineScript(s)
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
		defer b.temporaries()()
		v := b.promiseOperand(s.Expression)
		if b.definition(v.Type).Kind == ir.FunctionType {
			if d := b.definition(v.Type); len(d.Params) == 0 && d.Return == ir.Void {
				b.callback(s.Expression, v, nil)
			}
		}

	case *ast.BlockStatement:
		b.statementBlock(s, nil)
	case *ast.AssignmentStatement:
		b.assign(s)
	default:
		b.declarationOrControl(stmt)
	}
}

func (b *body) statementBlock(s *ast.BlockStatement, stops []token.Position) {
	if !sharedScope(s) {
		defer b.scope()()
	}
	b.sections(s.Statements, stops)
}

func (b *body) declarationOrControl(stmt ast.Statement) {
	switch s := stmt.(type) {
	case *ast.VarDeclStatement:
		b.variables(s)
	case *ast.ConstDecl:
		b.initialize(s.Name.Value, s.Type, s.Value)
	case *ast.ArrayDecl:
		b.aliases[ident.Normalize(s.Name.Value)] = b.resolved(s)
	case *ast.EnumDecl:
		b.aliases[ident.Normalize(s.Name.Value)] = b.resolved(s)
	case *ast.SetDecl:
		b.aliases[ident.Normalize(s.Name.Value)] = b.resolved(s)
	case *ast.HelperDecl:
		b.helperDeclaration(s)
	case *ast.OperatorDecl:
		b.operatorDeclaration(s)
	case *ast.ClassDecl:
		b.classDeclaration(s)
	case *ast.InterfaceDecl:
		b.aliases[ident.Normalize(s.Name.Value)] = b.resolved(s)
	case *ast.RecordDecl:
		b.recordDeclaration(s)
	case *ast.TypeDeclaration:
		// A scalar alias has no runtime representation.
		if !s.IsAlias && !s.IsFunctionPointer {
			b.unsupported(s, "")
			return
		}
		b.aliases[ident.Normalize(s.Name.Value)] = b.resolved(s)
	case *ast.FunctionDecl:
		b.routine(s)
	default:
		b.control(stmt)
	}
}

func (b *body) variables(s *ast.VarDeclStatement) {
	if s.IsExternal && b.browser != nil {
		for _, name := range s.Names {
			b.pageVariable(ir.Invalid, name.Value, s.ExternalName, s.Type, s.Value)
		}
		return
	}
	if s.IsExternal {
		b.unsupported(s, "external variable")
		return
	}
	for _, name := range s.Names {
		b.initialize(name.Value, s.Type, s.Value)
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
	case *ast.WithStatement:
		defer b.scope()()
		for _, decl := range s.Declarations {
			b.variables(decl)
		}
		b.statement(s.Body)
	case *ast.TryStatement:
		b.tryStatement(s)
	case *ast.RaiseStatement:
		defer b.temporaries()()
		b.raise(s)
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
	case *ast.ForInStatement:
		b.forIn(s)
	case *ast.BreakStatement, *ast.ContinueStatement:
		b.loopTransfer(stmt)
	case *ast.ExitStatement:
		b.ret(s.ReturnValue)
	case *ast.ReturnStatement:
		b.ret(s.ReturnValue)
	default:
		b.unsupported(stmt, "")
	}
}

func (b *body) loopTransfer(stmt ast.Statement) {
	if b.loop == nil {
		b.unsupported(stmt, "")
		return
	}
	if !b.leave(b.loop.cleanup) {
		return
	}
	if _, ok := stmt.(*ast.BreakStatement); ok {
		b.jump(&b.loop.done, "loop.exit")
	} else {
		b.jump(&b.loop.next, "loop.next")
	}
}

var compound = map[token.TokenType]ir.Op{
	token.PLUS_ASSIGN: ir.OpAdd, token.MINUS_ASSIGN: ir.OpSub, token.TIMES_ASSIGN: ir.OpMul, token.DIVIDE_ASSIGN: ir.OpCheckedDiv,
}

func (b *body) assign(s *ast.AssignmentStatement) {
	defer b.temporaries()()
	if b.pageAssign(s) || b.helperAssign(s) || b.compoundMethod(s) || b.propertyAssign(s) {
		return
	}
	if m, ok := s.Target.(*ast.MemberAccessExpression); ok && b.isFormatSettings(m.Object) {
		b.intrinsicCall(m.Member, "formatsettings.set"+ident.Normalize(m.Member.Value), ir.Void, b.expr(s.Value))
		return
	}
	if idx, ok := s.Target.(*ast.IndexExpression); ok && b.resolved(idx.Left) == ir.String {
		b.writeStringIndex(s, idx)
		return
	}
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
		v = b.assignmentValue(s, addr, t)
	} else {
		b.unsupported(s, "compound assignment")
		return
	}
	b.write(addr, b.convert(s, v, t))
}

func (b *body) assignmentValue(s *ast.AssignmentStatement, addr *ir.Value, t ir.Type) *ir.Value {
	if _, variable := s.Target.(*ast.Identifier); !variable || t != ir.Variant {
		return b.assignedValue(s.Value, t)
	}
	// A scalar produced by inference or compound assignment keeps
	// its binding on reassignment. Typed aggregate slots box anew.
	next := b.contextualValue(s.Value, t)
	old := b.emit.Emit(ir.OpLoad, t, addr)
	return b.intrinsicCall(s, "variant.assign", t, old, next)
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
	defer b.temporaries()()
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

type loop struct {
	next, done *ir.Block
	cleanup    *cleanup
}

func (b *body) loopBody(stmt ast.Statement, l *loop) {
	outer := b.loop
	l.cleanup = b.cleanup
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
	l := &loop{cleanup: b.cleanup}
	outer := b.loop
	b.loop = l
	done := b.scope()
	b.statement(s.Body)
	done()
	b.loop = outer
	b.jump(&l.next, "loop.next")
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
	t := start.Type
	start = b.asOrdinal(s.Start, start)
	limit := b.ordinalStep(s.EndValue)
	if start.Type != ir.Int || limit.Type != ir.Int {
		b.unsupported(s, "non-integer for loop")
		return
	}
	stride := b.loopStep(s, s.Step)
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
	b.emit.Effect(ir.OpStore, addr, b.convert(s, index.Result, t))
	b.loopBody(s.Body, l)
	if l.next != nil {
		b.enter(l.next)
		b.advance(head, l.done, index, limit, compare, stride)
	}
	b.enter(l.done)
}

// Keep constant strides folded, including the overflow guard at the latch.
type loopStride struct {
	dynamic  *ir.Value
	constant int64
}

func (b *body) loopStep(site ast.Node, expr ast.Expression) loopStride {
	if expr == nil {
		return loopStride{constant: 1}
	}
	if literal, ok := expr.(*ast.IntegerLiteral); ok && literal.Value > 0 {
		return loopStride{constant: literal.Value}
	}
	step := b.ordinalStep(expr)
	if step.Type != ir.Int {
		return loopStride{dynamic: b.unsupported(expr, "loop step type")}
	}
	if b.browserRelease() {
		return loopStride{dynamic: step}
	}
	valid, invalid := b.fn.AddBlock("step.valid"), b.fn.AddBlock("step.invalid")
	b.emit.Branch(b.emit.Emit(ir.OpGt, ir.Bool, step, b.zero(ir.Int)), valid, invalid)
	b.enter(invalid)
	text := b.intrinsicCall(site, "inttostr", ir.String, step)
	msg := b.emit.Emit(ir.OpAdd, ir.String, b.emit.Const(ir.String, "FOR loop STEP should be strictly positive: "), text)
	suffix := fmt.Sprintf(" [line: %d, column: %d]", site.Pos().Line, site.Pos().Column)
	msg = b.emit.Emit(ir.OpAdd, ir.String, msg, b.emit.Const(ir.String, suffix))
	b.emit.Throw(b.intrinsicCall(site, "exception.create", ir.Exception, b.emit.Const(ir.String, "Exception"), msg))
	b.enter(valid)
	return loopStride{dynamic: step}
}

// Check the arithmetic bound before stepping and the inclusive source
// bound afterwards. Neither i+step nor i-step can wrap at an int64 limit.
func (b *body) advance(head, done *ir.Block, index *ir.Phi, limit *ir.Value, compare ir.Op, stride loopStride) {
	update, check, edge := ir.OpAdd, ir.OpSub, int64(math.MaxInt64)
	if compare == ir.OpGe {
		update, check, edge = ir.OpSub, ir.OpAdd, math.MinInt64
	}
	var bound *ir.Value
	switch {
	case stride.dynamic != nil:
		bound = b.emit.Emit(check, ir.Int, b.emit.Const(ir.Int, edge), stride.dynamic)
	case check == ir.OpSub:
		bound = b.emit.Const(ir.Int, edge-stride.constant)
	default:
		bound = b.emit.Const(ir.Int, edge+stride.constant)
	}
	step := b.fn.AddBlock("for.step")
	safe := b.emit.Emit(compare, ir.Bool, index.Result, bound)
	b.emit.Branch(safe, step, done)
	b.enter(step)
	increment := stride.dynamic
	if increment == nil {
		increment = b.emit.Const(ir.Int, stride.constant)
	}
	next := b.emit.Emit(update, ir.Int, index.Result, increment)
	index.AddInput(step, next)
	b.emit.Branch(b.emit.Emit(compare, ir.Bool, next, limit), head, done)
}
