package frontend

import "testing"

func TestCompile_LoopBlockRecovery(t *testing.T) {
	t.Run("unfinished loop preserves diagnostics", func(t *testing.T) {
		const name = "for_var_usage5"
		assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
	})
	t.Run("only mutations of the control variable warn", func(t *testing.T) {
		assertDiagnostics(t, `var i, j: Integer;
for i := 1 to 5 do begin
  Inc(j, i);
  j := Succ(i);
  Dec(i);
end;
Inc(i);`, "complete.pas", []string{
			`Warning: Assignment to FOR-Loop variable [line: 5, column: 7]`,
		})
	})
	t.Run("grouped variable and var parameter", func(t *testing.T) {
		assertDiagnostics(t, `procedure Bump(var n: Integer);
begin
  Inc(n);
end;
for var i := 1 to 5 do begin
  Inc((i));
  Bump(i);
end;`, "reference.pas", []string{
			`Warning: Assignment to FOR-Loop variable [line: 6, column: 7]`,
			`Warning: Assignment to FOR-Loop variable [line: 7, column: 8]`,
		})
	})
	t.Run("nested blocks stop once at the last token", func(t *testing.T) {
		assertDiagnostics(t, `begin
  begin
    PrintLn(1); // unfinished
`, "nested.pas", []string{
			`Syntax Error: End of block expected [line: 3, column: 15]`,
		})
	})
}
