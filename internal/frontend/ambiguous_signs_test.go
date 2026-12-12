package frontend

import "testing"

func TestAmbiguousSignsWarningPositions(t *testing.T) {
	const script = `var n := 2;
var a := ++ {gap} n;
var b := a-- n;
var c := n + +n;
var d := n - -n;
var e := --(n + 1);`
	assertDiagnostics(t, script, "", []string{
		`Warning: Operator "++" is ambiguous [line: 2, column: 19]`,
		`Warning: Operator "--" is ambiguous [line: 3, column: 11]`,
		`Warning: Operator "--" is ambiguous [line: 6, column: 12]`,
	})
}
