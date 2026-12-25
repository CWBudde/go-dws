package ir

import (
	"math"
	"os"
	"testing"
)

func TestDump_Golden(t *testing.T) {
	for _, tc := range []struct {
		build func() *Module
		name  string
	}{
		{dumpDiamond, "diamond"},
		{dumpLoop, "loop"},
		{dumpUnwind, "unwind"},
		{dumpCalls, "calls"},
		{dumpLiterals, "literals"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want, err := os.ReadFile("testdata/" + tc.name + ".golden")
			if err != nil {
				t.Fatal(err)
			}
			// Rebuild with fresh pointer identities as well as dumping twice.
			for range 2 {
				m := tc.build()
				if err := Verify(m); err != nil {
					t.Fatal(err)
				}
				got := Dump(m)
				if got != string(want) {
					t.Fatalf("got:\n%s\nwant:\n%s", got, want)
				}
				if got != Dump(m) {
					t.Fatal("dump changed on repeated call")
				}
			}
		})
	}
}

func dumpDiamond() *Module {
	m := new(Module)
	f := m.AddFunction("choose", Int)
	flag := f.AddParam("flag", Bool)
	entry := f.AddBlock("entry")
	yes := f.AddBlock("arm")
	no := f.AddBlock("arm")
	join := f.AddBlock("join")
	NewBuilder(entry).Branch(flag, yes, no)
	y := NewBuilder(yes)
	a := y.Const(Int, int64(1))
	y.Jump(join)
	n := NewBuilder(no)
	b := n.Const(Int, int64(-1))
	n.Jump(join)
	j := NewBuilder(join)
	chosen := j.Phi(Int, Input{From: yes, Value: a}, Input{From: no, Value: b})
	chosen.Result.Name = "selected"
	j.Return(chosen.Result)
	return m
}

func dumpLoop() *Module {
	m := new(Module)
	f := m.AddFunction("count", Int)
	limit := f.AddParam("limit", Int)
	entry := f.AddBlock("")
	header := f.AddBlock("header")
	body := f.AddBlock("body")
	exit := f.AddBlock("exit")

	e := NewBuilder(entry)
	zero := e.Const(Int, int64(0))
	e.Jump(header)
	h := NewBuilder(header)
	i := h.Phi(Int, Input{From: entry, Value: zero})
	h.Branch(h.Emit(OpLt, Bool, i.Result, limit), body, exit)
	b := NewBuilder(body)
	next := b.Emit(OpAdd, Int, i.Result, b.Const(Int, int64(1)))
	b.Jump(header)
	i.AddInput(body, next)
	NewBuilder(exit).Return(i.Result)
	return m
}

func dumpUnwind() *Module {
	m := new(Module)
	work := m.AddFunction("work", Void)
	work.Builtin = true
	f := m.AddFunction("guard", Void)
	resource := f.AddParam("resource", String)
	entry := f.AddBlock("entry")
	protected := f.AddBlock("try")
	normal := f.AddBlock("normal")
	cleanup := f.AddBlock("cleanup")
	handler := f.AddBlock("except")
	outer := f.AddRegion(Catch, handler, nil)
	inner := f.AddRegion(Finally, cleanup, outer)
	protected.Region = inner
	normal.Region = outer
	cleanup.Region = outer

	e := NewBuilder(entry)
	e.Effect(OpRetain, resource)
	e.Jump(protected)
	p := NewBuilder(protected)
	p.Call(work)
	p.Jump(normal)
	n := NewBuilder(normal)
	n.Effect(OpRelease, resource)
	n.Return(nil)
	c := NewBuilder(cleanup)
	ex := c.Emit(OpException, Exception)
	c.Effect(OpRelease, resource)
	c.Throw(ex)
	h := NewBuilder(handler)
	h.Emit(OpException, Exception)
	h.Return(nil)
	return m
}

func dumpCalls() *Module {
	m := new(Module)
	count := m.AddGlobal("count", Int)
	addr := m.AddType(TypeDef{Kind: AddressType, Elem: Int})
	base := m.AddType(TypeDef{Kind: ClassType, Name: "base"})
	obj := m.AddType(TypeDef{Kind: ClassType, Name: "child", Parent: base, Fields: []Field{{Name: "n", Type: Int}}})
	iface := m.AddType(TypeDef{Kind: InterfaceType, Name: "reader"})
	arr := m.AddType(TypeDef{Kind: ArrayType, Elem: Int, Low: -2, Len: 5})

	main := m.AddFunction("main", Void)
	read := m.AddFunction("get", Int)
	read.Builtin = true
	read.AddParam("self", obj)
	other := m.AddFunction("get", Int)
	other.Builtin = true
	other.AddParam("self", iface)
	printNumber := m.AddFunction("print", Void)
	printNumber.Builtin = true
	printNumber.AddParam("value", Float)

	b := NewBuilder(main.AddBlock(""))
	v := b.Emit(OpNew, obj)
	b.Effect(OpRetain, v)
	self := b.Emit(OpConvert, iface, v)
	x := b.Dispatch(OpVirtualCall, read, 2, v)
	y := b.Dispatch(OpInterfaceCall, other, 0, self)
	field := b.Field(v, 0, addr)
	b.Effect(OpStore, field, x)
	global := b.Global(count, addr)
	b.Effect(OpStore, global, b.Emit(OpLoad, Int, field))
	a := b.Emit(OpArray, arr)
	idx := b.Emit(OpIndex, addr, a, b.Const(Int, int64(-2)))
	b.Effect(OpStore, idx, y)
	b.Call(printNumber, b.Emit(OpConvert, Float, b.Emit(OpLoad, Int, idx)))
	b.Effect(OpRelease, v)
	b.Return(nil)
	return m
}

func dumpLiterals() *Module {
	m := new(Module)
	enum := m.AddType(TypeDef{Kind: EnumType, Name: "kind"})
	set := m.AddType(TypeDef{Kind: SetType, Elem: enum})
	record := m.AddType(TypeDef{Kind: RecordType, Fields: []Field{{Name: "a\tb", Type: set}}})
	arr := m.AddType(TypeDef{Kind: ArrayType, Elem: record, Len: -1})
	f := m.AddFunction("say \"hi\"\n", Variant)
	b := NewBuilder(f.AddBlock("x\ny"))
	b.Const(Bool, true)
	b.Const(String, "ß\n\t\"\\\x00")
	b.Const(Float, math.Copysign(0, -1))
	b.Const(Float, 1.25)
	b.Const(Float, math.Float64frombits(0x7ff8000000000042))
	b.Const(arr, nil)
	b.Return(b.Const(Variant, nil))
	return m
}

func TestDump_OpNames(t *testing.T) {
	seen := make(map[string]bool)
	for op := OpConst; int(op) < len(opNames); op++ {
		name := op.String()
		if seen[name] || opNames[op] == "" {
			t.Fatalf("duplicate or missing mnemonic for opcode %d", op)
		}
		seen[name] = true
	}
	if Op(255).String() != "op(255)" || Op(0).String() != "op(0)" {
		t.Fatal("expected unknown opcodes to include their number")
	}
}
