package frontend

import "testing"

func TestCompile_InvalidConditionalSwitches(t *testing.T) {
	const name = "switch_invalid2"
	assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
}

func TestCompile_ConditionalBalanceAtEOF(t *testing.T) {
	assertDiagnostics(t, "{$IF True}\n{$ERROR 'body'}", "", []string{
		"Compile Error: body [line: 2, column: 3]",
		"Syntax Error: Unbalanced conditional directive [line: 1, column: 3]",
	})
	assertDiagnostics(t, "{$IF True}\nvar i := ;", "", []string{
		"Syntax Error: Expression expected [line: 2, column: 10]",
	})
	assertDiagnostics(t, "{$IF True}\nMissing;", "", []string{
		"Syntax Error: Unknown name \"Missing\" [line: 2, column: 1]",
	})
}
