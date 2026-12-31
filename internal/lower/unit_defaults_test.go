package lower_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/internal/testutil/irexec"
	"github.com/cwbudde/go-dws/internal/testutil/jsexec"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestUnitInterfaceDefaults(t *testing.T) {
	const unit = `unit Defaults;
interface
const Answer = 7;
procedure P(x: Integer = 7);
function Q(x: Integer = Answer): Integer;
procedure Repeated(x: Integer = Answer);
procedure Different(x: Integer = Answer);
procedure Hidden(x: Integer = Answer);
procedure Pick(x: Integer; y: Integer = 2); overload;
procedure Pick(x: String; y: String = 'b'); overload;
implementation
procedure P(x: iNTEGER); begin PrintLn(x) end;
function Q(actual: Integer): Integer; begin Result := actual + 1 end;
procedure Repeated(x: Integer = Answer); begin PrintLn(x) end;
procedure Different(x: Integer = 7); begin PrintLn(x) end;
procedure Hidden(x: Integer); begin PrintLn(x) end;
procedure Pick(x: String; y: String); overload; begin PrintLn(x,y) end;
procedure Pick(x: Integer; y: Integer); overload; begin PrintLn(x,y) end;
end.`
	const src = `uses Defaults;
procedure Hidden(x: String = 'local'); begin PrintLn(x) end;
procedure Caller;
begin
  var Answer := 41;
  PrintLn(Q());
  PrintLn(Defaults.Q);
  PrintLn(Q);
  PrintLn(Defaults.Q(Answer));
  Repeated(); Defaults.Repeated(Answer); Different(); Defaults.Different(2);
end;
P(); Defaults.P(); P(3); P; Defaults.P;
Caller;
Pick(1); Defaults.Pick('a'); Pick(1,9); Defaults.Pick('a','c');
Hidden(); Defaults.Hidden();`
	const want = "7\n7\n3\n7\n7\n8\n8\n8\n42\n7\n41\n7\n2\n12\nab\n19\nac\nlocal\n7\n"
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Defaults.pas"), []byte(unit), 0600); err != nil {
		t.Fatal(err)
	}
	checkUnitDefaultSource(t, checkUnitDefaultCalls(t, dir, src, want))
}

func TestUnitChangedDefault(t *testing.T) {
	const unit = `unit Defaults;
interface
const Answer = 7;
procedure Different(x: Integer = Answer);
implementation
procedure Different(x: Integer = 9); begin PrintLn(x) end;
end.`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Defaults.pas"), []byte(unit), 0600); err != nil {
		t.Fatal(err)
	}
	const src = "uses Defaults; Different(); Defaults.Different(2);"
	// The unchecked registry still uses the interface. Checking diagnoses
	// the change at the body without rewriting the literal.
	checkUnitDefaultEvaluation(t, dir, src, "7\n2\n", false)
	result := frontend.Compile(src, filepath.Join(dir, "Main.dws"), semantic.HintsLevelDisabled)
	if got := result.DiagnosticStrings(); len(got) != 1 || got[0] != "Syntax Error: Parameter 0 (x) - default value at implementation does not match declaration or forward [line: 6, column: 38, file: Defaults]" {
		t.Fatalf("diagnostics: %v", got)
	}
	u, ok := result.UnitRegistry.GetUnit("Defaults")
	if !ok {
		t.Fatal("missing unit")
	}
	body := u.Declaration.ImplementationSection.Statements[0].(*ast.FunctionDecl)
	if lit, ok := body.Parameters[0].DefaultValue.(*ast.IntegerLiteral); !ok || lit.Value != 9 {
		t.Fatalf("rewritten default: %v", body.Parameters[0].DefaultValue)
	}
}

func checkUnitDefaultCalls(t *testing.T, dir, src, want string) *frontend.Result {
	t.Helper()
	for _, mode := range []struct {
		name  string
		check bool
	}{{"checked", true}, {"unchecked", false}} {
		t.Run(mode.name, func(t *testing.T) {
			checkUnitDefaultEvaluation(t, dir, src, want, mode.check)
		})
	}

	r := frontend.Compile(src, filepath.Join(dir, "Main.dws"), semantic.HintsLevelDisabled)
	if r.HasFatalDiagnostics() || !r.SemanticSuccessful {
		t.Fatalf("compile: %v", r.Diagnostics)
	}
	for _, target := range []backend.Target{irexec.Target(), jsexec.Target()} {
		t.Run(target.Name, func(t *testing.T) {
			prog, err := target.Compile(t.Context(), verified(t, r), t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			for range 2 {
				got, err := prog.Run(t.Context(), dir)
				if err != nil || got.Failure != nil || got.Output != want {
					t.Fatalf("output %q, failure %+v, error %v, want %q", got.Output, got.Failure, err, want)
				}
			}
		})
	}

	return r
}

// The last direct import wins even if initialization registers another unit
// first. A private implementation never participates in that selection.
func TestUnitDefaultImportOrder(t *testing.T) {
	dir := t.TempDir()
	for name, source := range map[string]string{
		"First": `unit First; interface
			procedure P(x: Integer = 7);
			procedure FromFirst;
			implementation
			procedure P(x: Integer); begin Print(x) end;
			procedure FromFirst; begin P() end; end.`,
		"Second": `unit Second; interface
			procedure P(x: Integer = 5);
			implementation
			procedure P(x: Integer); begin Print(x) end; end.`,
		"PrivateUnit": `unit PrivateUnit; interface
			implementation
			procedure P(x: Integer = 3); begin Print(x) end; end.`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".pas"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ imports, want string }{
		{"First, Second, PrivateUnit", "75557"},
		{"Second, First, PrivateUnit", "75777"},
	} {
		t.Run(tc.imports, func(t *testing.T) {
			src := "uses " + tc.imports + "; First.P(); Second.P(); P(); P; First.FromFirst();"
			checkUnitDefaultCalls(t, dir, src, tc.want)
		})
	}
}

func checkUnitDefaultEvaluation(t *testing.T, dir, src, want string, check bool) {
	t.Helper()
	engine, err := dwscript.New(dwscript.WithUnitSearchPaths(dir), dwscript.WithOutput(nil), dwscript.WithTypeCheck(check))
	if err != nil {
		t.Fatal(err)
	}
	p, err := engine.Compile(src)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		got, err := engine.Run(p)
		if err != nil {
			t.Fatal(err)
		}
		if got.Output != want {
			t.Fatalf("output %q, want %q", got.Output, want)
		}
	}
}

func checkUnitDefaultSource(t *testing.T, r *frontend.Result) {
	t.Helper()
	u, ok := r.UnitRegistry.GetUnit("Defaults")
	if !ok {
		t.Fatal("missing unit")
	}
	count := 0
	for _, stmt := range u.Declaration.ImplementationSection.Statements {
		if decl, ok := stmt.(*ast.FunctionDecl); ok {
			switch decl.Name.Value {
			case "Repeated":
				if got, ok := decl.Parameters[0].DefaultValue.(*ast.Identifier); !ok || got.Value != "Answer" {
					t.Errorf("analysis or lowering replaced named default with %v", got)
				}
				continue
			case "Different":
				if got, ok := decl.Parameters[0].DefaultValue.(*ast.IntegerLiteral); !ok || got.Value != 7 {
					t.Errorf("analysis or lowering replaced literal default with %v", got)
				}
				continue
			}
			count++
			for _, param := range decl.Parameters {
				if param.DefaultValue != nil {
					t.Errorf("analysis or lowering changed the source header of %s", decl.Name.Value)
				}
			}
		}
	}
	if count != 5 {
		t.Fatalf("checked %d implementation headers, want 5", count)
	}
}
