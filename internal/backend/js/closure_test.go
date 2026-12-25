package js_test

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/token"
)

func TestEmit_ClosureArguments(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	ptr := m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: ir.Int})
	record := m.AddType(ir.TypeDef{Kind: ir.RecordType, Fields: []ir.Field{{Type: ir.Int}}})
	typ := m.AddType(ir.TypeDef{Kind: ir.FunctionType, Params: []ir.Type{ptr}, Return: ir.Void})
	add := m.AddFunction("add", ir.Void)
	r := add.AddParam("captured", record)
	arg := add.AddParam("counter", ptr)
	body := ir.NewBuilder(add.AddBlock("start"))
	inc := body.Emit(ir.OpLoad, ir.Int, body.Field(r, 0, ptr))
	old := body.Emit(ir.OpLoad, ir.Int, arg)
	body.Effect(ir.OpStore, arg, body.Emit(ir.OpAdd, ir.Int, old, inc))
	body.Return(nil)
	x := b.Emit(ir.OpNew, record)
	b.Effect(ir.OpStore, b.Field(x, 0, ptr), b.Const(ir.Int, int64(9)))
	fn := b.ClosureAt(token.Position{}, typ, add, x)
	b.Effect(ir.OpStore, b.Field(x, 0, ptr), b.Const(ir.Int, int64(15)))
	v := b.Emit(ir.OpAlloc, ptr)
	b.InvokeAt(token.Position{}, ir.Void, fn, v)
	b.InvokeAt(token.Position{}, ir.Void, fn, v)
	b.Call(printer(m, ir.Int), b.Emit(ir.OpLoad, ir.Int, v))
	b.Return(nil)
	execute(t, emit(t, m), ".js", "18", "")
}

func TestEmit_MethodReferences(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	ptr := m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: ir.Int})
	box := m.AddType(ir.TypeDef{Kind: ir.ClassType, Fields: []ir.Field{{Type: ir.Int}}})
	typ := m.AddType(ir.TypeDef{Kind: ir.FunctionType, Params: []ir.Type{ir.Int}, Return: ir.Int})
	method := func() *ir.Function {
		f := m.AddFunction("step", ir.Int)
		self := f.AddParam("self", box)
		delta := f.AddParam("n", ir.Int)
		body := ir.NewBuilder(f.AddBlock("start"))
		slot := body.Field(self, 0, ptr)
		next := body.Emit(ir.OpAdd, ir.Int, body.Emit(ir.OpLoad, ir.Int, slot), delta)
		body.Effect(ir.OpStore, slot, next)
		body.Return(next)
		return f
	}
	target := method()
	a, c := b.Emit(ir.OpNew, box), b.Emit(ir.OpNew, box)
	fn := b.ClosureAt(token.Position{}, typ, target, a)
	copyFn := b.ClosureAt(token.Position{}, typ, target, a)
	other := b.ClosureAt(token.Position{}, typ, target, c)
	different := b.ClosureAt(token.Position{}, typ, method(), a)
	out, bit := printer(m, ir.Int), printer(m, ir.Bool)
	b.Call(bit, b.Emit(ir.OpEq, ir.Bool, fn, copyFn))
	b.Call(bit, b.Emit(ir.OpNe, ir.Bool, fn, other))
	b.Call(bit, b.Emit(ir.OpEq, ir.Bool, fn, different))
	b.Call(bit, b.Emit(ir.OpEq, ir.Bool, fn, b.Const(typ, nil)))
	for _, v := range []*ir.Value{fn, copyFn, other} {
		b.Call(out, b.InvokeAt(token.Position{}, ir.Int, v, b.Const(ir.Int, int64(4))))
	}
	b.Return(nil)
	execute(t, emit(t, m), ".js", "TrueTrueFalseFalse484", "")
}

func TestEmit_ClosureLifetime(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	obj, ptr := trackedObject(m)
	typ := m.AddType(ir.TypeDef{Kind: ir.FunctionType, Return: ir.String})
	read := m.AddFunction("read", ir.String)
	self := read.AddParam("self", obj)
	body := ir.NewBuilder(read.AddBlock("start"))
	body.Return(body.Emit(ir.OpLoad, ir.String, body.Field(self, 0, ptr)))
	x := b.Emit(ir.OpNew, obj)
	b.Effect(ir.OpRetain, x)
	b.Effect(ir.OpStore, b.Field(x, 0, ptr), b.Const(ir.String, "object"))
	fn := b.ClosureAt(token.Position{}, typ, read, x)
	b.Effect(ir.OpRetain, fn)
	b.Effect(ir.OpRelease, x)
	out := printer(m, ir.String)
	b.Call(out, b.InvokeAt(token.Position{}, ir.String, fn))
	b.Call(out, b.Const(ir.String, "|"))
	b.Effect(ir.OpRelease, fn)
	b.Return(nil)
	execute(t, emit(t, m), ".js", "object|object", "")
}

func TestEmit_NilFunction(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	typ := m.AddType(ir.TypeDef{Kind: ir.FunctionType, Return: ir.Void})
	addr := m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: typ})
	unassigned := b.Emit(ir.OpLoad, typ, b.Emit(ir.OpAlloc, addr))
	b.Call(printer(m, ir.Bool), b.Emit(ir.OpEq, ir.Bool, unassigned, b.Const(typ, nil)))
	b.InvokeAt(token.Position{Line: 7, Column: 2}, ir.Void, unassigned)
	b.Return(nil)
	execute(t, emit(t, m), ".js", "True", "{\"message\":\"Function pointer is nil\",\"line\":7,\"column\":2}\n")
}

func TestEmit_SortCallback(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	a := m.AddType(ir.TypeDef{Kind: ir.ArrayType, Elem: ir.Int, Len: -1})
	ptr := m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: ir.Int})
	cmp := m.AddType(ir.TypeDef{Kind: ir.FunctionType, Params: []ir.Type{ir.Int, ir.Int}, Return: ir.Int})
	f := m.AddFunction("compare", ir.Int)
	dir := f.AddParam("direction", ir.Int)
	x, y := f.AddParam("a", ir.Int), f.AddParam("b", ir.Int)
	body := ir.NewBuilder(f.AddBlock("start"))
	body.Return(body.Emit(ir.OpMul, ir.Int, dir, body.Emit(ir.OpSub, ir.Int, x, y)))
	intVal := func(n int64) *ir.Value { return b.Const(ir.Int, n) }
	array := b.Emit(ir.OpArray, a, intVal(0))
	b.Call(intrinsic(m, "array.add", ir.Void, a, ir.Int, ir.Int, ir.Int), array, intVal(2), intVal(1), intVal(3))
	sort := intrinsic(m, "array.sort", a, a, cmp)
	for _, n := range []int64{1, -1} {
		callback := b.ClosureAt(token.Position{}, cmp, f, intVal(n))
		sorted := b.Call(sort, array, callback)
		first := b.Emit(ir.OpIndex, ptr, sorted, intVal(0))
		b.Call(printer(m, ir.Int), b.Emit(ir.OpLoad, ir.Int, first))
	}
	b.CallAt(token.Position{Line: 3, Column: 7}, sort, array, b.Const(cmp, nil))
	b.Return(nil)
	execute(t, emit(t, m), ".js", "13", "{\"message\":\"Function pointer is nil\",\"line\":3,\"column\":7}\n")
}
