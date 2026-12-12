package frontend

import "testing"

func TestCompile_VarBlockRecovery(t *testing.T) {
	t.Run("duplicate typed and inferred locals", func(t *testing.T) {
		const name = "var_block1"
		assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
	})
	t.Run("duplicate in group keeps siblings", func(t *testing.T) {
		assertDiagnostics(t, `var left, LEFT, right: Integer;
right := 3;`, "group.pas", []string{
			`Syntax Error: Name "LEFT" already exists [line: 1, column: 11]`,
		})
	})
	t.Run("duplicate local keeps latest position for unused hint", func(t *testing.T) {
		assertDiagnostics(t, `procedure P;
begin
  var Value: Integer;
  var value: String;
end;`, "local.pas", []string{
			`Syntax Error: Name "value" already exists [line: 4, column: 7]`,
			`Hint: Variable "value" declared but not used [line: 4, column: 7]`,
		})
	})
}
