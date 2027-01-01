package fixtureconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const checkJavaScriptDefines = `
{$ifndef CONDITION} {$error 'missing CONDITION'} {$endif}
{$ifndef JS_CODEGEN} {$error 'missing JS_CODEGEN'} {$endif}
{$ifdef INLINE_MAGICS} {$error 'unexpected INLINE_MAGICS'} {$endif}
`

func TestAnalyzeJavaScript_CompilerOptions(t *testing.T) {
	const source = checkJavaScriptDefines + `
type T = class public First: Integer; public Second: Integer; end;
var Foo := 1;
PrintLn(foo);
PrintLn({$I %MAINFILE%});
{$HINTS PEDANTIC}
procedure P; var Unused: Integer; begin end;`
	for _, tc := range []struct {
		category string
		pedantic bool
	}{
		{"Algorithms", false},
		{"FunctionsMath", false},
		{"FunctionsString", false},
		{"FunctionsTime", false},
		{"FunctionsVariant", false},
		{"BuildScripts", true},
		{"SimpleScripts", true},
		{"ArrayPass", true},
	} {
		t.Run(tc.category, func(t *testing.T) {
			name := "sample" + SourceExtension(tc.category)
			result := AnalyzeJavaScript(filepath.Join(tc.category, name), source)
			if result.HasFatalDiagnostics() || !result.SemanticSuccessful {
				t.Fatalf("compile: %v", result.DiagnosticStrings())
			}
			if got := result.Program.String(); !strings.Contains(got, `"`+name+`"`) {
				t.Errorf("expected basename in %%MAINFILE%%, got %s", got)
			}
			hints := strings.Join(result.HintStrings(), "\n")
			if !strings.Contains(hints, "Redundant specifier") {
				t.Errorf("missing strict hint in %q", hints)
			}
			if strings.Contains(hints, "does not match case") != tc.pedantic {
				t.Errorf("pedantic=%t, got hints %q", tc.pedantic, hints)
			}
			if !strings.Contains(hints, `Variable "Unused" declared but not used`) {
				t.Errorf("missing symbol dictionary hint in %q", hints)
			}
		})
	}
}

func TestAnalyzeJavaScript_VarStorage(t *testing.T) {
	const records = `type Rec=record x:Integer; end; type Alias=Rec;
procedure Update(var item:Alias); begin item.x:=1; end;
var items:array [0..1] of Rec; Update(items[0]);`
	if result := AnalyzeJavaScript("SimpleScripts/records.pas", records); result.HasFatalDiagnostics() {
		t.Fatalf("record element is a valid var parameter: %v", result.DiagnosticStrings())
	}
	const src = `type R=record n:Integer; end;
procedure Update(var n:Integer); begin n:=2; end;
var data:R; var items:array of Integer; var n:=1;
Update(n);
Update(data.n);
Update(items[0]);`
	path := filepath.Join("SimpleScripts", "byref.pas")
	native := AnalyzeSource(path, src, false, HintsLevel("SimpleScripts"))
	if native.HasFatalDiagnostics() {
		t.Fatalf("ordinary profile: %v", native.DiagnosticStrings())
	}
	js := AnalyzeJavaScript(path, src)
	const msg = "Only a variable can be be passed as Var-parameter"
	got := strings.Join(js.DiagnosticStrings(), "\n")
	if !js.HasFatalDiagnostics() || strings.Count(got, msg) != 2 || !strings.Contains(got, "line: 5, column: 8") || !strings.Contains(got, "line: 6, column: 8") {
		t.Fatalf("JS profile: %q", got)
	}
}

func TestAnalyzeJavaScript_SourceLookup(t *testing.T) {
	root := t.TempDir()
	for name, source := range map[string]string{
		"SimpleScripts/shared.inc":    "{$include 'nested.inc'}",
		"SimpleScripts/empty.inc":     "",
		"SimpleScripts/api.inc":       "const Answer = 42;",
		"BuildScripts/shared.inc":     "{$error 'wrong search order'}",
		"BuildScripts/empty.inc":      "PrintLn('fallback');",
		"BuildScripts/nested.inc":     "PrintLn('nested');",
		"BuildScripts/Facade.dws":     "{$error 'driver instead of unit'}",
		"BuildScripts/Facade.pas":     "unit Facade; interface uses Answers; implementation end.",
		"BuildScripts/Answers.pas":    "unit Answers; interface " + checkJavaScriptDefines + "{$include 'api.inc'} const CopyAnswer = Answer; implementation end.",
		"BuildScripts/OnlyDriver.dws": "unit OnlyDriver; interface implementation end.",
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(root, "Algorithms", "main.pas")
	const source = `{$undef CONDITION}
uses Facade;
{$include 'shared.inc'}
{$include 'empty.inc'}`
	result := AnalyzeJavaScript(path, source)
	if result.HasFatalDiagnostics() || !result.SemanticSuccessful {
		t.Fatalf("compile: %v", result.DiagnosticStrings())
	}
	if got := result.Program.String(); !strings.Contains(got, "nested") || !strings.Contains(got, "fallback") {
		t.Errorf("missing include contents in %s", got)
	}
	if _, ok := result.UnitRegistry.GetUnit("Answers"); !ok {
		t.Error("nested unit was not loaded")
	}
	for _, bad := range []string{"uses OnlyDriver;", "{$include 'missing.inc'}"} {
		if result := AnalyzeJavaScript(path, bad); !result.HasFatalDiagnostics() {
			t.Errorf("%s unexpectedly compiled", bad)
		}
	}
}

func TestAnalyzeJavaScript_AllowClosures(t *testing.T) {
	const source = `type TProc = procedure;
procedure Outer;
begin
  var n := 1;
  procedure Local; begin PrintLn(n); end;
  var p: TProc := @Local;
  p();
  p := procedure begin PrintLn(n); end;
  p();
end;
Outer;`
	const path = "SimpleScripts/nested.pas"
	native := AnalyzeSource(path, source, false, HintsLevel("SimpleScripts"))
	if got := strings.Join(native.DiagnosticStrings(), "\n"); !strings.Contains(got, "cannot be used as delegate") || !strings.Contains(got, "cannot be captured") {
		t.Fatalf("ordinary compatibility checks = %q", got)
	}
	js := AnalyzeJavaScript(path, source)
	if js.HasFatalDiagnostics() || !js.SemanticSuccessful {
		t.Fatalf("coAllowClosures: %v", js.DiagnosticStrings())
	}
}
