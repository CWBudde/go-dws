package frontend

import "testing"

func TestCompile_ClassInheritanceCycles(t *testing.T) {
	for _, name := range []string{"class_loop", "class_circular"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}
	t.Run("independent cycles", func(t *testing.T) {
		assertDiagnostics(t, "type TA = class(TA) end;\ntype TB = class(TB) end;", "cycles.pas", []string{
			`Syntax Error: Class "TA" isn't defined completely [line: 1, column: 17]`,
			`Syntax Error: Class "TB" isn't defined completely [line: 2, column: 17]`,
		})
	})
	t.Run("later parent completes a valid forward", func(t *testing.T) {
		assertDiagnostics(t, `type TBase = class;
type TDerived = class(TBase) end;
type TBase = class end;`, "forward.pas", nil)
	})
}
