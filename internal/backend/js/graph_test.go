package js_test

import (
	"math"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/token"
)

func printer(m *ir.Module, typ ir.Type) *ir.Function {
	printFn := m.AddFunction("Print", ir.Void)
	printFn.Builtin = true
	printFn.AddParam("value", typ)
	return printFn
}

func TestEmit_QuotingAndCollisions(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	printFn := printer(m, ir.String)
	typ := m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: ir.String})
	const payload = "\"; process.exit(99); //\x00\n</script>\u2028\\"
	for _, name := range []string{"", "π", "π", "a-b", "a$u2d_b", payload} {
		ptr := b.Global(m.AddGlobal(name, ir.String), typ)
		b.Effect(ir.OpStore, ptr, b.Const(ir.String, payload))
		v := b.Emit(ir.OpLoad, ir.String, ptr)
		v.Name = name
		b.Call(printFn, v)
	}
	b.Return(nil)
	code := emit(t, m)
	if strings.Contains(code, "</script>") {
		t.Fatal("unescaped closing tag")
	}
	execute(t, code, ".js", strings.Repeat(payload, 6), "")
}

func TestEmit_NumericLiterals(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("main", ir.Void).AddBlock("entry"))
	printFn := printer(m, ir.Bool)
	for _, x := range []float64{math.Inf(1), math.Inf(-1), math.NaN(), math.Copysign(0, -1), -0.125} {
		v := b.Const(ir.Float, x)
		b.Call(printFn, b.Emit(ir.OpEq, ir.Bool, v, v))
	}
	b.Return(nil)
	execute(t, emit(t, m), ".js", "TrueTrueFalseTrueTrue", "")
}

func TestEmit_Dispatch(t *testing.T) {
	m := new(ir.Module)
	f := m.AddFunction("entry", ir.Void)
	printFn := printer(m, ir.String)
	start, left, right, done := f.AddBlock("start"), f.AddBlock("left"), f.AddBlock("right"), f.AddBlock("done")
	b := ir.NewBuilder(start)
	b.Branch(b.Const(ir.Bool, true), left, right)
	a := ir.NewBuilder(left)
	a.Call(printFn, a.Const(ir.String, "left"))
	a.Jump(right)
	r := ir.NewBuilder(right)
	r.Call(printFn, r.Const(ir.String, "right"))
	r.Branch(r.Const(ir.Bool, false), left, done)
	ir.NewBuilder(done).Return(nil)
	code := emit(t, m)
	if !strings.Contains(code, "switch ($pc)") {
		t.Fatal("test graph did not exercise dispatcher")
	}
	execute(t, code, ".js", "leftright", "")
}

func TestEmit_CleanupAndRethrow(t *testing.T) {
	for _, caught := range []bool{false, true} {
		m := new(ir.Module)
		f := m.AddFunction("main", ir.Void)
		printFn := printer(m, ir.String)
		start, cleanup := f.AddBlock("start"), f.AddBlock("cleanup")
		var outer *ir.Region
		want := "before cleanup"
		failure := "{\"message\":\"Division by zero\",\"line\":8,\"column\":5}\n"
		if caught {
			handler := f.AddBlock("recover")
			outer = f.AddRegion(ir.Catch, handler, nil)
			c := ir.NewBuilder(handler)
			c.Emit(ir.OpException, ir.Exception)
			c.Call(printFn, c.Const(ir.String, " caught"))
			c.Return(nil)
			want += " caught"
			failure = ""
		}
		cleanup.Region = outer
		start.Region = f.AddRegion(ir.Finally, cleanup, outer)
		b := ir.NewBuilder(start)
		b.Call(printFn, b.Const(ir.String, "before"))
		b.EmitAt(token.Position{Line: 8, Column: 5}, ir.OpIntDiv, ir.Int, b.Const(ir.Int, int64(1)), b.Const(ir.Int, int64(0)))
		b.Return(nil)
		h := ir.NewBuilder(cleanup)
		err := h.Emit(ir.OpException, ir.Exception)
		h.Call(printFn, h.Const(ir.String, " cleanup"))
		h.Throw(err)
		execute(t, emit(t, m), ".js", want, failure)
	}
}

func TestEmit_PrintNonfinite(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	printFloat, printString := printer(m, ir.Float), printer(m, ir.String)
	convert := intrinsic(m, "FloatToStr", ir.String, ir.Float)
	for _, n := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		x := b.Const(ir.Float, n)
		b.Call(printFloat, x)
		b.Call(printString, b.Call(convert, x))
	}
	b.Return(nil)
	execute(t, emit(t, m), ".js", "NaNNANInfinityINF-Infinity-INF", "")
}
