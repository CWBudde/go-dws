package rt

import (
	"math"
	"strings"
	"testing"
)

func builtinFor(t *testing.T, l *Layout, name string, result ID, params ...ID) Builtin {
	t.Helper()
	fn := l.Bind(&Function{Name: name, Return: result, Params: params, Builtin: true})
	if fn == nil {
		t.Fatalf("missing builtin %s%v", name, params)
	}
	return fn
}

func TestScalarServices(t *testing.T) {
	l := baseLayout()
	l.Types = append(l.Types, Type{Kind: Variant})
	r, err := New(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		arg  any
		want any
		name string
		p    ID
	}{
		{true, TextOf("True"), "booltostr", 5}, {TextOf("b"), TextOf("False"), "booltostr", 7}, {1.5, TextOf("2"), "inttostr", 7}, {math.Copysign(0, -1), TextOf("0"), "floattostr", 7}, {TextOf("12,35"), TextOf("12.35"), "floattostr", 7}, {true, TextOf("1"), "floattostr", 7}, {TextOf("cat"), TextOf("cat"), "string", 7}, {true, int64(1), "ord", 5}, {TextOf("xx"), int64('x'), "ord", 7},
	} {
		out := ID(4)
		if tc.name == "ord" {
			out = 2
		}
		got := builtinFor(t, &l, tc.name, out, tc.p)(r, []any{tc.arg})
		if got != tc.want || r.Failed() {
			t.Errorf("%v=%v, %v", tc, got, r.Take())
		}
	}
	if got := builtinFor(t, &l, "floattostr", 4, 3, 2)(r, []any{1.5, int64(3)}); got != TextOf("1.500") {
		t.Error(got)
	}
	for _, name := range []string{"inttostr", "floattostr", "ord"} {
		out := ID(4)
		var arg any = TextOf("bad")
		if name == "ord" {
			out, arg = 2, nil
		}
		builtinFor(t, &l, name, out, 7)(r, []any{arg})
		if e := r.Take(); e == nil {
			t.Fatalf("%s accepted invalid input", name)
		}
	}
}

func TestObjectOutput(t *testing.T) {
	l := objectLayout()
	r, err := New(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	var output strings.Builder
	r.Output = &output
	writeLine := builtinFor(t, &l, "println", objVoid, objBase, objReader, objBase, objReader)
	child := r.NewObject(objChild)
	writeLine(r, []any{child, child, (*Object)(nil), nil})
	if got := output.String(); got != "Child instanceTInterfaceSymbolnilnil\n" || r.Failed() {
		t.Fatalf("got %q, failure %v", got, r.Take())
	}
}

func TestObjectServices(t *testing.T) {
	l := objectLayout()
	const boolean, addr, exception ID = 14, 15, 16
	l.Types = append(l.Types, Type{Kind: Boolean}, Type{Kind: Address, Elem: objBase}, Type{Kind: ExceptionKind})
	r, err := New(l, func(ID, []any) any { return nil })
	if err != nil {
		t.Fatal(err)
	}
	child := r.NewObject(objChild)
	cell := r.NewCell(objBase)
	builtinFor(t, &l, "object.assign", objVoid, addr, objBase)(r, []any{cell, child})
	if cell.Value != child || child.refs != 1 {
		t.Fatal("didn't retain object")
	}
	ex := builtinFor(t, &l, "exception.create", exception, objBaseRef, objString)(r, []any{ClassRef(objChild), TextOf("Boom!")})
	for _, tc := range []struct {
		want   any
		name   string
		params []ID
		args   []any
		ret    ID
	}{
		{TextOf("Child"), "object.classname", []ID{objBase}, []any{child}, objString},
		{TextOf("Child"), "object.classname", []ID{objBaseRef}, []any{ClassRef(objChild)}, objString},
		{ClassRef(objBase), "object.classparent", []ID{objChildRef}, []any{ClassRef(objChild)}, objBaseRef},
		{nil, "object.classparent", []ID{objBaseRef}, []any{ClassRef(objBase)}, objBaseRef},
		{true, "object.is", []ID{objBase, objInt}, []any{child, int64(objMarker)}, boolean},
		{false, "object.implements", []ID{objBase, objInt}, []any{child, int64(objMarker)}, boolean},
		{true, "object.inheritsfrom", []ID{objBaseRef, objBaseRef}, []any{ClassRef(objChild), ClassRef(objBase)}, boolean},
		{true, "object.equal", []ID{objReader, objWriter}, []any{child, child}, boolean},
		{true, "exception.is", []ID{objBaseRef, exception}, []any{ClassRef(objBase), ex}, boolean},
		{true, "exception.is", []ID{exception, objString}, []any{ex, TextOf("baSE")}, boolean},
		{false, "exception.is", []ID{exception, objString}, []any{ex, TextOf("other")}, boolean},
		{TextOf("Child"), "exception.classname", []ID{exception}, []any{ex}, objString},
		{TextOf("Boom!"), "exception.message", []ID{exception}, []any{ex}, objString},
		{ex, "exception.raised", []ID{exception}, []any{ex}, exception},
	} {
		if got := builtinFor(t, &l, tc.name, tc.ret, tc.params...)(r, tc.args); got != tc.want || r.Failed() {
			t.Errorf("%v=%v %v", tc, got, r.Take())
		}
	}
	builtinFor(t, &l, "object.free", objVoid, objBase)(r, []any{child})
	r.At = Position{Line: 3, Column: 9}
	r.Cast(r.NewObject(objBase), objChild, false)
	caught := r.Take()
	if got := builtinFor(t, &l, "exception.message", objString, exception)(r, []any{caught}); got != TextOf(`Cannot cast instance of type "Base" to class "Child" [line: 3, column: 9]`) {
		t.Errorf("wrong cast error: %v", got)
	}
	if !child.destroyed {
		t.Fatal("not freed")
	}
	for _, p := range []ID{objReader, objBaseRef, objBase} {
		builtinFor(t, &l, "object.classname", objString, p)(r, []any{nil})
		if r.Take() == nil {
			t.Fatal("nil object")
		}
	}
	for _, f := range []Function{
		{Name: "object.assign", Params: []ID{addr, objChild}, Return: objVoid, Builtin: true},
		{Name: "object.equal", Params: []ID{objBaseRef, objBase}, Return: boolean, Builtin: true},
		{Name: "object.is", Params: []ID{objInt, objInt}, Return: boolean, Builtin: true},
	} {
		if l.Bind(&f) != nil {
			t.Fatal("mistyped", f)
		}
	}
}

func TestBuiltinHandlerOverloads(t *testing.T) {
	l := objectLayout()
	l.Types[objBase].Name = "Exception"
	l.Types[objChild].Name = "EScriptError"
	l.Types[objLeaf].Name = "EScriptStackOverflow"
	boolean := ID(len(l.Types))
	exception := boolean + 1
	l.Types = append(l.Types, Type{Kind: Boolean}, Type{Kind: ExceptionKind})
	r, err := New(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	byClass := builtinFor(t, &l, "exception.is", boolean, objBaseRef, exception)
	byName := builtinFor(t, &l, "exception.is", boolean, exception, objString)
	for _, e := range []*Exception{
		r.NewException(TextOf("escriptstackoverflow"), TextOf("named")),
		r.NewException(ClassRef(objLeaf), TextOf("nominal")),
	} {
		for _, id := range []ID{objBase, objChild, objLeaf, objOther} {
			want := id != objOther
			if byClass(r, []any{ClassRef(id), e}) != want || byName(r, []any{e, TextOf(l.Types[id].Name)}) != want {
				t.Errorf("handler mismatch for %s as %s", e.Class, l.Types[id].Name)
			}
		}
		if got := r.Convert(exception, objChild, e); got != e || r.Failed() {
			t.Errorf("conversion to declared ancestor lost the exception: %v", r.Take())
		}
	}
}

func TestStackTrace(t *testing.T) {
	l := baseLayout()
	l.Functions[1].Name = ""
	s, err := Start(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.Enter(1, 1)
	s.At.Line, s.At.Column = 9, 2
	s.Enter(2, 1)
	s.At.Line, s.At.Column = 4, 3
	want := TextOf("next [line: 4, column: 3]\n [line: 9, column: 2]")
	if got := builtinFor(t, &l, "currentstacktrace", 4)(s.Runtime, nil); got != want {
		t.Fatal(got)
	}
	e := s.NewException(TextOf("Exception"), TextOf("explicit"))
	s.Fail("bad")
	fault := s.Take()
	s.Leave(0, 0)
	for _, x := range []*Exception{e, fault} {
		if got := builtinFor(t, &l, "exception.stacktrace", 4, 6)(s.Runtime, []any{x}); got != want {
			t.Error(got)
		}
	}
	message := builtinFor(t, &l, "exception.message", 4, 6)
	if message(s.Runtime, []any{e}) != TextOf("explicit") || message(s.Runtime, []any{fault}) != TextOf("bad in next [line: 4, column: 3]") {
		t.Fatal("wrong message")
	}
}
