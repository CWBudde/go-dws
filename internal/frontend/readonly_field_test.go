package frontend

import "testing"

func TestCompile_ReadOnlyField(t *testing.T) {
	t.Run("property writer and direct write", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "readonly_field.pas"), "", fixtureExpectation(t, "readonly_field.txt"))
	})
	t.Run("initializer and out of line constructor", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "../SimpleScripts/readonly_field.pas"), "", nil)
	})
	t.Run("grouped fields and inline constructor", func(t *testing.T) {
		assertDiagnostics(t, `type T = class
   A, B: Integer; readonly;
   C: Integer;
   constructor Create; begin A := 1; Self.B := 2; end;
   procedure Change; begin
      A := 3;
      Self.B := 4;
      C := 5;
   end;
end;`, "", []string{
			"Syntax Error: Cannot assign a value to the left-side argument [line: 6, column: 9]",
			"Syntax Error: Cannot assign a value to the left-side argument [line: 7, column: 14]",
		})
	})
	t.Run("inherited field in subclass constructor", func(t *testing.T) {
		assertDiagnostics(t, `type TBase = class
   F: Integer; readonly;
end;
type TChild = class(TBase)
   constructor Init; begin
      F := 1;
   end;
end;`, "", []string{
			"Syntax Error: Cannot assign a value to the left-side argument [line: 6, column: 9]",
		})
	})
}
