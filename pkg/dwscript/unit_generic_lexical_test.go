package dwscript_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

type unitGenericCase struct{ name, source, output string }

func writeUnits(t *testing.T, sources map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, source := range sources {
		if err := os.WriteFile(filepath.Join(dir, name+".pas"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func checkUnitGenericCases(t *testing.T, dir string, cases []unitGenericCase) {
	t.Helper()
	for name, check := range map[string]bool{"checked": true, "unchecked": false} {
		t.Run(name, func(t *testing.T) { checkUnitGenericMode(t, dir, check, cases) })
	}
}

func checkUnitGenericMode(t *testing.T, dir string, check bool, cases []unitGenericCase) {
	t.Helper()
	engine, err := dwscript.New(dwscript.WithTypeCheck(check), dwscript.WithOutput(nil), dwscript.WithUnitSearchPaths(dir))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := engine.Eval(tc.source)
			if err != nil || !result.Success || result.Output != tc.output {
				t.Fatalf("want %q, got %+v, %v", tc.output, result, err)
			}
		})
	}
}

// A specialization for a type declared by the caller is emitted in the caller.
// Everything the template itself names still belongs to the declaring unit.
func TestUnitGenericLexicalScope(t *testing.T) {
	dir := writeUnits(t, map[string]string{
		"Bases": `unit Bases; interface
type TBase = class procedure Hi; end;
type IFoo = interface procedure Hi; end;
const K = 3;
type THelp = helper for Integer function Twice: Integer; end;
implementation
procedure TBase.Hi; begin PrintLn('base'); end;
function THelp.Twice: Integer; begin Result := Self * 2; end;
end.`,
		"Lib": `unit Lib; interface uses Bases;
type TBox<T> = class(TBase, IFoo) V: T; F: Integer = K; A: array [0..K] of T; end;
type IBox<T> = interface(IFoo) procedure Bye; end;
type TImpl<T> = class(TObject, IBox<T>) V: T; procedure Hi; procedure Bye; end;
type TNested<T> = class type TItem = class X: T; end; Item: TItem; procedure Fill(v: T); end;
procedure Use(foo: IFoo);
implementation
procedure Use(foo: IFoo); begin foo.Hi; end;
procedure TImpl<T>.Hi; begin PrintLn('impl'); end;
procedure TImpl<T>.Bye; begin PrintLn('bye'); end;
procedure TNested<T>.Fill(v: T);
begin Item := new TItem; Item.X := v; var again: TItem := Item; PrintLn(again.X.C); end;
end.`,
		"Priv": `unit Priv; interface
type TRun<T> = class V: T; procedure Run; end;
procedure Later(i: Integer);
implementation uses Bases;
type TEnum = (eA, eB);
type TPriv = class procedure Hi; begin PrintLn('private'); end; end;
type TInner<T> = class(TPriv)
  W: T;
  procedure Go;
  begin
    type TLocal = Integer;
    var n: TLocal := 5; PrintLn(n);
    type TRec = record Q: TLocal; end;
    var r: TRec; r.Q := 6; PrintLn(r.Q);
  end;
end;
procedure TRun<T>.Run;
begin
  var inner := new TInner<T>; inner.Hi; inner.Go;
  PrintLn(Ord(TEnum.eB)); PrintLn((4).Twice); PrintLn(Bases.K);
  Later(7);
end;
procedure Later(i: Integer); begin PrintLn(i); end;
end.`,
		"Open": `unit Open; uses Bases;
type TOpen<T> = class
  V: T;
  procedure Run;
  begin type TLocal = Integer; var n: TLocal := K; PrintLn(n); var b := new TBase; b.Hi; end;
end;`,
		"Unknown": `unit Unknown; interface
type TBad<T> = class(TMissing) V: T; F: TAbsent; end;
implementation end.`,
	})
	const local = `type TVal = record C: Integer; end; `
	checkUnitGenericCases(t, dir, []unitGenericCase{
		{"hidden ancestor and constants", `uses Lib; ` + local + `
var x := new TBox<TVal>; x.Hi; PrintLn(x.F); PrintLn(x.A.High); Use(x);`, "base\n3\n3\nbase\n"},
		{"hidden interface parent", `uses Lib; ` + local + `
var x: IBox<TVal> := new TImpl<TVal>; x.Hi; x.Bye;`, "impl\nbye\n"},
		{"argument named like the interface", `uses Lib; type IFoo = interface procedure Other; end;
var x := new TBox<IFoo>; Use(x); PrintLn(x.V = nil);`, "base\nTrue\n"},
		{"argument in a block", `uses Lib; begin ` + local + `
var x := new TBox<TVal>; x.Hi; PrintLn(x.F); end;`, "base\n3\n"},
		{"nested type", `uses Lib; ` + local + `
var v: TVal; v.C := 8; var x := new TNested<TVal>; x.Fill(v);`, "8\n"},
		{"private scope", `uses Priv; ` + local + `
var x := new TRun<TVal>; x.Run;`, "private\n5\n6\n1\n8\n3\n7\n"},
		{"shadowed private ancestor", `uses Priv; ` + local + `
type TPriv = class procedure Hi; begin PrintLn('main'); end; end;
var x := new TRun<TVal>; x.Run; var y := new TPriv; y.Hi;`, "private\n5\n6\n1\n8\n3\n7\nmain\n"},
		{"inline method", `uses Open; ` + local + `
var x := new TOpen<TVal>; x.Run;`, "3\nbase\n"},
	})

	engine, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithUnitSearchPaths(dir))
	if err != nil {
		t.Fatal(err)
	}
	program, err := engine.Compile(`uses Unknown; ` + local + `var x: TBad<TVal>;`)
	var ce *dwscript.CompileError
	if program != nil || !errors.As(err, &ce) || len(ce.Errors) != 2 ||
		ce.Errors[0].Message != `Unknown name "TMissing"` || ce.Errors[1].Message != `Unknown name "TAbsent"` {
		t.Fatalf("want both unknown names, got %v", err)
	}
	// The helper of a template's unit stays invisible to the caller.
	if program, err := engine.Compile(`uses Priv; ` + local + `var x := new TRun<TVal>; PrintLn((4).Twice);`); program != nil || err == nil {
		t.Fatal("expected the unit's helper to stay hidden")
	}
}

// One specialization is one class, whichever private section declares it first.
func TestUnitGenericClassIdentity(t *testing.T) {
	dir := writeUnits(t, map[string]string{
		"A": `unit A; interface
type TBox<T> = class V: T; class var N: Integer; constructor Create; procedure Show; virtual; end;
implementation
constructor TBox<T>.Create; begin N += 1; end;
procedure TBox<T>.Show; begin PrintLn(ClassName); end;
end.`,
		"Vals": `unit Vals; interface type TVal = record C: Integer; end; implementation end.`,
		"Maker": `unit Maker; interface function Make: TObject; implementation uses A, Vals;
function Make: TObject; begin var b := new TBox<TVal>; b.V.C := 5; Result := b; end; end.`,
		"Taker": `unit Taker; interface procedure Take(o: TObject); implementation uses Vals, A;
procedure Take(o: TObject);
begin PrintLn(o is TBox<TVal>); var b := o as TBox<TVal>; PrintLn(b.V.C); b.Show; end; end.`,
		"Hidden": `unit Hidden; interface function Check: Boolean; implementation
type TItem<T> = class V: T; end;
function Check: Boolean;
begin var o: TObject := new TItem<Integer>; Result := (o is TItem<Integer>) and ((o as TItem<Integer>).V = 0); end; end.`,
		"Tree": `unit Tree; interface
type TArr<T> = array of T;
type TNode<T> = class;
type TList<T> = class Head: TNode<T>; function Add(v: T): TNode<T>; end;
type TNode<T> = class V: T; Owner: TList<T>; Kids: TArr<TNode<T>>; end;
implementation
function TList<T>.Add(v: T): TNode<T>;
begin Result := new TNode<T>; Result.V := v; Result.Owner := Self; Head := Result; end;
end.`,
		"UseTree": `unit UseTree; interface uses Tree; type TVal = record C: Integer; end; procedure Run;
implementation type TPriv = record C: Integer; end;
procedure Run;
begin
  var v: TVal; v.C := 1; var a := new TList<TVal>; PrintLn(a.Add(v).Owner.Head.V.C);
  var p: TPriv; p.C := 2; var b := new TList<TPriv>; PrintLn(b.Add(p).Owner.Head.V.C);
end; end.`,
	})
	checkUnitGenericCases(t, dir, []unitGenericCase{
		{"is and as across units", `uses Maker, Taker, A, Vals;
var o := Make; PrintLn(o is TBox<TVal>); PrintLn(o is TBox<Integer>); Take(o);
Take(new TBox<TVal>); PrintLn(TBox<TVal>.N);`, "True\nFalse\nTrue\n5\nTBox<TVal>\nTrue\n0\nTBox<TVal>\n2\n"},
		{"subclass in the program", `uses Taker, A, Vals;
type TSub = class(TBox<TVal>) procedure Show; override; begin PrintLn('sub'); end; end;
Take(new TSub);`, "True\n0\nsub\n"},
		{"private template", `uses Hidden; PrintLn(Check);`, "True\n"},
		{"mutual references", `uses Tree; var l := new TList<Integer>;
var n := l.Add(4); n.Kids.Add(n); PrintLn(n.Owner.Head.Kids[0].V);`, "4\n"},
		{"mutual references in an importer", `uses UseTree; Run;`, "1\n2\n"},
	})
}

// B is checked before A in a cycle, yet its specializations need A's private names.
func TestUnitGenericImplementationCycle(t *testing.T) {
	const head = `unit A; interface type TBox<T> = class V: T; procedure Show; end; procedure Go;
implementation uses B;
type TPriv = record Z: Integer; end;
procedure Report; begin PrintLn('private'); end;
procedure Go; begin Run; end;
`
	bodies := map[string]string{
		"direct": head + `procedure TBox<T>.Show; begin Report; var p: TPriv; p.Z := 3; PrintLn(p.Z); end; end.`,
		"chained": head + `type TInner<U> = class W: U; procedure Show; end;
procedure TInner<U>.Show; begin var p: TPriv; p.Z := 3; PrintLn(p.Z); end;
procedure TBox<T>.Show; begin Report; var i := new TInner<T>; i.Show; end; end.`,
	}
	peers := map[string]string{
		"implementation": `unit B; interface type TPub = record C: Integer; end; procedure Run;
implementation uses A; type TLoc = record C: Integer; end;
procedure Run; begin var x := new TBox<TPub>; x.Show; var y := new TBox<TLoc>; y.Show; end; end.`,
		"interface": `unit B; interface uses A; type TPub = record C: Integer; end; var Box: TBox<TPub>; procedure Run;
implementation
procedure Run; begin Box := new TBox<TPub>; Box.Show; Box.Show; end; end.`,
	}
	const output = "private\n3\nprivate\n3\n"
	cases := []unitGenericCase{
		{"A first", "uses A, B; Go;", output},
		{"B first", "uses B, A; Go;", output},
	}
	for body, a := range bodies {
		for peer, b := range peers {
			t.Run(body+"/"+peer, func(t *testing.T) {
				dir := writeUnits(t, map[string]string{"A": a, "B": b})
				if body == "chained" {
					// Unchecked execution imports A's private section before B's
					// interface, so no private class there can use B's types.
					checkUnitGenericMode(t, dir, true, cases)
					return
				}
				checkUnitGenericCases(t, dir, cases)
			})
		}
	}
}
