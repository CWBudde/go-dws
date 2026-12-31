package rt

import (
	"fmt"
	"math"
	"math/bits"
)

var numericCalls = mathLibrary()

func (l *Layout) bindMath(f *Function) Builtin { return numericCalls.bind(l, f) }

func mathLibrary() serviceTable {
	s := make(serviceTable)
	s.add("pi", mathConstant(math.Pi), Float)
	s.add("infinity", mathConstant(math.Inf(1)), Float)
	s.add("nan", mathConstant(math.NaN()), Float)
	s.add("maxint", mathConstant(int64(math.MaxInt32)), Integer)
	s.add("minint", mathConstant(int64(math.MinInt64)), Integer)
	for _, k := range []Kind{Integer, Float, Variant} {
		s.add("abs", mathAbs, k, k)
		for _, other := range []Kind{Integer, Float, Variant} {
			// An integer pair remains exact. A mixed pair promotes to
			// Float, and Variant arguments defer that choice to runtime.
			result := Integer
			if k == Variant || other == Variant {
				result = Variant
			} else if k == Float || other == Float {
				result = Float
			}
			s.add("min", mathExtremum(true), result, k, other)
			s.add("max", mathExtremum(false), result, k, other)
			if result != Variant {
				s.add("comparenum", mathCompare, Integer, k, other)
			}
		}
	}
	s.add("minint", mathExtremum(true), Integer, Integer, Integer)
	s.add("maxint", mathExtremum(false), Integer, Integer, Integer)
	s.add("clampint", mathClamp[int64], Integer, Integer, Integer, Integer)
	s.add("clamp", mathClamp[float64], Float, Float, Float, Float)
	s.add("round", mathRound, Integer, Float)
	s.add("round", mathRound, Integer, Variant)
	s.add("factorial", mathFactorial, Integer, Integer)
	s.add("logn", mathLogN, Float, Float, Float)
	s.optional("haversine", mathHaversine, Float, Float, Float, Float, Float, Float)
	mathIntegerCalls(s)
	mathFloatCalls(s)
	mathRandomCalls(s)
	return s
}

func mathConstant(value any) Builtin {
	return func(*Runtime, []any) any { return value }
}

func mathIntegerCalls(s serviceTable) {
	s.add("odd", mathUnary(func(x int64) bool { return x&1 != 0 }), Boolean, Integer)
	s.add("sqr", mathUnary(func(x int64) int64 { return x * x }), Integer, Integer)
	s.add("sqr", mathVariantSquare, Variant, Variant)
	s.add("unsigned32", mathUnary(func(x int64) int64 { return int64(uint32(x)) }), Integer, Integer)
	s.add("popcount", mathUnary(func(x int64) int64 { return int64(bits.OnesCount64(uint64(x))) }), Integer, Integer)
	s.add("testbit", mathBinary(func(x, n int64) bool { return n >= 0 && n < 64 && x&(1<<n) != 0 }), Boolean, Integer, Integer)
	s.add("gcd", mathBinary(mathGCD), Integer, Integer, Integer)
	s.add("lcm", mathBinary(mathLCM), Integer, Integer, Integer)
	s.add("leastfactor", mathUnary(mathLeastFactor), Integer, Integer)
	s.add("isprime", mathUnary(func(n int64) bool { return n >= 2 && mathLeastFactor(n) == n }), Boolean, Integer)
	s.add("isnan", mathConstant(false), Boolean, Integer)
}

func mathFloatCalls(s serviceTable) {
	s.add("sqr", mathUnary(func(x float64) float64 { return x * x }), Float, Float)
	s.add("float.mod", mathBinary(func(x, y float64) float64 {
		// As in the evaluator, only the remainder operator normalizes -0.
		if r := math.Mod(x, y); r != 0 {
			return r
		}
		return 0
	}), Float, Float, Float)
	s.add("isnan", mathUnary(math.IsNaN), Boolean, Float)
	s.add("isfinite", mathUnary(func(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }), Boolean, Float)
	s.add("isinfinite", mathUnary(func(x float64) bool { return math.IsInf(x, 0) }), Boolean, Float)
	s.add("int", mathUnary(math.Trunc), Float, Float)
	s.add("frac", mathUnary(func(x float64) float64 { return math.Mod(x, 1) }), Float, Float)
	s.add("trunc", mathUnary(mathTrunc), Integer, Float)
	s.add("floor", mathUnary(func(x float64) int64 { return mathTrunc(math.Floor(x)) }), Integer, Float)
	s.add("ceil", mathUnary(func(x float64) int64 { return mathTrunc(math.Ceil(x)) }), Integer, Float)
	s.add("sign", mathUnary(mathSign), Integer, Float)
	s.add("power", mathBinary(math.Pow), Float, Float, Float)
	s.add("intpower", mathBinary(mathIntPower), Float, Float, Integer)
	s.add("exp", mathUnary(math.Exp), Float, Float)
	s.add("sin", mathUnary(math.Sin), Float, Float)
	s.add("cos", mathUnary(math.Cos), Float, Float)
	s.add("tan", mathUnary(math.Tan), Float, Float)
	s.add("arctan", mathUnary(math.Atan), Float, Float)
	s.add("arctan2", mathBinary(math.Atan2), Float, Float, Float)
	s.add("degtorad", mathUnary(func(x float64) float64 { return x * math.Pi / 180 }), Float, Float)
	s.add("radtodeg", mathUnary(func(x float64) float64 { return x * 180 / math.Pi }), Float, Float)
	s.add("hypot", mathBinary(math.Hypot), Float, Float, Float)
	s.add("sinh", mathUnary(math.Sinh), Float, Float)
	s.add("cosh", mathUnary(math.Cosh), Float, Float)
	s.add("tanh", mathUnary(math.Tanh), Float, Float)
	s.add("arcsinh", mathUnary(math.Asinh), Float, Float)
	mathDomainChecks(s)
}

// mathUnary and mathBinary adapt the standard library's typed operations.
// Variant overloads have their own checked conversions below.
func mathUnary[A, B any](op func(A) B) Builtin {
	return func(r *Runtime, args []any) any {
		x, ok := args[0].(A)
		if !ok {
			r.Fail("Invalid numeric argument")
			return nil
		}
		return op(x)
	}
}

func mathBinary[A, B, C any](op func(A, B) C) Builtin {
	return func(r *Runtime, args []any) any {
		x, okX := args[0].(A)
		y, okY := args[1].(B)
		if !okX || !okY {
			r.Fail("Invalid numeric arguments")
			return nil
		}
		return op(x, y)
	}
}

func mathDomainChecks(s serviceTable) {
	checked := func(name string, op func(float64) float64, outside func(float64) bool, message string) {
		s.add(name, func(r *Runtime, args []any) any {
			x := r.NumberValue(args[0])
			if outside(x) {
				r.Fail(fmt.Sprintf(message, x))
				return nil
			}
			return op(x)
		}, Float, Float)
	}
	nonPositive := func(x float64) bool { return x <= 0 }
	outsideUnit := func(x float64) bool { return math.Abs(x) > 1 }
	checked("sqrt", math.Sqrt, func(x float64) bool { return x < 0 }, "Sqrt() of negative number (%f)")
	checked("ln", math.Log, nonPositive, "Ln() of non-positive number (%f)")
	checked("log2", math.Log2, nonPositive, "Log2() of non-positive number (%f)")
	checked("log10", math.Log10, nonPositive, "Log10() argument must be positive, got %f")
	checked("cotan", func(x float64) float64 { return 1 / math.Tan(x) }, func(x float64) bool { return math.Tan(x) == 0 }, "CoTan() undefined at x=%f (division by zero)")
	checked("arcsin", math.Asin, outsideUnit, "ArcSin() argument must be in [-1, 1], got %f")
	checked("arccos", math.Acos, outsideUnit, "ArcCos() argument must be in [-1, 1], got %f")
	checked("arccosh", math.Acosh, func(x float64) bool { return x < 1 }, "ArcCosh() argument must be >= 1, got %f")
	checked("arctanh", math.Atanh, func(x float64) bool { return math.Abs(x) >= 1 }, "ArcTanh() argument must be in (-1, 1), got %f")
}

func mathLogN(r *Runtime, args []any) any {
	base, x := r.NumberValue(args[0]), r.NumberValue(args[1])
	if x <= 0 {
		r.Fail(fmt.Sprintf("LogN() second argument must be positive, got %f", x))
		return nil
	}
	if base <= 0 || base == 1 {
		r.Fail(fmt.Sprintf("LogN() base must be positive and not equal to 1, got %f", base))
		return nil
	}
	return math.Log(x) / math.Log(base)
}

func mathType(x any) string {
	switch x.(type) {
	case variantNil:
		return "NIL"
	case int64:
		return "INTEGER"
	case float64:
		return "FLOAT"
	case bool:
		return "BOOLEAN"
	case Text:
		return "STRING"
	default:
		return "UNASSIGNED"
	}
}

func mathAbs(r *Runtime, args []any) any {
	switch x := variantPayload(args[0]).(type) {
	case int64:
		return mathAbsInt(x)
	case float64:
		return math.Abs(x)
	default:
		r.Fail("Abs() expects Integer or Float, got VARIANT")
		return nil
	}
}

// An inferred Sqr callback can receive either numeric payload.
func mathVariantSquare(r *Runtime, args []any) any {
	switch x := variantPayload(args[0]).(type) {
	case int64:
		return x * x
	case float64:
		return x * x
	default:
		r.Fail("Sqr() expects Integer or Float, got VARIANT")
		return nil
	}
}

func mathAbsInt(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}

func mathTrunc(x float64) int64 {
	if math.IsNaN(x) || x < math.MinInt64 || x >= 1<<63 {
		return math.MinInt64
	}
	return int64(x)
}

func mathRound(r *Runtime, args []any) any {
	switch x := variantPayload(args[0]).(type) {
	case int64:
		return x
	case float64:
		return mathTrunc(math.RoundToEven(x))
	default:
		r.Fail("Round() expects Integer or Float as argument, got " + mathType(x))
		return nil
	}
}

func mathSign(x float64) int64 {
	switch {
	case x < 0:
		return -1
	case x > 0:
		return 1
	default:
		return 0
	}
}

func mathClamp[T int64 | float64](r *Runtime, args []any) any {
	x, okX := args[0].(T)
	lo, okLo := args[1].(T)
	hi, okHi := args[2].(T)
	switch {
	case !okX || !okLo || !okHi:
		r.Fail("Invalid numeric arguments")
		return nil
	case x < lo:
		return lo
	case x > hi:
		return hi
	default:
		return x
	}
}

// Like DWScript, select the second operand on ties or an unordered
// comparison. The built-in min and max differ for NaNs and signed zero.
func mathExtremum(minimum bool) Builtin {
	return func(r *Runtime, args []any) any {
		left, right := variantPayload(args[0]), variantPayload(args[1])
		a, intA := left.(int64)
		b, intB := right.(int64)
		if intA && intB {
			if minimum {
				return min(a, b)
			}
			return max(a, b)
		}
		if !numeric(left) || !numeric(right) {
			name := "Max"
			if minimum {
				name = "Min"
			}
			r.Fail(fmt.Sprintf("%s() expects Integer or Float arguments, got %s and %s", name, mathType(left), mathType(right)))
			return nil
		}
		x, y := r.NumberValue(args[0]), r.NumberValue(args[1])
		if minimum && x < y || !minimum && x > y {
			return x
		}
		return y
	}
}

func mathCompare(r *Runtime, args []any) any {
	a, intA := args[0].(int64)
	b, intB := args[1].(int64)
	if intA && intB {
		return mathOrder(a, b)
	}
	return mathOrder(r.NumberValue(args[0]), r.NumberValue(args[1]))
}

func mathOrder[T int64 | float64](a, b T) int64 {
	switch {
	case a < b:
		return -1
	case a == b:
		return 0
	default:
		return 1
	}
}

func mathFactorial(r *Runtime, args []any) any {
	n := r.IntegerValue(args[0])
	if n < 0 {
		r.Fail(fmt.Sprintf("Factorial() expects non-negative integer, got %d", n))
		return nil
	}
	if n > 20 {
		r.Fail(fmt.Sprintf("Factorial() overflow: %d! is too large for Integer", n))
		return nil
	}
	result := int64(1)
	for i := int64(2); i <= n; i++ {
		result *= i
	}
	return result
}

func mathGCD(a, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	return mathAbsInt(a)
}

func mathLCM(a, b int64) int64 {
	if a == 0 || b == 0 {
		return 0
	}
	return mathAbsInt(a) / mathGCD(a, b) * mathAbsInt(b)
}

func mathLeastFactor(n int64) int64 {
	switch {
	case n <= 0:
		return 0
	case n%2 == 0:
		return 2
	case n%3 == 0:
		return 3
	}
	limit := int64(math.Sqrt(float64(n)))
	for i := int64(5); i <= limit; i += 6 {
		if n%i == 0 {
			return i
		}
		if n%(i+2) == 0 {
			return i + 2
		}
	}
	return n
}

func mathIntPower(base float64, n int64) float64 {
	// Keep every exponent bit, including the magnitude of MinInt64.
	if n < 0 {
		base = 1 / base
	}
	acc := 1.0
	for p := uint64(mathAbsInt(n)); p > 0; p >>= 1 {
		if p&1 != 0 {
			acc *= base
		}
		base *= base
	}
	return acc
}

func mathHaversine(r *Runtime, args []any) any {
	const rad = math.Pi / 180
	a, b := r.NumberValue(args[0])*rad, r.NumberValue(args[2])*rad
	dy := math.Sin((b - a) / 2)
	dx := math.Sin((r.NumberValue(args[3]) - r.NumberValue(args[1])) * rad / 2)
	h := min(1.0, dy*dy+math.Cos(a)*math.Cos(b)*dx*dx)
	radius := 6371.0
	if len(args) == 5 {
		radius = r.NumberValue(args[4])
	}
	return radius * (2 * math.Atan2(math.Sqrt(h), math.Sqrt(1-h)))
}
