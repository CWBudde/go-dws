package js_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend/js"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/token"
)

func compareOptimized(t *testing.T, m *ir.Module, out, fault string) {
	t.Helper()
	execute(t, emit(t, m), ".js", out, fault)
	for _, o := range []js.Options{{Optimize: true}, {Optimize: true, SmartLink: true, InlineMagics: true, Obfuscate: true, OptimizeForSize: true}} {
		execute(t, emitWith(t, m, o), ".mjs", out, fault)
	}
}

func TestOptimize_ConstantExpressions(t *testing.T) {
	m := checked(t, `
PrintLn(12346-5);
PrintLn(9223372036854775807+1);
PrintLn(1 shl 32); PrintLn(1 shl 64);
PrintLn((-1) shr 32); PrintLn((-1) shr 64);
PrintLn(5 shl 4294967296); PrintLn(5 shl 9223372036854775807);
PrintLn((1 shl 62) * 4);`, "")
	const want = "12341\n-9223372036854775808\n4294967296\n0\n-1\n-1\n0\n0\n0\n"
	compareOptimized(t, m, want, "")
	for _, opt := range []bool{false, true} {
		src := emitWith(t, m, js.Options{Optimize: opt})
		_, body, ok := strings.Cut(src, "function $program(")
		if !ok {
			t.Fatal("entry disappeared")
		}
		if strings.Contains(body, "$shift(") == opt || strings.Contains(body, "12346n") == opt || strings.Contains(body, "12341n") != opt {
			t.Fatalf("optimize=%t, unexpected entry: %.860s", opt, body)
		}
	}
}

func TestOptimize_IEEE(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	float := func(x float64) *ir.Value { return b.Const(ir.Float, x) }
	out := printer(m, ir.Float)
	zero := float(0)
	for _, neg := range []*ir.Value{
		b.Emit(ir.OpNeg, ir.Float, zero),
		b.Emit(ir.OpMul, ir.Float, zero, float(-1)),
	} {
		b.Call(out, b.Emit(ir.OpDiv, ir.Float, float(1), neg))
	}
	nan := b.Emit(ir.OpMul, ir.Float, float(math.Inf(1)), zero)
	b.Call(out, nan)
	b.Call(printer(m, ir.Bool), b.Emit(ir.OpEq, ir.Bool, nan, nan))
	b.Call(out, b.Emit(ir.OpAdd, ir.Float, float(math.NaN()), float(1)))
	b.Return(nil)
	compareOptimized(t, m, "-Infinity-InfinityNaNFalseNaN", "")
}

func TestOptimize_ThrowingConstants(t *testing.T) {
	for _, tc := range []struct {
		left, right any
		message     string
		typ         ir.Type
		op          ir.Op
	}{
		{int64(1), int64(-1), "negative shift amount", ir.Int, ir.OpShl},
		{int64(1), int64(-1), "negative shift amount", ir.Int, ir.OpShr},
		{int64(1), int64(0), "Division by zero", ir.Int, ir.OpIntDiv},
		{int64(1), int64(0), "Division by zero", ir.Int, ir.OpMod},
		{float64(1), math.Copysign(0, -1), "Division by zero", ir.Float, ir.OpCheckedDiv},
	} {
		t.Run(tc.op.String(), func(t *testing.T) {
			m := new(ir.Module)
			b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
			out := printer(m, ir.String)
			b.Call(out, b.Const(ir.String, "before"))
			// Even an unused result must preserve the throw and its position.
			b.EmitAt(token.Position{Line: 9, Column: 17}, tc.op, tc.typ, b.Const(tc.typ, tc.left), b.Const(tc.typ, tc.right))
			b.Call(out, b.Const(ir.String, "after"))
			b.Return(nil)
			compareOptimized(t, m, "before", fmt.Sprintf("{\"message\":%q,\"line\":9,\"column\":17}\n", tc.message))
		})
	}
}

func TestOptimize_Order(t *testing.T) {
	m := checked(t, `type T = class(IInterface)
   destructor Destroy; override; begin Print('drop '); end;
end;
var x: IInterface := new T;
var y := x;
x := nil;
Print('alive ');
var n:=41;
function Change: Integer; begin n:=0; Print('call '); Result:=1; end;
PrintLn(n+Change());
y:=nil;
PrintLn(n);
PrintLn(1 div n);`, "")
	compareOptimized(t, m, "alive call 42\ndrop 0\n", "{\"message\":\"Division by zero\",\"line\":13,\"column\":11}\n")
}
