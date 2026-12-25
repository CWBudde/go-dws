package wasm

import (
	"strconv"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/structure"
	"github.com/cwbudde/go-dws/pkg/token"
)

func printer(m *ir.Module, t ir.Type) *ir.Function {
	fn := m.AddFunction("Print", ir.Void)
	fn.Builtin = true
	fn.AddParam("value", t)
	return fn
}

func TestEmit_Irreducible(t *testing.T) {
	m := new(ir.Module)
	f := m.AddFunction("main", ir.Void)
	output := printer(m, ir.String)
	first, left, right, last := f.AddBlock("first"), f.AddBlock("left"), f.AddBlock("right"), f.AddBlock("last")
	start := ir.NewBuilder(first)
	start.Branch(start.Const(ir.Bool, true), left, right)
	a := ir.NewBuilder(left)
	a.Call(output, a.Const(ir.String, "left"))
	a.Jump(right)
	b := ir.NewBuilder(right)
	b.Call(output, b.Const(ir.String, "right"))
	b.Branch(b.Const(ir.Bool, false), left, last)
	ir.NewBuilder(last).Return(nil)
	tree, err := structure.Build(m)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := tree.Functions[0].Body[0].(*structure.Dispatch); !ok {
		t.Fatal("expected dispatcher")
	}
	if got := runModule(t, m); got.Failure != nil || got.Output != "leftright" {
		t.Fatalf("got %+v", got)
	}
}

func TestEmit_Callback(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	ptr := m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: ir.Bool})
	typ := m.AddType(ir.TypeDef{Kind: ir.FunctionType, Params: []ir.Type{ptr}, Return: ir.Bool})
	toggle := m.AddFunction("toggle", ir.Bool)
	x := toggle.AddParam("x", ptr)
	body := ir.NewBuilder(toggle.AddBlock("start"))
	next := body.Emit(ir.OpNot, ir.Bool, body.Emit(ir.OpLoad, ir.Bool, x))
	body.Effect(ir.OpStore, x, next)
	body.Return(next)
	slot := b.Emit(ir.OpAlloc, ptr)
	fn := b.ClosureAt(token.Position{}, typ, toggle)
	output := printer(m, ir.Bool)
	b.Call(output, b.InvokeAt(token.Position{}, ir.Bool, fn, slot))
	b.Call(output, b.Emit(ir.OpLoad, ir.Bool, slot))
	b.Call(output, b.InvokeAt(token.Position{}, ir.Bool, fn, slot))
	b.Return(nil)
	if got := runModule(t, m); got.Output != "TrueTrueFalse" || got.Failure != nil {
		t.Fatal(got)
	}
}

func TestEmit_EntryAsCallback(t *testing.T) {
	// A verified graph may also take a reference to the first routine.
	// Reentry must not initialize its global counter again.
	m := new(ir.Module)
	f := m.AddFunction("entry", ir.Void)
	start, call, done := f.AddBlock("start"), f.AddBlock("call"), f.AddBlock("done")
	b := ir.NewBuilder(start)
	ptr := m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: ir.Int})
	cell := b.Global(m.AddGlobal("count", ir.Int), ptr)
	n := b.Emit(ir.OpLoad, ir.Int, cell)
	b.Call(printer(m, ir.Int), n)
	b.Branch(b.Emit(ir.OpEq, ir.Bool, n, b.Const(ir.Int, int64(0))), call, done)
	step := ir.NewBuilder(call)
	step.Effect(ir.OpStore, cell, step.Const(ir.Int, int64(1)))
	typ := m.AddType(ir.TypeDef{Kind: ir.FunctionType, Return: ir.Void})
	step.InvokeAt(token.Position{}, ir.Void, step.ClosureAt(token.Position{}, typ, f))
	step.Jump(done)
	ir.NewBuilder(done).Return(nil)
	if got := runModule(t, m); got.Output != "01" || got.Failure != nil {
		t.Fatal(got)
	}
}

func TestEmit_LargeImportTable(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("main", ir.Void).AddBlock("start"))
	output := printer(m, ir.String)
	const payload = "\"; process.exit(99); //\x00\n</script>\u2028\\"
	f := m.AddFunction(payload, ir.String)
	result := ir.NewBuilder(f.AddBlock("start"))
	result.Return(result.Const(ir.String, payload))
	var want strings.Builder
	for i := range 160 {
		text := strconv.Itoa(i)
		b.Call(output, b.Const(ir.String, text))
		want.WriteString(text)
	}
	b.Call(output, b.Call(f))
	b.Return(nil)
	if got := runModule(t, m); got.Output != want.String()+payload || got.Failure != nil {
		t.Fatal(got)
	}
}
