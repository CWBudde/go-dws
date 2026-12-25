package dwscript_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestUnitGenericTemplates(t *testing.T) {
	const private = `type TBox<T> = record V: T; end;
procedure Show;
begin
  var x: TBox<Integer>;
  x.V := 5; PrintLn(x.V);
end;`
	dir := t.TempDir()
	for name, source := range map[string]string{
		"PrivateBox": `unit PrivateBox; interface procedure Show; implementation ` + private + ` end.`,
		"OtherBox": `unit OtherBox; interface procedure Other; implementation
type TBox<T> = record Text: String; end;
procedure Other; begin var x: TBox<Integer>; x.Text := 'other'; PrintLn(x.Text); end;
end.`,
		"PublicBox": `unit PublicBox;
interface
type TBox<T> = record V: T; end;
implementation
initialization
  var i: TBox<String>; i.V := 'init'; PrintLn(i.V);
finalization
  var f: TBox<String>; f.V := 'done'; PrintLn(f.V);
end.`,
		"Consumer": `unit Consumer;
interface
uses PublicBox;
type TOuter<T> = record Inner: TBox<T>; end;
procedure UseBox(b: TBox<Integer>);
implementation
procedure UseBox(b: TBox<Integer>); begin PrintLn(b.V); end;
initialization PrintLn('consumer');
finalization PrintLn('finish');
end.`,
		"MixedBox": `unit MixedBox;
interface
type TBox<T> = class Value: T; procedure Show; end;
implementation
procedure Report(msg: String); begin PrintLn(msg); end;
procedure TBox<T>.Show; begin Report('private'); PrintLn(Value); end;
end.`,
		"Boxes": `unit Boxes; interface type TBox<T> = class Value: T; procedure Show; end;
implementation
var Secret: String := 'private';
procedure Report(msg: String); begin PrintLn(msg); end;
procedure TBox<T>.Show; begin Report(Secret); end;
end.`,
		"Vals": `unit Vals; interface type TVal=record C: Integer; end; implementation end.`,
		"Owner": `unit Owner; interface uses Boxes; type TVal=record C: Integer; end; procedure Go;
implementation procedure Go; begin var x := new TBox<TVal>; x.Show; end; end.`,
		"PrivateType": `unit PrivateType;
interface type TBox<T> = class Value:T; procedure Show; end;
implementation
type TSecret = record Code: String; end;
type TInner<U> = record Code: U; end;
procedure TBox<T>.Show;
begin
  var s: TSecret; s.Code := 'secret'; PrintLn(s.Code);
  var g: TInner<String>; g.Code := 'inner'; PrintLn(g.Code);
  var v: T := Value; PrintLn(v.C);
end;
end.`,
		"ReportUnit": `unit ReportUnit; interface procedure Report;
implementation procedure Report; begin PrintLn('import'); end; end.`,
		"PrivateShadow": `unit PrivateShadow; interface procedure Go;
implementation uses ReportUnit;
type TBox<T> = class procedure Show; end;
procedure TBox<T>.Show; begin Report; end;
procedure Report; begin PrintLn('late'); end;
procedure Go; begin var x := new TBox<Integer>; x.Show; end; end.`,
		"Shadow": `unit Shadow; interface type TBox<T> = class procedure Show; end;
implementation uses ReportUnit;
procedure TBox<T>.Show; begin Report; end;
procedure Report; begin PrintLn('late'); end; end.`,
		"Both": `unit Both; interface type TBox<T> = record Value:T; end;
implementation
type TBox<T> = record Other:T; end; end.`,
		"Stored": `unit Stored; interface
type THolder<T> = class Value: T; function ReadValue: T; end;
implementation
function THolder<T>.ReadValue: T; begin Result := Value; end; end.`,
		"LeftBox": `unit LeftBox; interface procedure Left; implementation
type TCounter<T> = class class var N: Integer; end;
procedure Left; begin TCounter<Integer>.N += 1; PrintLn(TCounter<Integer>.N); end; end.`,
		"RightBox": `unit RightBox; interface procedure Right; implementation
type TCounter<T> = class class var N: Integer; end;
procedure Right; begin TCounter<Integer>.N += 10; PrintLn(TCounter<Integer>.N); end; end.`,
		"Plain":    `unit Plain; type TItem<T> = record Item: T; end;`,
		"AllItems": `unit namespace AllItems; uses Plain;`,
		"PeerA": `unit PeerA; interface
type TThing<T> = record A: T; end;
implementation uses PeerB;
end.`,
		"PeerB": `unit PeerB; interface procedure Peer; implementation uses PeerA;
procedure Peer; begin var x: TThing<Integer>; x.A := 11; PrintLn(x.A); end;
end.`,
		"Duplicates": `unit Duplicates; interface
type TBox<T> = class end;
     tBox<T> = class end;
implementation end.`,
		"Growth": `unit Growth; interface
type TLoop<T> = record Next: TLoop<TLoop<T>>; end;
implementation end.`,
		"Hidden": `unit Hidden; interface
procedure Bad(b: TItem<Integer>);
implementation uses Plain;
procedure Bad(b: TItem<Integer>); begin end; end.`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".pas"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []struct {
		name  string
		check bool
	}{{"checked", true}, {"unchecked", false}} {
		t.Run(mode.name, func(t *testing.T) {
			engine, err := dwscript.New(dwscript.WithTypeCheck(mode.check), dwscript.WithOutput(nil), dwscript.WithUnitSearchPaths(dir))
			if err != nil {
				t.Fatal(err)
			}
			checkUnitGenericPrograms(t, engine, private)
			checkUnitGenericDiagnostics(t, engine, mode.check)
		})
	}
}

func checkUnitGenericPrograms(t *testing.T, engine *dwscript.Engine, private string) {
	for _, tc := range []struct{ name, source, output string }{
		{"standalone", private + " Show;", "5\n"},
		{"private", "uses PrivateBox; Show;", "5\n"},
		{"siblings", "uses PrivateBox, OtherBox; Show; Other; Show;", "5\nother\n5\n"},
		{"interface and lifecycle", `uses Consumer, PublicBox, PublicBox;
var x: tBOX<Integer>; x.V := 5; UseBox(x);
var y: TOuter<String>; y.Inner.V := 'text'; PrintLn(y.Inner.V);`, "init\nconsumer\n5\ntext\nfinish\ndone\n"},
		{"implementation method", `uses MixedBox; var x := new TBox<Integer>; x.Value := 42; x.Show;`, "private\n42\n"},
		{"namespace and sectionless", `uses AllItems; var x: TItem<Integer>; x.Item := 9; PrintLn(x.Item);`, "9\n"},
		{"private class variables", "uses LeftBox, RightBox; Left; Right; Left;", "1\n10\n2\n"},
		{"qualified type", `uses Plain; var x: Plain.TItem<Integer>; x.Item := 9; PrintLn(x.Item);`, "9\n"},
		{"caller type argument", `uses Stored; type TLocal = Integer;
var x := new THolder<TLocal>; x.Value := 33; PrintLn(x.ReadValue());`, "33\n"},
		{"nested imported argument", `uses PublicBox, Plain;
var x: TItem<TBox<Integer>>; x.Item.V := 8; PrintLn(x.Item.V);`, "init\n8\ndone\n"},
		{"method in caller", `uses Boxes; type TVal=record C: Integer; end;
var Secret := 'caller'; procedure Report(msg: String); begin PrintLn('caller'); end;
var x := new TBox<TVal>; x.Show;`, "private\n"},
		{"method with sibling argument", `uses Boxes, Vals; var x := new TBox<TVal>; x.Show;`, "private\n"},
		{"method in importer", `uses Owner; Go;`, "private\n"},
		{"private and caller types", `uses PrivateType; type TLocal=record C:Integer; end;
var x := new TBox<TLocal>; x.Value.C := 7; x.Show;`, "secret\ninner\n7\n"},
		{"private method source order", "uses PrivateShadow; Go;", "import\n"},
		{"method source order", `uses Shadow; var x := new TBox<Integer>; x.Show;`, "import\n"},
		{"implementation cycle", `uses PeerA, PeerB; Peer;`, "11\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			program, err := engine.Compile(tc.source)
			if err != nil {
				t.Fatal(err)
			}
			for range 2 {
				result, err := engine.Run(program)
				if err != nil || !result.Success || result.Output != tc.output {
					t.Fatalf("want %q, got %+v, %v", tc.output, result, err)
				}
			}
		})
	}
}

func checkUnitGenericDiagnostics(t *testing.T, engine *dwscript.Engine, checked bool) {
	for _, tc := range []struct {
		source, code string
		line, column int
	}{
		{"uses Both;", "E_GENERICS_DUPLICATE", 3, 6},
		{"uses Duplicates;", "E_GENERICS_DUPLICATE", 3, 6},
		{"uses Growth; var x: TLoop<Integer>;", "E_GENERICS_LIMIT", 2, 30},
	} {
		program, err := engine.Compile(tc.source)
		var ce *dwscript.CompileError
		if program != nil || !errors.As(err, &ce) || len(ce.Errors) != 1 || ce.Errors[0].Code != tc.code ||
			ce.Errors[0].Line != tc.line || ce.Errors[0].Column != tc.column {
			t.Errorf("%s: expected %s at %d:%d, got %v", tc.source, tc.code, tc.line, tc.column, err)
		}
	}
	if checked {
		for _, tc := range []struct{ source, name string }{
			{"uses PrivateBox; var x: TBox<Integer>;", "TBox"},
			{"uses Consumer; var x: TBox<Integer>;", "TBox"},
			{"uses Hidden;", "TItem"},
		} {
			program, err := engine.Compile(tc.source)
			if program != nil || err == nil || !strings.Contains(err.Error(), tc.name) {
				t.Errorf("%s: expected inaccessible %s, got %v", tc.source, tc.name, err)
			}
		}
	}
}
