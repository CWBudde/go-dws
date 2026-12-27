package irexec

import (
	"fmt"
	"math"
	"strconv"
	"unicode/utf8"

	"github.com/cwbudde/go-dws/internal/dwsfmt"
	"github.com/cwbudde/go-dws/internal/dwsstring"
	"github.com/cwbudde/go-dws/internal/ir"
)

// A Variant carries the concrete scalar unchanged. Empty slots and nil
// have typ == ir.Variant. Addresses are shared with var formals.
type value struct {
	addr     *value
	s        string
	i        int64
	f        float64
	typ      ir.Type
	b        bool
	nilValue bool
}

func integer(i int64) value { return value{typ: ir.Int, i: i} }
func float(f float64) value { return value{typ: ir.Float, f: f} }
func boolean(b bool) value  { return value{typ: ir.Bool, b: b} }
func str(s string) value    { return value{typ: ir.String, s: s} }

func literal(in *ir.Instr) value {
	switch v := in.Literal.(type) {
	case int64:
		return integer(v)
	case float64:
		return float(v)
	case bool:
		return boolean(v)
	case string:
		return str(v)
	}
	return value{typ: ir.Variant}
}

func (v value) text() string {
	if v.nilValue {
		return "nil"
	}
	switch v.typ {
	case ir.Int:
		return strconv.FormatInt(v.i, 10)
	case ir.Float:
		return dwsfmt.FloatToStr(v.f)
	case ir.Bool:
		if v.b {
			return "True"
		}
		return "False"
	}
	return v.s
}

// A literal nil inside a Variant has a printable spelling and no
// numeric value. Keep it separate from an uninitialized slot.
func convertNil(in *ir.Instr, x value) (value, error) {
	switch in.Result.Type {
	case ir.Int:
		return value{}, fault(in, "cannot cast NIL to Integer")
	case ir.Float:
		return value{}, fault(in, "cannot cast NIL to Float")
	case ir.String:
		return str(x.text()), nil
	case ir.Bool:
		return boolean(false), nil
	default:
		return x, nil
	}
}

func convert(in *ir.Instr, x value) (value, error) {
	to := in.Result.Type
	if x.nilValue {
		return convertNil(in, x)
	}
	if to == ir.Variant || x.typ == to {
		return x, nil
	}
	if x.typ == ir.Variant {
		// Only an empty Variant has no concrete scalar payload.
		return value{typ: to}, nil
	}
	if to == ir.String {
		return str(x.text()), nil
	}
	if x.typ == ir.Bool {
		x = integer(ordinal(x.b))
		if to == ir.Int {
			return x, nil
		}
	}
	switch x.typ {
	case ir.Int:
		if to == ir.Float {
			return float(float64(x.i)), nil
		}
		return boolean(x.i != 0), nil
	case ir.Float:
		if to == ir.Int {
			return integer(int64(math.RoundToEven(x.f))), nil
		}
		return boolean(x.f != 0), nil
	case ir.String:
		return parse(in, x.s)
	}
	return value{}, fault(in, "cannot convert non-scalar value")
}

func parse(in *ir.Instr, s string) (value, error) {
	// Explicit Variant casts scan a numeric prefix, as in the AST evaluator.
	switch in.Result.Type {
	case ir.Int:
		var n int64
		if _, err := fmt.Sscanf(s, "%d", &n); err != nil {
			return value{}, fault(in, fmt.Sprintf("cannot convert string '%s' to Integer", s))
		}
		return integer(n), nil
	case ir.Float:
		var n float64
		if _, err := fmt.Sscanf(s, "%f", &n); err != nil {
			return value{}, fault(in, fmt.Sprintf("cannot convert string '%s' to Float", s))
		}
		return float(n), nil
	default:
		return boolean(dwsstring.ToBoolean(s)), nil
	}
}

func scalar(in *ir.Instr, x, y value) (value, error) {
	switch in.Op {
	case ir.OpConvert:
		return convert(in, x)
	case ir.OpLen:
		return integer(int64(utf8.RuneCountInString(x.s))), nil
	case ir.OpEq, ir.OpNe, ir.OpLt, ir.OpLe, ir.OpGt, ir.OpGe:
		switch x.typ {
		case ir.Int:
			return boolean(compare(in.Op, x.i, y.i)), nil
		case ir.Float:
			return boolean(compare(in.Op, x.f, y.f)), nil
		case ir.String:
			return boolean(compare(in.Op, x.s, y.s)), nil
		case ir.Bool:
			return boolean((x.b == y.b) == (in.Op == ir.OpEq)), nil
		}
	}
	switch x.typ {
	case ir.Int:
		return intOp(in, x.i, y.i)
	case ir.Float:
		return floatOp(in, x.f, y.f)
	case ir.String:
		return str(x.s + y.s), nil
	default:
		return boolean(boolOp(in.Op, x.b, y.b)), nil
	}
}

// Use IEEE comparisons directly, including unordered NaN operands.
func compare[T int64 | float64 | string](op ir.Op, x, y T) bool {
	switch op {
	case ir.OpEq:
		return x == y
	case ir.OpNe:
		return x != y
	case ir.OpLt:
		return x < y
	case ir.OpLe:
		return x <= y
	case ir.OpGt:
		return x > y
	default:
		return x >= y
	}
}

func boolOp(op ir.Op, x, y bool) bool {
	switch op {
	case ir.OpAnd:
		return x && y
	case ir.OpOr:
		return x || y
	case ir.OpXor:
		return x != y
	default:
		return !x
	}
}

func intOp(in *ir.Instr, x, y int64) (value, error) {
	switch in.Op {
	case ir.OpAdd:
		return integer(x + y), nil
	case ir.OpSub:
		return integer(x - y), nil
	case ir.OpMul:
		return integer(x * y), nil
	case ir.OpNeg:
		return integer(-x), nil
	case ir.OpIntDiv, ir.OpMod:
		if y == 0 {
			return value{}, fault(in, "Division by zero")
		}
		if in.Op == ir.OpMod {
			return integer(x % y), nil
		}
		return integer(x / y), nil
	case ir.OpAnd:
		return integer(x & y), nil
	case ir.OpOr:
		return integer(x | y), nil
	case ir.OpXor:
		return integer(x ^ y), nil
	case ir.OpNot:
		return integer(^x), nil
	}
	if y < 0 {
		return value{}, fault(in, "negative shift amount")
	}
	if in.Op == ir.OpShl {
		return integer(x << y), nil
	}
	return integer(x >> y), nil
}

func floatOp(in *ir.Instr, x, y float64) (value, error) {
	switch in.Op {
	case ir.OpAdd:
		return float(x + y), nil
	case ir.OpSub:
		return float(x - y), nil
	case ir.OpMul:
		return float(x * y), nil
	case ir.OpNeg:
		return float(-x), nil
	case ir.OpCheckedDiv:
		if y == 0 {
			return value{}, fault(in, "Division by zero")
		}
	}
	return float(x / y), nil
}
