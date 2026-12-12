package frontend

import "testing"

// Pin complete fixture output, including already passing F2 diagnostics, so
// recovery cannot trade one missing diagnostic for an unrelated cascade.
func TestCompile_F2ArrayDiagnostics(t *testing.T) {
	for _, name := range []string{
		"array_not_array", "array_index_extra", "array_bounds", "array_index_int",
		"array_index_bool", "array_index_enum", "array_bounds_not_ordinal",
		"array_error1", "array_error2", "array_error3", "array_error4", "array_error5", "array_error7",
		"array_index_bracket_missing", "array_index_bracket_missing1", "array_index_bracket_missing2",
		"array_method1", "array_range1", "array_range2", "case_range_mismatch", "case_error5", "in_operator8",
	} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}
}

func TestArrayConstructorRange(t *testing.T) {
	for _, source := range []string{
		"var x := [0..1024, 1024..0];",
		"const N = 5; var x := [-N..N, (1 shl 2)..8];",
		"type T = (a, b); var x := [a..b]; var y := [1..b.Value];",
		"var i: Integer; if i in [i..i+2] then PrintLn(i);",
	} {
		assertDiagnostics(t, source, "", nil)
	}
	for _, source := range []string{"var x := [0..1025];", "var x := [1025..0];"} {
		assertDiagnostics(t, source, "", []string{
			"Syntax Error: Range is too large [line: 1, column: 18]",
		})
	}
	assertDiagnostics(t, "var i: Integer; var x := [i .. 2, 1..i {gap} ];", "", []string{
		"Syntax Error: Constant expression expected [line: 1, column: 30]",
		"Syntax Error: Constant expression expected [line: 1, column: 46]",
	})
	assertDiagnostics(t, "var x := [1..1 shl -1];", "", []string{
		"Syntax Error: Constant expression expected [line: 1, column: 22]",
	})
	assertDiagnostics(t, "var i: Integer; var x := [i..i, i..i];", "", []string{
		"Syntax Error: Constant expression expected [line: 1, column: 29]",
		"Syntax Error: Constant expression expected [line: 1, column: 31]",
		"Syntax Error: Constant expression expected [line: 1, column: 35]",
		"Syntax Error: Constant expression expected [line: 1, column: 37]",
	})
}
