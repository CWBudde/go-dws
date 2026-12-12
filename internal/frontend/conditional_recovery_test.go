package frontend

import "testing"

func TestConditionalExpressionRecovery(t *testing.T) {
	for _, name := range []string{"ifthenelse_expression3", "operator1"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}
}

func TestConditionalExpressionRecoveryControls(t *testing.T) {
	assertDiagnostics(t, "var x := if true then\nPrint('x') else 1;", "", []string{
		"Syntax Error: Expression expected [line: 2, column: 1]",
		"Syntax Error: Assignment's right-side-argument has no return type [line: 1, column: 7]",
	})
	assertDiagnostics(t, "var x := 0; x := if true then 1 else\nPrint('x');", "", []string{
		"Syntax Error: Expression expected [line: 2, column: 1]",
		"Syntax Error: Assignment's right-side-argument has no return type [line: 1, column: 15]",
	})
	assertDiagnostics(t, "if True ; Missing;", "", []string{
		"Syntax Error: THEN expected [line: 1, column: 9]",
	})
	assertDiagnostics(t, "var x := if true then 1 else 'a'; PrintLn(x + 2);", "", []string{
		"Syntax Error: Invalid argument combination [line: 1, column: 10]",
	})
	assertDiagnostics(t, "var x := if true then 1 else 2.5;", "", nil)
	assertDiagnostics(t, "procedure P; begin end; var f := if true then @P else @P; f();", "", nil)
}
