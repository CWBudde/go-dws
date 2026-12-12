package frontend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestCompile_OverloadSimple(t *testing.T) {
	base := filepath.Join("..", "..", "testdata", "fixtures", "OverloadsFail", "overload_simple")
	source, err := os.ReadFile(base + ".pas")
	if err != nil {
		t.Fatal(err)
	}
	expected, err := os.ReadFile(base + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	result := Compile(string(source), "", semantic.HintsLevelPedantic)
	want := strings.TrimSpace(strings.ReplaceAll(string(expected), "\r\n", "\n"))
	if got := strings.Join(result.DiagnosticStrings(), "\n"); got != want || !result.HasFatalDiagnostics() {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestCompile_OverloadReturnTypeConflict(t *testing.T) {
	const prefix = `unit Nested; interface implementation
function Choose(x: Integer): Integer; overload; begin Result := x; end;
`
	for _, tc := range []struct{ name, source, want string }{
		{"different result", "function Choose(x: Integer): String; overload; begin Result := ''; end;",
			`Syntax Error: Overload of "Choose" will be ambiguous with a previously declared version [line: 3, column: 1]`},
		{"procedure after function", "procedure Choose(x: Integer); overload; begin end;",
			`Syntax Error: Overload of "Choose" will be ambiguous with a previously declared version [line: 3, column: 1]`},
		{"different argument", "function Choose(x: String): String; overload; begin Result := x; end;", ""},
		{"nested shadow", "procedure Outer; function Choose(x: Integer): String; overload; begin Result := ''; end; begin PrintLn(Choose(1)); end;", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := Compile(prefix+tc.source+" end.", "", semantic.HintsLevelPedantic)
			if got := strings.Join(result.DiagnosticStrings(), "\n"); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
