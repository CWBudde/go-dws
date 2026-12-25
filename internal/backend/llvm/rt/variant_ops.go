package rt

import (
	"cmp"
	"math"
)

func variantNeg(r *Runtime, args []any) any {
	switch x := scalar(args[0]).(type) {
	case int64:
		return -x
	case float64:
		return -x
	default:
		r.Fail("expected numeric Variant")
		return nil
	}
}

func variantNot(_ *Runtime, args []any) any {
	if n, ok := scalar(args[0]).(int64); ok {
		return ^n
	}
	return !truthy(args[0])
}

func variantBinary(op string) Builtin {
	return func(r *Runtime, args []any) any {
		a, b := scalar(args[0]), scalar(args[1])
		if nullish(a) || nullish(b) {
			r.Fail("cannot perform operation on unassigned Variant")
			return nil
		}
		_, leftText := a.(Text)
		_, rightText := b.(Text)
		if op == "add" && (leftText || rightText) {
			s := r.Concat(r.StringValue(a), r.StringValue(b))
			if r.Failed() {
				return nil
			}
			return s
		}
		x, leftInt := a.(int64)
		y, rightInt := b.(int64)
		if leftInt && rightInt {
			return r.variantIntegers(op, x, y)
		}
		return r.variantMixed(op, a, b)
	}
}

// Integer operations retain all 64 bits. Ordinary division promotes both
// arguments to Float, while div truncates toward zero.
func (r *Runtime) variantIntegers(op string, a, b int64) any {
	switch op {
	case "add":
		return a + b
	case "sub":
		return a - b
	case "mul":
		return a * b
	case "and":
		return a & b
	case "or":
		return a | b
	case "xor":
		return a ^ b
	case "intdiv", "mod":
		if b == 0 {
			r.Fail("Division by zero")
			return nil
		}
		if op == "mod" {
			return a % b
		}
		return a / b
	case "shl", "shr":
		if b < 0 {
			r.Fail("negative shift amount")
			return nil
		}
		if op == "shl" {
			return a << b
		}
		return a >> b
	default:
		return r.variantMixed(op, a, b)
	}
}

func (r *Runtime) variantMixed(op string, a, b any) any {
	if numeric(a) && numeric(b) {
		x, y := r.NumberValue(a), r.NumberValue(b)
		switch op {
		case "add":
			return x + y
		case "sub":
			return x - y
		case "mul":
			return x * y
		case "div", "checkeddiv":
			if op == "checkeddiv" && y == 0 {
				r.Fail("Division by zero")
				return nil
			}
			return x / y
		case "mod":
			result := math.Mod(x, y)
			if result == 0 {
				return float64(0)
			}
			return result
		}
	}
	return r.variantLogical(op, a, b)
}

func (r *Runtime) variantLogical(op string, a, b any) any {
	_, leftBool := a.(bool)
	_, rightBool := b.(bool)
	if (leftBool || numeric(a)) && (rightBool || numeric(b)) {
		switch op {
		case "and":
			return truthy(a) && truthy(b)
		case "or":
			return truthy(a) || truthy(b)
		case "xor":
			return truthy(a) != truthy(b)
		}
	}
	r.Fail("incompatible Variant types for " + op)
	return nil
}

func variantCompare(op string, mixed bool) Builtin {
	return func(r *Runtime, args []any) any {
		a, b := r.comparisonScalar(args[0]), r.comparisonScalar(args[1])
		switch op {
		case "strict":
			return a == b
		case "eq", "ne":
			return r.variantEqual(a, b, mixed) == (op == "eq")
		}
		if nullish(a) || nullish(b) {
			r.Fail("cannot perform operation on unassigned Variant")
			return nil
		}
		order, ok := r.variantOrder(a, b)
		if !ok {
			return false
		}
		switch op {
		case "lt":
			return order < 0
		case "le":
			return order <= 0
		case "gt":
			return order > 0
		default:
			return order >= 0
		}
	}
}

// Against a statically typed scalar an unassigned Variant converts to
// that scalar's zero value. Comparisons with Variant nil or Null use
// nullish equality, keeping a boxed zero distinct from nil.
func (r *Runtime) variantEqual(a, b any, mixed bool) bool {
	if mixed {
		if a == nil {
			return !truthy(b)
		}
		if b == nil {
			return !truthy(a)
		}
	}
	return r.Equal(a, b)
}

// Two strings compare in UTF-16 order. For string versus number the whole
// string must parse, and a failed parse or NaN is unordered.
func (r *Runtime) variantOrder(a, b any) (int, bool) {
	if s, ok := a.(Text); ok && numeric(b) {
		a = parseNumber(s)
	}
	if s, ok := b.(Text); ok && numeric(a) {
		b = parseNumber(s)
	}
	if numeric(a) && numeric(b) {
		x, leftInt := a.(int64)
		y, rightInt := b.(int64)
		if leftInt && rightInt {
			return cmp.Compare(x, y), true
		}
		left, right := r.NumberValue(a), r.NumberValue(b)
		return cmp.Compare(left, right), !math.IsNaN(left) && !math.IsNaN(right)
	}
	return cmp.Compare(r.StringValue(a), r.StringValue(b)), true
}
