package frontend

import "testing"

func TestCompile_ArrayAppend(t *testing.T) {
	for _, name := range []string{"array_plus_assign", "array_assign_add"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), "", fixtureExpectation(t, name+".txt"))
		})
	}
	t.Run("append values and arrays", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "../ArrayPass/array_plus_assign.pas"), "", nil)
	})
	t.Run("valueless appends recover", func(t *testing.T) {
		assertDiagnostics(t, `var a : array of Integer;
var n : Integer;
n := a.Push(1);
a[0] := a.Add(2);
a.Add(3);
a += 'x';`, "", []string{
			"Syntax Error: Expression expected [line: 3, column: 15]",
			"Syntax Error: Expression expected [line: 4, column: 17]",
			"Syntax Error: Incompatible parameter types - \"Integer\" expected (instead of \"String\") [line: 6, column: 3]",
		})
	})
	t.Run("ordinary methods named Add return values", func(t *testing.T) {
		assertDiagnostics(t, `type T = class
    function Add(n: Integer): Integer; begin Result := n end;
end;
var obj := new T;
var n := obj.Add(1);`, "", nil)
	})
}
