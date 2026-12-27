package lower

import (
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Key the implementation by the selected signature. A later declaration
// with the same spelling must not change previously bound operators.
func (b *body) operatorDeclaration(d *ast.OperatorDecl) {
	if d.BindingHelper != nil {
		b.helperOperatorDecl(d)
		return
	}
	binding, ok := b.info.GetOverload(d)
	if !ok || binding.Signature == nil || d.Binding == nil {
		b.unsupported(d, "operator declaration")
		return
	}
	target := binding.Declaration
	if target == nil {
		if candidates := b.names[ident.Normalize(d.Binding.Value)]; len(candidates) == 1 {
			target = candidates[0]
		}
	}
	if b.routines[target] == nil {
		b.unsupported(d, "operator routine")
		return
	}
	b.operatorTargets[binding.Signature] = target
}
func (b *body) operatorCall(e *ast.BinaryExpression) (*ir.Value, bool) {
	binding, ok := b.info.GetOverload(e)
	if !ok {
		return nil, false
	}
	if target := b.operatorTargets[binding.Signature]; target != nil {
		return b.direct(e, target, []ast.Expression{e.Left, e.Right}), true
	}
	if m := b.owners[binding.Declaration]; m != nil {
		if ident.Equal(e.Operator, "in") && len(m.fn.Params) == 2 {
			// Preserve left-to-right evaluation even though the receiver is last.
			left := b.savedOperand(b.assignedValue(e.Left, m.fn.Params[1].Type), e.Right)
			receiver := b.methodReceiver(e, b.expr(e.Right), m)
			return b.dispatchMethod(e, m, []*ir.Value{receiver, left}, true), true
		}
		return b.methodCall(e, e, b.expr(e.Left), m, []ast.Expression{e.Right}, true), true
	}
	return b.unsupported(e, "operator binding"), true
}
func (b *body) compoundMethod(s *ast.AssignmentStatement) bool {
	binding, ok := b.info.GetOverload(s)
	if !ok {
		return false
	}
	if _, class := binding.Owner.(*types.ClassType); !class {
		return false
	}
	m := b.owners[binding.Declaration]
	if m == nil {
		b.unsupported(s, "compound operator binding")
		return true
	}
	b.methodCall(s.Target, s, b.expr(s.Target), m, []ast.Expression{s.Value}, true)
	return true
}
