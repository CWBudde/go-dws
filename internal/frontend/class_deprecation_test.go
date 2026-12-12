package frontend

import "testing"

func TestCompile_ClassDeprecation(t *testing.T) {
	assertDiagnostics(t, fixtureSource(t, "class_deprecated.pas"), "class_deprecated.pas", fixtureExpectation(t, "class_deprecated.txt"))
}

func TestCompile_ClassDeprecationTypePosition(t *testing.T) {
	const source = "type TLegacy = class end; deprecated;\nvar item : {comment}\n    TLegacy;"
	assertDiagnostics(t, source, "legacy.pas", []string{
		`Warning: "TLegacy" has been deprecated [line: 2, column: 10]`,
	})
}
