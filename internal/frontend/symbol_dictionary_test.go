package frontend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestSymbolDictionaryDiagnostics(t *testing.T) {
	for _, tc := range []struct{ name, source, hint string }{
		{"local", "procedure P; var Unused: Integer; begin end;", `Variable "Unused" declared but not used`},
		{"result", "function F: Integer; begin end;", "Result is never used"},
		{"field", "type T = class private FUnused: Integer; end;", `Private field "FUnused" declared but never used`},
		{"method", "type T = class private procedure Unused; begin end; end;", `Private method "Unused" declared but never used`},
		{"reference parameter", "procedure P(var Obj: TObject); begin end;", `"Obj" parameter is a reference type passed as VAR`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, disabled := range []bool{false, true} {
				r := CompileWithOptions(tc.source, Options{HintsLevel: semantic.HintsLevelPedantic, DisableSymbolDictionaryDiagnostics: disabled})
				if r.HasFatalDiagnostics() {
					t.Fatalf("compile: %v", r.DiagnosticStrings())
				}
				if got := strings.Contains(strings.Join(r.HintStrings(), "\n"), tc.hint); got == disabled {
					t.Errorf("disabled=%v: diagnostics %v", disabled, r.DiagnosticStrings())
				}
			}
		})
	}
}

func TestSymbolDictionaryDiagnostics_PreservesOtherHints(t *testing.T) {
	r := CompileWithOptions("{$HINT 'explicit'}\nvar Foo := 1; PrintLn(foo);", Options{HintsLevel: semantic.HintsLevelPedantic, DisableSymbolDictionaryDiagnostics: true})
	got := strings.Join(r.HintStrings(), "\n")
	if r.HasFatalDiagnostics() || !strings.Contains(got, "explicit") || !strings.Contains(got, "does not match case") {
		t.Fatalf("diagnostics: %v", r.DiagnosticStrings())
	}
}

func TestSymbolDictionaryDiagnostics_InterfaceImplementation(t *testing.T) {
	for _, source := range []string{
		`type I = interface procedure Hello; end;
type T = class(TObject, I) private procedure Hello; begin end; procedure Unused; begin end; end;`,
		`type I = interface procedure Hello; end;
type TBase = class(TObject, I) private procedure Hello; begin end; procedure Unused; begin end; end;
type T = class(TBase) end;`,
		`type I = interface procedure Hello; end;
type IChild = interface(I) end;
type T = class(TObject, IChild) private procedure hELLo; begin end; procedure Unused; begin end; end;`,
	} {
		r := Compile(source, "", semantic.HintsLevelPedantic)
		if r.HasFatalDiagnostics() {
			t.Fatalf("compile: %v", r.DiagnosticStrings())
		}
		var private []string
		for _, h := range r.HintStrings() {
			if strings.Contains(h, "Private method") {
				private = append(private, h)
			}
		}
		if len(private) != 1 || !strings.Contains(private[0], `"Unused"`) {
			t.Fatalf("private hints: %v", private)
		}
	}
}

func TestSymbolDictionaryDiagnostics_IntfPrivate(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "fixtures", "InterfacesPass", "intf_private.pas")
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, disabled := range []bool{false, true} {
		r := CompileWithOptions(string(source), Options{HintsLevel: semantic.HintsLevelPedantic, DisableSymbolDictionaryDiagnostics: disabled})
		if r.HasFatalDiagnostics() {
			t.Fatalf("compile: %v", r.DiagnosticStrings())
		}
		want := `Hint: Private method "Unused" declared but never used [line: 10, column: 20]`
		if disabled {
			want = ""
		}
		if got := strings.Join(r.HintStrings(), "\n"); got != want {
			t.Errorf("disabled=%v: got %q, want %q", disabled, got, want)
		}
	}
}

func TestSymbolDictionaryDiagnostics_Units(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "HintsUnit.pas"), []byte(`unit HintsUnit;
interface
procedure P;
implementation
procedure P; var Unused: Integer; begin end;
end.`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, disabled := range []bool{false, true} {
		r := CompileWithOptions("uses HintsUnit; P;", Options{UnitSearchPaths: []string{dir}, HintsLevel: semantic.HintsLevelPedantic, DisableSymbolDictionaryDiagnostics: disabled})
		if r.HasFatalDiagnostics() {
			t.Fatalf("compile: %v", r.DiagnosticStrings())
		}
		if got := strings.Contains(strings.Join(r.HintStrings(), "\n"), `Variable "Unused"`); got == disabled {
			t.Errorf("disabled=%v: %v", disabled, r.DiagnosticStrings())
		}
	}
}

func TestPrivateOverloadDiagnostics(t *testing.T) {
	base := filepath.Join("..", "..", "testdata", "fixtures", "OverloadsFail", "meth_private_public")
	source, err := os.ReadFile(base + ".pas")
	if err != nil {
		t.Fatal(err)
	}
	expected, err := os.ReadFile(base + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.TrimSpace(strings.ReplaceAll(string(expected), "\r\n", "\n"))
	for _, disabled := range []bool{false, true} {
		res := CompileWithOptions(string(source), Options{HintsLevel: semantic.HintsLevelPedantic, DisableSymbolDictionaryDiagnostics: disabled})
		if disabled {
			want, _, _ = strings.Cut(want, "\nHint:")
		}
		if got := strings.Join(res.DiagnosticStrings(), "\n"); got != want || !res.HasFatalDiagnostics() {
			t.Errorf("disabled=%t: got %q, want %q", disabled, got, want)
		}
	}
}

func TestPrivateOverloadUsage(t *testing.T) {
	const prefix = `type T = class
private
 procedure Test(x: Integer); overload; begin end;
 procedure Test(x: Boolean); overload; begin end;
public
 procedure Test(x: String); overload; begin end;
 procedure Run; begin `
	for _, tc := range []struct{ call, line string }{
		{"Test(1)", "4"}, {"Self.Test(1)", "4"}, {"Test(True)", "3"}, {"Self.Test(True)", "3"},
	} {
		r := Compile(prefix+tc.call+"; end; end; var obj := new T; obj.Test('ok'); obj.Run();", "", semantic.HintsLevelPedantic)
		want := `Hint: Private method "Test" declared but never used [line: ` + tc.line + `, column: 12]`
		if got := strings.Join(r.DiagnosticStrings(), "\n"); got != want || r.HasFatalDiagnostics() {
			t.Errorf("%s: got %q, want %q", tc.call, got, want)
		}
	}
}

func TestPrivateOverloadIndirectUsage(t *testing.T) {
	for _, source := range []string{
		`type I = interface procedure Run; end;
type T = class(TObject, I) private procedure Run; overload; begin end; end;`,
		`type T = class private procedure Run; overload; begin end;
public procedure Invoke; begin Self.Run; end; end;`,
	} {
		r := Compile(source, "", semantic.HintsLevelPedantic)
		if got := r.DiagnosticStrings(); len(got) > 0 {
			t.Errorf("%s: %v", source, got)
		}
	}
}
