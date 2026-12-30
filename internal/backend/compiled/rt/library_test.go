package rt

import "testing"

func TestLibrarySignatures(t *testing.T) {
	l := baseLayout()
	f := Function{Name: "print", Builtin: true, Return: 1, Params: []ID{2, 4, 5}}
	if !l.signature(&f, Void, Integer, String, Boolean) || l.signature(&f, Void, Integer, String) || l.signature(&f, Void, Boolean, String, Integer) || l.signature(&f, Integer, Integer, String, Boolean) {
		t.Fatal("incorrect signature comparison")
	}
	if l.TypeKind(1234) != Invalid {
		t.Fatal("missing type has a kind")
	}
	if l.Bind(&f) == nil {
		t.Fatal("missing print binding")
	}
	for _, bad := range []Function{
		{Builtin: true, Name: "print", Return: 2, Params: []ID{2}},
		{Builtin: true, Name: "abs", Return: 2, Params: []ID{4}},
		{Name: "print", Return: 1, Params: []ID{2}},
		{Builtin: true, Name: "missing", Return: 1},
	} {
		if l.Bind(&bad) != nil {
			t.Fatalf("invalid signature accepted: %+v", bad)
		}
	}
}

func TestLibraryValues(t *testing.T) {
	r, err := New(baseLayout(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		v    any
		want string
	}{{int64(9007199254740993), "9007199254740993"}, {true, "True"}, {float64(1.75), "1.75"}, {TextOf("a🚀"), "a🚀"}, {nil, ""}, {Null{}, ""}} {
		if got := r.StringValue(tc.v).String(); got != tc.want {
			t.Errorf("%v: %q, want %q", tc.v, got, tc.want)
		}
	}
	if n := r.IntegerValue(TextOf("  -903x")); n != -903 {
		t.Error(n)
	}
	if n := r.NumberValue(TextOf("  1.25e2x")); n != 125 {
		t.Error(n)
	}
	if r.Failed() {
		t.Fatal(r.Take())
	}
	r.IntegerValue(TextOf("bad"))
	if r.Take() == nil {
		t.Fatal("invalid number accepted")
	}
	if !r.Equal(int64(7), float64(7)) || r.Equal(nil, int64(0)) {
		t.Fatal("incorrect variant equality")
	}
}

func TestLibraryClosure(t *testing.T) {
	l := baseLayout()
	l.Functions = append(l.Functions, Function{Name: "sum", Return: 2, Params: []ID{2, 2}})
	r, err := New(l, func(_ ID, args []any) any { return args[0].(int64) + args[1].(int64) })
	if err != nil {
		t.Fatal(err)
	}
	c := r.BindClosure(3, []any{int64(7)})
	if got := r.Invoke(c, []any{int64(9)}); got != int64(16) {
		t.Fatal(got)
	}
	r.Invoke(nil, nil)
	if e := r.Take(); e == nil || e.Message != "Function pointer is nil" {
		t.Fatal(e)
	}
}
