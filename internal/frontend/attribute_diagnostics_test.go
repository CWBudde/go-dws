package frontend

import "testing"

func TestCompile_AttributeDiagnostics(t *testing.T) {
	for _, name := range []string{"attribute_incorrect1", "attribute_incorrect2"} {
		t.Run(name, func(t *testing.T) {
			file := "../AttributesFail/" + name
			assertDiagnostics(t, fixtureSource(t, file+".pas"), "", fixtureExpectation(t, file+".txt"))
		})
	}
	t.Run("successive attributes and abbreviated class name", func(t *testing.T) {
		assertDiagnostics(t, `type
  AuditAttribute = class(TCustomAttribute) end;
  [Audit][TCustomAttribute()]
  TLogged = class end;`, "", nil)
	})
	t.Run("subclass required on each attribute", func(t *testing.T) {
		assertDiagnostics(t, "type [TObject][TObject()] T = Integer;", "", []string{
			`Syntax Error: Subclass of TCustomAttribute expected [line: 1, column: 7]`,
			`Syntax Error: Subclass of TCustomAttribute expected [line: 1, column: 16]`,
		})
	})
	t.Run("missing bracket stops at opening bracket", func(t *testing.T) {
		assertDiagnostics(t, "type [ {gap}\n TCustomAttribute T = class end; Missing;", "", []string{
			`Syntax Error: "]" expected [line: 1, column: 6]`,
		})
	})
}
