package lower

import (
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// Case and bracket membership evaluate the selector once, then test labels
// from left to right, including both endpoints of a reached range.
func (b *body) match(selector *ir.Value, labels []ast.Expression, hit *ir.Block) {
	for _, label := range labels {
		// A hit can leave before later labels are evaluated. Release each
		// label's temporaries on its own path, before branching.
		done := b.temporaries()
		var test *ir.Value
		if r, ok := label.(*ast.RangeExpression); ok {
			low, high := b.expr(r.Start), b.expr(r.RangeEnd)
			ge := b.operation(r, ir.OpGe, selector, low)
			le := b.operation(r, ir.OpLe, selector, high)
			test = b.emit.Emit(ir.OpAnd, ir.Bool, ge, le)
		} else {
			test = b.operation(label, ir.OpEq, selector, b.expr(label))
		}
		done()
		miss := b.fn.AddBlock("next.label")
		b.emit.Branch(test, hit, miss)
		b.enter(miss)
	}
}

func (b *body) caseStatement(s *ast.CaseStatement) {
	defer b.temporaries()()
	selector := b.expr(s.Expression)
	var join *ir.Block
	for _, arm := range s.Cases {
		if len(arm.Values) == 0 {
			b.unsupported(s, "empty case label")
			return
		}
		hit := b.fn.AddBlock("case")
		b.match(selector, arm.Values, hit)
		miss := b.block
		b.enter(hit)
		b.branch(arm.Statement)
		b.jump(&join, "case.end")
		b.enter(miss)
	}
	b.branch(s.Else)
	b.jump(&join, "case.end")
	if join != nil {
		b.enter(join)
	}
}

func (b *body) membership(e *ast.BinaryExpression, selector *ir.Value) *ir.Value {
	labels, _, ok := ast.BracketElements(e.Right)
	if !ok {
		x := b.expr(e.Right)
		if x.Type == ir.String && selector.Type == ir.String {
			return b.intrinsicCall(e, "strcontains", ir.Bool, x, selector)
		}
		switch d := b.definition(x.Type); d.Kind {
		case ir.SetType:
			return b.intrinsicCall(e, "set.contains", ir.Bool, x, b.convert(e.Left, selector, d.Elem))
		case ir.MapType:
			return b.intrinsicCall(e, "map.contains", ir.Bool, x, b.convert(e.Left, selector, d.Key))
		}
		if d := b.definition(x.Type); d.Kind == ir.ArrayType {
			return b.intrinsicCall(e, "array.contains", ir.Bool, x, b.convert(e.Left, selector, d.Elem))
		}
		return b.unsupported(e, "membership container")
	}
	if len(labels) == 0 {
		return b.emit.Const(ir.Bool, false)
	}
	hit, join := b.fn.AddBlock("match"), b.fn.AddBlock("in.end")
	b.match(selector, labels, hit)
	no := ir.Input{From: b.block, Value: b.emit.Const(ir.Bool, false)}
	b.emit.Jump(join)
	b.enter(hit)
	yes := ir.Input{From: hit, Value: b.emit.Const(ir.Bool, true)}
	b.emit.Jump(join)
	b.enter(join)
	return b.emit.Phi(ir.Bool, yes, no).Result
}
