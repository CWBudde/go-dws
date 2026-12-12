package frontend

import "testing"

func TestCompile_ImplementsOperands(t *testing.T) {
	const name = "implements_error"
	assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
}

func TestCompile_ImplementsAdditiveTarget(t *testing.T) {
	assertDiagnostics(t, "var n := 1;\nvar b := TObject implements n + 2;", "", []string{
		`Syntax Error: Interface expected [line: 2, column: 18]`,
	})
}
