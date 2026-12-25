package rt

import (
	"math"
	"strings"
	"testing"
)

const (
	strInt      ID = 2
	strFloat    ID = 3
	strString   ID = 4
	strBool     ID = 5
	strVariant  ID = 7
	strArray    ID = 8
	strIntRef   ID = 9
	strFloatRef ID = 10
	strValues   ID = 11
	strStatic   ID = 12
	strFloats   ID = 13
	strMatrix   ID = 14
)

func stringsRuntime(t *testing.T) *Runtime {
	t.Helper()
	l := baseLayout()
	l.Types = append(l.Types, Type{Kind: Variant}, Type{Kind: ArrayKind, Elem: strString, Len: -1},
		Type{Kind: Address, Elem: strInt}, Type{Kind: Address, Elem: strFloat},
		Type{Kind: ArrayKind, Elem: strVariant, Len: -1}, Type{Kind: ArrayKind, Elem: strString, Len: 2},
		Type{Kind: ArrayKind, Elem: strFloat, Len: -1}, Type{Kind: ArrayKind, Elem: strArray, Len: -1})
	r, err := New(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.At = Position{Line: 3, Column: 7}
	return r
}

func stringsCall(t *testing.T, r *Runtime, name string, result ID, params ...ID) func(...any) any {
	t.Helper()
	f := &Function{Builtin: true, Name: name, Return: result, Params: params}
	call := r.Bind(f)
	if call == nil {
		t.Fatalf("rejected %s(%v) -> %d", name, params, result)
	}
	return func(args ...any) any { return call(r, args) }
}

func TestStrings_ParseSignatures(t *testing.T) {
	r := stringsRuntime(t)
	for _, name := range []string{"trystrtoint", "trystrtofloat"} {
		t.Run(name, func(t *testing.T) {
			for _, params := range [][]ID{nil, {strString}, {strIntRef}} {
				f := &Function{Builtin: true, Name: name, Return: strBool, Params: params}
				if r.Bind(f) != nil || r.bindTextParse(f) != nil {
					t.Errorf("accepted incomplete signature %s(%v)", name, params)
				}
			}
		})
	}
}

func TestStrings_InvalidSignatures(t *testing.T) {
	r := stringsRuntime(t)
	for _, f := range []Function{
		{Name: "unknown", Return: strString, Params: []ID{strString}},
		{Name: "trim", Return: strString, Params: []ID{strString, strInt}},
		{Name: "strfind", Return: strString, Params: []ID{strString, strString}},
		{Name: "strfind", Return: strInt, Params: []ID{strString, strInt}},
		{Name: "strsplit", Return: strStatic, Params: []ID{strString, strString}},
		{Name: "strsplit", Return: strValues, Params: []ID{strString, strString}},
		{Name: "string.characters", Return: strInt, Params: []ID{strString}},
		{Name: "strjoin", Return: strString, Params: []ID{strValues, strString}},
		{Name: "strreplacemacros", Return: strString, Params: []ID{strString, strValues}},
		{Name: "trystrtoint", Return: strBool, Params: []ID{strString, strFloatRef}},
		{Name: "trystrtofloat", Return: strBool, Params: []ID{strString, strFloat}},
		{Name: "ord", Return: strInt, Params: []ID{strBool}},
		{Name: "format", Return: strString, Params: []ID{strString}},
		{Name: "format", Return: strString, Params: []ID{strString, strInt}},
		{Name: "format", Return: strString, Params: []ID{strString, strMatrix}},
		{Name: "format.values", Return: strString, Params: []ID{strString, strFloatRef}},
		{Name: "string.index", Return: strString},
		{Name: "strsplit", Return: 99, Params: []ID{strString, strString}},
		{Name: "trystrtofloat", Return: strBool, Params: []ID{strString, 99}},
	} {
		if r.bindText(&f) != nil {
			t.Errorf("accepted invalid builtin %#v", f)
		}
	}
}

// Use Go literals for the table inputs. Binding still uses the concrete
// ABI types, including int64 for integers and UTF-16 for script text.
func stringsLiteral(v any) (ID, any) {
	switch x := v.(type) {
	case int:
		return strInt, int64(x)
	case int64:
		return strInt, x
	case string:
		return strString, TextOf(x)
	case Text:
		return strString, x
	case bool:
		return strBool, x
	case float64:
		return strFloat, x
	default:
		return strVariant, x
	}
}

type stringsCase struct {
	name string
	want any
	args []any
}

func checkStrings(t *testing.T, cases []stringsCase) {
	t.Helper()
	r := stringsRuntime(t)
	for _, tc := range cases {
		out, want := stringsLiteral(tc.want)
		types := make([]ID, len(tc.args))
		args := make([]any, len(tc.args))
		for i, arg := range tc.args {
			types[i], args[i] = stringsLiteral(arg)
		}
		got := stringsCall(t, r, tc.name, out, types...)(args...)
		if err := r.Take(); err != nil || got != want {
			t.Errorf("%s(%v) = %v, %v; want %v", tc.name, tc.args, got, err, want)
		}
	}
}

func TestStrings_UnitOperations(t *testing.T) {
	hi, lo := Text("\xd8\x3d"), Text("\xde\x00")
	checkStrings(t, []stringsCase{
		{"chr", "😀", []any{0x1f600}},
		{"chr", hi, []any{0xd83d}},
		{"ord", 0x1f600, []any{"😀!"}},
		{"ord", 0, []any{""}},
		{"string.index", lo, []any{"😀", 2}},
		{"string.set", hi + TextOf("x"), []any{"😀", 2, "xy"}},
		{"charat", "", []any{"abc", 0}},
		{"copy", "", []any{"abc", 0}},
		{"string.copy", "ab", []any{"abc", 0, 2}},
		{"substr", "abc", []any{"😀abc", 3}},
		{"midstr", "bc", []any{"abc", 2, int64(math.MaxInt64)}},
		{"substring", "ab", []any{"abc", 1, 3}},
		{"substring", "", []any{"abc", 2, int64(math.MinInt64)}},
		{"leftstr", hi, []any{"😀", 1}},
		{"rightstr", "", []any{"abc", int64(math.MinInt64)}},
		{"rightstr", "abc", []any{"abc", int64(math.MaxInt64)}},
		{"strdeleteleft", "bc", []any{"abc", 1}},
		{"strdeleteright", "abc", []any{"abc", int64(math.MinInt64)}},
		{"string.delete", "a", []any{"abc", 2, int64(math.MaxInt64)}},
		{"string.delete", "abc", []any{"abc", 0, 2}},
		{"string.insert", "xabc", []any{"x", "abc", int64(math.MinInt64)}},
		{"string.insert", "abcx", []any{"x", "abc", int64(math.MaxInt64)}},
		{"string.setlength", "a  ", []any{"a", 3}},
		{"string.setlength", "", []any{"a", -1}},
		{"stringofchar", "   ", []any{"", 3}},
		{"stringofstring", "abab", []any{"ab", 2}},
		{"dupestring", "", []any{"", int64(math.MaxInt64)}},
		{"padleft", "00x", []any{"x", 3, "01"}},
		{"padright", "ab", []any{"ab", 1}},
		{"quotedstr", "'a''b'", []any{"a'b"}},
		{"quotedstr", "\"a\"\"b\"", []any{"a\"b", "\""}},
		{"strreplace", "$&aa", []any{"aaaa", "aa", "$&", 1}},
		{"strreplace", "Ł䄀", []any{"Ł䄀", "䅁", "!"}},
		{"strreplace", "zacaza", []any{"bacaba", "ba", "za"}},
		{"reversestring", "cba", []any{"abc"}},
		{"trim", "word", []any{" \tword\r "}},
		{"trim", "abc", []any{"abcde", -1, 2}},
		{"trimleft", "word ", []any{" word "}},
		{"trimright", " word", []any{" word "}},
	})
	r := stringsRuntime(t)
	if got := stringsCall(t, r, "leftstr", strString, strVariant, strInt)(int64(123), int64(2)); got != TextOf("12") {
		t.Fatalf("LeftStr(Variant) = %v", got)
	}
}

func TestStrings_Search(t *testing.T) {
	checkStrings(t, []stringsCase{
		{"strbeginswith", false, []any{"abc", ""}},
		{"strendswith", true, []any{"abc", "bc"}},
		{"strcontains", true, []any{"", ""}},
		{"pos", 1, []any{"", "abc"}},
		{"posex", 2, []any{"aa", "aaaa", 2}},
		{"revpos", 4, []any{"ana", "banana"}},
		{"revpos", 0, []any{"䅁", "Ł䄀"}},
		{"revpos", 1, []any{"䅁", "䅁Ł䄀"}},
		{"strfind", 3, []any{"😀abc", "a"}},
		{"strfind", 0, []any{"abc", ""}},
		{"strbefore", "abc", []any{"abc", ""}},
		{"strafter", "", []any{"abc", ""}},
		{"strbeforelast", "ban", []any{"banana", "ana"}},
		{"strafterlast", "a", []any{"banana", "an"}},
		{"strbetween", "nana", []any{"banana", "ba", "naZ"}},
		{"strbetween", "na", []any{"banane", "ba", "ne"}},
		{"isdelimiter", true, []any{",:", "a:b", 2}},
		{"lastdelimiter", 6, []any{",:", "a:b;c:d"}},
		{"lastdelimiter", 0, []any{"!", "a:b;c:d"}},
		{"finddelimiter", -1, []any{"?", "a:b;c:d"}},
		{"finddelimiter", 6, []any{",:", "a:b;c:d", 3}},
		{"strmatches", true, []any{"file.txt", "f*e.???"}},
		{"strmatches", false, []any{"abc", "a.c"}},
		{"strmatches", true, []any{"😀", "??"}},
		{"strmatches", true, []any{"", "**"}},
		{"strmatches", true, []any{"aababa", "a*ba**"}},
		{"strmatches", false, []any{"aaaa", "a*b"}},
	})
}

func TestStrings_Unicode(t *testing.T) {
	high := Text("\xd8\x3d")
	checkStrings(t, []stringsCase{
		{"asciiuppercase", "éRIC", []any{"éric"}},
		{"asciilowercase", "Éric", []any{"ÉRIC"}},
		{"ansiuppercase", "ÉRIC", []any{"éric"}},
		{"lowercase", high + TextOf("é"), []any{high + TextOf("É")}},
		{"strisascii", false, []any{"étude"}},
		{"strisascii", true, []any{"\x00AZ"}},
		{"stripaccents", "ec", []any{"éç"}},
		{"normalizestring", "é", []any{"e\u0301"}},
		{"normalizestring", TextOf("é") + high + TextOf("ç"), []any{TextOf("e\u0301") + high + TextOf("c\u0327")}},
		{"normalize", "e\u0301", []any{"é", "nfkd"}},
		{"normalize", "e\u0301", []any{"é", "NFD"}},
		{"normalize", "1", []any{"①", "NFKC"}},
		{"sametext", true, []any{"É", "é"}},
		{"comparetext", 0, []any{"É", "é"}},
		{"comparestr", -1, []any{"😀", "\ue000"}},
		{"comparelocalestr", -1, []any{"côte", "coté", "fr", false}},
		{"comparelocalestr", -1, []any{"coté", "côté", "fr-FR"}},
		{"comparelocalestr", 1, []any{"côte", "coté", "en", false}},
		{"comparelocalestr", 1, []any{"Hello", "hello", "en", true}},
		{"comparelocalestr", 0, []any{"Hello", "hello"}},
	})
}

func TestStrings_Encoding(t *testing.T) {
	checkStrings(t, []stringsCase{
		{"strtohtml", "&lt;&gt;&quot;&#39;&amp;&nbsp;", []any{"<>\"'&\u00a0"}},
		{"strtohtmlattribute", "&#60;&#62;&#233;", []any{"<>é"}},
		{"strtohtmlattribute", "AZaz90Δ", []any{"AZaz90Δ"}},
		{"strtocsstext", "\\\"\\}", []any{"\"}"}},
		{"strtojson", `"\"\n\t<😀>"`, []any{"\"\n\t<😀>"}},
		{"strtojson", `"\ud83d"`, []any{Text("\xd8\x3d")}},
		{"strtoxml", "&apos;a\tb", []any{"'a\t\vb"}},
		{"strtoxml", "a&#11;b", []any{"a\vb", 1}},
		{"strtojson", `"\\\r\b\f\u0000"`, []any{"\\\r\b\f\x00"}},
	})
}

func TestStrings_Conversions(t *testing.T) {
	checkStrings(t, []stringsCase{
		{"inttostr", "-zz", []any{-1295, 36}},
		{"inttohex", "007B", []any{123, 4}},
		{"inttohex", strings.Repeat("F", 16), []any{-1}},
		{"inttobin", strings.Repeat("1", 64), []any{-1, 3}},
		{"bytesizetostr", "2.00 MB", []any{2 << 20}},
		{"strtoint", int64(math.MinInt64), []any{"-8000000000000000", 16}},
		{"strtoint", 255, []any{"0Xff", 16}},
		{"strtoint", 255, []any{"$ff", 16}},
		{"strtoint", int64(math.MaxInt64), []any{" 9223372036854775807 "}},
		{"strtointdef", 9, []any{"9223372036854775808", 9}},
		{"strtointdef", 35, []any{"z", 9, 36}},
		{"hextoint", 255, []any{"$ff"}},
		{"strtofloat", -1.25, []any{"-125e-2"}},
		{"strtofloatdef", 1.25, []any{"x", 1.25}},
		{"strtobool", true, []any{"000123"}},
		{"strtobool", false, []any{"no"}},
		{"strtobool", true, []any{"YeS"}},
		{"strtobool", false, []any{""}},
		{"strtobooldef", true, []any{"?", true}},
	})
	r := stringsRuntime(t)
	convert := stringsCall(t, r, "vartofloatdef", strFloat, strVariant, strFloat)
	for _, tc := range []struct {
		value any
		want  float64
	}{
		{nil, 2.5}, {Null{}, 0}, {TextOf("3,5"), 3.5}, {true, 1}, {false, 0}, {int64(5), 5}, {float64(3.125), 3.125}, {TextOf("bad"), 2.5},
	} {
		if got := convert(tc.value, 2.5); got != tc.want {
			t.Errorf("VarToFloatDef(%v) = %v, want %v", tc.value, got, tc.want)
		}
	}
}

func TestStrings_TryParse(t *testing.T) {
	r := stringsRuntime(t)
	parse := stringsCall(t, r, "trystrtoint", strBool, strString, strInt, strIntRef)
	ref := &Cell{Value: int64(1)}
	if parse(TextOf("ff"), int64(16), ref) != true || ref.Value != int64(255) {
		t.Fatalf("hex parse = %v", ref.Value)
	}
	if parse(TextOf("1"), int64(1), ref) != false || ref.Value != int64(255) {
		t.Fatal("invalid base wrote a value")
	}
	a := r.NewArray(strFloats, 1)
	floatRef := r.Index(a, 0)
	parseFloat := stringsCall(t, r, "trystrtofloat", strBool, strString, strFloatRef)
	if parseFloat(TextOf(".25"), floatRef) != true || r.Load(floatRef) != 0.25 {
		t.Fatal("did not update projected var parameter")
	}
	if parseFloat(TextOf("2x"), floatRef) != false || r.Load(floatRef) != 0.25 {
		t.Fatal("invalid float changed the destination")
	}
	r.Resize(a, 0)
	got := parseFloat(TextOf("1.0"), floatRef)
	if e := r.Take(); got != nil || e == nil || e.Message != "Upper bound exceeded! Index 0" {
		t.Errorf("stale destination = %v, %+v", got, e)
	}
}

func TestStrings_Arrays(t *testing.T) {
	r := stringsRuntime(t)
	split := stringsCall(t, r, "strsplit", strArray, strString, strString)
	join := stringsCall(t, r, "strjoin", strString, strArray, strString)
	for _, tc := range []struct {
		s, sep, want string
		n            int
	}{
		{"", "", "", 0}, {"", ",", "", 1}, {",aa,,b,", ",", "|aa||b|", 5}, {"ababa", "aba", "|ba", 2}, {"😀", "", "\ufffd|\ufffd", 2},
	} {
		a := split(TextOf(tc.s), TextOf(tc.sep)).(*Array)
		got := join(a, TextOf("|")).(Text).String()
		if got != tc.want || len(a.Cells) != tc.n {
			t.Errorf("split(%q,%q) = %q, %d", tc.s, tc.sep, got, len(a.Cells))
		}
	}
	if got := join(nil, TextOf("|")); got != Text("") {
		t.Errorf("join(nil) = %q", got)
	}
	chars := stringsCall(t, r, "string.characters", strArray, strString)(TextOf("a😀b")).(*Array)
	if got := join(chars, TextOf("|")); got != TextOf("a|😀|b") {
		t.Errorf("characters = %q", got)
	}
	macros := stringsCall(t, r, "strreplacemacros", strString, strString, strStatic, strString, strString)
	pairs := r.NewArray(strStatic, 2)
	pairs.Cells[0].Value, pairs.Cells[1].Value = TextOf("x"), TextOf("$&")
	if got := macros(TextOf("a<x><y>"), pairs, TextOf("<"), TextOf(">")); got != TextOf("a$&<y>") {
		t.Errorf("macros = %q", got)
	}
	symmetric := stringsCall(t, r, "strreplacemacros", strString, strString, strStatic, strString)
	if got := symmetric(TextOf("*x*"), pairs, TextOf("*")); got != TextOf("$&") {
		t.Errorf("symmetric macro = %q", got)
	}
	for _, s := range []string{"", "*y*"} {
		if got := symmetric(TextOf(s), pairs, TextOf("*")); got != TextOf(s) {
			t.Errorf("unexpected substitution = %q", got)
		}
	}
}

func TestStrings_Format(t *testing.T) {
	r := stringsRuntime(t)
	format := stringsCall(t, r, "format", strString, strString, strValues)
	a := r.NewArray(strValues, 3)
	a.Cells[0].Value, a.Cells[1].Value, a.Cells[2].Value = int64(7), TextOf("😀"), 1.25
	if got := format(TextOf("%3.3d %4s %.2f %%"), a); got != TextOf("007   😀 1.25 %") {
		t.Errorf("format = %q", got)
	}
	reals := stringsCall(t, r, "format.values", strString, strString, strFloat, strFloat, strFloat)
	if got := reals(TextOf("%6.2f/%.2f/%.2f"), -1e-14, -0.01, math.Copysign(0, -1)); got != TextOf("  0.00/-0.01/0.00") {
		t.Errorf("rounded signs: %q", got)
	}
	values := stringsCall(t, r, "format.values", strString, strString, strInt, strInt, strInt)
	if got := values(TextOf("%+05d/%x/%d"), int64(-2), int64(255), int64(9007199254740993)); got != TextOf("-0002/ff/9007199254740993") {
		t.Errorf("format.values = %q", got)
	}
	asOne := stringsCall(t, r, "format.values", strString, strString, strValues)
	if got := asOne(TextOf("(%s)"), a); got != TextOf("(7,😀,1.25)") {
		t.Errorf("format array as one value = %q", got)
	}
	if got := asOne(TextOf("%d"), a); got != nil {
		t.Errorf("formatted an array as an integer: %v", got)
	}
	if e := r.Take(); e == nil || e.Class != "EDelphi" || e.Message != "Format '%d' invalid or incompatible with argument" || e.Position != r.At {
		t.Errorf("format exception = %+v", e)
	}
}

func TestStrings_Errors(t *testing.T) {
	r := stringsRuntime(t)
	for _, tc := range []struct {
		name, message string
		args          []any
		result        ID
	}{
		{"chr", "Invalid codepoint: 1114112", []any{0x110000}, strString},
		{"chr", "Invalid codepoint: -1", []any{-1}, strString},
		{"string.index", "Lower bound exceeded! Index 0", []any{"ab", 0}, strString},
		{"string.set", "cannot assign empty string to string index", []any{"ab", 1, ""}, strString},
		{"strtoint", `"bad" is not a valid integer value`, []any{"bad"}, strInt},
		{"strtoint", `"z" is not a valid 64bit integer value in base 35`, []any{"z", 35}, strInt},
		{"strtoint", "Invalid base for string to integer conversion (1)", []any{"1", 1}, strInt},
		{"strtointdef", "StrToIntDef() base must be between 2 and 36, got 1", []any{"1", 7, 1}, strInt},
		{"inttostr", "IntToStr() base must be between 2 and 36, got 37", []any{1, 37}, strString},
		{"hextoint", `"!" is not a valid hexadecimal number`, []any{"!"}, strInt},
		{"strtofloat", `"bad" is not a valid floating point value`, []any{"bad"}, strFloat},
		{"strtoxml", "Unsupported character #11", []any{"a\vb", 2}, strString},
		{"stringofstring", "Invalid string length", []any{"a", int64(math.MaxInt64)}, strString},
		{"padleft", "Invalid string length", []any{"a", int64(math.MaxInt64)}, strString},
		{"inttohex", "Invalid string length", []any{1, int64(math.MaxInt64)}, strString},
	} {
		types := make([]ID, len(tc.args))
		for i, v := range tc.args {
			types[i], tc.args[i] = stringsLiteral(v)
		}
		got := stringsCall(t, r, tc.name, tc.result, types...)(tc.args...)
		if e := r.Take(); got != nil || e == nil || e.Position != r.At || e.Message != tc.message {
			t.Errorf("%s = %v, %+v; want %q at %+v", tc.name, got, e, tc.message, r.At)
		}
	}
}

func TestStrings_FormatBoundaries(t *testing.T) {
	r := stringsRuntime(t)
	values := stringsCall(t, r, "format.values", strString, strString, strString, strFloat)
	if got := values(TextOf("[%-3.1s] %f"), TextOf("😀"), 2.5); got != TextOf("[")+Text("\xd8\x3d")+TextOf("  ] 2.50") {
		t.Fatalf("format width and precision = %v", got)
	}
	format := stringsCall(t, r, "format", strString, strString, strValues)
	if got := format(TextOf("100%%"), nil); got != TextOf("100%") {
		t.Fatalf("percent escape = %v", got)
	}
	arg := r.NewArray(strValues, 1)
	arg.Cells[0].Value = TextOf("not numeric")
	if got := format(TextOf("%.3f"), arg); got != nil || r.Take() == nil {
		t.Errorf("accepted text as a float: %v", got)
	}
	arg.Cells[0].Value = int64(3)
	for _, s := range []string{"%", "%.f", "%d%d", "%q", "%1000001d", "%.1000001f", "%9223372036854775807d", "%%"} {
		got := format(TextOf(s), arg)
		if e := r.Take(); got != nil || e == nil || e.Class != "EDelphi" || e.Position != r.At {
			t.Errorf("malformed format %q => %v, %+v", s, got, e)
		}
	}
}

func TestStrings_SplitLimit(t *testing.T) {
	r := stringsRuntime(t)
	split := stringsCall(t, r, "strsplit", strArray, strString, strString)
	got := split(Text(strings.Repeat("\x00a", MaxElements+1)), Text(""))
	if e := r.Take(); got != nil || e == nil || e.Message != "Array length too large" || e.Position != r.At {
		t.Errorf("oversized split = %v, %+v", got, e)
	}
}

func TestStrings_NormalizeExpandedText(t *testing.T) {
	// U+2167 decomposes into four ASCII units. The final combining
	// sequence and the lone surrogate must survive chunk boundaries.
	s := strings.Repeat("Ⅷ", 2047) + "e\u0301"
	high := Text("\xd8\x3d")
	want := TextOf(strings.Repeat("VIII", 2047)+"é") + high + TextOf("VIII")
	r := stringsRuntime(t)
	normalize := stringsCall(t, r, "normalize", strString, strString, strString)
	if got := normalize(TextOf(s)+high+TextOf("Ⅷ"), TextOf("NFKC")); got != want || r.Failed() {
		t.Errorf("incorrect compatibility decomposition across a long span, error %v", r.Take())
	}
}
