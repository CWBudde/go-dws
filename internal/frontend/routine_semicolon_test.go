package frontend

import "testing"

func TestCompile_RoutineSemicolonRecovery(t *testing.T) {
	const name = "proc_semi_warning"
	assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
}

func TestCompile_RoutineSemicolonLocalScope(t *testing.T) {
	const source = "procedure P\nconst C = 2;\nvar I: Integer;\nbegin I := C; PrintLn(I); end;\nMissing;"
	assertDiagnostics(t, source, "", []string{
		`Warning: ";" expected [line: 2, column: 1]`,
		`Syntax Error: Unknown name "Missing" [line: 5, column: 1]`,
	})
}

func TestCompile_UndeclaredMethodSemicolon(t *testing.T) {
	assertDiagnostics(t, "type T = class end;\nmethod T.M\nbegin end;", "", []string{
		`Syntax Error: "M" is not a method of class "T" [line: 2, column: 10]`,
		`Syntax Error: ";" expected [line: 3, column: 1]`,
	})
}
