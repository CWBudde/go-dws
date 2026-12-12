package frontend

import "testing"

func TestCompile_BuiltinOperands(t *testing.T) {
	for _, name := range []string{"internal_unsupported", "special_funcs2", "assigned", "func_toomanyargs"} {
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

func TestCompile_ExcessConversionArguments(t *testing.T) {
	const procedure = "procedure Take(n: Integer); begin end;\n"
	t.Run("valid optional forms", func(t *testing.T) {
		assertDiagnostics(t, "var s := IntToBin(2) + IntToBin(4, 8); var i := StrToInt(s) + StrToInt(s, 2);", "", nil)
	})
	t.Run("child error before enclosing count", func(t *testing.T) {
		assertDiagnostics(t, procedure+"Take(1,\n  StrToInt('10', 2, 0));", "", []string{
			`Syntax Error: There is no overloaded version of "StrToInt" that can be called with these arguments [line: 3, column: 3]`,
			"Syntax Error: Too many arguments [line: 2, column: 1]",
		})
	})
	t.Run("unknown name stops before enclosing count", func(t *testing.T) {
		assertDiagnostics(t, procedure+"Take(1, Missing); Later;", "", []string{
			`Syntax Error: Unknown name "Missing" [line: 2, column: 9]`,
		})
	})
	t.Run("nested excess argument", func(t *testing.T) {
		assertDiagnostics(t, procedure+"Take(1, IntToBin(1, 2, 3));", "", []string{
			"Syntax Error: Too many arguments [line: 2, column: 9]",
			"Syntax Error: Too many arguments [line: 2, column: 1]",
		})
	})
}

func TestCompile_ExcessChildOrder(t *testing.T) {
	for _, tc := range []struct{ declaration, message string }{
		{"procedure Take; begin end;", "No arguments expected"},
		{"procedure Take; overload; begin end;", `There is no overloaded version of "Take" that can be called with these arguments`},
	} {
		assertDiagnostics(t, tc.declaration+"\nTake(\n StrToInt('10', 2, 0));", "", []string{
			`Syntax Error: There is no overloaded version of "StrToInt" that can be called with these arguments [line: 3, column: 2]`,
			"Syntax Error: " + tc.message + " [line: 2, column: 1]",
		})
	}
}
