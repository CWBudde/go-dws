package frontend

import "testing"

func TestMethodReintroduction(t *testing.T) {
	const name = "reintroduce"
	assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
}
