package frontend

import "testing"

func TestCompile_AssertAndByName(t *testing.T) {
	for _, name := range []string{"assert", "enum_byname"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}
	t.Run("extra argument after identifier condition", func(t *testing.T) {
		assertDiagnostics(t, "var b := True;\nAssert(b, 1 + 2\n  , Missing); Later;", "", []string{
			"Syntax Error: String expected [line: 2, column: 11]",
			`Syntax Error: ")" expected [line: 3, column: 3]`,
		})
	})
	t.Run("extra enum lookup argument", func(t *testing.T) {
		assertDiagnostics(t, "type E = enum (Red);\nPrintLn(E.ByName('Red'  , Missing)); Later;", "", []string{
			`Syntax Error: ")" expected [line: 2, column: 25]`,
		})
	})
	t.Run("valid arguments", func(t *testing.T) {
		assertDiagnostics(t, "type E = enum (Red); var b: Variant := True; Assert(b, 'ok'); PrintLn(E.ByName('Red'));", "", nil)
	})
}
