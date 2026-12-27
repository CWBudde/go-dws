package dwscript_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func runCheckedOverloads(t *testing.T, source string, options ...dwscript.Option) string {
	t.Helper()
	engine, err := dwscript.New(append(options, dwscript.WithOutput(&bytes.Buffer{}))...)
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.Eval(source)
	if err != nil {
		t.Fatal(err)
	}
	return result.Output
}

// The class behind a reference can hide its ancestor's constructors by
// overriding one of them without the overload directive.
func TestStaticOverload_ClassReferenceConstructors(t *testing.T) {
	const classes = `
type TBase = class end;
type TDerived = class(TBase) end;
type TItem = class
  constructor Create(x: TBase); overload; virtual; begin PrintLn('base') end;
  constructor Create(x: TDerived); overload; virtual; begin PrintLn('derived') end;
end;
type TItemClass = class of TItem;
var arg: TBase := TDerived.Create;
var c: TItemClass;
`
	for _, tc := range []struct{ name, child, want string }{
		{"one override", `constructor Create(x: TBase); override; begin PrintLn('child base') end;`,
			"child base\nderived\nchild base\nderived\n"},
		{"both overrides", `constructor Create(x: TBase); override; begin PrintLn('child base') end;
  constructor Create(x: TDerived); override; begin PrintLn('child derived') end;`,
			"child base\nchild derived\nchild base\nchild derived\n"},
		{"unrelated constructor", `constructor Create(s: String); begin PrintLn('hidden') end;`,
			"base\nderived\nbase\nderived\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := classes + "type TChild = class(TItem) " + tc.child + ` end;
c := TChild;
c.Create(arg); c.Create(TDerived.Create);
new c(arg); new c(TDerived.Create);`
			if got := runCheckedOverloads(t, source); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// Slash yields a Float for Integer operands, in overload selection too.
func TestStaticOverload_RealDivision(t *testing.T) {
	const source = `
procedure P(x: Integer); overload; begin PrintLn('int ' + IntToStr(x)) end;
procedure P(x: Float); overload; begin PrintLn('float ' + FloatToStr(x)) end;
const half = 1 / 2;
var n := 7;
P(n / 2); P(1 / 2 + 1); P(half); P(n div 2); n /= 2; P(n);`
	const want = "float 3.5\nfloat 1.5\nfloat 0.5\nint 3\nint 3\n"
	if got := runCheckedOverloads(t, source); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	engine, err := dwscript.New(dwscript.WithOutput(&bytes.Buffer{}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Compile("var n := 7; var i: Integer := n / 2;"); err == nil || !strings.Contains(err.Error(), "Float") {
		t.Errorf("expected a Float to Integer mismatch, got %v", err)
	}
}

// Selecting a target before evaluating its arguments must not change the
// message or the position of a failure inside an argument.
func TestStaticOverload_ArgumentErrors(t *testing.T) {
	const declarations = `
type C = class
  constructor Create(i: Integer); overload; begin end;
  constructor Create(s: String); overload; begin end;
  procedure M(i: Integer); overload; begin end;
  procedure M(s: String); overload; begin end;
  class procedure S(i: Integer); overload; begin end;
  class procedure S(s: String); overload; begin end;
end;
type R = record
  procedure M(i: Integer); overload; begin end;
  procedure M(s: String); overload; begin end;
  class procedure S(i: Integer); overload; begin end;
  class procedure S(s: String); overload; begin end;
end;
procedure P(i: Integer); overload; begin end;
procedure P(s: String); overload; begin end;
procedure Single(i: Integer); begin end;
var o := new C(1);
var rec: R;
var zero := 0;
`
	for _, call := range []string{"P", "Single", "o.M", "C.S", "new C", "C.Create", "rec.M", "R.S"} {
		t.Run(call, func(t *testing.T) {
			source := declarations + "try " + call + "(\n1 div zero) except on E: Exception do PrintLn(E.Message) end;"
			const want = "Division by zero [line: 23, column: 3]\n"
			if got := runCheckedOverloads(t, source); got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

// Classes in an implementation section are registered under their unit. An
// inherited call must still find the class declaring the executing method.
func TestStaticOverload_InheritedInUnitImplementation(t *testing.T) {
	dir := writeUnits(t, map[string]string{"Shapes": `
unit Shapes;
interface
procedure Run;
implementation
type TBase = class end;
type TDerived = class(TBase) end;
type A = class
  procedure P(x: TBase); overload; virtual; begin PrintLn('A base') end;
  procedure P(x: TDerived); overload; virtual; begin PrintLn('A derived') end;
end;
type B = class(A)
  procedure P(x: TBase); override; begin PrintLn('B'); inherited P(x) end;
end;
type D = class(B)
  procedure P(x: TBase); override; begin PrintLn('D'); inherited end;
end;
type E = class(D) end;
procedure Run;
begin
  var x: TBase := new TDerived;
  var a1: A := new E;
  a1.P(x);
end;
end.`})
	const want = "D\nB\nA base\n"
	if got := runCheckedOverloads(t, "uses Shapes; Run;", dwscript.WithUnitSearchPaths(dir)); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
