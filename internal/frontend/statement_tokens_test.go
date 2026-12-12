package frontend

import (
	"strings"
	"testing"
)

func TestCompile_StatementTokens(t *testing.T) {
	for _, name := range []string{"else_unexpected1", "else_unexpected2", "for_empty", "external2", "binary_literal1", "binary_literal2", "../OverloadsFail/func_ptr_overload", "for_var_error4"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}

	t.Run("external names", func(t *testing.T) {
		assertDiagnostics(t, "procedure P; external; procedure Q; external 'q';", "", nil)
	})
	t.Run("index as a loop variable", func(t *testing.T) {
		assertDiagnostics(t, "for var Index := 1 to 3 do PrintLn(Index);", "", nil)
	})
	t.Run("bad external name stops", func(t *testing.T) {
		assertDiagnostics(t, "procedure P; external 42; Missing;", "", []string{
			"Syntax Error: String expected [line: 1, column: 23]",
		})
	})
	for _, prefix := range []string{"%", "0b"} {
		t.Run("binary "+prefix, func(t *testing.T) {
			literal := prefix + "0_" + strings.Repeat("1_", 63) + "1"
			assertDiagnostics(t, "PrintLn("+literal+");", "", nil)
			overflow := prefix + strings.Repeat("1", 65)
			assertDiagnostics(t, "PrintLn("+overflow+"); Missing;", "", []string{
				`Syntax Error: Invalid integer constant "` + overflow + `"`,
			})
		})
	}
}
