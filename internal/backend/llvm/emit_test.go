package llvm

import (
	"errors"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/lower"
)

func checked(t *testing.T, src string) *ir.Module {
	t.Helper()
	r := frontend.CompileWithOptions(src, frontend.Options{Filename: "main.dws"})
	if r.HasFatalDiagnostics() {
		t.Fatal(r.Diagnostics)
	}
	m, err := lower.Lower(r)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// The exit precedes the loop in declaration order. The back edge rotates
// two references simultaneously and performs a native i64 increment.
func rotate() *ir.Module {
	m := new(ir.Module)
	f := m.AddFunction("main", ir.Void)
	printer := m.AddFunction("PrintLn", ir.Void)
	printer.Builtin = true
	printer.AddParam("first", ir.String)
	printer.AddParam("second", ir.String)
	start := f.AddBlock("init")
	done := f.AddBlock("done")
	loop := f.AddBlock("loop")
	b := ir.NewBuilder(start)
	x, y := b.Const(ir.String, "x"), b.Const(ir.String, "y")
	zero, one := b.Const(ir.Int, int64(0)), b.Const(ir.Int, int64(1))
	b.Jump(loop)
	body := ir.NewBuilder(loop)
	a := body.Phi(ir.String, ir.Input{From: start, Value: x})
	c := body.Phi(ir.String, ir.Input{From: start, Value: y})
	n := body.Phi(ir.Int, ir.Input{From: start, Value: zero})
	next := body.Emit(ir.OpAdd, ir.Int, n.Result, one)
	a.Inputs = append(a.Inputs, ir.Input{From: loop, Value: c.Result})
	c.Inputs = append(c.Inputs, ir.Input{From: loop, Value: a.Result})
	n.Inputs = append(n.Inputs, ir.Input{From: loop, Value: next})
	body.Branch(body.Emit(ir.OpLt, ir.Bool, n.Result, one), loop, done)
	exit := ir.NewBuilder(done)
	exit.Call(printer, a.Result, c.Result)
	exit.Return(nil)
	return m
}

func TestEmitSSA(t *testing.T) {
	m := rotate()
	before := ir.Dump(m)
	a, err := Compile(m)
	if err != nil {
		t.Fatal(err)
	}
	text := a.String()
	for _, want := range []string{"target triple = \"x86_64-unknown-linux-gnu\"", " phi i64 ", " add i64 ", " icmp slt i64 ", "br i1 ", "call void @DWSMove", "define i32 @main("} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in LLVM module", want)
		}
	}
	b, err := Compile(m)
	if err != nil || text != b.String() || before != ir.Dump(m) {
		t.Fatalf("non-deterministic or mutated IR: %v", err)
	}
}

func TestEmitInvalid(t *testing.T) {
	unverified := rotate()
	unverified.Functions[0].Blocks[0].Term = nil
	param := rotate()
	param.Functions[0].AddParam("argument", ir.Int)
	unknown := rotate()
	unknown.Functions[1].Name = "unregistered"
	invalid := rotate()
	invalid.Functions[1].Name = "sqrt"
	for i, m := range []*ir.Module{nil, new(ir.Module), unverified, param, unknown, invalid} {
		out, err := Compile(m)
		if err == nil || out != nil {
			t.Fatalf("case %d: generated invalid native program", i)
		}
		if errors.Is(err, backend.ErrUnsupported) != (i >= 4) {
			t.Fatalf("case %d: %v", i, err)
		}
	}
}

func TestEmitParseSignatures(t *testing.T) {
	// The verifier checks the declared types, while Compile checks the
	// builtin contract, including declarations with no reachable call.
	const intRef, floatRef = ir.FirstUser, ir.FirstUser + 1
	for _, tc := range []struct {
		name   string
		params []ir.Type
		valid  bool
	}{
		{"TryStrToInt", nil, false},
		{"TryStrToFloat", nil, false},
		{"TryStrToInt", []ir.Type{ir.String}, false},
		{"TryStrToFloat", []ir.Type{ir.String, ir.Float}, false},
		{"TryStrToFloat", []ir.Type{ir.String, intRef}, false},
		{"TryStrToInt", []ir.Type{ir.String, floatRef}, false},
		{"TryStrToFloat", []ir.Type{ir.String, ir.Int, floatRef}, false},
		{"TryStrToInt", []ir.Type{ir.String, intRef}, true},
		{"TryStrToInt", []ir.Type{ir.String, ir.Int, intRef}, true},
		{"TryStrToFloat", []ir.Type{ir.String, floatRef}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := rotate()
			m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: ir.Int})
			m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: ir.Float})
			f := m.AddFunction(tc.name, ir.Bool)
			f.Builtin = true
			for _, typ := range tc.params {
				f.AddParam("", typ)
			}
			if err := ir.Verify(m); err != nil {
				t.Fatal(err)
			}
			out, err := Compile(m)
			if tc.valid {
				if out == nil || err != nil {
					t.Fatalf("rejected %s(%v): %v", tc.name, tc.params, err)
				}
			} else if out != nil || !errors.Is(err, backend.ErrUnsupported) || !strings.Contains(err.Error(), tc.name) {
				t.Fatalf("expected unsupported %s(%v), got %v", tc.name, tc.params, err)
			}
		})
	}
}

func TestEmitScalarInstructions(t *testing.T) {
	m := checked(t, `function F(x, y: Integer): Integer;
 begin Result := (x div y) + (x mod y) + (x shl y) + (x shr y); end;
 function G(x: Float): Float;
 begin Result := (x + 0.125) * x; end;
 var x := 3; PrintLn(not (x=2)); PrintLn(not x); PrintLn(F(19,3)); PrintLn(G(2));`)
	out, err := Compile(m)
	if err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{" xor i1 ", " xor i64 ", " sdiv i64 ", " srem i64 ", " shl i64 ", " ashr i64 ", " fadd double ", " fmul double ", "call i64 @dws.fn.", "call double @dws.fn."} {
		if !strings.Contains(text, want) {
			t.Error("missing", want)
		}
	}
}
