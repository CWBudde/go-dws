package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/internal/units"
)

// The frontend tests pin the complete tuples. Exercise the binary as well
// so flag handling, diagnostic order, successful hints and the exit status
// cannot drift from the options used for those comparisons.
func TestCompileOnlyDiagnosticParity(t *testing.T) {
	fixture := func(suite, name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", suite, name+".pas"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	const readOnly = `type TObj = class F: Integer; property Prop: Integer read F; end;
var t := new TObj;
begin t.Prop := 1; end; {$HINT 'late'}`
	const unused = "type TObj = record private F: Integer; end;"
	for _, tt := range []struct {
		name, source string
		exit         int
	}{
		{"owning unit", "PrintLn(Internal.Abs(-3));", 0},
		{"wrong unit", "PrintLn(System.Abs(-3));", 1},
		{"truncated special", "Default.Low(; {$HINT 'late'}", 1},
		{"interrupted argument", "PrintLn(debugbreak(; {$HINT 'late'}", 1},
		{"property", fixture("FailureScripts", "property_reintroduce2"), 1},
		{"read only", readOnly, 1},
		{"unused field", unused, 0},
		{"recoverable error", unused + "\nvar i:=1; i:='a';", 1},
		{"terminal stop", unused + "\nMissing;", 1},
		{"missing bodies", fixture("OverloadsFail", "overloads_not_implem"), 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			opts := frontend.Options{
				Filename: "<eval>", AnonymousMain: true, UnitSearchPaths: units.GetDefaultSearchPaths(),
				HintsLevel: semantic.HintsLevelPedantic, DWScriptCompatibility: true,
			}
			result := frontend.CompileWithOptions(tt.source, opts)
			if result.HasFatalDiagnostics() != (tt.exit != 0) {
				t.Fatalf("unexpected frontend result: %q", result.DiagnosticStrings())
			}
			want := strings.Join(result.DiagnosticStrings(), "\n")
			if want != "" {
				want += "\n"
			}
			got := checkCompileCLI(t, tt.exit, "", "run", "--compile-only", "--dwscript-compatibility", "--hints", "pedantic", "-e", tt.source)
			if got != want {
				t.Fatalf("CLI %q, frontend %q", got, want)
			}
		})
	}
}

func TestPrivateInterfaceOverloadDispatch(t *testing.T) {
	const source = `type I = interface procedure M(a: String); end;
type TObj = class(TObject, I)
 private procedure M(i: Integer); overload; begin PrintLn('integer'); end;
 procedure M(s: String); overload; begin PrintLn('string'); end;
end;
var obj: I := new TObj;
obj.M('two');`
	want := "Hint: Private method \"M\" declared but never used [line: 3, column: 20]\n"
	if got := checkCompileCLI(t, 0, "string\n", "run", "--dwscript-compatibility", "--hints", "pedantic", "-e", source); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
