package bytecode

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/ir"
)

func (m *machine) scalar(f *frame, in *operation) runtime.Value {
	x := f.slots[in.args[0]]
	y := x // Unary operations ignore their second argument.
	if len(in.args) == 2 {
		y = f.slots[in.args[1]]
	}
	if t := f.fn.slots[in.args[0]]; t > ir.String && (in.op == ir.OpEq || in.op == ir.OpNe) {
		return literal(m.store.Same(uint32(t), raw(x), raw(y)) == (in.op == ir.OpEq))
	}
	switch v := x.(type) {
	case *runtime.IntegerValue:
		if w, ok := y.(*runtime.IntegerValue); ok {
			return m.integer(in.op, v.Value, w.Value)
		}
	case *runtime.FloatValue:
		if w, ok := y.(*runtime.FloatValue); ok {
			return m.floating(in.op, v.Value, w.Value)
		}
	case *runtime.BooleanValue:
		if w, ok := y.(*runtime.BooleanValue); ok {
			return booleanOp(in.op, v.Value, w.Value)
		}
	case *runtime.StringValue:
		if w, ok := y.(*runtime.StringValue); ok {
			return m.text(in.op, v.Value, w.Value)
		}
	}
	m.err = fmt.Errorf("bytecode: incompatible %s operands %T and %T", in.op, x, y)
	return nil
}

// Keep IEEE unordered comparisons intact. In particular !(x < y) is not
// equivalent to x >= y when an operand is NaN.
func comparison[T int64 | float64 | string](op ir.Op, x, y T) runtime.Value {
	switch op {
	case ir.OpEq:
		return literal(x == y)
	case ir.OpNe:
		return literal(x != y)
	case ir.OpGt:
		return literal(x > y)
	case ir.OpGe:
		return literal(x >= y)
	case ir.OpLt:
		return literal(x < y)
	default:
		return literal(x <= y)
	}
}

func booleanOp(op ir.Op, x, y bool) runtime.Value {
	switch op {
	case ir.OpAnd:
		return literal(x && y)
	case ir.OpOr:
		return literal(x || y)
	case ir.OpNot:
		return literal(!x)
	case ir.OpEq:
		return literal(x == y)
	default:
		return literal(x != y) // xor, ne
	}
}

func (m *machine) integer(op ir.Op, x, y int64) runtime.Value {
	switch op {
	case ir.OpAdd:
		return literal(x + y)
	case ir.OpSub:
		return literal(x - y)
	case ir.OpMul:
		return literal(x * y)
	case ir.OpNeg:
		return literal(-x)
	case ir.OpIntDiv, ir.OpMod:
		if y == 0 {
			m.store.Fail("Division by zero")
			return nil
		}
		if op == ir.OpMod {
			return literal(x % y)
		}
		return literal(x / y)
	case ir.OpAnd, ir.OpOr, ir.OpXor, ir.OpNot, ir.OpShl, ir.OpShr:
		return m.bits(op, x, y)
	default:
		return comparison(op, x, y)
	}
}

func (m *machine) bits(op ir.Op, x, y int64) runtime.Value {
	switch op {
	case ir.OpAnd:
		return literal(x & y)
	case ir.OpOr:
		return literal(x | y)
	case ir.OpXor:
		return literal(x ^ y)
	case ir.OpNot:
		return literal(^x)
	}
	if y < 0 {
		m.store.Fail("negative shift amount")
		return nil
	}
	if op == ir.OpShl {
		return literal(x << y)
	}
	return literal(x >> y)
}

func (m *machine) floating(op ir.Op, x, y float64) runtime.Value {
	switch op {
	case ir.OpAdd:
		return literal(x + y)
	case ir.OpSub:
		return literal(x - y)
	case ir.OpMul:
		return literal(x * y)
	case ir.OpNeg:
		return literal(-x)
	case ir.OpDiv, ir.OpCheckedDiv:
		if op == ir.OpCheckedDiv && y == 0 {
			m.store.Fail("Division by zero")
			return nil
		}
		return literal(x / y)
	default:
		return comparison(op, x, y)
	}
}

func (m *machine) text(op ir.Op, x, y string) runtime.Value {
	if op != ir.OpAdd {
		return comparison(op, x, y)
	}
	const maxStringBytes = 64 << 20
	if len(x) > maxStringBytes-len(y) {
		m.store.Fail("Invalid string length")
		return nil
	}
	return literal(x + y)
}
