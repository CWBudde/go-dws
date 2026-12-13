package frontend

import (
	"os"
	"testing"
)

func TestAnonymousFunctionDiagnostics(t *testing.T) {
	source, err := os.ReadFile("../../testdata/fixtures/LambdaFail/invalid_expression.pas")
	if err != nil {
		t.Fatal(err)
	}
	// Capture by reference is supported here. The malformed operand still stops compilation.
	assertDiagnostics(t, string(source), "", []string{"Syntax Error: Expression expected [line: 23, column: 24]"})
}

func TestAnonymousFunctionInvalidBody(t *testing.T) {
	const prefix = "var f: function: Integer; f := function"
	for _, tc := range []struct{ body, diagnostic string }{
		{" begin end;", `Syntax Error: Colon ":" expected [line: 1, column: 41]`},
		{": Integer 5;", "Syntax Error: BEGIN expected [line: 1, column: 50]"},
		{": Integer begin Result:=1;;", "Syntax Error: End of block expected [line: 1, column: 66]"},
		{": Integer begin Result:=False end;", `Syntax Error: Incompatible types: Cannot assign "Boolean" to "Integer" [line: 1, column: 64]`},
	} {
		t.Run(tc.body, func(t *testing.T) {
			assertDiagnostics(t, prefix+tc.body, "", []string{tc.diagnostic})
		})
	}
}
