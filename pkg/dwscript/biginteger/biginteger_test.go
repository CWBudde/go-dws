package biginteger_test

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/dwscript/biginteger"
)

func engine(t *testing.T) *dwscript.Engine {
	t.Helper()
	e, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithCapabilities(dwscript.Capabilities{HostUnits: []string{"system.bigintegers"}}))
	if err != nil {
		t.Fatal(err)
	}
	if err := biginteger.Register(e); err != nil {
		t.Fatal(err)
	}
	return e
}

type scriptCase struct{ name, source, want string }

func checkScripts(t *testing.T, tests []scriptCase) {
	t.Helper()
	e := engine(t)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p, err := e.Compile(tc.source)
			if err != nil {
				t.Fatal(err)
			}
			for i := 1; i <= 2; i++ {
				r, err := e.Run(p)
				if err != nil || r.Output != tc.want {
					t.Fatalf("run %d: %+v, %v, want %q", i, r, err, tc.want)
				}
			}
		})
	}
}

func TestBigInteger(t *testing.T) {
	checkScripts(t, []scriptCase{
		{"zero", `var a:BigInteger; var b:array [0..1] of BigInteger; function F:BigInteger; begin end;
    PrintLn(a); PrintLn(b[0]); PrintLn(F()); PrintLn(Default(BigInteger)); PrintLn(''.ToBigInteger);`, "0\n0\n0\n0\n0\n"},
		{"copy", `procedure Change(a:BigInteger); begin a*=2; PrintLn(a); end;
    var a:=BigInteger('123456789012345678901234567890'); var b:=a;
    Change(a); b+=a; a-=1; b*=-2; PrintLn(a); PrintLn(b);`,
			"246913578024691357802469135780\n123456789012345678901234567889\n-493827156049382715604938271560\n"},
		{"div and mod", `var b:=BigInteger(-17); PrintLn(b div 5); PrintLn(b mod 5);
    PrintLn(17 div BigInteger(-5)); PrintLn(17 mod BigInteger(-5)); PrintLn(b div BigInteger(-5)); PrintLn(b mod BigInteger(-5));`,
			"-3\n3\n-3\n2\n3\n3\n"},
		{"text", `PrintLn('+0010'.ToBigInteger); PrintLn(BigInteger('-255').ToHex); PrintLn('Ff'.ToBigInteger(16).ToString(2)); PrintLn(BigInteger('+007').ToString);`,
			"10\n-ff\n11111111\n7\n"},
		{"casts", `type Wide=BigInteger; var b:=Wide(-9.99); PrintLn(Integer(b)); PrintLn(Float(b*3)); PrintLn(BigInteger(1e20)); PrintLn(Integer(BigInteger('-9223372036854775808'))); PrintLn(Integer(BigInteger('9223372036854775807')));`,
			"-9\n-27\n100000000000000000000\n-9223372036854775808\n9223372036854775807\n"},
		{"compare", `var a:=BigInteger('9223372036854775808'); PrintLn((a>High(Integer)) and (0<a) and (a>=a) and (a<=a) and (a<>-a) and (a=1*(a+0))); PrintLn(-a=Low(Integer));`, "True\nTrue\n"},
		{"qualified", `uses System.BigIntegers; var b: System.BigIntegers.BigInteger:=System.BigIntegers.BigInteger(42); PrintLn(b.ToString);`, "42\n"},
		{"truncated float", `PrintLn(BigInteger(Float(BigInteger('9007199254740995'))));`, "9007199254740994\n"},
		{"conversion helpers", `var b:=BigInteger(22); PrintLn(b.ToInteger); PrintLn(b.ToFloat);
PrintLn(HexToBigInteger('ff')); PrintLn('ff'.HexToBigInteger); PrintLn('9'.ToInteger);
PrintLn(BigIntegerToString(StringToBigInteger('100')));`, "22\n22\n255\n255\n9\n100\n"},
		{"exception preserves value", `var a:=BigInteger(1); try a:=a div 0; except PrintLn(a); end;`, "1\n"},
		{"ordinary width", `PrintLn(High(Integer)); PrintLn(Low(Integer)); PrintLn(-17 mod 5); PrintLn(-17 div 5);`, "9223372036854775807\n-9223372036854775808\n-2\n-3\n"},
	})
}

func TestBigIntegerErrors(t *testing.T) {
	e := engine(t)
	checkErrors(t, e, []struct{ expr, problem string }{
		{"BigInteger('no')", "invalid BigInteger in base 10"},
		{"'2'.ToBigInteger(2)", "invalid BigInteger in base 2"},
		{"'1'.ToBigInteger(1)", "invalid BigInteger base 1"},
		{"BigInteger(3).ToString(63)", "invalid BigInteger base 63"},
		{"Integer(BigInteger('9223372036854775808'))", "BigInteger outside integer range"},
		{"Integer(BigInteger('-9223372036854775809'))", "BigInteger outside integer range"},
		{"BigInteger(1) div 0", "Division by zero"},
		{"1 mod BigInteger(0)", "Division by zero"},
		{"BigInteger(0.0/0.0)", "Invalid conversion to BigInteger"},
		{"BigInteger(1.0/0.0)", "Invalid conversion to BigInteger"},
		{"Float(BigInteger(StringOfChar('9', 400)))", "BigInteger outside float range"},
	})
	for _, src := range []string{"PrintLn(BigInteger(True));", "var a:=BigInteger(1)+1.2;", "var a:=BigInteger('1') / 2;", "var a:=BigInteger(2); a /= 3;"} {
		if _, err := e.Compile(src); err == nil {
			t.Errorf("accepted %s", src)
		}
	}
}

func checkErrors(t *testing.T, e *dwscript.Engine, tests []struct{ expr, problem string }) {
	t.Helper()
	for _, tc := range tests {
		t.Run(tc.expr, func(t *testing.T) {
			r, err := e.Eval("try PrintLn(" + tc.expr + "); except on E:Exception do PrintLn(E.Message); end;")
			if err != nil || !strings.HasPrefix(r.Output, tc.problem) || !strings.Contains(r.Output, "[line: ") {
				t.Fatalf("got %+v, %v, want catchable %q with location", r, err, tc.problem)
			}
		})
	}
}

func TestBigIntegerSelection(t *testing.T) {
	e, err := dwscript.New(dwscript.WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Compile("PrintLn(BigInteger(1));"); err == nil || !strings.Contains(err.Error(), "BigInteger") {
		t.Fatalf("without library: %v", err)
	}
	r, err := e.Eval("function BigInteger(n:Integer): Integer; begin Result:=n+2 end; PrintLn(BigInteger(1));")
	if err != nil || r.Output != "3\n" {
		t.Fatalf("ordinary routine: %+v, %v", r, err)
	}
}

func TestBigIntegerTextDigits(t *testing.T) {
	checkScripts(t, []scriptCase{
		{"small base", `PrintLn(BigInteger(35).ToString(36)); PrintLn('A'.ToBigInteger(36)); PrintLn('a'.ToBigInteger(36));`, "z\n10\n10\n"},
		{"mixed case output", `PrintLn(BigInteger(35).ToString(37)); PrintLn(BigInteger(36).ToString(37));
PrintLn(BigInteger(61).ToString(62)); PrintLn(BigInteger('-10000000000000000000000000000000').ToString(62));`, "Z\na\nz\n-3NlQYCRsAXzJKDJsDA\n"},
		{"mixed case input", `PrintLn('A'.ToBigInteger(37)); PrintLn('a'.ToBigInteger(37)); PrintLn('-Za'.ToBigInteger(62));
PrintLn('-3NlQYCRsAXzJKDJsDA'.ToBigInteger(62));`, "10\n36\n-2206\n-10000000000000000000000000000000\n"},
		{"grouped digits", `PrintLn('a b'.ToBigInteger(16)); PrintLn(BigInteger('1 234')); PrintLn(HexToBigInteger('FF' + #9 + 'aa'));`, "171\n1234\n65450\n"},
	})
	checkErrors(t, engine(t), []struct{ expr, problem string }{
		{"'b'.ToBigInteger(37)", "invalid BigInteger in base 37"},
		{"'1 2x'.ToBigInteger(10)", "invalid BigInteger in base 10"},
	})
}

func TestBigIntegerOperatorDeclarations(t *testing.T) {
	checkScripts(t, []scriptCase{
		{"ordinary", `var a:=BigInteger(1); PrintLn(a+a);`, "2\n"},
		{"operator", `function Add(a,b:BigInteger):String; begin Result:='selected' end;
operator + (BigInteger,BigInteger):String uses Add;
var a:=BigInteger(1); PrintLn(a+a); PrintLn(1+1);`, "selected\n2\n"},
		{"conversion", `function Into(a:Integer):BigInteger; begin Result:=BigInteger(a+1) end;
operator implicit (Integer): BigInteger uses Into; var b:BigInteger; b:=5; PrintLn(b);`, "6\n"},
	})
}

func TestBigIntegerVariantStorage(t *testing.T) {
	checkScripts(t, []scriptCase{
		{"explicit cast", `var v:Variant:=High(Integer); PrintLn(BigInteger(v)+1);`, "9223372036854775808\n"},
		{"initializer", `var v:Variant:=High(Integer); var n:BigInteger:=v; PrintLn(n+1); n+=2; PrintLn(n);`, "9223372036854775808\n9223372036854775809\n"},
		{"assignment", `var v:Variant:='9223372036854775808'; var n:BigInteger; n:=v; n+=1; PrintLn(n);`, "9223372036854775809\n"},
		{"argument", `function Add(a:BigInteger):BigInteger; begin Result:=a+1; end;
var v:Variant:=High(Integer); PrintLn(Add(v));`, "9223372036854775808\n"},
		{"return", `function ReadBack(v:Variant):BigInteger; begin Result:=v end;
PrintLn(ReadBack(High(Integer))+1);`, "9223372036854775808\n"},
		{"boxed", `var v:Variant:=BigInteger('1234567890123456789012345'); var n:BigInteger:=v; n+=1; PrintLn(n); PrintLn(BigInteger(v));`,
			"1234567890123456789012346\n1234567890123456789012345\n"},
		{"array literal", `var v:Variant:=High(Integer); var a:array of BigInteger:=[BigInteger(2),v];
var b:array [0..0] of BigInteger:=[v]; PrintLn(a[0]+a[1]); PrintLn(b[0]+1);
v:='bad'; try a:=[v]; except PrintLn(a[0]); end;`, "9223372036854775809\n9223372036854775808\n2\n"},
		{"class field", `type TestClass=class n:BigInteger; end; var a:=TestClass.Create;
var v:Variant:=High(Integer); a.n:=v; PrintLn(a.n+1);`, "9223372036854775808\n"},
		{"invalid aggregate", `var v:Variant:='bad'; type R=record n:BigInteger end; var a:R; a.n:=BigInteger(6);
try a.n:=v; except PrintLn(a.n); end;
var b:array [0..1] of BigInteger; b[0]:=BigInteger(7); try b[0]:=v; except PrintLn(b[0]); end;`, "6\n7\n"},
		{"aggregate", `type R=record n:BigInteger end; var a:R; var b:array [0..1] of BigInteger;
var v:Variant:=High(Integer); a.n:=v; b[1]:=v; PrintLn(a.n+1); PrintLn(b[1]+1);`, "9223372036854775808\n9223372036854775808\n"},
		{"invalid", `var v:Variant:='bad'; var n:=BigInteger(7); try n:=v; except PrintLn(n); end; PrintLn(n+1);`, "7\n8\n"},
		{"float", `var v:Variant:=-3.9; var n:BigInteger:=v; PrintLn(n+1);`, "-2\n"},
	})
}
