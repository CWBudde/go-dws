package frontend

import (
	"fmt"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func checkPropertyDiagnostics(t *testing.T, source, want string) {
	t.Helper()
	for _, strict := range []bool{false, true} {
		result := CompileWithOptions(source, Options{
			Filename: "<test>", HintsLevel: semantic.HintsLevelNormal,
			DWScriptCompatibility: strict, DisableSymbolDictionaryDiagnostics: true,
		})
		if got := strings.Join(result.DiagnosticStrings(), "\n"); got != want {
			t.Errorf("compatibility=%t\n%s\ngot:\n%s\nwant:\n%s", strict, source, got, want)
		}
	}
}

func TestCompile_RecordIndexArguments(t *testing.T) {
	const member = `
 function Get(var actual: Integer; const y: Integer): Integer; begin Result := actual+y; end;
 property P[var a: Integer; const b: Integer]: Integer read Get; default;
end;
`
	for _, prefix := range []string{"type TR = record", "var r: record", "var r := record"} {
		source := prefix + member
		if prefix == "type TR = record" {
			source += "var r: TR; "
		}
		source += "var i := 3; const C = 2;\n"
		for _, tc := range []struct {
			expr, message string
			column        int
		}{
			{"r.P[i,2]", "", 0},
			{"r[i,2]", "", 0},
			{"r.P", "More arguments expected", 9},
			{"r.P[]", "More arguments expected", 9},
			{"r.P[i]", "More arguments expected", 9},
			{"r[i,1,2]", "Too many arguments", 8},
			{"r.P[i,True]", `Argument 1 expects type "Integer" instead of "Boolean"`, 9},
			{"r[1,2]", "Argument 0 (actual) cannot be passed as Var-parameter", 8},
			{"r.P[C,2]", "Argument 0 (actual) cannot be passed as Var-parameter", 9},
			{"r.P[(i+1),2]", "Argument 0 (actual) cannot be passed as Var-parameter", 9},
		} {
			t.Run(prefix+"/"+tc.expr, func(t *testing.T) {
				want := ""
				if tc.message != "" {
					want = fmt.Sprintf("Syntax Error: %s [line: 6, column: %d]", tc.message, tc.column)
				}
				checkPropertyDiagnostics(t, source+"Print("+tc.expr+");", want)
			})
		}
	}
}
