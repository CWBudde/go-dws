package lower

import (
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

func (b *body) expr(expr ast.Expression) *ir.Value {
	if b.err != nil {
		return &ir.Value{}
	}
	switch e := expr.(type) {
	case *ast.IntegerLiteral:
		return b.emit.Const(ir.Int, e.Value)
	case *ast.FloatLiteral:
		return b.emit.Const(ir.Float, e.Value)
	case *ast.BooleanLiteral:
		return b.emit.Const(ir.Bool, e.Value)
	case *ast.StringLiteral:
		return b.emit.Const(ir.String, e.Value)
	case *ast.CharLiteral:
		return b.emit.Const(ir.String, string(e.Value))
	case *ast.GroupedExpression:
		return b.expr(e.Expression)
	case *ast.Identifier:
		return b.identifier(e)
	case *ast.BinaryExpression:
		return b.binary(e)
	case *ast.UnaryExpression:
		return b.unary(e)
	case *ast.IfExpression:
		return b.choice(e)
	}
	return b.callOrMember(expr)
}

func (b *body) callOrMember(expr ast.Expression) *ir.Value {
	switch e := expr.(type) {
	case *ast.CallExpression:
		if id, ok := e.Function.(*ast.Identifier); ok {
			return b.call(e, id, e.Arguments)
		}
		if member, ok := e.Function.(*ast.MemberAccessExpression); ok {
			return b.unitCall(e, member.Object, member.Member, e.Arguments)
		}
	case *ast.MethodCallExpression:
		if b.info.UnitReceiver(e.Object) != "" {
			return b.unitCall(e, e.Object, e.Method, e.Arguments)
		}
		return b.stringMethod(e)
	case *ast.MemberAccessExpression:
		if s, ok := b.unitStorage(e); ok {
			return b.emit.Emit(ir.OpLoad, s.typ, b.addr(s))
		}
		return b.unitCall(e, e.Object, e.Member, nil)
	}
	return b.unsupported(expr, "")
}

func (b *body) identifier(e *ast.Identifier) *ir.Value {
	if s, ok := b.lookup(e); ok {
		return b.emit.Emit(ir.OpLoad, s.typ, b.addr(s))
	}
	return b.call(e, e, nil)
}

func (b *body) stringMethod(e *ast.MethodCallExpression) *ir.Value {
	if !ident.Equal(e.Method.Value, "Copy") || b.resolved(e.Object) != ir.String {
		return b.unsupported(e, "")
	}
	// String.Copy clamps an index below one. Keep the receiver explicit
	// and distinguish this operation from the global Copy intrinsic.
	actual := []*ir.Value{b.expr(e.Object)}
	for _, arg := range e.Arguments {
		v := b.expr(arg)
		if v.Type != ir.Int {
			return b.unsupported(e, "string copy index")
		}
		actual = append(actual, v)
	}
	return b.callIntrinsic(e, "string.copy", actual)
}

func (b *body) convert(node ast.Node, v *ir.Value, to ir.Type) *ir.Value {
	from := v.Type
	switch {
	case from == ir.Void || to == ir.Void:
		return b.unsupported(node, "void conversion")
	case from == ir.Float && to == ir.Bool:
		return b.emit.Emit(ir.OpNe, ir.Bool, v, b.zero(ir.Float))
	case from == to:
		return v
	case from == ir.Variant || to == ir.Variant,
		from == ir.Int && (to == ir.Float || to == ir.Bool),
		to == ir.Int && (from == ir.Float || from == ir.Bool):
		return b.emit.EmitAt(node.Pos(), ir.OpConvert, to, v)
	}
	return b.unsupported(node, "scalar conversion")
}

func (b *body) unary(e *ast.UnaryExpression) *ir.Value {
	v := b.expr(e.Right)
	switch ident.Normalize(e.Operator) {
	case "+":
		if numeric(v.Type) {
			return v
		}
	case "-":
		if numeric(v.Type) {
			return b.emit.Emit(ir.OpNeg, v.Type, v)
		}
	case "not":
		if v.Type == ir.Bool || v.Type == ir.Int {
			return b.emit.Emit(ir.OpNot, v.Type, v)
		}
	}
	return b.unsupported(e, "unary operator")
}

var operators = map[string]ir.Op{
	"+": ir.OpAdd, "-": ir.OpSub, "*": ir.OpMul, "/": ir.OpDiv, "div": ir.OpIntDiv, "mod": ir.OpMod,
	"and": ir.OpAnd, "or": ir.OpOr, "xor": ir.OpXor, "shl": ir.OpShl, "shr": ir.OpShr,
	"=": ir.OpEq, "<>": ir.OpNe, "<": ir.OpLt, "<=": ir.OpLe, ">": ir.OpGt, ">=": ir.OpGe,
}

func numeric(t ir.Type) bool { return t == ir.Int || t == ir.Float }

func (b *body) binary(e *ast.BinaryExpression) *ir.Value {
	name := ident.Normalize(e.Operator)
	x := b.expr(e.Left)
	switch name {
	case "in":
		return b.membership(e, x)
	case "??":
		if x.Type != ir.String && !numeric(x.Type) && x.Type != ir.Bool {
			return b.unsupported(e, "coalesce operand type")
		}
		skip := b.emit.Emit(ir.OpNe, ir.Bool, x, b.zero(x.Type))
		return b.shortCircuit(skip, b.convert(e, x, b.resolved(e)), e.Right)
	case "implies":
		if x.Type != ir.Bool {
			return b.unsupported(e, "implication operand type")
		}
		inverse := b.emit.Emit(ir.OpNot, ir.Bool, x)
		return b.shortCircuit(inverse, inverse, e.Right)
	}
	op, ok := operators[name]
	if !ok {
		return b.unsupported(e, "binary operator")
	}
	if x.Type == ir.Bool && op == ir.OpAnd {
		return b.shortCircuit(b.emit.Emit(ir.OpNot, ir.Bool, x), x, e.Right)
	}
	if x.Type == ir.Bool && op == ir.OpOr {
		return b.shortCircuit(x, x, e.Right)
	}
	return b.operation(e, op, x, b.expr(e.Right))
}

func (b *body) operation(node ast.Node, op ir.Op, x, y *ir.Value) *ir.Value {
	if numeric(x.Type) && numeric(y.Type) && (x.Type != y.Type || op == ir.OpDiv) {
		x = b.convert(node, x, ir.Float)
		y = b.convert(node, y, ir.Float)
	}
	result := b.module.BinaryResult(op, x.Type)
	if x.Type != y.Type || result == ir.Invalid {
		return b.unsupported(node, "operator operand types")
	}
	return b.emit.EmitAt(node.Pos(), op, result, x, y)
}

func (b *body) shortCircuit(skip, x *ir.Value, right ast.Expression) *ir.Value {
	rhs, join := b.fn.AddBlock("rhs"), b.fn.AddBlock("logic.end")
	first := ir.Input{From: b.block, Value: x}
	b.emit.Branch(skip, join, rhs)
	b.enter(rhs)
	y := b.convert(right, b.expr(right), x.Type)
	last := ir.Input{From: b.block, Value: y}
	b.emit.Jump(join)
	b.enter(join)
	return b.emit.Phi(x.Type, first, last).Result
}

func (b *body) choice(e *ast.IfExpression) *ir.Value {
	t := b.resolved(e)
	if t == ir.Void {
		return b.unsupported(e, "void conditional")
	}
	cond := b.condition(e.Condition)
	yes, no, join := b.fn.AddBlock("then"), b.fn.AddBlock("else"), b.fn.AddBlock("choice.end")
	b.emit.Branch(cond, yes, no)
	arm := func(block *ir.Block, expr ast.Expression) ir.Input {
		b.enter(block)
		var v *ir.Value
		if expr == nil {
			v = b.zero(t)
		} else {
			v = b.convert(expr, b.expr(expr), t)
		}
		b.emit.Jump(join)
		return ir.Input{From: b.block, Value: v}
	}
	left, right := arm(yes, e.Consequence), arm(no, e.Alternative)
	b.enter(join)
	return b.emit.Phi(t, left, right).Result
}
