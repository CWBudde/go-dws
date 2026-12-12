package frontend

import "testing"

func TestCompile_LazyParameterRecovery(t *testing.T) {
	t.Run("lazy parameter fixture", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "lazy.pas"), "lazy.pas", fixtureExpectation(t, "lazy.txt"))
	})
	t.Run("const storage and lazy expression", func(t *testing.T) {
		assertDiagnostics(t, `procedure P(const c: Integer; lazy x: Integer);
begin
  c := 1;
  x := Missing;
end;`, "assign.pas", []string{
			`Syntax Error: Cannot assign a value to the left-side argument [line: 3, column: 5]`,
			`Syntax Error: Cannot assign a value to the left-side argument [line: 4, column: 3]`,
			`Syntax Error: Unknown name "Missing" [line: 4, column: 8]`,
		})
	})
	t.Run("nested decrement checks both arguments", func(t *testing.T) {
		assertDiagnostics(t, `procedure P(lazy x: Integer);
begin
  Dec(Dec(x));
end;`, "decrement.pas", []string{
			`Syntax Error: Argument 0 (a) cannot be passed as Var-parameter [line: 3, column: 11]`,
			`Syntax Error: Argument 0 (a) cannot be passed as Var-parameter [line: 3, column: 7]`,
		})
	})
	t.Run("multiline retains inner error first", func(t *testing.T) {
		assertDiagnostics(t, `procedure P(lazy x: Integer);
begin
  Inc(Dec(
    x));
end;`, "multiline.pas", []string{
			`Syntax Error: Argument 0 (a) cannot be passed as Var-parameter [line: 4, column: 5]`,
			`Syntax Error: Argument 0 (a) cannot be passed as Var-parameter [line: 3, column: 7]`,
		})
	})
	t.Run("stop at second modifier", func(t *testing.T) {
		assertDiagnostics(t, `procedure P(lazy const x: Integer); begin end;
Missing;`, "modifiers.pas", []string{
			`Syntax Error: Name expected [line: 1, column: 18]`,
		})
	})
}
