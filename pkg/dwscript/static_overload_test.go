package dwscript_test

import (
	"bytes"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestStaticOverload(t *testing.T) {
	const objects = `
type TBase = class end;
type TDerived = class(TBase) end;
var arg: TBase := TDerived.Create;
`
	const routines = `
function Pick(x: TBase): String; overload; begin Result := 'base' end;
function Pick(x: TDerived): String; overload; begin Result := 'derived' end;
`
	for _, tc := range []struct {
		name, source, want string
		unchecked          bool
	}{
		{"routine", routines + `PrintLn(Pick(arg)); PrintLn(Pick(TDerived.Create));`, "base\nderived\n", false},
		{"unchecked", routines + `PrintLn(Pick(arg));`, "derived\n", true},
		{"nested", "procedure Outer; begin " + routines + "PrintLn(Pick(arg)); end; Outer();", "base\n", false},
		{"method", `
type TReceiver = class
  procedure Pick(x: TBase); overload; begin PrintLn('base') end;
  procedure Pick(x: TDerived); overload; begin PrintLn('derived') end;
  procedure Run; begin Pick(arg) end;
end;
var obj := TReceiver.Create;
obj.Pick(arg);
obj.Run();
`, "base\nbase\n", false},
		{"method on descendant", `
type TReceiver = class
  procedure Pick(x: TDerived); overload; begin PrintLn('derived') end;
  procedure Pick(x: TBase); overload; begin PrintLn('base') end;
end;
type TChild = class(TReceiver)
  procedure Pick(x: TBase); begin PrintLn('hidden') end;
end;
var obj: TReceiver := TChild.Create;
obj.Pick(arg);
obj.Pick(TDerived.Create);
`, "base\nderived\n", false},
		{"virtual", `
type TReceiver = class
  procedure Pick(x: TBase); overload; virtual; begin PrintLn('base') end;
  procedure Pick(x: TDerived); overload; virtual; begin PrintLn('derived') end;
end;
type TChild = class(TReceiver)
  procedure Pick(x: TBase); overload; override; begin PrintLn('child base') end;
  procedure Pick(x: TDerived); overload; override; begin PrintLn('child derived') end;
end;
var obj: TReceiver := TChild.Create;
obj.Pick(arg);
obj.Pick(TDerived.Create);
`, "child base\nchild derived\n", false},
		{"inherited", `
type TReceiver = class
  procedure Pick(x: TBase); overload; begin PrintLn('base') end;
  procedure Pick(x: TDerived); overload; begin PrintLn('derived') end;
end;
type TChild = class(TReceiver)
  procedure Run; begin inherited Pick(arg) end;
end;
TChild.Create.Run();
`, "base\n", false},
		{"record", `
type TRec = record
  procedure Pick(x: TBase); overload;
  procedure Pick(x: TDerived); overload;
  class procedure Choose(x: TBase); overload;
  class procedure Choose(x: TDerived); overload;
end;
procedure TRec.Pick(x: TBase); begin PrintLn('base') end;
procedure TRec.Pick(x: TDerived); begin PrintLn('derived') end;
class procedure TRec.Choose(x: TBase); begin PrintLn('base') end;
class procedure TRec.Choose(x: TDerived); begin PrintLn('derived') end;
var r: TRec;
r.Pick(arg);
TRec.Choose(arg);
`, "base\nbase\n", false},
		{"constructor", `
type TReceiver = class
  constructor Create(x: TBase); overload; begin PrintLn('base') end;
  constructor Create(x: TDerived); overload; begin PrintLn('derived') end;
end;
TReceiver.Create(arg);
new TReceiver(arg);
`, "base\nbase\n", false},
		{"class method", `
type TReceiver = class
  class procedure Pick(x: TBase); overload; begin PrintLn('base') end;
  class procedure Pick(x: TDerived); overload; begin PrintLn('derived') end;
end;
TReceiver.Pick(arg);
`, "base\n", false},
		{"constructor argument modes", `
type TReceiver = class
  constructor Create(x: TBase; var i: Integer; lazy unused: Integer); overload; begin Inc(i) end;
  constructor Create(x: TDerived; var i: Integer; unused: Integer); overload; begin i := 99 end;
end;
function Effect: Integer; begin PrintLn('unexpected'); Result := 0 end;
var i := 0;
TReceiver.Create(arg, i, Effect());
new TReceiver(arg, i, Effect());
PrintLn(i);
`, "2\n", false},
		{"defaulted", `
procedure Pick(i: Integer); overload; begin PrintLn('int') end;
procedure Pick(s: String = 'default'); overload; begin PrintLn(s) end;
Pick;
`, "default\n", false},
		{"nil receiver", `
type TReceiver = class
  procedure Pick(x: TBase); overload; begin PrintLn('base') end;
  procedure Pick(x: TDerived); overload; virtual; begin PrintLn('derived') end;
end;
var obj: TReceiver;
obj.Pick(arg);
`, "base\n", false},
		{"helper constructor", `
type TItems = array of String;
type TItemsHelper = helper for TItems
  class function Create(x: TBase): TItems; overload; begin Result := ['base'] end;
  class function Create(x: TDerived): TItems; overload; begin Result := ['derived'] end;
end;
var values := TItems.Create(arg);
PrintLn(values[0]);
`, "base\n", false},
		{"virtual reintroduction", `
type TReceiver = class
  procedure Pick(x: TBase); overload; virtual; begin PrintLn('base') end;
  procedure Pick(x: TDerived); overload; virtual; begin PrintLn('derived') end;
end;
type TChild = class(TReceiver)
  procedure Pick(x: TBase); reintroduce; virtual; begin PrintLn('hidden') end;
end;
type TGrandChild = class(TChild)
  procedure Pick(x: TBase); override; begin PrintLn('override') end;
end;
var obj: TReceiver := TGrandChild.Create;
obj.Pick(arg);
obj.Pick(TDerived.Create);
`, "base\nderived\n", false},
		{"virtual defaults", `
type TReceiver = class
  procedure Pick(x: TBase; labelText: String = 'base'); overload; virtual; begin PrintLn('base') end;
  procedure Pick(x: TDerived); overload; begin PrintLn('derived') end;
end;
type TChild = class(TReceiver)
  procedure Pick(x: TBase; labelText: String); override; begin PrintLn('child ' + labelText) end;
end;
var obj: TReceiver := TChild.Create;
obj.Pick(arg);
`, "child base\n", false},
		{"bare implicit self", `
type TReceiver = class
  procedure Pick(i: Integer); overload; begin PrintLn('int') end;
  procedure Pick(s: String = 'default'); overload; begin PrintLn(s) end;
  procedure Run; begin Pick end;
end;
var obj := TReceiver.Create;
obj.Pick;
obj.Run;
`, "default\ndefault\n", false},
		{"record class method calls", `
type TRec = record
  class procedure Pick(x: TBase; var i: Integer); overload;
  class procedure Pick(x: TDerived; var i: Integer); overload;
  class procedure Run;
end;
class procedure TRec.Pick(x: TBase; var i: Integer); begin Inc(i) end;
class procedure TRec.Pick(x: TDerived; var i: Integer); begin i := 99 end;
class procedure TRec.Run; begin var i := 1; Pick(arg, i); PrintLn(i) end;
TRec.Run();
`, "2\n", false},
		{"builtin extension", `
function IntToStr(const s: Variant): String; overload; begin Result := 'script' end;
PrintLn(IntToStr(42));
PrintLn(IntToStr('abc'));
`, "42\nscript\n", false},
		{"inherited helper", `
type H = helper for Integer
  procedure Pick(x: TBase); overload; begin PrintLn('base') end;
  procedure Pick(x: TDerived); overload; begin PrintLn('derived') end;
end;
type U = helper(H) for Integer
  procedure Run; begin inherited Pick(arg) end;
end;
var n := 1;
n.Run;
`, "base\n", false},
		{"interface", `
type IReceiver = interface
  procedure Pick(x: TBase);
end;
type TReceiver = class(TObject, IReceiver)
  procedure Pick(x: TBase); overload; begin PrintLn('base') end;
  procedure Pick(x: TDerived); overload; begin PrintLn('derived') end;
end;
var obj: IReceiver := TReceiver.Create;
obj.Pick(arg);
`, "base\n", false},
		{"bare inherited", `
type A = class
  procedure P; overload; virtual; begin PrintLn('zero') end;
  procedure P(x: Integer); overload; virtual; begin PrintLn(x) end;
end;
type B = class(A)
  procedure P(x: Integer); override; begin inherited end;
end;
B.Create.P(123);
`, "123\n", false},
		{"bare inherited argument modes", `
type A = class
  procedure P; overload; virtual; begin PrintLn('zero') end;
  procedure P(var n: Integer; lazy x: Integer); overload; virtual; begin Inc(n) end;
end;
type B = class(A)
  procedure P(var m: Integer; lazy y: Integer); override; begin inherited end;
end;
function Effect: Integer; begin PrintLn('unexpected'); Result := 0 end;
var i := 1;
B.Create.P(i, Effect());
PrintLn(i);
`, "2\n", false},
		{"bare inherited class", `
type A = class
  class procedure P; overload; virtual; begin PrintLn('zero') end;
  class procedure P(x: Integer); overload; virtual; begin PrintLn(x) end;
end;
type B = class(A)
  class procedure P(y: Integer); override; begin Inc(y); inherited end;
end;
B.P(123);
`, "124\n", false},
		{"lazy interface", `
type IReceiver = interface
  procedure Pick(x: TBase; lazy y: Integer);
end;
type TReceiver = class(TObject, IReceiver)
  procedure Pick(x: TBase; lazy y: Integer); overload; begin PrintLn('base') end;
  procedure Pick(x: TDerived; y: Integer); overload; begin PrintLn('derived') end;
end;
function Effect: Integer; begin PrintLn('unexpected'); Result := 0 end;
var obj: IReceiver := TReceiver.Create;
obj.Pick(arg, Effect());
`, "base\n", false},
		{"nested builtin extension", `
procedure Outer;
begin
  function IntToStr(v: Variant): String; overload; begin Result := 'script' end;
  PrintLn(IntToStr(42));
  PrintLn(IntToStr('abc'));
end;
Outer();
`, "42\nscript\n", false},
		{"nested builtin overloads", `
procedure Outer;
begin
  function IntToStr(v: Variant): String; overload; begin Result := 'script' end;
  function IntToStr(v: Boolean): String; overload; begin Result := 'bool' end;
  PrintLn(IntToStr(42));
  PrintLn(IntToStr(True));
end;
Outer();
`, "42\nbool\n", false},
		{"writable", `
procedure Pick(x: TBase; var i: Integer); overload; begin i := 1 end;
procedure Pick(x: TDerived; var i: Integer); overload; begin i := 2 end;
var a: array of Integer := [0];
function Index: Integer; begin PrintLn('index'); Result := 0 end;
Pick(arg, a[Index()]);
PrintLn(a[0]);
`, "index\n1\n", false},
		{"lazy", `
procedure Pick(x: TBase; lazy y: Integer); overload; begin PrintLn('base') end;
procedure Pick(x: TDerived; y: Integer); overload; begin PrintLn('derived') end;
function Effect: Integer; begin PrintLn('unexpected'); Result := 0 end;
Pick(arg, Effect());
`, "base\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			engine, err := dwscript.New(dwscript.WithTypeCheck(!tc.unchecked), dwscript.WithOutput(&output))
			if err != nil {
				t.Fatal(err)
			}
			program, err := engine.Compile(objects + tc.source)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := engine.Run(program); err != nil {
				t.Fatal(err)
			}
			if got := output.String(); got != tc.want {
				t.Errorf("output %q, want %q", got, tc.want)
			}
		})
	}
}
