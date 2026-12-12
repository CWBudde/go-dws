package frontend

import "testing"

func TestCompile_InlineLoopScope(t *testing.T) {
	t.Run("routine boundaries and nested blocks", func(t *testing.T) {
		const name = "for_var_overwrite1"
		assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
	})
	t.Run("case insensitive for in duplicate", func(t *testing.T) {
		assertDiagnostics(t, `var n: Integer;
for var N in 'abc' do break;`, "duplicate.pas", []string{
			`Syntax Error: Name "N" already exists [line: 2, column: 9]`,
		})
	})
	t.Run("parameter is local inside nested block", func(t *testing.T) {
		assertDiagnostics(t, `procedure Walk(n: Integer);
begin
  begin
    for var N := 1 to 3 do break;
  end;
end;`, "parameter.pas", []string{
			`Syntax Error: Name "N" already exists [line: 4, column: 13]`,
		})
	})
	t.Run("nested global block shadows outer variable", func(t *testing.T) {
		assertDiagnostics(t, `var item: String;
begin
  for var Item in 'abc' do break;
end;`, "shadow.pas", []string{
			`Hint: Name "Item" could be ambiguous in its scope context [line: 3, column: 11]`,
		})
	})
}
