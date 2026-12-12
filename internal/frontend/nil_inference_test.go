package frontend

import "testing"

func TestCompile_NilTypeInference(t *testing.T) {
	t.Run("fixture", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "nil_type_inference.pas"), "", fixtureExpectation(t, "nil_type_inference.txt"))
	})

	t.Run("explicit reference types", func(t *testing.T) {
		assertDiagnostics(t, `const n = nil;
var obj: TObject := n;
type TRec = record F: TObject := nil; end;
type TCls = class F: TObject := n; end;`, "", nil)
	})

	t.Run("lookahead and recovery", func(t *testing.T) {
		assertDiagnostics(t, `const n = nil;
const alias = n;
var v {gap} = alias;
var other := v;
type TRec = record
  F := n {gap} ;
end;
type TCls = class
  F := nil
  ;
end;`, "", []string{
			"Syntax Error: Type could not be inferenced [line: 3, column: 13]",
			"Syntax Error: Type could not be inferenced [line: 4, column: 11]",
			"Syntax Error: Type could not be inferenced [line: 6, column: 16]",
			"Syntax Error: Type could not be inferenced [line: 10, column: 3]",
		})
	})
}
