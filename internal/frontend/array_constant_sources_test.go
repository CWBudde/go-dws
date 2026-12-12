package frontend

import "testing"

func TestCompile_ArrayConstantSources(t *testing.T) {
	t.Run("dynamic constructor and open parameter", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "const_array3.pas"), "", fixtureExpectation(t, "const_array3.txt"))
	})
	t.Run("nonempty enum array needs a runtime conversion", func(t *testing.T) {
		assertDiagnostics(t, `type TKind = (First, Second);
const Items: array of TKind =
  [First, Second];
const CopyItems = Items;`, "", []string{
			"Syntax Error: Constant expression expected [line: 3, column: 3]",
		})
	})
	t.Run("dynamic alias", func(t *testing.T) {
		assertDiagnostics(t, `type TList = array of Integer;
const Items: TList = [1];`, "", []string{
			"Syntax Error: Constant expression expected [line: 2, column: 22]",
		})
	})
	t.Run("open parameter has no expression position", func(t *testing.T) {
		assertDiagnostics(t, `procedure Check(const args: array of const; const values: array of Variant);
begin
  const C = {comment}
    args;
  const D = {comment}
    values;
end;`, "", []string{
			"Syntax Error: Constant expression expected [line: 3, column: 11]",
			"Syntax Error: Constant expression expected [line: 6, column: 5]",
		})
	})
	t.Run("inline method", func(t *testing.T) {
		assertDiagnostics(t, `type TThing = class
  procedure Check(const args: array of const);
  begin
    const C = args;
  end;
end;`, "", []string{
			"Syntax Error: Constant expression expected [line: 4, column: 13]",
		})
	})
	t.Run("empty, static and inferred constants and dynamic variables", func(t *testing.T) {
		assertDiagnostics(t, `type TKind = (First, Second);
const Empty: array of Integer = [];
const Items: array[0..0] of TKind = [First];
const Inferred = [1, 2];
var Numbers: array of Integer := [1];
var Kinds: array of TKind := [Second];`, "", nil)
	})
}
