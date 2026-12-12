package frontend

import "testing"

func TestCompile_EnumMembers(t *testing.T) {
	for _, name := range []string{"enums", "enums_alias"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}
	const prefix = "type TColor = enum (Red, Green);\ntype TAlias = TColor;\n"
	t.Run("unknown alias element permits later diagnostics", func(t *testing.T) {
		assertDiagnostics(t, prefix+"var c := TAlias.Blue;\nMissing;", "", []string{
			`Syntax Error: Unknown name "TColor.Blue" [line: 3, column: 17]`,
			`Syntax Error: Unknown name "Missing" [line: 4, column: 1]`,
		})
	})
	t.Run("invalid alias method stops before arguments", func(t *testing.T) {
		assertDiagnostics(t, prefix+"TAlias.Blue(Missing);\nLater;", "", []string{
			`Syntax Error: There is no accessible method with name "Blue" for type TColor [line: 3, column: 8]`,
		})
	})
	t.Run("enum value retains member lookup", func(t *testing.T) {
		assertDiagnostics(t, prefix+"var c := TColor.Red;\nPrintLn(c.Blue);\nLater;", "", []string{
			`Syntax Error: There is no accessible member with name "Blue" for type TColor [line: 4, column: 11]`,
		})
	})
}
