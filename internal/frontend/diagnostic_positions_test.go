package frontend

import "testing"

func TestCompile_DiagnosticPositions(t *testing.T) {
	for _, name := range []string{
		"property_error7", "property_read1",
		"record_recursive2", "record_recursive1",
		"resourcestring1", "resourcestring3",
		"../InnerClassesFail/sub_outside_scope",
	} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}

	t.Run("resource string checks at the next token", func(t *testing.T) {
		assertDiagnostics(t, "resourcestring a = 1 + 2\n  ;", "resourcestring.pas", []string{
			"Syntax Error: String expected [line: 2, column: 3]",
		})
	})
}
