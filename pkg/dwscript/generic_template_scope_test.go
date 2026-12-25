package dwscript_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestGenericTemplateScope(t *testing.T) {
	for _, mode := range []struct {
		name  string
		check bool
	}{{"checked", true}, {"unchecked", false}} {
		t.Run(mode.name, func(t *testing.T) {
			engine, err := dwscript.New(dwscript.WithTypeCheck(mode.check), dwscript.WithOutput(nil))
			if err != nil {
				t.Fatal(err)
			}
			checkDuplicateTemplates(t, engine)
			if mode.check {
				checkLocalTemplateDiagnostics(t, engine)
			}
			checkTemplateSpecializations(t, engine)
		})
	}
}

func checkDuplicateTemplates(t *testing.T, engine *dwscript.Engine) {
	for _, tc := range []struct {
		name, src, duplicate string
		line, column         int
	}{
		{"case variant after use", `type TBox<T> = record V: T; end;
var x: TBox<Integer>;
type tBOX<T> = record V: String; end;
x.V := 'wrong'; PrintLn(x.V);`, "tBOX", 3, 6},
		{"unused in one type section", `type TBox<T> = class end;
     TBox<U> = class end;`, "TBox", 2, 6},
		{"across type sections", `type TBox<T> = array of T;
     TOther = Integer;
type tBox<T,U> = record end;`, "tBox", 3, 6},
		{"block", `begin
  type TBox<T> = record V: T; end;
  type TBox<U> = class end;
end;`, "TBox", 3, 8},
		{"same class", `type TA = class
  type TBox<T> = class end;
  type tBox<T> = record V: String; end;
end;
PrintLn(8);`, "tBox", 3, 8},
		{"routine", `procedure P;
begin
  type TBox<T> = record V: T; end;
  type tbox<U> = array of U;
end;`, "tbox", 4, 8},
		{"repeat body", `repeat
  type TBox<T> = record V: T; end;
  type TBox<U> = class end;
  PrintLn(1);
until True;`, "TBox", 3, 8},
		{"repeated forward", `type TBox<T> = class;
type tBox<T> = class;`, "tBox", 2, 6},
		{"forward after definition", `type TBox<T> = class end;
type tBox<T> = class;`, "tBox", 2, 6},
		{"second definition after forward", `type TBox<T> = class;
type TBox<T> = class V: T; end;
type tBox<T> = class V: String; end;`, "tBox", 3, 6},
		{"forward completed by another kind", `type TBox<T> = class;
type tBox<T> = record V: T; end;`, "tBox", 2, 6},
		{"forward completed with another arity", `type IBox<T> = interface;
type iBox<T,U> = interface end;`, "iBox", 2, 6},
		{"partial class", `type TBox<T> = partial class A: T; end;
type tBox<T> = partial class B: T; end;`, "tBox", 2, 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			program, err := engine.Compile(tc.src)
			var ce *dwscript.CompileError
			if program != nil || !errors.As(err, &ce) || len(ce.Errors) != 1 {
				t.Fatalf("want one compile error and no program, got %v", err)
			}
			d := ce.Errors[0]
			if d.Code != "E_GENERICS_DUPLICATE" || d.Message != "Name \""+tc.duplicate+"\" already exists" || d.Line != tc.line || d.Column != tc.column {
				t.Fatalf("unexpected diagnostic: %+v", d)
			}
		})
	}
}

func checkLocalTemplateDiagnostics(t *testing.T, engine *dwscript.Engine) {
	t.Run("local type diagnostic", func(t *testing.T) {
		const src = `begin type TBox<T> = record V: T; end; var x: TBox<Integer>; PrintLn(x.unknown); end;`
		program, err := engine.Compile(src)
		var ce *dwscript.CompileError
		if program != nil || !errors.As(err, &ce) || len(ce.Errors) != 1 {
			t.Fatalf("want one compile error and no program, got %v", err)
		}
		if d := ce.Errors[0]; d.Message != `There is no accessible member with name "unknown" for type TBox<Integer>` {
			t.Fatalf("unexpected diagnostic: %+v", d)
		}
	})
	t.Run("local names in type errors", func(t *testing.T) {
		const src = `begin
  type TBox<T> = class end;
  type IBox<T> = interface function Get: T; end;
  var x: TBox<Integer> := new TBox<String>;
  type TBad = class(TObject, IBox<Integer>) end;
end;`
		_, err := engine.Compile(src)
		var ce *dwscript.CompileError
		if !errors.As(err, &ce) || len(ce.Errors) != 2 {
			t.Fatalf("want two compile errors, got %v", err)
		}
		if got := ce.Errors[1].Message; got != `Missing matching method "Get" for interface "IBox<Integer>"` {
			t.Errorf("unexpected diagnostic: %q", got)
		}
		if strings.Contains(err.Error(), "#") {
			t.Errorf("private specialization name in diagnostic: %v", err)
		}
	})
	t.Run("block private", func(t *testing.T) {
		for _, src := range []string{
			`begin type TBox<T> = record V: T; end; var x: TBox<Integer>; end; var outside: TBox<Integer>;`,
			`begin type TBox<T> = class end; var x := new TBox<Integer>; end; PrintLn(TBox<Integer>.ClassName);`,
		} {
			if program, err := engine.Compile(src); program != nil || err == nil {
				t.Errorf("local template escaped its scope: %s", src)
			}
		}
	})
}

func checkTemplateSpecializations(t *testing.T, engine *dwscript.Engine) {
	for _, tc := range []struct{ name, src, output string }{
		{"repeat and distinct specializations", `type TBox<T> = record V: T; end;
var x: TBox<Integer>; var y: tbox<integer>; var s: TBox<String>;
x.V := 7; y := x; s.V := 'ok'; PrintLn(y.V); PrintLn(s.V);`, "7\nok\n"},
		{"class forward", `type TNode<T> = class;
type TList<T> = class Head: TNode<T>; end;
var l: TList<Integer>;
type tNode<U> = class V: U; Owner: TList<U>; function Get: U; end;
function TNode<U>.Get: U; begin Result := V; end;
l := new TList<Integer>; l.Head := new TNode<Integer>;
l.Head.V := 5; l.Head.Owner := l; PrintLn(l.Head.Owner.Head.Get());`, "5\n"},
		{"interface forward in block", `begin
  type IBox<T> = interface;
  type IBox<T> = interface function Get: T; end;
  type TBox = class(TObject, IBox<Integer>) function Get: Integer; begin Result := 6; end; end;
  var i: IBox<Integer> := new TBox; PrintLn(i.Get());
end;`, "6\n"},
		{"repeat body starting with a type", `type TBox<T> = record V: T; end;
var i := 0;
repeat
  type TBox<T> = record S: String; end;
  var x: TBox<Integer>; x.S := 'ok'; PrintLn(x.S); Inc(i);
until i > 1;
var y: TBox<Integer>; y.V := 7; PrintLn(y.V);`, "ok\nok\n7\n"},
		{"failed cast to a local type", `type TBase = class end;
begin
  type TBox<T> = class(TBase) end;
  var b := new TBase;
  try var x := b as TBox<Integer>; except on E: Exception do PrintLn(E.Message); end;
end;`, "Cannot cast instance of type \"TBase\" to class \"TBox<Integer>\" [line: 5, column: 18]\n"},
		{"sibling blocks", `begin
  type TBox<T> = record V: T; end;
  var x: TBox<Integer>; x.V := 7; PrintLn(x.V);
end;
begin
  type tBOX<T> = record S: String; end;
  var x: TBox<Integer>; x.S := 'ok'; PrintLn(x.S);
end;`, "7\nok\n"},
		{"sibling routines", `procedure A;
begin
  type TBox<T> = record V: T; end;
  var x: TBox<Integer>; x.V := 7; PrintLn(x.V);
end;
procedure B;
begin
  type TBox<T> = record S: String; end;
  var x: TBox<Integer>; x.S := 'ok'; PrintLn(x.S);
end;
A; B; A;`, "7\nok\n7\n"},
		{"outer template first used inside block", `type TBox<T> = record V: T; end;
begin var x: TBox<Integer>; x.V := 7; PrintLn(x.V); end;
var y: TBox<Integer>; y.V := 9; PrintLn(y.V);`, "7\n9\n"},
		{"dependency bound at declaration", `type TBox<T> = record V: T; end;
type TOuter<T> = record Box: TBox<T>; end;
begin
  type TBox<T> = record S: String; end;
  var x: TBox<Integer>; x.S := 'inner'; PrintLn(x.S);
  var z: TOuter<Integer>; z.Box.V := 22; PrintLn(z.Box.V);
end;`, "inner\n22\n"},
		{"local argument", `type TOuter<T> = record V: T; end;
begin
  type TLocal = record X: Integer; end;
  var x: TOuter<TLocal>; x.V.X := 7; PrintLn(x.V.X);
end;`, "7\n"},
		{"sibling template arguments", `type TContainer<T> = record Item: T; end;
begin
  type TBox<T> = record V: T; end;
  var x: TContainer<TBox<Integer>>; x.Item.V := 1; PrintLn(x.Item.V);
end;
begin
  type TBox<T> = record S: String; end;
  var x: TContainer<TBox<Integer>>; x.Item.S := 'ok'; PrintLn(x.Item.S);
end;`, "1\nok\n"},
		{"nested type parameters", `type TOuter<T> = class procedure P; end;
procedure TOuter<T>.P;
begin
  type TBox<T> = record V: T; end;
  var x: TBox<String>; x.V := 'hello'; PrintLn(x.V);
end;
var y := new TOuter<Integer>; y.P;`, "hello\n"},
		{"nested class names", `type TOuter<T> = class end;
begin
  type TLocal<T> = class end;
  var x := new TOuter<TLocal<Integer>>;
  PrintLn(x.ClassName); PrintLn(TOuter<TLocal<Integer>>.ClassName);
end;`, "TOuter<TLocal<Integer>>\nTOuter<TLocal<Integer>>\n"},
		{"independent nested classes", `type TA = class type TBox<T> = class end; end;
type TB = class type TBox<T> = class end; end;
PrintLn(8);`, "8\n"},
		{"class variable on nested argument", `type TOuter<T> = class class var a: Integer; end;
type TInner<T> = class end;
var x := new TOuter<TInner<Integer>>; x.a := 5;
begin
  type TInner<T> = class end;
  var y := new TOuter<TInner<Integer>>; y.a := 8;
  PrintLn(TOuter<TInner<Integer>>.a);
end;
PrintLn(x.a);`, "8\n5\n"},
		{"local type display", `begin
  type TBox<T> = class end;
  var x := new TBox<Integer>;
  PrintLn(x);
  type TRec<T> = record V: T; end;
  var r: TRec<Integer>; r.V := 7; PrintLn(r);
  PrintLn('TBox<Integer>#1');
end;`, "TBox<Integer> instance\nTRec<Integer>(v: 7)\nTBox<Integer>#1\n"},
		{"class names", `type TBox<T> = class end;
var x := new TBox<Integer>;
begin
  type TBox<T> = class end;
  var y := new TBox<Integer>;
  PrintLn(y.ClassName); PrintLn(TBox<Integer>.ClassName);
end;
PrintLn(x.ClassName);`, "TBox<Integer>\nTBox<Integer>\nTBox<Integer>\n"},
		{"out of line methods", `begin
  type TBox<T> = class function Get: T; end;
  function TBox<T>.Get: T; begin Result := 7; end;
  var x := new TBox<Integer>; PrintLn(x.Get());
end;
begin
  type TBox<T> = class function Get: T; end;
  function TBox<T>.Get: T; begin Result := 9; end;
  var x := new TBox<Integer>; PrintLn(x.Get());
end;`, "7\n9\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := engine.Eval(tc.src)
			if err != nil {
				t.Fatal(err)
			}
			if result.Output != tc.output {
				t.Fatalf("output = %q, want %q", result.Output, tc.output)
			}
		})
	}
}
