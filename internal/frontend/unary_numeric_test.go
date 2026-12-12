package frontend

import "testing"

func TestCompile_UnaryNumericOperands(t *testing.T) {
	for _, name := range []string{"neg_type", "plus_non_numeric"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}
	t.Run("accepted operands", func(t *testing.T) {
		assertDiagnostics(t, "var v: Variant; v := +v; v := -1; v := +1.5;", "numeric.pas", nil)
	})
}
