package mathcomplex_test

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/dwscript/mathcomplex"
)

func engine(t *testing.T) *dwscript.Engine {
	t.Helper()
	e, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithCapabilities(dwscript.Capabilities{HostUnits: []string{"system.mathcomplex"}}))
	if err != nil {
		t.Fatal(err)
	}
	if err := mathcomplex.Register(e); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestComplex(t *testing.T) {
	e := engine(t)
	for _, tc := range []struct{ name, source, want string }{
		{"constant", `const i = Complex(0, 1 + 1); PrintLn(i.Re); PrintLn(i.Im); PrintLn(i.ToString);`, "0\n2\n0.00 + 2.00i\n"},
		{"qualified", `uses System.MathComplex; const c=System.MathComplex.Complex(-1,2); PrintLn(c.ToString);`, "-1.00 + 2.00i\n"},
		{"zero divisor", `var z:=Complex(1,2)/Complex(0,0); PrintLn(IsNaN(z.Re)); PrintLn(IsNaN(z.Im));`, "True\nTrue\n"},
		{"typed constant", `const z: TComplex = (Re: -3; Im: -4); var c := z; c.Im := 0; PrintLn(Abs(z)); PrintLn(Abs(c));`, "5\n3\n"},
		{"zero", `var z:TComplex; PrintLn(z.ToString); PrintLn(Abs(z)); PrintLn(z.Exp.ToString);`, "0.00\n0\n0.00 + 1.00i\n"},
		{"signed", `var c:=Complex(-1.234, -3.456); PrintLn(c.ToString); PrintLn(c.Real.ToString(3)); PrintLn(c.Imag.ToString(3));`, "-1.23 - 3.46i\n-1.234\n-3.456\n"},
		{"helpers", `var c:=Complex(3, -4); PrintLn(c.Mult(c.Conjugate).ToString); PrintLn(c.Sub(c).ToString); PrintLn(c.Div(c).ToString);`, "25.00\n0.00\n1.00\n"},
		{"operators", `var c:=Complex(1,2); var b:=Complex(2,3); PrintLn((c * b - c + b).ToString); PrintLn((c / b).ToString);`, "-3.00 + 8.00i\n0.62 + 0.08i\n"},
		{"unit operator binding", `function ComplexAdd(a, b:TComplex):TComplex; begin Result := b; end;
 var c:=Complex(1,2); PrintLn((c+c).ToString); PrintLn(ComplexAdd(c,c).ToString);`, "2.00 + 4.00i\n1.00 + 2.00i\n"},
		{"typed Abs", `function Kind(x:Integer):String; overload; begin Result:='I' end;
 function Kind(x:Float):String; overload; begin Result:='F' end;
 function Kind(x:Variant):String; overload; begin Result:='V' end;
 var v:Variant := -1; Print(Kind(Abs(-3))); Print(Kind(Abs(-1.5))); Print(Kind(Abs(v))); Print(Kind(Abs(Complex(3,4))));`, "IFVF"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := e.Eval(tc.source)
			if err != nil || r.Output != tc.want {
				t.Fatalf("got %+v, %v, want %q", r, err, tc.want)
			}
		})
	}
}

func TestComplexErrors(t *testing.T) {
	e := engine(t)
	for _, tc := range []struct{ source, problem string }{
		{"var x:=Complex(1, 0) + 1;", "Invalid Operands"},
		{"var x:=1.5 * Complex(2, 0);", "Invalid Operands"},
		{"PrintLn(Abs('x'));", "no overloaded version"},
		{"var n:=1; const c=Complex(n,1);", "Constant expression expected"},
		{"function Complex(a,b:Float):TComplex; begin Result.Re:=a; end; const c=Complex(1,1);", "Constant expression expected"},
		{"var c:=Complex('bad',0);", "Float"},
	} {
		if _, err := e.Compile(tc.source); err == nil || !strings.Contains(err.Error(), tc.problem) {
			t.Errorf("%s: %v, want %s", tc.source, err, tc.problem)
		}
	}
}

func TestComplexAbsArgumentCount(t *testing.T) {
	without, err := dwscript.New(dwscript.WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	with := engine(t)
	for _, q := range []string{"Abs()", "Abs(1,2)"} {
		src := "PrintLn(" + q + ");"
		_, baseline := without.Compile(src)
		_, got := with.Compile(src)
		if baseline == nil || got == nil || got.Error() != baseline.Error() {
			t.Errorf("%s: %v, want %v", src, got, baseline)
		}
	}
}
