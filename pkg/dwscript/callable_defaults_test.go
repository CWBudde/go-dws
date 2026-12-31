package dwscript

import (
	"strings"
	"testing"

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
