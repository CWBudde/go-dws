package rt

import (
	"math"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/jsonvalue"
)

const (
	variantIntID    ID = 2
	variantFloatID  ID = 3
	variantStringID ID = 4
	variantBoolID   ID = 5
	variantID       ID = 7
)

func variantRuntime(t *testing.T) *Runtime {
	t.Helper()
	l := baseLayout()
	l.Types = append(l.Types, Type{Kind: Variant}, Type{Kind: ArrayKind, Elem: variantID, Len: -1})
	r, err := New(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.At = Position{Line: 9, Column: 11}
	return r
}

func variantCall(t *testing.T, r *Runtime, name string, result ID, params ...ID) func(...any) any {
	t.Helper()
	fn := &Function{Name: name, Builtin: true, Return: result, Params: params}
	call := r.Bind(fn)
	if call == nil {
		t.Fatalf("rejected %s(%v) -> %d", name, params, result)
	}
	return func(a ...any) any { return call(r, a) }
}

func TestVariant_InvalidSignatures(t *testing.T) {
	r := variantRuntime(t)
	const v, i, s, b = variantID, variantIntID, variantStringID, variantBoolID
	for _, f := range []Function{
		{Name: "variant.add", Return: v, Params: []ID{i, i}},
		{Name: "variant.add", Return: v, Params: []ID{v}},
		{Name: "variant.add", Return: b, Params: []ID{v, s}},
		{Name: "variant.eq", Return: v, Params: []ID{v, v}},
		{Name: "variant.neg", Return: v, Params: []ID{s}},
		{Name: "variant.index", Return: v, Params: []ID{v, b}},
		{Name: "variant.nativeparse", Return: v, Params: []ID{v}},
		{Name: "varastype", Return: v, Params: []ID{i, b}},
		{Name: "varisnumeric", Return: b, Params: []ID{8}},
		{Name: "vartype", Return: i, Params: []ID{0}},
		{Name: "varisnull", Return: b, Params: []ID{99}},
		{Name: "variant.null", Return: v, Params: []ID{v}},
		{Name: "variant.unassigned", Return: b},
		{Name: "variant.nil", Return: v, Params: []ID{i}},
		{Name: "variant.box", Return: v, Params: []ID{s}},
		{Name: "variant.assign", Return: v, Params: []ID{v}},
		{Name: "variant.assign", Return: v, Params: []ID{v, b}},
		{Name: "variant.result", Return: b, Params: []ID{v}},
		{Name: "variant.unknown", Return: v, Params: []ID{v, v}},
	} {
		if r.bindVariant(&f) != nil {
			t.Errorf("accepted invalid builtin %+v", f)
		}
	}
}

func TestVariant_Kinds(t *testing.T) {
	r := variantRuntime(t)
	const v, i, s = variantID, variantIntID, variantStringID
	kind := variantCall(t, r, "vartype", i, v)
	asText := variantCall(t, r, "vartostr", s, v)
	parse := variantCall(t, r, "variant.nativeparse", v, s)
	nilView := interfaceView{}
	view := interfaceView{object: &Object{}}
	for _, tc := range []struct {
		value   any
		printed string
		code    int64
	}{
		{nil, "", 0}, {Null{}, "Null", 1}, {nilView, "nil", 0}, {view, "TInterfaceSymbol", 0},
		{TextOf("hello"), "hello", 256}, {true, "True", 11}, {int64(123), "123", 20}, {1.5, "1.5", 5},
		{parse(TextOf("123")), "123", 5}, {parse(TextOf("123.5")), "123.5", 5},
		{parse(TextOf(`"v"`)), "v", 8}, {parse(TextOf("false")), "False", 11},
		{parse(TextOf("null")), "null", 1}, {parse(TextOf("[]")), "[]", 8204}, {parse(TextOf("{}")), "{}", 9},
	} {
		x := tc.value
		if got := kind(x); got != tc.code {
			t.Errorf("VarType(%v) = %v, want %d", x, got, tc.code)
		}
		checkVariantKinds(t, r, x, tc.code)
		if got := r.printText(x); got != tc.printed {
			t.Errorf("print(%v) = %q, want %q", x, got, tc.printed)
		}
		want := tc.printed
		if x == (Null{}) {
			want = ""
		}
		if got := asText(x); got != TextOf(want) || r.Failed() {
			t.Errorf("VarToStr(%v) = %v, %v; want %q", x, got, r.Take(), want)
		}
	}
}

func checkVariantKinds(t *testing.T, r *Runtime, x any, code int64) {
	t.Helper()
	for _, check := range []struct {
		name string
		want bool
	}{
		{"varisempty", x == nil}, {"varisclear", x == nil}, {"varisnull", code == 1}, {"defined", x != nil},
		{"varisnumeric", code == 20 || code == 5}, {"varisstr", code == 256 || code == 8}, {"varisarray", code == 8204},
	} {
		if got := variantCall(t, r, check.name, variantBoolID, variantID)(x); got != check.want {
			t.Errorf("%s(%v) = %v, want %v", check.name, x, got, check.want)
		}
	}
}

func TestVariant_JSONOrder(t *testing.T) {
	r := variantRuntime(t)
	const v, i, s = variantID, variantIntID, variantStringID
	parse := variantCall(t, r, "variant.nativeparse", v, s)
	index := variantCall(t, r, "variant.index", v, v, i)
	member := variantCall(t, r, "variant.index", v, v, s)
	object := parse(TextOf(`{"b":12,"1":"hi","0":"zero","t":2,"b":44}`))
	if got := r.printText(object); got != `{"1":"hi","0":"zero","t":2,"b":44}` {
		t.Errorf("duplicate keys or numeric member order changed: %q", got)
	}
	if scalar(index(object, int64(0))) != TextOf("hi") || scalar(index(object, int64(1))) != TextOf("zero") || scalar(member(object, TextOf("b"))) != int64(44) {
		t.Error("object indexing disagrees with serialization")
	}
	const source = `[9223372036854775807,-9223372036854775808,1.25,true,"a\"b"]`
	if got := r.printText(parse(TextOf(source))); got != source {
		t.Errorf("JSON scalar values = %q, want %q", got, source)
	}
	if parse(TextOf("  \n ")) != nil || r.Failed() {
		t.Fatal("empty JSON must yield Unassigned")
	}
}

func TestVariant_JSONComparison(t *testing.T) {
	r := variantRuntime(t)
	const v, s, b = variantID, variantStringID, variantBoolID
	parse := variantCall(t, r, "variant.nativeparse", v, s)
	index := variantCall(t, r, "variant.index", v, v, s)
	eq := variantCall(t, r, "variant.eq", b, v, v)
	strict := variantCall(t, r, "variant.strict", b, v, v)
	for _, doc := range []string{
		`{}`, `[]`, `{"a":1,"b":true}`, `[{"x":null},"z"]`,
		`{"b":2,"1":null,"a":[true,"x"]}`,
		`{"🐧/":"\u000b","é":["\\u000a","ÿĀ","\/","\u001a"]}`,
		`[1.0000000000000002,0.00001,0.0001,1e100,-0.00,5e-324]`,
		`[9223372036854775807,9223372036854775808,-9223372036854775808,1.234567890123456e18]`,
	} {
		value, err := jsonvalue.Parse(doc)
		if err != nil {
			t.Fatal(err)
		}
		want := jsonvalue.Stringify(value)
		a, other := parse(TextOf(doc)), parse(TextOf(doc))
		if got := r.printText(a); got != want {
			t.Errorf("serialization of %s = %s, want %s", doc, got, want)
		}
		if eq(a, other) != true || strict(a, other) != true || eq(a, TextOf(want)) != true || eq(TextOf(want), a) != true {
			t.Errorf("comparison mismatch for %s", doc)
		}
	}
	a := parse(TextOf(`{"a":1,"b":2}`))
	other := parse(TextOf(`{"b":2,"a":1}`))
	if eq(a, other) != false || strict(a, other) != false || scalar(index(a, TextOf("a"))) != int64(1) || r.Failed() {
		t.Fatal("lost order or mutation after comparison", r.Take())
	}
}

func TestVariant_JSONMembers(t *testing.T) {
	r := variantRuntime(t)
	const v, i, s = variantID, variantIntID, variantStringID
	parse := variantCall(t, r, "variant.nativeparse", v, s)
	index := variantCall(t, r, "variant.index", v, v, i)
	member := variantCall(t, r, "variant.index", v, v, s)
	obj := parse(TextOf(`{"Items":[9007199254740993,null,{"a":"<ok>"},["😀a"]],"length":"custom","__proto__":false}`))
	array := member(obj, TextOf("Items"))
	if got := r.printText(array); got != `[9007199254740993,null,{"a":"<ok>"},["\uD83D\uDE00a"]]` {
		t.Errorf("nested array = %q", got)
	}
	if scalar(index(array, int64(0))) != int64(9007199254740993) || scalar(index(array, int64(1))) != (Null{}) {
		t.Error("lost nested integer or JSON null")
	}
	if scalar(member(obj, TextOf("__proto__"))) != false || member(obj, TextOf("items")) != nil || member(obj, TextOf("constructor")) != nil {
		t.Error("object member lookup must use exact, own keys")
	}
	for _, n := range []int64{-1, 4, math.MaxInt64} {
		if index(array, n) != nil {
			t.Errorf("array index %d unexpectedly present", n)
		}
	}
	if member(array, TextOf("length")) != nil || member(index(array, int64(1)), TextOf("toString")) != nil || index(nil, int64(0)) != nil {
		t.Error("exposed missing member")
	}
}

func TestVariant_JSONLength(t *testing.T) {
	r := variantRuntime(t)
	const v, i, s = variantID, variantIntID, variantStringID
	parse := variantCall(t, r, "variant.nativeparse", v, s)
	index := variantCall(t, r, "variant.index", v, v, i)
	member := variantCall(t, r, "variant.index", v, v, s)
	length := variantCall(t, r, "variant.lengthmember", v, v, s)
	obj := parse(TextOf(`{"Items":["😀a"],"length":"custom"}`))
	array := member(obj, TextOf("Items"))
	word := index(array, int64(0))
	for _, tc := range []struct {
		value, want any
		code        int64
	}{
		{length(array, TextOf("Length")), int64(1), 5},
		{length(word, TextOf("length")), int64(2), 5},
		{length(obj, TextOf("length")), TextOf("custom"), 8},
		{length(TextOf("😀a"), TextOf("Length")), int64(2), 20},
	} {
		if scalar(tc.value) != tc.want || variantType(tc.value) != tc.code {
			t.Errorf("wrong Length value %v (VarType %d), want %v (%d)", scalar(tc.value), variantType(tc.value), tc.want, tc.code)
		}
	}
	a := r.NewArray(8, 1)
	a.Cells[0].Value = int64(55)
	if length(a, TextOf("length")) != int64(1) || index(a, int64(0)) != int64(55) || index(a, int64(1)) != nil {
		t.Error("wrong native array length or index")
	}
}

func TestVariant_JSONInvalid(t *testing.T) {
	r := variantRuntime(t)
	parse := variantCall(t, r, "variant.nativeparse", variantID, variantStringID)
	for _, s := range []string{"{", "[1,", `{"a":}`, "1e9999", "[1e9999]", "true trailing", "null null", strings.Repeat("[", 2000) + strings.Repeat("]", 2000)} {
		got := parse(TextOf(s))
		if e := r.Take(); got != nil || e == nil || e.Message == "" || e.Position != r.At {
			t.Errorf("invalid JSON %.20q = %v, %+v", s, got, e)
		}
	}
}

func TestVariant_Arithmetic(t *testing.T) {
	r := variantRuntime(t)
	const v, i, s, b, d = variantID, variantIntID, variantStringID, variantBoolID, variantFloatID
	for _, tc := range []struct {
		a     any
		b     any
		want  any
		op    string
		left  ID
		right ID
	}{
		{int64(9007199254740992), int64(1), int64(9007199254740993), "add", v, i},
		{int64(math.MaxInt64), int64(1), int64(math.MinInt64), "add", i, v},
		{true, TextOf("!"), TextOf("True!"), "add", v, s},
		{TextOf("x"), int64(3), TextOf("x3"), "add", s, v},
		{int64(3), 1.75, 4.75, "add", v, d},
		{int64(3), 1.75, 1.25, "sub", v, v},
		{int64(3), int64(5), int64(-2), "sub", v, v},
		{1.5, int64(5), 7.5, "mul", d, v},
		{int64(3), int64(5), int64(15), "mul", v, i},
		{int64(3), int64(2), 1.5, "div", i, v},
		{int64(5), int64(2), 2.5, "checkeddiv", v, i},
		{int64(-7), int64(3), int64(-2), "intdiv", v, v},
		{int64(-7), int64(3), int64(-1), "mod", v, i},
		{int64(-2), 2.0, 0.0, "mod", v, d},
		{int64(7), 2.75, 1.5, "mod", v, d},
		{int64(1), int64(math.MaxInt64), int64(0), "shl", v, i},
		{int64(-3), int64(2), int64(-1), "shr", v, i},
		{false, true, true, "or", b, v},
		{true, int64(0), false, "and", v, v},
		{true, false, true, "xor", v, b},
		{int64(7), int64(2), int64(7), "or", v, v},
		{int64(7), int64(2), int64(2), "and", v, v},
		{int64(7), int64(2), int64(5), "xor", v, v},
	} {
		got := variantCall(t, r, "variant."+tc.op, v, tc.left, tc.right)(tc.a, tc.b)
		if got != tc.want || r.Failed() {
			t.Errorf("%v %s %v = %v, %v; want %v", tc.a, tc.op, tc.b, got, r.Take(), tc.want)
		}
	}
}

func TestVariant_Unary(t *testing.T) {
	r := variantRuntime(t)
	const v, b = variantID, variantBoolID
	if got := variantCall(t, r, "variant.null", v)(); got != (Null{}) {
		t.Errorf("null = %v", got)
	}
	neg := variantCall(t, r, "variant.neg", v, v)
	if neg(int64(math.MinInt64)) != int64(math.MinInt64) || neg(5.5) != -5.5 {
		t.Error("wrong unary minus")
	}
	truth := variantCall(t, r, "variant.truthy", b, v)
	if truth(nil) != false || truth(Null{}) != false || truth(interfaceView{}) != false || truth(TextOf("false")) != true {
		t.Error("wrong Variant truth conversion")
	}
}

func TestVariant_ResultBinding(t *testing.T) {
	r := variantRuntime(t)
	const v, b = variantID, variantBoolID
	not := variantCall(t, r, "variant.not", v, v)
	result := variantCall(t, r, "variant.result", v, v)
	box := variantCall(t, r, "variant.box", v, v)
	assign := variantCall(t, r, "variant.assign", v, v, v)
	raw := result(int64(7))
	if not(assign(raw, int64(2))) != int64(-3) || not(assign(int64(2), raw)) != false {
		t.Error("reassignment changed destination binding")
	}
	if not(raw) != int64(-8) || not(box(raw)) != false || not(true) != false || not(false) != true {
		t.Error("wrong unary not")
	}
	logical := variantCall(t, r, "variant.not", b, v)
	if logical(int64(7)) != false || logical(raw) != false {
		t.Error("wrong logical not")
	}
	if variantType(raw) != 20 || r.printText(raw) != "7" {
		t.Error("raw result changed its scalar type or text")
	}
}

func TestVariant_Comparisons(t *testing.T) {
	r := variantRuntime(t)
	const v, i, s, b, d = variantID, variantIntID, variantStringID, variantBoolID, variantFloatID
	unassigned := variantCall(t, r, "variant.unassigned", v)()
	boxedNil := variantCall(t, r, "variant.nil", v)()
	for _, tc := range []struct {
		a     any
		b     any
		op    string
		left  ID
		right ID
		want  bool
	}{
		{int64(9007199254740993), TextOf("9007199254740993"), "eq", v, s, true},
		{int64(1), float64(1), "eq", v, v, true},
		{int64(1), float64(1), "strict", v, v, false},
		{int64(1), TextOf("1"), "strict", v, v, false},
		{int64(1), int64(1), "strict", v, v, true},
		{nil, Null{}, "eq", v, v, true},
		{nil, Null{}, "strict", v, v, false},
		{int64(0), nil, "eq", v, v, true},
		{nil, int64(0), "ne", v, v, false},
		{unassigned, int64(0), "eq", v, i, false},
		{int64(0), unassigned, "eq", v, v, false},
		{nil, unassigned, "strict", v, v, true},
		{boxedNil, int64(0), "eq", v, v, false},
		{boxedNil, nil, "strict", v, v, false},
		{boxedNil, Null{}, "strict", v, v, false},
		{boxedNil, unassigned, "eq", v, v, true},
		{interfaceView{}, boxedNil, "eq", v, v, true},
		{interfaceView{}, Null{}, "eq", v, v, true},
		{interfaceView{}, boxedNil, "strict", v, v, false},
		{int64(0), nil, "eq", i, v, true},
		{int64(1), TextOf("2"), "lt", i, v, true},
		{nil, int64(0), "eq", v, i, true},
		{nil, float64(0), "eq", v, d, true},
		{nil, Text(""), "eq", v, s, true},
		{Null{}, int64(0), "eq", v, i, false},
		{int64(1), TextOf("x"), "ne", v, s, true},
		{math.NaN(), math.NaN(), "eq", v, d, false},
		{TextOf("10"), TextOf("2"), "lt", v, v, true},
		{TextOf("x"), int64(9), "le", v, i, false},
		{TextOf("10"), int64(2), "gt", s, v, true},
		{int64(9007199254740993), int64(9007199254740992), "gt", v, v, true},
		{float64(5), int64(5), "ge", v, i, true},
		{math.NaN(), float64(5), "ge", v, d, false},
		{true, false, "le", v, b, false},
	} {
		got := variantCall(t, r, "variant."+tc.op, b, tc.left, tc.right)(tc.a, tc.b)
		if got != tc.want || r.Failed() {
			t.Errorf("%v %s %v = %v, %v; want %v", tc.a, tc.op, tc.b, got, r.Take(), tc.want)
		}
	}
}

func TestVariant_Conversions(t *testing.T) {
	r := variantRuntime(t)
	const v, i, s, b, d = variantID, variantIntID, variantStringID, variantBoolID, variantFloatID
	for _, tc := range []struct {
		value, want any
		code        int64
		src         ID
	}{
		{int64(123), TextOf("123"), 256, i},
		{1.75, int64(1), 3, d},
		{TextOf("false"), true, 11, s},
		{TextOf("3,5"), 3.5, 5, s},
		{Null{}, int64(0), 20, v},
		{nil, 0.0, 4, v},
		{true, variantCall(t, r, "variant.nil", v)(), 0, b},
	} {
		got := variantCall(t, r, "varastype", v, tc.src, i)(tc.value, tc.code)
		if got != tc.want || r.Failed() {
			t.Errorf("VarAsType(%v,%d) = %v, %v; want %v", tc.value, tc.code, got, r.Take(), tc.want)
		}
	}
	toInt := variantCall(t, r, "vartoint", i, v)
	toIntDef := variantCall(t, r, "vartointdef", i, s, i)
	if toInt(false) != int64(0) || toInt(TextOf("123")) != int64(123) || toIntDef(TextOf("12x"), int64(7)) != int64(7) {
		t.Error("variant integer conversion")
	}
	toFloat := variantCall(t, r, "vartofloat", d, v)
	toFloatDef := variantCall(t, r, "vartofloatdef", d, s, d)
	if toFloat(true) != 1.0 || toFloat(int64(3)) != 3.0 || toFloatDef(TextOf("bad"), 1.25) != 1.25 {
		t.Error("variant float conversion")
	}
}

func TestVariant_Errors(t *testing.T) {
	r := variantRuntime(t)
	const v, i, d, b = variantID, variantIntID, variantFloatID, variantBoolID
	for _, tc := range []struct {
		name, message string
		args          []any
		types         []ID
		out           ID
	}{
		{"variant.shl", "negative shift amount", []any{int64(2), int64(-1)}, []ID{v, i}, v},
		{"variant.checkeddiv", "Division by zero", []any{int64(7), float64(0)}, []ID{v, d}, v},
		{"variant.intdiv", "Division by zero", []any{int64(7), int64(0)}, []ID{v, i}, v},
		{"variant.mod", "Division by zero", []any{int64(7), int64(0)}, []ID{v, i}, v},
		{"variant.neg", "expected numeric Variant", []any{true}, []ID{v}, v},
		{"variant.not", "NOT operator requires Boolean or Integer operand, got FLOAT", []any{variantResult{1.0}}, []ID{v}, v},
		{"variant.not", "NOT operator requires Boolean or Integer operand, got STRING", []any{variantResult{TextOf("abc")}}, []ID{v}, v},
		{"variant.add", "cannot perform operation on unassigned Variant", []any{variantNil{}, int64(2)}, []ID{v, i}, v},
		{"vartoint", "cannot convert JSON to Integer", []any{&jsonValue{leaf: false}}, []ID{v}, i},
		{"vartofloat", "cannot convert JSON to Float", []any{&jsonValue{leaf: Null{}}}, []ID{v}, d},
		{"varastype", "cannot convert JSON to Boolean", []any{&jsonValue{leaf: int64(2)}, int64(11)}, []ID{v, i}, v},
		{"variant.add", "cannot perform operation on unassigned Variant", []any{nil, int64(2)}, []ID{v, i}, v},
		{"variant.lt", "cannot perform operation on unassigned Variant", []any{nil, Null{}}, []ID{v, v}, b},
		{"variant.ge", "cannot perform operation on unassigned Variant", []any{int64(1), &jsonValue{leaf: Null{}}}, []ID{i, v}, b},
		{"variant.sub", "incompatible Variant types for sub", []any{TextOf("bad"), int64(2)}, []ID{v, i}, v},
		{"varastype", "unsupported VarType code: 12345", []any{int64(2), int64(12345)}, []ID{i, i}, v},
		{"vartoint", "cannot convert string '12x' to Integer", []any{TextOf("12x")}, []ID{v}, i},
		{"vartofloat", "cannot convert string 'x' to Float", []any{TextOf("x")}, []ID{v}, d},
	} {
		got := variantCall(t, r, tc.name, tc.out, tc.types...)(tc.args...)
		if e := r.Take(); got != nil || e == nil || e.Message != tc.message || e.Position != r.At {
			t.Errorf("%s = %v, %+v; want %q at %+v", tc.name, got, e, tc.message, r.At)
		}
	}
}
