package frontend

import "testing"

func TestCompile_BuiltinOperands(t *testing.T) {
	for _, name := range []string{"internal_unsupported", "special_funcs2", "assigned"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}
	t.Run("void operand stops before later statements", func(t *testing.T) {
		assertDiagnostics(t, "High(PrintLn('')); Missing;", "", []string{
			"Syntax Error: Invalid Operands [line: 1, column: 6]",
		})
	})
	t.Run("constant hints resume after a failed call", func(t *testing.T) {
		assertDiagnostics(t, "Length(1 + 2);\nAbs(1);", "", []string{
			"Syntax Error: Invalid argument type [line: 1, column: 8]",
			"Hint: Constant Instruction - has no effect [line: 2, column: 1]",
		})
	})
}
