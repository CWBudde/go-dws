package frontend

import "testing"

func TestCompile_LambdaBody(t *testing.T) {
	t.Run("statement with arrow", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "../LambdaFail/no_arrow.pas"), "", fixtureExpectation(t, "../LambdaFail/no_arrow.txt"))
	})
	t.Run("inferred procedure with arrow", func(t *testing.T) {
		assertDiagnostics(t, "procedure P; begin end;\nvar f := lambda => {body}\n  P();", "", []string{
			`Syntax Error: Unexpected "=>" for a lambda statement [line: 3, column: 3]`,
		})
	})
	t.Run("missing name", func(t *testing.T) {
		assertDiagnostics(t, "var f := lambda => Missing();", "", []string{
			`Syntax Error: Unknown name "Missing" [line: 1, column: 20]`,
		})
	})
	t.Run("statement forms", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "../LambdaPass/simple_proc.pas"), "", nil)
		assertDiagnostics(t, fixtureSource(t, "../LambdaFail/no_begin.pas"), "", nil)
	})
	t.Run("value expression", func(t *testing.T) {
		assertDiagnostics(t, "var f: function(i: Integer): Integer; f := lambda(i) => i * 2;", "", nil)
	})
}
