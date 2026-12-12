package frontend

import "testing"

func TestCompile_DiagnosticPositions(t *testing.T) {
	for _, name := range []string{
		"property_error7", "property_read1",
		"record_recursive2", "record_recursive1",
		"resourcestring1", "resourcestring2", "resourcestring3",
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

func TestCompile_ResourceStringAssignment(t *testing.T) {
	for _, tc := range []struct {
		name, declarations, target, column string
	}{
		{"single", "resourcestring A = 'one';", "A", "3"},
		{"first", "resourcestring A = 'one'; B = 'two';", "A", "3"},
		{"second", "resourcestring A = 'one'; B = 'two';", "B", "3"},
		{"constant", "const A = 'one'; B = 'two';", "B", "5"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "unit Strings;\ninterface\n" + tc.declarations + "\nimplementation\ninitialization\nbegin\n  " + tc.target + " := 'changed';\nend;"
			assertDiagnostics(t, source, "Strings.dws", []string{
				"Syntax Error: Cannot assign a value to the left-side argument [line: 7, column: " + tc.column + "]",
			})
		})
	}
}
