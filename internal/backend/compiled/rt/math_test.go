package rt

import (
	"math"
	"testing"
)

func TestMathSeedSequence(t *testing.T) {
	r := serviceRuntime(t)
	other := serviceRuntime(t)
	serviceCall(t, r, "setrandseed", Void, int64(1234))
	if got := serviceCall(t, r, "randseed", Integer); got != int64(1234) {
		t.Fatalf("seed = %v", got)
	}
	for i, want := range []int64{47687, 125347, 903103} {
		if got := serviceCall(t, r, "randomint", Integer, int64(1_000_000)); got != want {
			t.Errorf("draw %d = %v, want %d", i, got, want)
		}
	}
	if got := serviceCall(t, other, "randseed", Integer); got != int64(0) {
		t.Fatalf("seed in separate execution = %v", got)
	}
}

func TestMathSignatures(t *testing.T) {
	r := serviceRuntime(t)
	for _, f := range []Function{
		{Name: "sin", Return: ID(Float), Params: []ID{ID(Integer)}},
		{Name: "abs", Return: ID(Float), Params: []ID{ID(Integer)}},
		{Name: "min", Return: ID(Integer), Params: []ID{ID(Integer), ID(Float)}},
		{Name: "maxint", Return: ID(Integer), Params: []ID{ID(Integer)}},
		{Name: "random", Return: ID(Integer)},
		{Name: "randg", Return: ID(Float), Params: []ID{ID(Float)}},
		{Name: "clampint", Return: ID(Integer), Params: []ID{ID(Integer), ID(Integer), ID(Float)}},
		{Name: "sqrt", Return: ID(Float), Params: []ID{0}},
		{Name: "isprime", Return: ID(Boolean), Params: []ID{1234}},
		{Name: "unknown", Return: ID(Float)},
	} {
		if r.bindMath(&f) != nil {
			t.Errorf("accepted %+v", f)
		}
	}
}

func TestMathCalls(t *testing.T) {
	r := serviceRuntime(t)
	const high int64 = 1<<53 + 1
	for _, tc := range []struct {
		want   any
		name   string
		args   []any
		result Kind
	}{
		{int64(math.MinInt64), "abs", []any{int64(math.MinInt64)}, Integer},
		{int64(-2), "round", []any{-2.5}, Integer},
		{int64(4), "round", []any{3.5}, Integer},
		{int64(math.MinInt64), "trunc", []any{math.Inf(1)}, Integer},
		{int64(math.MinInt64), "ceil", []any{math.NaN()}, Integer},
		{int64(-2), "floor", []any{-1.5}, Integer},
		{-0.5, "frac", []any{-1.5}, Float},
		{-0.5, "float.mod", []any{-2.5, 2.0}, Float},
		{true, "isnan", []any{math.NaN()}, Boolean},
		{false, "isnan", []any{int64(1)}, Boolean},
		{false, "isfinite", []any{math.Inf(-1)}, Boolean},
		{true, "isinfinite", []any{math.Inf(-1)}, Boolean},
		{int64(0), "sign", []any{math.NaN()}, Integer},
		{int64(5), "clampint", []any{int64(1), int64(5), int64(2)}, Integer},
		{high, "max", []any{high, high - 1}, Integer},
		{1.5, "min", []any{math.NaN(), 1.5}, Float},
		{2.0, "max", []any{int64(2), 1.5}, Float},
		{int64(1), "comparenum", []any{high, high - 1}, Integer},
		{int64(0), "comparenum", []any{high, float64(high - 1)}, Integer},
		{int64(math.MaxInt32), "maxint", nil, Integer},
		{int64(math.MinInt64), "minint", nil, Integer},
		{true, "odd", []any{int64(-3)}, Boolean},
		{true, "testbit", []any{int64(-1), int64(63)}, Boolean},
		{false, "testbit", []any{int64(-1), int64(64)}, Boolean},
		{false, "testbit", []any{int64(-1), int64(-1)}, Boolean},
		{int64(64), "popcount", []any{int64(-1)}, Integer},
		{int64(math.MaxUint32), "unsigned32", []any{int64(-1)}, Integer},
		{int64(2432902008176640000), "factorial", []any{int64(20)}, Integer},
		{int64(14), "gcd", []any{int64(-42), int64(56)}, Integer},
		{int64(0), "lcm", []any{int64(0), int64(0)}, Integer},
		{int64(-2), "lcm", []any{int64(math.MaxInt64), int64(2)}, Integer},
		{int64(0), "leastfactor", []any{int64(-1)}, Integer},
		{int64(7), "leastfactor", []any{int64(49)}, Integer},
		{false, "isprime", []any{int64(1)}, Boolean},
		{true, "isprime", []any{int64(97)}, Boolean},
		{0.125, "intpower", []any{2.0, int64(-3)}, Float},
		{-1.0, "intpower", []any{-1.0, high}, Float},
		{1.0, "intpower", []any{-1.0, int64(math.MinInt64)}, Float},
		{1.0, "power", []any{1.0, math.NaN()}, Float},
		{3.0, "logn", []any{2.0, 8.0}, Float},
		{math.Pi, "arctan2", []any{0.0, -1.0}, Float},
		{math.Pi * 6371, "haversine", []any{0.0, 0.0, 0.0, 180.0}, Float},
		{7.0, "randg", []any{7.0, 0.0}, Float},
	} {
		got := serviceCall(t, r, tc.name, tc.result, tc.args...)
		if err := r.Take(); err != nil || got != tc.want {
			t.Errorf("%s%v = %v, %v; want %v", tc.name, tc.args, got, err, tc.want)
		}
	}
}

func TestMathVariants(t *testing.T) {
	r := serviceRuntime(t)
	const high int64 = 1<<53 + 1
	for _, tc := range []struct {
		want   any
		name   string
		args   []any
		result Kind
	}{
		{int64(3), "abs", []any{int64(-3)}, Variant},
		{high, "round", []any{high}, Integer},
		{int64(2), "round", []any{2.5}, Integer},
		{1.75, "min", []any{int64(2), 1.75}, Variant},
		{high, "max", []any{high, high - 1}, Variant},
	} {
		f := Function{Name: tc.name, Return: ID(tc.result)}
		for range tc.args {
			f.Params = append(f.Params, ID(Variant))
		}
		op := r.bindMath(&f)
		if op == nil {
			t.Fatalf("unsupported function %+v", f)
		}
		got := op(r, tc.args)
		if err := r.Take(); err != nil || got != tc.want {
			t.Errorf("variant %s%v = %v, %v; want %v", tc.name, tc.args, got, err, tc.want)
		}
	}
}

func TestMathErrors(t *testing.T) {
	r := serviceRuntime(t)
	for _, tc := range []struct {
		name, message string
		args          []any
		result        Kind
	}{
		{"abs", "Abs() expects Integer or Float, got VARIANT", []any{true}, Variant},
		{"round", "Round() expects Integer or Float as argument, got BOOLEAN", []any{true}, Integer},
		{"round", "Round() expects Integer or Float as argument, got NIL", []any{variantNil{}}, Integer},
		{"max", "Max() expects Integer or Float arguments, got BOOLEAN and INTEGER", []any{true, int64(3)}, Variant},
		{"factorial", "Factorial() expects non-negative integer, got -1", []any{int64(-1)}, Integer},
		{"factorial", "Factorial() overflow: 21! is too large for Integer", []any{int64(21)}, Integer},
		{"randomint", "RandomInt() expects max > 0, got 0", []any{int64(0)}, Integer},
		{"sqrt", "Sqrt() of negative number (-1.000000)", []any{-1.0}, Float},
		{"ln", "Ln() of non-positive number (-1.000000)", []any{-1.0}, Float},
		{"logn", "LogN() base must be positive and not equal to 1, got 1.000000", []any{1.0, 2.0}, Float},
		{"logn", "LogN() second argument must be positive, got -1.000000", []any{1.0, -1.0}, Float},
		{"arccos", "ArcCos() argument must be in [-1, 1], got 2.000000", []any{2.0}, Float},
		{"arctanh", "ArcTanh() argument must be in (-1, 1), got 1.000000", []any{1.0}, Float},
		{"cotan", "CoTan() undefined at x=0.000000 (division by zero)", []any{0.0}, Float},
	} {
		got := serviceCall(t, r, tc.name, tc.result, tc.args...)
		if err := r.Take(); err == nil || err.Message != tc.message || err.Position != r.At || got != nil {
			t.Errorf("%s%v = %v, %+v; want %q at %+v", tc.name, tc.args, got, err, tc.message, r.At)
		}
	}
}

// Exercise every declared overload through the same ABI word conversion
// and dispatch table as a generated native call. A wrong numeric width must
// fail even when the value would look correct as printed text.
func TestMathAndDatesNativeSignatures(t *testing.T) {
	for _, table := range []serviceTable{numericCalls, calendarCalls} {
		for name, overloads := range table {
			for _, sig := range overloads {
				f := Function{Name: name, Builtin: true, Return: ID(sig.result)}
				for _, param := range sig.params {
					f.Params = append(f.Params, ID(param))
				}
				checkServiceABI(t, f)
			}
		}
	}
}

func checkServiceABI(t *testing.T, f Function) {
	t.Helper()
	l := serviceRuntime(t).Layout
	l.Functions = []Function{{}, {Name: "driver", Return: ID(Void)}, f}
	s, err := Start(l, nil)
	if err != nil {
		t.Fatalf("binding %+v: %v", f, err)
	}
	if !s.Enter(1, ID(len(f.Params))) {
		t.Fatal(s.Take())
	}
	words := make([]uint64, len(f.Params))
	for i, typ := range f.Params {
		value := serviceSample(f.Name, s.TypeKind(typ))
		words[i] = s.Encode(typ, ID(i+1), value)
	}
	word := s.LibraryCall(0, 2, words)
	got := s.Decode(f.Return, word)
	if e := s.Take(); e != nil {
		t.Errorf("%s%v: %+v", f.Name, f.Params, e)
	} else if s.TypeKind(f.Return) == String {
		if _, ok := got.(Text); !ok {
			t.Errorf("%s%v returned %T, want Text", f.Name, f.Params, got)
		}
	} else if s.TypeKind(f.Return) == Variant && !numeric(got) {
		t.Errorf("%s%v returned %T, want numeric Variant", f.Name, f.Params, got)
	}
	s.Leave(0, 0)
}

func serviceSample(name string, k Kind) any {
	switch k {
	case Float:
		if name == "arccosh" {
			return 1.0
		}
		return 0.5
	case String:
		if name == "strtotime" || name == "strtotimedef" {
			return TextOf("12:00")
		}
		return TextOf("1970-01-01")
	default:
		if name == "sleep" {
			return int64(0)
		}
		return int64(1)
	}
}

func TestMathSignedZero(t *testing.T) {
	r := serviceRuntime(t)
	negativeZero := math.Copysign(0, -1)
	for _, op := range []string{"min", "max"} {
		x := serviceCall(t, r, op, Float, 0.0, negativeZero).(float64)
		if !math.Signbit(x) {
			t.Errorf("%s(+0,-0) returned +0", op)
		}
	}
	if math.Signbit(serviceCall(t, r, "abs", Float, negativeZero).(float64)) {
		t.Error("Abs(-0) returned -0")
	}
}
