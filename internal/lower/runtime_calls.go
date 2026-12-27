package lower

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func (b *body) runtimeCall(site ast.Expression, name string, args []ast.Expression) (*ir.Value, bool) {
	switch name {
	case "exceptobject":
		if len(args) == 0 && b.activeException != nil {
			return b.emit.Emit(ir.OpLoad, ir.Exception, b.exceptionSlot()), true
		}
	case "default":
		if len(args) == 1 {
			return b.zero(b.resolved(site)), true
		}
	case "assert":
		if len(args) == 1 || len(args) == 2 {
			return b.assertion(site, args), true
		}
	case "swap":
		if len(args) == 2 {
			return b.swap(site, args[0], args[1]), true
		}
	}
	return nil, false
}

func (b *body) assertion(site ast.Expression, args []ast.Expression) *ir.Value {
	// Assert has a Boolean parameter. Convert a Variant explicitly so that
	// string values such as "false" follow Boolean conversion rules.
	test := b.assignedValue(args[0], ir.Bool)
	pass, fail := b.fn.AddBlock("assert.pass"), b.fn.AddBlock("assert.fail")
	b.emit.Branch(test, pass, fail)
	b.enter(fail)
	pos := site.Pos()
	message := b.emit.Const(ir.String, fmt.Sprintf("Assertion failed [line: %d, column: %d]", pos.Line, pos.Column))
	if len(args) == 2 {
		done := b.temporaries()
		detail := b.assignedValue(args[1], ir.String)
		done()
		plain := ir.Input{From: b.block, Value: message}
		add, join := b.fn.AddBlock("assert.detail"), b.fn.AddBlock("assert.message")
		b.emit.Branch(b.emit.Emit(ir.OpEq, ir.Bool, detail, b.zero(ir.String)), join, add)
		b.enter(add)
		prefix := b.emit.Emit(ir.OpAdd, ir.String, message, b.emit.Const(ir.String, " : "))
		full := ir.Input{From: b.block, Value: b.emit.Emit(ir.OpAdd, ir.String, prefix, detail)}
		b.emit.Jump(join)
		b.enter(join)
		message = b.emit.Phi(ir.String, plain, full).Result
	}
	b.emit.Throw(b.intrinsicCall(site, "exception.create", ir.Exception, b.emit.Const(ir.String, "EAssertionFailed"), message))
	b.enter(pass)
	return &ir.Value{Type: ir.Void}
}

// Evaluate each address once. A by-value aggregate needs distinct storage
// while the first assignment overwrites its original cells. A managed value
// instead needs a temporary retain until the second slot acquires it.
func (b *body) swap(site, left, right ast.Expression) *ir.Value {
	a, t := b.target(left)
	z, u := b.target(right)
	if t != u || b.err != nil {
		return b.unsupported(site, "swap targets")
	}
	x := b.emit.Emit(ir.OpLoad, t, a)
	y := b.emit.Emit(ir.OpLoad, t, z)
	d := b.definition(t)
	if d.Kind == ir.RecordType || d.Kind == ir.ArrayType && d.Len >= 0 {
		x = b.emit.Emit(ir.OpLoad, t, b.temporary(x))
	} else {
		b.keepAlive(x)
	}
	b.write(a, y)
	b.write(z, x)
	return &ir.Value{Type: ir.Void}
}
