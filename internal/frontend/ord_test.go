package frontend

import "testing"

func TestCompile_OrdOperands(t *testing.T) {
	t.Run("object and class reference", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "ord.pas"), "", fixtureExpectation(t, "ord.txt"))
	})
	t.Run("invalid operands recover", func(t *testing.T) {
		assertDiagnostics(t, `var a : array of Integer;
PrintLn(Ord(2.5));
PrintLn(Ord(a));`, "", []string{
			"Syntax Error: Invalid Operands [line: 2, column: 13]",
			"Syntax Error: Invalid Operands [line: 3, column: 13]",
		})
	})
	t.Run("ordinal types and aliases", func(t *testing.T) {
		assertDiagnostics(t, `type E = (Red, Blue);
type A = E;
type V = Variant;
var color : A := Blue;
var value : V := 2.5;
PrintLn(Ord(color), Ord(10), Ord('a'), Ord(False), Ord(value));`, "", nil)
	})
	t.Run("record method", func(t *testing.T) {
		assertDiagnostics(t, `type R = record
    function Ord(x: Float): Integer; begin Result := 1 end;
end;
var rec : R;
PrintLn(rec.Ord(1.5));`, "", nil)
	})
}
