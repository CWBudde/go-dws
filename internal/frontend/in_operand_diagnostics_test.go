package frontend

import "testing"

func TestCompile_InOperandDiagnostics(t *testing.T) {
	for _, name := range []string{"in_operator1", "in_operator2", "in_operator5"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}

	t.Run("data and folded constants differ from computed values", func(t *testing.T) {
		assertDiagnostics(t, `var b: Boolean;
var x := 1 in b;
var y := 1 in (1=2);
var z := 1 in ((not b));
PrintLn(z);`, "in.pas", []string{
			`Syntax Error: Incompatible operands [line: 2, column: 12]`,
			`Syntax Error: Incompatible operands [line: 3, column: 12]`,
			`Syntax Error: Object expected [line: 4, column: 12]`,
		})
	})
}
