package irexec_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/lower"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/internal/testutil/irexec"
)

func lowerSource(t *testing.T, src string) *ir.Module {
	t.Helper()
	r := frontend.Compile(src, "test.pas", semantic.HintsLevelPedantic)
	if r.HasFatalDiagnostics() || !r.SemanticSuccessful {
		t.Fatalf("compile: %v", r.Diagnostics)
	}
	m, err := lower.Lower(r)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func compile(t *testing.T, m *ir.Module) backend.Program {
	t.Helper()
	p, err := irexec.Target().Compile(t.Context(), m, "")
	if err != nil {
		t.Fatalf("compile: %v\n%s", err, ir.Dump(m))
	}
	return p
}

func TestRun_ScalarPrograms(t *testing.T) {
	for _, tt := range []struct{ name, src, want string }{
		{"empty", "", ""},
		{"numeric string to boolean", `var v:Variant:='001'; Print(Boolean(v));`, "True"},
		{"empty variant casts", `var v: Variant; PrintLn(Integer(v), Float(v)+0.5, Boolean(v), '[', String(v), ']');`, "00.5False[]\n"},
		{"wide integers", `PrintLn(Round(High(Integer))); PrintLn(Trunc(9007199254740993));`, "9223372036854775807\n9007199254740993\n"},
		{"variant conditions", `var v: Variant; if v then Print('x'); v:='no'; if v then Print('T') else Print('F'); Print(Boolean(v)); v:=''; if v then Print('x'); v:=0.5; if v then Print(1); v:=0; if v then Print('x'); v:=true; if v then Print(2);`, "TFalse12"},
		{"numeric prefixes", `var v: Variant:='12.5'; Print(Integer(v)); v:='13.5kg'; Print(Float(v));`, "1213.5"},
		{"copy", `var s:='𠀀xy'; PrintLn(Copy(s, 1, 1), s.Copy(2)); PrintLn(Copy(s,0),s.Copy(0,1)); PrintLn(Copy(s, High(Integer), 10));`, "𠀀xy\n𠀀\n\n"},
		{"alias", `procedure P(var a,b: Integer); begin Inc(a); b+=a end;
var n:=1; P(n,n); PrintLn(n);`, "4\n"},
		{"boxed", `procedure P(var a: Variant); begin a:=9 end;
var n: Variant:=7; P(n); PrintLn(n); n:='True'; PrintLn(Boolean(n));`, "9\nTrue\n"},
		{"recursive", `function F(n: Integer): Integer; begin if n=0 then exit(1); Result:=n*F(n-1) end; PrintLn(F(4));`, "24\n"},
		{"loops", `for var i:=5 downto 1 step 2 do begin if i=3 then continue; Print(i) end;`, "51"},
		{"short circuit", `var i:=0; PrintLn((i<>0) and (1 div i>0), True or (1 mod i=0));`, "FalseTrue\n"},
		{"arithmetic", `PrintLn(9007199254740993>9007199254740992, 17 div 5, 17 mod 5, (1 shl 4) shr 2);
PrintLn(Integer(1.5), Integer(2.5), Integer(True), Boolean(0));`, "True324\n221False\n"},
		{"bitwise", `PrintLn(7 and 3, 5 or 2, 1 xor 3, not 0, False xor True);`, "372-1True\n"},
		{"comparisons", `PrintLn(1<=2, 'ab'<'abc', 1.0>=2, True<>False, False=True);`, "TrueTrueFalseTrueFalse\n"},
		{"empty Variant values", `var x: Variant := nil; var y: Variant := Unassigned;
PrintLn(x); PrintLn(String(x)); PrintLn(y); if x then PrintLn('nil'); if y then PrintLn('unassigned');
x := 7; PrintLn(x); y := x; PrintLn(y);`, "nil\nnil\n\n7\n7\n"},
		{"variant conversions", `var v: Variant:='12'; PrintLn(Integer(v)+1, Float(v)/2); v:=3.5; PrintLn(String(v));`, "136\n3.5\n"},
		{"precision", `PrintLn(FloatToStr(123.4,-1), FloatToStr(2, 1000000000), Round(Pi));`, "12023\n"},
		{"strings", `var s:='A'+Chr(131072); PrintLn(s, Length(s), Ord(True), IntToStr(42), 'a'#0'b');`, "A𠀀2142a\x00b\n"},
		{"math", `PrintLn(FloatToStr(Sqrt(Sqr(3)), 2), BoolToStr(False), Round(2.5), Trunc(2.9));`, "3.00False22\n"},
		{"ieee", `var zero:=0; PrintLn(1/zero, 0/zero, 1.0e-5);`, "INFNAN1E-5\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := compile(t, lowerSource(t, tt.src))
			for range 2 {
				got, err := p.Run(t.Context(), "")
				if err != nil || got.Failure != nil || got.Output != tt.want {
					t.Fatalf("got %q, failure %+v, error %v, want %q", got.Output, got.Failure, err, tt.want)
				}
			}
		})
	}
}

func TestRun_Failure(t *testing.T) {
	for _, tt := range []struct {
		src, msg string
		column   int
	}{
		{"Print(1 div zero)", "Division by zero", 9},
		{"Print(1 mod zero)", "Division by zero", 9},
		{"var f:=1.0; f/=zero", "Division by zero", 14},
		{"Print(1 shl -1)", "negative shift amount", 9},
		{"Print(Chr(-1))", "Invalid codepoint: -1", 7},
		{"var v: Variant := nil; Print(Integer(v))", "cannot cast NIL to Integer", 30},
		{"var v: Variant := nil; Print(Float(v))", "cannot cast NIL to Float", 30},
		{"Print(Sqrt(-1.0))", "Sqrt() of negative number (-1.000000)", 7},
	} {
		src := "procedure Fail; begin var zero:=0;\n" + tt.src + "; end; Print('before'); Fail; Print('after');"
		p := compile(t, lowerSource(t, src))
		got, err := p.Run(t.Context(), "")
		want := backend.Failure{Message: tt.msg, Line: 2, Column: tt.column}
		if err != nil || got.Output != "before" || got.Failure == nil || *got.Failure != want {
			t.Errorf("%s: got %q, failure %+v, error %v, want before and %+v", tt.src, got.Output, got.Failure, err, want)
		}
	}
}

// A loop back edge swaps two SSA values. Sequential phi assignment loses the first one.
func TestRun_ParallelPhis(t *testing.T) {
	m := new(ir.Module)
	fn := m.AddFunction("$program", ir.Void)
	printer := m.AddFunction("print", ir.Void)
	printer.Builtin = true
	printer.AddParam("a", ir.Int)
	printer.AddParam("b", ir.Int)
	entry, loop, exit := fn.AddBlock("entry"), fn.AddBlock("swap"), fn.AddBlock("exit")
	start := ir.NewBuilder(entry)
	one, two := start.Const(ir.Int, int64(1)), start.Const(ir.Int, int64(2))
	start.Jump(loop)
	next := ir.NewBuilder(loop)
	a := next.Phi(ir.Int, ir.Input{From: entry, Value: one})
	b := next.Phi(ir.Int, ir.Input{From: entry, Value: two})
	a.AddInput(loop, b.Result)
	b.AddInput(loop, a.Result)
	next.Branch(next.Emit(ir.OpEq, ir.Bool, a.Result, one), loop, exit)
	end := ir.NewBuilder(exit)
	end.Call(printer, a.Result, b.Result)
	end.Return(nil)
	got, err := compile(t, m).Run(t.Context(), "")
	if err != nil || got.Failure != nil || got.Output != "21" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestCompile_Preflight(t *testing.T) {
	target := irexec.Target()
	for _, m := range []*ir.Module{nil, {}, {Functions: []*ir.Function{{}}}} {
		if p, err := target.Compile(t.Context(), m, ""); p != nil || err == nil || errors.Is(err, backend.ErrUnsupported) {
			t.Fatalf("malformed program: %v, %v", p, err)
		}
	}
	m := lowerSource(t, "")
	other := m.AddFunction("unused", ir.Void)
	b := ir.NewBuilder(other.AddBlock("begin"))
	b.Effect(ir.OpRetain, b.Const(ir.String, ""))
	b.Return(nil)
	if p, err := target.Compile(t.Context(), m, ""); p != nil || !errors.Is(err, backend.ErrUnsupported) || !strings.Contains(err.Error(), "retain") {
		t.Fatalf("unsupported operation in unused function: %v, %v", p, err)
	}
}

func TestCompile_DeadBranch(t *testing.T) {
	m := new(ir.Module)
	fn := m.AddFunction("$program", ir.Void)
	callee := m.AddFunction("unavailable", ir.Float)
	callee.Builtin = true
	callee.AddParam("f", ir.Float)
	entry, dead, exit := fn.AddBlock("entry"), fn.AddBlock("dead"), fn.AddBlock("exit")
	start := ir.NewBuilder(entry)
	start.Branch(start.Const(ir.Bool, false), dead, exit)
	b := ir.NewBuilder(dead)
	b.Call(callee, b.Const(ir.Float, 4.0))
	b.Jump(exit)
	ir.NewBuilder(exit).Return(nil)
	for _, name := range []string{"unavailable", "chr"} {
		// Neither an unknown builtin nor an incompatible signature may run.
		callee.Name = name
		p, err := irexec.Target().Compile(t.Context(), m, "")
		if p != nil || !errors.Is(err, backend.ErrUnsupported) || !strings.Contains(err.Error(), name) {
			t.Fatalf("unsupported call in dead branch: %v, %v", p, err)
		}
	}
	callee.Name = "sqrt"
	compile(t, m)
}

func TestRun_Limits(t *testing.T) {
	for _, tt := range []struct{ src, limit string }{
		{`procedure Recur; begin Recur() end; Recur();`, "recursion"},
		{`while True do begin end;`, "step"},
		{`var s:='a'; while True do s:=s+s;`, "string"},
		{`var s:='a'; for var i:=1 to 12 do s:=s+s; while True do Print(s);`, "output"},
	} {
		p := compile(t, lowerSource(t, tt.src))
		got, err := p.Run(t.Context(), "")
		if !errors.Is(err, backend.ErrUnsupported) || !strings.Contains(err.Error(), tt.limit) || got.Failure != nil {
			t.Errorf("%s: got failure %+v, error %v", tt.src, got.Failure, err)
		}
	}
}

func TestRun_Canceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	m := lowerSource(t, "Print(1);")
	if _, err := irexec.Target().Compile(ctx, m, ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("compile: %v", err)
	}
	if _, err := compile(t, m).Run(ctx, ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("run: %v", err)
	}
}
