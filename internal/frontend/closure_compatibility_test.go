package frontend

import (
	"os"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestDWScriptCompatibilityClosures(t *testing.T) {
	for _, fixture := range []string{"LambdaFail/global_ref", "LambdaFail/no_capture", "LambdaFail/no_local_func", "LambdaFail/invalid_expression", "FailureScripts/func_ptr_local"} {
		t.Run(fixture, func(t *testing.T) {
			read := func(ext string) string {
				t.Helper()
				data, err := os.ReadFile("../../testdata/fixtures/" + fixture + ext)
				if err != nil {
					t.Fatal(err)
				}
				return strings.ReplaceAll(string(data), "\r\n", "\n")
			}
			source := read(".pas")
			want := strings.TrimSpace(read(".txt"))
			result := CompileWithOptions(source, Options{DWScriptCompatibility: true, HintsLevel: semantic.HintsLevelPedantic, AnonymousMain: true})
			if got := strings.Join(result.DiagnosticStrings(), "\n"); got != want {
				t.Errorf("compatibility diagnostics\n%s\nwant\n%s", got, want)
			}
			var ordinary []string
			if fixture == "LambdaFail/invalid_expression" {
				ordinary = []string{"Syntax Error: Expression expected [line: 23, column: 24]"}
			}
			assertDiagnostics(t, source, "", ordinary)
		})
	}
}

func TestDWScriptCompatibilityClosuresScope(t *testing.T) {
	for _, tt := range []struct {
		name, source, want string
	}{
		{
			name: "constants globals and shadowing",
			source: `const Factor = 3;
var v: Integer;
function Scale(x: Integer): Integer;
begin Result := Factor*x end;
var f := lambda (v: Integer) => Factor*Scale(v);
PrintLn(f(v));`,
		},
		{
			name: "local direct call and global address",
			source: `procedure Global; begin end;
procedure Outer;
begin
   procedure Inner; begin end;
   var p: procedure := @Global;
   Inner();
   p();
end;
Outer();`,
		},
		{
			name: "local address",
			source: `procedure Outer;
begin
   procedure Inner; begin end;
   var p: procedure := @Inner;
end;`,
			want: "Syntax Error: Local procedure/function cannot be used as delegate [line: 4, column: 25]",
		},
		{
			name: "each use of outer name",
			source: `var Value: Integer;
var f := lambda => Value+Value;`,
			want: `Syntax Error: Symbol "Value" cannot be captured [line: 2, column: 20]
Syntax Error: Symbol "Value" cannot be captured [line: 2, column: 26]`,
		},
		{
			name: "write to outer name",
			source: `var v: Integer;
var f := lambda v := 3 end;`,
			want: `Syntax Error: Symbol "v" cannot be captured [line: 2, column: 17]`,
		},
		{
			name: "nested block local",
			source: `var v: Integer;
var f := lambda begin var v := 3; v := 4; PrintLn(v) end end;`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			result := CompileWithOptions(tt.source, Options{DWScriptCompatibility: true, AnonymousMain: true})
			if got := strings.Join(result.DiagnosticStrings(), "\n"); got != tt.want {
				t.Errorf("diagnostics\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}
