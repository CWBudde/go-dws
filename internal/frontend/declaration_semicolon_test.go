package frontend

import "testing"

func TestDeclarationSemicolonOrder(t *testing.T) {
	const name = "missing_semi1"
	assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
}
