package frontend

import "testing"

func TestCompile_ClassOfRecovery(t *testing.T) {
	assertDiagnostics(t, fixtureSource(t, "class_of.pas"), "class_of.pas", fixtureExpectation(t, "class_of.txt"))
}

func TestCompile_ClassOfAliasTargets(t *testing.T) {
	assertDiagnostics(t, "type TBase = TObject; type TMeta = class of tBASE;", "", nil)
	assertDiagnostics(t, "type T1 = class of Missing; var value: T1 := TObject;", "", []string{
		`Syntax Error: Unknown name "Missing" [line: 1, column: 20]`,
	})
	assertDiagnostics(t, "type T1 = class of 3;", "", []string{
		`Syntax Error: Name expected [line: 1, column: 20]`,
	})
}
