package frontend

import "testing"

func TestCompile_PropertyDefaultValue(t *testing.T) {
	t.Run("incompatible constant", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "property_default1.pas"), "", fixtureExpectation(t, "property_default1.txt"))
	})
	t.Run("nonconstant", func(t *testing.T) {
		assertDiagnostics(t, `var v: Integer;
type T = class
 F: Integer;
 property P: Integer read F default v;
end;`, "", []string{
			"Syntax Error: Constant expression expected [line: 4, column: 37]",
		})
	})
	t.Run("folded mismatch and recovery", func(t *testing.T) {
		assertDiagnostics(t, `type T = class
 F: String;
 property P: String read F default {gap}
   1 + 2;
 property Q: String read F default 'ok' description 'label';
end;`, "", []string{
			`Syntax Error: Incompatible types: "String" and "Integer" [line: 3, column: 28]`,
		})
	})
}
