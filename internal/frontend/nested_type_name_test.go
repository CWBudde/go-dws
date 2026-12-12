package frontend

import "testing"

func TestCompile_NestedTypeNames(t *testing.T) {
	t.Run("duplicate before field name stop", func(t *testing.T) {
		const name = "nested_type2"
		assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
	})
	t.Run("record name follows type on another line", func(t *testing.T) {
		assertDiagnostics(t, `type TOuter = class
  type Data = record I: Integer end;
  type
    DATA = record X: Integer end;
end;`, "duplicate.pas", []string{
			`Syntax Error: Name "DATA" already exists [line: 4, column: 5]`,
		})
	})
	t.Run("range at field name", func(t *testing.T) {
		assertDiagnostics(t, "type T = class\n  ..\nend;", "range.pas", []string{
			`Syntax Error: Name expected [line: 2, column: 4]`,
		})
	})
	t.Run("single dot at field name", func(t *testing.T) {
		assertDiagnostics(t, "type T = class\n  .\nend;", "dot.pas", []string{
			`Syntax Error: Name expected [line: 2, column: 3]`,
		})
	})
}
