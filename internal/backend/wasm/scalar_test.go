package wasm

import (
	"testing"

	bin "github.com/cwbudde/go-dws/internal/backend/wasm/wasmbin"
	"github.com/cwbudde/go-dws/internal/ir"
)

func TestArithmeticSelection(t *testing.T) {
	// All primitive binary operations must be native, including comparisons
	// with a different result type. Only the guards call back into the host.
	m := new(ir.Module)
	for _, typ := range []ir.Type{ir.Bool, ir.Int, ir.Float} {
		for op := ir.OpAdd; op <= ir.OpGe; op++ {
			if result := m.BinaryResult(op, typ); result != ir.Invalid {
				checkSelection(t, op, typ, result, 2, true)
			}
		}
	}
	checkSelection(t, ir.OpNeg, ir.Int, ir.Int, 1, true)
	checkSelection(t, ir.OpNeg, ir.Float, ir.Float, 1, true)
	checkSelection(t, ir.OpNot, ir.Int, ir.Int, 1, true)
	checkSelection(t, ir.OpNot, ir.Bool, ir.Bool, 1, true)
	checkSelection(t, ir.OpConvert, ir.Int, ir.Float, 1, true)
	checkSelection(t, ir.OpConvert, ir.Bool, ir.Int, 1, true)
	checkSelection(t, ir.OpConvert, ir.Int, ir.Bool, 1, true)

	checkSelection(t, ir.OpConst, ir.Invalid, ir.Int, 0, false)
	checkSelection(t, ir.OpAdd, ir.String, ir.String, 2, false)
	checkSelection(t, ir.OpEq, ir.Exception, ir.Bool, 2, false)
	checkSelection(t, ir.OpLt, ir.FirstUser, ir.Bool, 2, false)
	checkSelection(t, ir.OpConvert, ir.Int, ir.Variant, 1, false)
	checkSelection(t, ir.OpConvert, ir.Variant, ir.Int, 1, false)
	checkSelection(t, ir.OpConvert, ir.Float, ir.Int, 1, false)
}

func checkSelection(t *testing.T, op ir.Op, from, to ir.Type, arity int, want bool) {
	t.Helper()
	in := &ir.Instr{Op: op, Result: &ir.Value{Type: to}}
	for range arity {
		in.Args = append(in.Args, &ir.Value{Type: from})
	}
	var code bin.Code
	get := func(*ir.Value) { code.Op(bin.LocalGet, 0) }
	var guard string
	check := func(name string) { guard += name }
	if ok := arithmetic(&code, in, get, check); ok != want || (len(code) > 0) != want {
		t.Errorf("%s (%d -> %d): handled=%t, emitted %x, want handled=%t", op, from, to, ok, code, want)
	}
	var wantGuard string
	switch op {
	case ir.OpIntDiv, ir.OpMod, ir.OpCheckedDiv:
		wantGuard = "$divisor"
	case ir.OpShr, ir.OpShl:
		wantGuard = "$shift"
	}
	if guard != wantGuard {
		t.Errorf("%s: called %q, want %q", op, guard, wantGuard)
	}
}

func TestArithmetic(t *testing.T) {
	for _, tc := range []struct {
		name, src, output, failure string
	}{
		{"signed division", `
			var x := 1 shl 63;
			PrintLn(x div (-1)); PrintLn(x mod (-1));
			PrintLn((-5) div 3); PrintLn((-5) mod 3);
		`, "-9223372036854775808\n0\n-1\n-2\n", ""},
		{"wide shifts", `
			var n := 9223372036854775807;
			PrintLn(1 shl 64); PrintLn(1 shl n);
			PrintLn((-5) shr 1); PrintLn((-5) shr n); PrintLn(1 shr 64);
		`, "0\n0\n-3\n-1\n0\n", ""},
		{"comparisons and conversions", `
			var x := 9007199254740993;
			PrintLn(x > (x-1)); PrintLn(x = (x-1)); PrintLn((-x) < 0);
			PrintLn(not Boolean(x) xor True); PrintLn(Integer(x <> 0));
			PrintLn((2 + 0.5) * 2 - 1.5);
		`, "True\nFalse\nTrue\nTrue\n1\n3.5\n", ""},
		{"IEEE division", `
			var z := 0.0;
			var n := z / z;
			PrintLn(n = n); PrintLn(n <> n); PrintLn(n <= z);
			PrintLn((1 / (-z)) < z);
		`, "False\nTrue\nFalse\nTrue\n", ""},
		{"checked division", "var x := 2.0;\nx /= -0.0;", "", "Division by zero"},
		{"zero divisor", "var z := 0; Print(5);\nPrint(1 div z);", "5", "Division by zero"},
		{"zero modulus", "var z := 0;\nPrint(1 mod z);", "", "Division by zero"},
		{"negative shift", "var n := -1;\nPrint(1 shl n);", "", "negative shift amount"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := runScript(t, tc.src)
			if got.Output != tc.output {
				t.Errorf("output %q, want %q", got.Output, tc.output)
			}
			if tc.failure == "" {
				if got.Failure != nil {
					t.Fatalf("unexpected failure: %+v", got.Failure)
				}
			} else if got.Failure == nil || got.Failure.Message != tc.failure || got.Failure.Line != 2 || got.Failure.Column < 1 {
				t.Fatalf("failure %+v, want %q on line 2", got.Failure, tc.failure)
			}
		})
	}
}
