package frontend

import (
	"fmt"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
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

func TestCompile_RecordIndexWrites(t *testing.T) {
	for _, tc := range equivalence.IndexCompounds() {
		t.Run(tc.Name, func(t *testing.T) {
			options := Options{DWScriptCompatibility: true, DisableSymbolDictionaryDiagnostics: true}
			result := CompileWithOptions(tc.Source, options)
			prefix, _, _ := strings.Cut(tc.Source, " += RHS()")
			line, column := strings.Count(prefix, "\n")+1, len(prefix)-strings.LastIndex(prefix, "\n")+1
			want := fmt.Sprintf("Syntax Error: Cannot use combined assignment on property [line: %d, column: %d]", line, column)
			if got := strings.Join(result.DiagnosticStrings(), "\n"); got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}
	const prefix = `type TR = record
 function Get(var x: Integer): Integer; begin Result := x; end;
 procedure Put(var y: Integer; v: Integer); begin y := v; end;
 property P[var a: Integer]: Integer read Get;
 property Q[var a: Integer]: Integer write Put; default;
end;
var r: TR; var i := 1;
`
	for _, tc := range []struct{ stmt, want string }{
		{"r[i] := 3;", ""},
		{"r.Q[1] := 3;", "Syntax Error: Argument 0 (y) cannot be passed as Var-parameter [line: 8, column: 3]"},
		{"r.P[i] := 3;", "Syntax Error: Cannot set a value for a read-only property [line: 8, column: 3]"},
		{"Print(r.Q[i]);", "Syntax Error: Cannot read a write only property [line: 8, column: 9]"},
	} {
		t.Run(tc.stmt, func(t *testing.T) { checkPropertyDiagnostics(t, prefix+tc.stmt, tc.want) })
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
