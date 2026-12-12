package frontend

import "testing"

func TestUnknownAncestorRecovery(t *testing.T) {
	assertDiagnostics(t, fixtureSource(t, "missing_class1.pas"), "missing_class1.pas", fixtureExpectation(t, "missing_class1.txt"))
}

func TestUnknownAncestorRetainsMembers(t *testing.T) {
	for _, name := range []string{"TMissing", "Missing"} {
		t.Run(name, func(t *testing.T) {
			source := "type TChild = class(" + name + ")\n" +
				"  Field: Integer;\n" +
				"end;\n" +
				"var c := TChild.Create;\n" +
				"c.Field := 2;"
			assertDiagnostics(t, source, "ancestor.pas", []string{
				`Syntax Error: Unknown name "` + name + `" [line: 1, column: 21]`,
			})
		})
	}
}
