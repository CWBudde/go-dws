package dwscript

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
	"github.com/cwbudde/go-dws/pkg/printer"
)

func TestMemberDefaultLocalConstant(t *testing.T) {
	checkBothModesOutput(t, `type H = helper for Integer
 const D = 7;
 procedure Pick(v: Integer = D); begin Print(v); end;
end;
type R = record
 const D = 8;
 procedure Pick(v: Integer = D); begin Print(v); end;
end;
var D := 99;
var x := 1;
var item: R;
x.Pick(); H.Pick(x); item.Pick(); item.Pick(D);`, "77899")
}

func TestAnonymousProcedureDefaultSource(t *testing.T) {
	const source = "var f := procedure(a: Integer = 4) begin Print(a); end; f(8);"
	engine, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	program, err := engine.Compile(source)
	if err != nil {
		t.Fatal(err)
	}
	rendered := printer.New(printer.DefaultOptions()).Print(program.AST())
	for _, s := range []string{program.AST().String(), rendered} {
		if !strings.Contains(s, "procedure(a: Integer = 4)") {
			t.Errorf("lost procedure header in %s", s)
		}
	}
	checkBothModesOutput(t, rendered, "8")
}

func TestCompositeDefaultArgument(t *testing.T) {
	for _, tc := range equivalence.CompositeDefaults() {
		t.Run(tc.Name, func(t *testing.T) {
			dir := t.TempDir()
			for name, src := range tc.Units {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0600); err != nil {
					t.Fatal(err)
				}
			}
			checkBothModesOutput(t, tc.Source, tc.Output, WithUnitSearchPaths(dir))
		})
	}
}

func TestCompositeDefaultMember(t *testing.T) {
	checkBothModesOutput(t, `type Pair = array[0..1] of Integer;
type R = record const D=6; procedure Pick(x:Pair=[1,D]); end;
type T = class const D=7; procedure Pick(x:Pair=[1,D]); end;
type H = helper for Integer const D=8; procedure Pick(x:Pair=[1,D]); end;
procedure R.Pick(x:Pair=[1,D]); begin Print(x[1]); end;
procedure T.Pick(x:Pair); begin Print(x[1]); end;
procedure H.Pick(x:Pair); begin Print(x[1]); end;
procedure Call; const D=99; var item:R; var i:=1; begin
 item.Pick(); T.Create.Pick(); i.Pick(); H.Pick(i); item.Pick([1,D]);
end;
Call;`, "678899")
}
