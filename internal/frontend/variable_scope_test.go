package frontend

import "testing"

func TestCompile_VariableScope(t *testing.T) {
	t.Run("parameters nested routines and unused locals", func(t *testing.T) {
		const name = "var_ambiguous_in_scope"
		assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
	})
	t.Run("case insensitive shadow in loop block", func(t *testing.T) {
		assertDiagnostics(t, `var item: String;
for var i := 1 to 3 do begin
  var Item := i;
  PrintLn(Item);
end;
item := 'done';`, "loop.pas", []string{
			`Hint: Name "Item" could be ambiguous in its scope context [line: 3, column: 7]`,
		})
	})
	t.Run("routine boundary hides global", func(t *testing.T) {
		assertDiagnostics(t, `var item: Integer;
procedure Outer;
begin
  var item := 'inner';
  PrintLn(item);
end;`, "routine.pas", nil)
	})
	t.Run("nested block conflicts with parameter", func(t *testing.T) {
		assertDiagnostics(t, `procedure P(item: Integer);
begin
  begin
    var Item := 'changed';
    PrintLn(Item);
  end;
end;`, "param.pas", []string{
			`Syntax Error: Name "Item" already exists [line: 4, column: 9]`,
		})
	})
}
