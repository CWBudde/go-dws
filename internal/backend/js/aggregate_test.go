package js_test

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/token"
)

func TestEmit_AggregateStorage(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	addr := func(t ir.Type) ir.Type { return m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: t}) }
	integer := func(n int64) *ir.Value { return b.Const(ir.Int, n) }
	out := printer(m, ir.Int)
	p := addr(ir.Int)
	dynamic := m.AddType(ir.TypeDef{Kind: ir.ArrayType, Len: -1, Elem: ir.Int})
	pd := addr(dynamic)
	record := m.AddType(ir.TypeDef{Kind: ir.RecordType, Fields: []ir.Field{{Type: ir.Int}, {Type: dynamic}}})
	pr := addr(record)
	const low = -9007199254740993
	fixed := m.AddType(ir.TypeDef{Kind: ir.ArrayType, Low: low, Len: 2, Elem: record})
	pf := addr(fixed)
	a := b.Global(m.AddGlobal("a", fixed), pf)
	c := b.Emit(ir.OpAlloc, pf)
	first := func(v *ir.Value) *ir.Value { return b.Emit(ir.OpIndex, pr, v, integer(low)) }
	display := func(v *ir.Value) { b.Call(out, b.Emit(ir.OpLoad, ir.Int, v)) }
	// Keep an alias to the first field across assignment of the enclosing array.
	alias := b.Field(first(c), 0, p)
	r := b.Emit(ir.OpNew, record)
	b.Effect(ir.OpStore, b.Field(r, 0, p), integer(3))
	values := b.Emit(ir.OpArray, dynamic, integer(1))
	b.Effect(ir.OpStore, b.Field(r, 1, pd), values)
	b.Effect(ir.OpStore, first(a), r)
	b.Effect(ir.OpStore, c, b.Emit(ir.OpLoad, fixed, a))
	display(alias)
	change := m.AddFunction("change", ir.Void)
	ref := change.AddParam("ref", p)
	cb := ir.NewBuilder(change.AddBlock("start"))
	cb.Effect(ir.OpStore, ref, cb.Const(ir.Int, int64(7)))
	cb.Return(nil)
	b.Call(change, alias)
	display(b.Field(first(c), 0, p))
	display(b.Field(first(a), 0, p))
	display(b.Field(b.Emit(ir.OpIndex, pr, c, integer(low+1)), 0, p))
	b.Call(change, b.Emit(ir.OpIndex, p, values, integer(0)))
	shared := b.Emit(ir.OpLoad, dynamic, b.Field(first(c), 1, pd))
	display(b.Emit(ir.OpIndex, p, shared, integer(0)))
	get := m.AddFunction("get", fixed)
	gb := ir.NewBuilder(get.AddBlock("start"))
	gb.Return(gb.Emit(ir.OpLoad, fixed, gb.Global(m.Globals[0], pf)))
	b.Call(change, b.Field(first(b.Call(get)), 0, p))
	display(b.Field(first(a), 0, p))
	b.Effect(ir.OpStore, c, b.Emit(ir.OpArray, fixed))
	display(alias)
	b.Return(nil)
	execute(t, emit(t, m), ".js", "3730730", "")
}

func TestEmit_ArrayHelpers(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	a := m.AddType(ir.TypeDef{Kind: ir.ArrayType, Len: -1, Elem: ir.Int})
	p := m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: ir.Int})
	n := func(v int64) *ir.Value { return b.Const(ir.Int, v) }
	printInt := printer(m, ir.Int)
	printAt := func(v *ir.Value, i int64) {
		b.Call(printInt, b.Emit(ir.OpLoad, ir.Int, b.Emit(ir.OpIndex, p, v, n(i))))
	}
	v := b.Emit(ir.OpArray, a, n(0))
	b.Call(intrinsic(m, "array.add", ir.Void, a, ir.Int, ir.Int), v, n(3), n(5))
	b.Call(intrinsic(m, "array.insert", ir.Void, a, ir.Int, ir.Int), v, n(1), n(4))
	w := b.Call(intrinsic(m, "array.copy", a, a, ir.Int, ir.Int), v, n(1), n(99))
	b.Call(intrinsic(m, "array.delete", ir.Void, a, ir.Int), v, n(0))
	b.Call(intrinsic(m, "array.reverse", ir.Void, a), v)
	b.Call(intrinsic(m, "array.setlength", ir.Void, a, ir.Int), v, n(3))
	printAt(v, 0)
	printAt(v, 2)
	b.Call(printInt, b.Call(intrinsic(m, "array.indexof", ir.Int, a, ir.Int, ir.Int), v, n(4), n(1)))
	b.Effect(ir.OpStore, b.Emit(ir.OpIndex, p, v, n(1)), n(8))
	printAt(w, 0)
	b.Call(printInt, b.Emit(ir.OpLen, ir.Int, w))
	nilArray := b.Const(a, nil)
	b.Call(printInt, b.Emit(ir.OpLen, ir.Int, nilArray))
	b.Call(printer(m, ir.Bool), b.Emit(ir.OpNe, ir.Bool, nilArray, v))
	b.Return(nil)
	execute(t, emit(t, m), ".js", "501420True", "")
}

func TestEmit_IndexChecks(t *testing.T) {
	for _, tc := range []struct{ name, diagnostic string }{
		{"array", "{\"message\":\"Lower bound exceeded! Index -3\",\"line\":4,\"column\":9}\n"},
		{"string", "{\"message\":\"Upper bound exceeded! Index 5\",\"line\":4,\"column\":9}\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := new(ir.Module)
			b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
			pos := token.Position{Line: 4, Column: 9}
			if tc.name == "array" {
				a := m.AddType(ir.TypeDef{Kind: ir.ArrayType, Len: 2, Low: -2, Elem: ir.Int})
				p := m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: ir.Int})
				b.EmitAt(pos, ir.OpIndex, p, b.Emit(ir.OpArray, a), b.Const(ir.Int, int64(-3)))
			} else {
				set := intrinsic(m, "string.set", ir.String, ir.String, ir.Int, ir.String)
				get := intrinsic(m, "string.index", ir.String, ir.String, ir.Int)
				s := b.Call(set, b.Const(ir.String, "a😀b"), b.Const(ir.Int, int64(4)), b.Const(ir.String, "z"))
				b.CallAt(pos, get, s, b.Const(ir.Int, int64(5)))
			}
			b.Return(nil)
			execute(t, emit(t, m), ".js", "", tc.diagnostic)
		})
	}
}

func TestEmit_ArrayMath(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	a := m.AddType(ir.TypeDef{Kind: ir.ArrayType, Len: -1, Elem: ir.Float})
	v := b.Emit(ir.OpArray, a, b.Const(ir.Int, int64(1)))
	two := b.Const(ir.Float, 2.0)
	x := b.Call(intrinsic(m, "array.offset", a, a, ir.Float), v, two)
	y := b.Call(intrinsic(m, "array.multiply", a, a, ir.Float), x, two)
	z := b.Call(intrinsic(m, "array.reciprocal", a, a), y)
	b.Call(intrinsic(m, "array.multiplyadd", a, a, ir.Float, ir.Float), z, two, two)
	b.Call(printer(m, ir.Float), b.Call(intrinsic(m, "array.peek", ir.Float, a), v))
	b.Return(nil)
	execute(t, emit(t, m), ".js", "2.5", "")
}

func TestEmit_StringArraysAndReferences(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	a := m.AddType(ir.TypeDef{Kind: ir.ArrayType, Len: -1, Elem: ir.String})
	p := m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: ir.Int})
	stringValue := func(s string) *ir.Value { return b.Const(ir.String, s) }
	values := b.Call(intrinsic(m, "strsplit", a, ir.String, ir.String), stringValue("a,b"), stringValue(","))
	b.Call(intrinsic(m, "array.add", ir.Void, a, a), values, values)
	b.Call(printer(m, ir.String), b.Call(intrinsic(m, "strjoin", ir.String, a, ir.String), values, stringValue("-")))
	ref := b.Emit(ir.OpAlloc, p)
	success := b.Call(intrinsic(m, "trystrtoint", ir.Bool, ir.String, ir.Int, p), stringValue("101"), b.Const(ir.Int, int64(2)), ref)
	b.Call(printer(m, ir.Bool), success)
	b.Call(printer(m, ir.Int), b.Emit(ir.OpLoad, ir.Int, ref))
	b.Return(nil)
	execute(t, emit(t, m), ".js", "a-b-a-bTrue5", "")
}

func TestEmit_ExceptionMembers(t *testing.T) {
	m := new(ir.Module)
	f := m.AddFunction("entry", ir.Void)
	start, handler := f.AddBlock("start"), f.AddBlock("handler")
	start.Region = f.AddRegion(ir.Catch, handler, nil)
	b := ir.NewBuilder(start)
	b.EmitAt(token.Position{Line: 7, Column: 9}, ir.OpIntDiv, ir.Int, b.Const(ir.Int, int64(1)), b.Const(ir.Int, int64(0)))
	b.Return(nil)
	h := ir.NewBuilder(handler)
	exception := h.Emit(ir.OpException, ir.Exception)
	printText := printer(m, ir.String)
	h.Call(printText, h.Call(intrinsic(m, "exception.classname", ir.String, ir.Exception), exception))
	h.Call(printText, h.Call(intrinsic(m, "exception.message", ir.String, ir.Exception), exception))
	h.Return(nil)
	execute(t, emit(t, m), ".js", "ExceptionDivision by zero [line: 7, column: 9]", "")
}

func TestEmit_AggregatePrograms(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{"record fields", `type TData=record N: Integer; S: String; end;
 procedure Update(var i:Integer); begin Inc(i); end;
 var d:TData; var a:array of TData;
 d.N:=7; d.S:='a'; a.Add(d); Update(a[0].N);
 PrintLn(d.N); PrintLn(a[0].N); PrintLn(a[0].S);`, "7\n8\na\n"},
		{"static array", `var a:array[-2..-1] of Integer:=[3,4]; var b:=a;
 b[-1]:=9; for var x in a do PrintLn(x); PrintLn(b[-1]);`, "3\n4\n9\n"},
		{"numeric methods", `var a:array of Float; a.Add(2, 4); a.Multiply(2).Reciprocal;
 PrintLn(a.Peek);`, "0.125\n"},
		{"mixed argument array", `var i:=1; PrintLn(Format('%d %s', [i, 'abc']));`, "1 abc\n"},
		{"text iteration", `var s:='abc'; s[2]:='z'; for var c in s do PrintLn(c);`, "a\nz\nc\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			execute(t, emit(t, checked(t, tc.source, "")), ".js", tc.want, "")
		})
	}
}

func TestEmit_ArrayMutations(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{"array order", `var a:array of String; a.Add('c','a','','b'); a.Pack;
 PrintLn(a.Sort.Reverse.Join('')); PrintLn(a.Swap(0,1).Join('')); a.Move(1,2);
 PrintLn(a.Join('')); PrintLn(a.Contains('c')); PrintLn(a.Remove('a')); PrintLn(a.Join(''));
 a.Clear; PrintLn(a.Length);`, "cba\nbca\nbac\nTrue\n1\nbc\n0\n"},
		{"live reference", `var a:array of Integer;
 procedure Update(var i:Integer); begin
 a.Reverse; PrintLn(i); a.Clear; a.SetLength(1); PrintLn(i); i:=8;
 end;
 a.Add(1,2); Update(a[0]); PrintLn(a[0]);`, "2\n0\n8\n"},
		{"flatten", `var a:array of String; var v:array of Variant; a.Add('a','b'); v.Add(a); for var e in v do PrintLn(e);`, "a\nb\n"},
	} {
		t.Run(tc.name, func(t *testing.T) { execute(t, emit(t, checked(t, tc.source, "")), ".js", tc.want, "") })
	}
}

func TestEmit_ArrayConcat(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	a := m.AddType(ir.TypeDef{Kind: ir.ArrayType, Len: -1, Elem: ir.String})
	s := func(v string) *ir.Value { return b.Const(ir.String, v) }
	first := b.Emit(ir.OpArray, a, b.Const(ir.Int, int64(0)))
	b.Call(intrinsic(m, "array.add", ir.Void, a, ir.String), first, s("one"))
	second := b.Call(intrinsic(m, "array.concat", a, a, ir.String), first, s("two"))
	result := b.Call(intrinsic(m, "array.concat", a, a, a), second, first)
	b.Call(intrinsic(m, "array.clear", ir.Void, a), first)
	b.Call(printer(m, ir.String), b.Call(intrinsic(m, "strjoin", ir.String, a, ir.String), result, s(" ")))
	b.Return(nil)
	execute(t, emit(t, m), ".js", "one two one", "")
}

func TestEmit_ExplicitException(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	s := func(v string) *ir.Value { return b.Const(ir.String, v) }
	e := b.CallAt(token.Position{Line: 3, Column: 5}, intrinsic(m, "exception.create", ir.Exception, ir.String, ir.String), s("EMyError"), s("failure"))
	is := intrinsic(m, "exception.is", ir.Bool, ir.Exception, ir.String)
	printString, printBool := printer(m, ir.String), printer(m, ir.Bool)
	b.Call(printString, b.Call(intrinsic(m, "exception.classname", ir.String, ir.Exception), e))
	b.Call(printString, b.Call(intrinsic(m, "exception.message", ir.String, ir.Exception), e))
	for _, name := range []string{"exception", "emyerror", "other"} {
		b.Call(printBool, b.Call(is, e, s(name)))
	}
	b.Call(printer(m, ir.Variant), b.Call(intrinsic(m, "variant.null", ir.Variant)))
	b.Throw(e)
	execute(t, emit(t, m), ".js", "EMyErrorfailureTrueTrueFalseNull", "{\"message\":\"failure\",\"line\":3,\"column\":5}\n")
}
