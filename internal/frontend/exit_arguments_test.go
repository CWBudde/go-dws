package frontend

import "testing"

func TestCompile_ExitArguments(t *testing.T) {
	for _, name := range []string{"exit_result2", "exit_result5", "exit_result6"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}
	t.Run("procedure stops before checking the value", func(t *testing.T) {
		assertDiagnostics(t, "procedure P; begin Exit (Missing + 1); end; Later;", "", []string{
			"Syntax Error: No result required [line: 1, column: 25]",
		})
	})
	t.Run("void argument allows subsequent diagnostics", func(t *testing.T) {
		assertDiagnostics(t, "function F: Integer; begin Exit PrintLn(''); end; Later;", "", []string{
			"Syntax Error: Invalid Exit argument [line: 1, column: 33]",
			`Syntax Error: Unknown name "Later" [line: 1, column: 51]`,
		})
	})
	t.Run("missing header semicolon still reads the body", func(t *testing.T) {
		assertDiagnostics(t, "function F: Integer\nbegin Exit(1); end;", "", []string{
			`Warning: ";" expected [line: 2, column: 1]`,
		})
	})
}
