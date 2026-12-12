package frontend

import "testing"

func TestMethodDirectiveFixtures(t *testing.T) {
	for _, name := range []string{"virtual1", "final", "virtual2", "reintroduce"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}
}

func TestMethodOverrideChecks(t *testing.T) {
	const base = "type TBase = class\n procedure P(Value: Integer); virtual; begin end;\nend;\n"
	const final = "type TChild = class(TBase)\n procedure P(value: Integer); override; final; begin end;\nend;\n"
	assertDiagnostics(t, base+final, "", nil)
	assertDiagnostics(t, base+final+"type TMid = class(TChild) end;\ntype TLast = class(TMid)\n procedure P(Value: Integer);\n  override; begin end;\nend;", "", []string{
		`Syntax Error: Method "P" marked as final. "override" not applicable [line: 10, column: 3]`,
	})
	assertDiagnostics(t, base+"type TChild = class(TBase)\n procedure P(Other: Integer);\n  override; begin end;\nend;", "", nil)
	assertDiagnostics(t, base+"type TChild = class(TBase)\n procedure P(Value: String);\n  override; begin end;\nend;", "", []string{
		`Syntax Error: Parameter list doesn't match the inherited method [line: 6, column: 3]`,
	})
	assertDiagnostics(t, "type T = class\n procedure P;\n  final;\nend;", "", []string{
		`Syntax Error: Cannot mark "final" without overriding [line: 3, column: 3]`,
		`Syntax Error: Method "P" of class "T" not implemented [line: 2, column: 12]`,
	})
}

func TestMethodDirectiveFatalStop(t *testing.T) {
	const pending = "type T = class procedure P; end;\n"
	for _, directive := range []string{"{$FATAL 'stop'}", "{$FATAL 3}"} {
		result := CompileWithOptions(pending+directive, Options{})
		if !result.HasParserStop() || len(result.Diagnostics) != 1 {
			t.Fatalf("%s should suppress the missing body at end of compilation, got %v", directive, result.DiagnosticStrings())
		}
	}
	assertDiagnostics(t, pending+"{$ERROR 'keep going'}", "", []string{
		"Compile Error: keep going [line: 2, column: 3]",
		`Syntax Error: Method "P" of class "T" not implemented [line: 1, column: 26]`,
	})
}
