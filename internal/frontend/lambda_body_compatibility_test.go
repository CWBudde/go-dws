package frontend

import (
	"slices"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestDWScriptCompatibilityLambdaBody(t *testing.T) {
	const prefix = "var pp : procedure (str : String);\n\npp := lambda (a) "
	const block = "begin PrintLn(a+'!') end"
	for _, tc := range []struct {
		name, body    string
		want          []string
		compatibility bool
	}{
		{"default single block", block + ";\npp('bye');", nil, false},
		{"unclosed statement list", block + ";\npp('bye');", []string{"Syntax Error: End of block expected [line: 4, column: 10]"}, true},
		{"inner block and outer end", block + " end;", nil, true},
		{"additional statement", block + "; PrintLn(a) end;", nil, true},
		{"ordinary statement list", "PrintLn(a) end;", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			compiled := CompileWithOptions(prefix+tc.body, Options{
				DWScriptCompatibility: tc.compatibility,
				HintsLevel:            semantic.HintsLevelPedantic,
			})
			if got := compiled.DiagnosticStrings(); !slices.Equal(got, tc.want) {
				t.Fatalf("diagnostics = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDWScriptCompatibilityLambdaResults(t *testing.T) {
	for _, body := range []string{
		"lambda (x) => x + 1",
		"lambda (x) Result := x + 1 end",
		"lambda (x) begin Result := x + 1 end end",
		"function(x: Integer): Integer begin Result := x + 1 end",
	} {
		t.Run(body, func(t *testing.T) {
			source := "var f: function(x: Integer): Integer; f := " + body + "; PrintLn(f(2));"
			compiled := CompileWithOptions(source, Options{
				DWScriptCompatibility: true,
				HintsLevel:            semantic.HintsLevelPedantic,
			})
			if got := compiled.DiagnosticStrings(); len(got) > 0 {
				t.Fatalf("unexpected diagnostics: %q", got)
			}
		})
	}
}
