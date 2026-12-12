package frontend

import (
	"fmt"
	"testing"
)

func TestCompile_MethodDefaultComparison(t *testing.T) {
	for _, tc := range []struct {
		name, declared, implemented string
		mismatch                    bool
	}{
		{"omitted", "Integer = 1", "Integer", false},
		{"repeated", "Integer = 1", "Integer = 1", false},
		{"folded", "Integer = 2 * 3", "Integer = 1 + 5", false},
		{"named constant", "Integer = Count", "Integer = 6", false},
		{"promoted float", "Float = 1", "Float = 1.0", false},
		{"string concatenation", "String = 'ab'", "String = 'a' + 'b'", false},
		{"added", "Integer", "Integer = 1", true},
		{"changed", "Integer = 0", "Integer = 1", true},
		{"different constants", "Integer = Count", "Integer = 7", true},
		{"folded mismatch", "Integer = 2 * 3", "Integer = 2 * 4", true},
		{"different case in value", "String = 'a'", "String = 'A'", true},
		{"large integer", "Integer = 9007199254740992", "Integer = 9007199254740993", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			header := "procedure T.Take(CountArg: " + tc.implemented + ");"
			src := "const Count = 6;\ntype T = class procedure Take(CountArg: " + tc.declared + "); end;\n" + header + " begin end;"
			var want []string
			if tc.mismatch {
				want = []string{fmt.Sprintf("Syntax Error: Parameter 0 (CountArg) - default value at implementation does not match declaration or forward [line: 3, column: %d]", len(header))}
			}
			assertDiagnostics(t, src, "", want)
		})
	}
}

func TestCompile_MethodDefaultRecovery(t *testing.T) {
	assertDiagnostics(t, `type T = class procedure Take(a, b: Integer); end;
procedure T.Take(a: Integer; b: Integer = 5); begin end;
var obj: T;
obj.Take(1);`, "", []string{
		`Syntax Error: Parameter 1 (b) - default value at implementation does not match declaration or forward [line: 2, column: 45]`,
		`Syntax Error: More arguments expected [line: 4, column: 5]`,
	})
	assertDiagnostics(t, `type T = class procedure Take(a: Integer; b: Integer = 5); end;
procedure T.Take(a, b: Integer); begin end;
var obj: T;
obj.Take(1);`, "", nil)
}
