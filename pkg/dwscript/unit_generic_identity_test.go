package dwscript_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestUnitGenericIdentity(t *testing.T) {
	dir := t.TempDir()
	for name, source := range map[string]string{
		"A": `unit A; interface
type TBox<T> = record AA: T; end;
type TOuter<T> = record Inner: TBox<T>; end;
type TCounter<T> = class class var N: Integer; end;
type TPair<T,U> = class Box: TBox<T>; Value: U; class var N: Integer; end;
implementation end.`,
		"Vals":  `unit Vals; interface type TVal = record C: Integer; end; implementation end.`,
		"Other": `unit Other; interface type TVal = record C: Integer; end; implementation end.`,
		"API": `unit API; interface uses A, Vals;
procedure ReadBox(x: TBox<TVal>);
procedure IncBox;
implementation
procedure ReadBox(x: TBox<TVal>); begin PrintLn(x.AA.C); end;
procedure IncBox; begin TCounter<TVal>.N += 1; end;
end.`,
		"Delayed": `unit Delayed; interface
type TTrigger<T> = class procedure Run; end;
implementation uses A, Vals;
procedure TTrigger<T>.Run; begin TCounter<TVal>.N += 3; TPair<TVal,Integer>.N += 1; end;
end.`,
		"DelayedDep": `unit DelayedDep; interface
type TTrigger<T> = class procedure Run; end;
implementation uses A, Vals;
procedure TTrigger<T>.Run;
begin var outer: TOuter<TVal>; outer.Inner.AA.C := 13; PrintLn(outer.Inner.AA.C); end;
end.`,
		"Early": `unit Early; interface procedure ReadEarly;
implementation uses A, Vals;
procedure ReadEarly; begin var x: TBox<TVal>; x.AA.C := 7; PrintLn(x.AA.C); end;
end.`,
		"Peer": `unit Peer; interface procedure Report;
implementation uses Vals, A;
procedure Report; begin PrintLn(TCounter<TVal>.N); end;
end.`,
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
			for _, tc := range []struct{ name, source, output string }{
				{"shared parameter", `uses API, A, Vals; var x: TBox<TVal>; x.AA.C := 13; ReadBox(x);`, "13\n"},
				{"shared counter", `uses API, A, Vals; IncBox; PrintLn(TCounter<TVal>.N);`, "1\n"},
				{"qualified argument", `uses API, A, Vals; IncBox; PrintLn(TCounter<Vals.TVal>.N);`, "1\n"},
				{"early private use", `uses API, Early; ReadEarly;`, "7\n"},
				{"late private use", `uses Early, API; ReadEarly;`, "7\n"},
				{"qualified parameter", `uses A, API, Vals; var x: TBox<Vals.TVal>; x.AA.C := 13; ReadBox(x);`, "13\n"},
				{"reverse imports", `uses Vals, A, API; IncBox; PrintLn(TCounter<TVal>.N);`, "1\n"},
				{"peer implementations", `uses Peer, API; IncBox; Report;`, "1\n"},
				{"delayed body", `uses Delayed, A, Vals;
var x := new TTrigger<Integer>; x.Run; PrintLn(TCounter<TVal>.N);`, "3\n"},
				{"delayed body after first use", `uses Delayed, A, Vals; TCounter<TVal>.N := 2;
var x := new TTrigger<Integer>; x.Run; PrintLn(TCounter<TVal>.N);`, "5\n"},
				{"delayed dependencies", `uses Delayed, A, Vals; var b: TBox<TVal>; TPair<TVal,Integer>.N := 2;
var x := new TTrigger<String>; x.Run; PrintLn(TPair<TVal,Integer>.N);`, "3\n"},
				{"cached record dependency", `uses DelayedDep, A, Vals;
var b: TBox<TVal>; var o: TOuter<TVal>; var x := new TTrigger<Integer>; x.Run;`, "13\n"},
				{"nested argument", `uses Early, A, Vals; var x: TBox<TBox<TVal>>; x.AA.AA.C := 13; PrintLn(x.AA.AA.C);`, "13\n"},
				{"separate argument units", `uses API, A, Other; IncBox; PrintLn(TCounter<TVal>.N);`, "0\n"},
				{"local argument", `uses API, A; type TVal = record C: Integer; end; IncBox; PrintLn(TCounter<TVal>.N);`, "0\n"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					result, err := engine.Eval(tc.source)
					if err != nil || !result.Success || result.Output != tc.output {
						t.Fatalf("want %q, got %+v, %v", tc.output, result, err)
					}
				})
			}
			if mode.check {
				for _, src := range []string{
					"uses API, A; var x: TBox<TVal>;",
					"uses API, Vals; var x: TBox<TVal>;",
					"uses API, A, Other; var x: TBox<TVal>; ReadBox(x);",
				} {
					if program, err := engine.Compile(src); program != nil || err == nil {
						t.Errorf("expected inaccessible or incompatible type for %s", src)
					}
				}
			}
		})
	}
}
