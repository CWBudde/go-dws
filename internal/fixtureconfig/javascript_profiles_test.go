package fixtureconfig

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/ast"
)

func TestJavaScriptProfiles(t *testing.T) {
	// UJSCodeGenTests.SetUp creates a fresh compiler and generator for each test.
	want := []JavaScriptProfile{
		{Name: "CompilationNormal", CompileOnly: true, Optimize: true, InlineMagics: true},
		{Name: "CompilationWithMapAndSymbols", CompileOnly: true, Optimize: true},
		{Name: "ExecutionNonOptimized", Verbose: true},
		{Name: "ExecutionNonOptimizedWithInlineMagics", InlineMagics: true},
		{Name: "ExecutionOptimized", Optimize: true},
		{Name: "ExecutionOptimizedWithInlineMagics", Optimize: true, InlineMagics: true},
		{Name: "ExecutionOptimizedAndSmartLinked", Optimize: true, InlineMagics: true, SmartLink: true, Devirtualize: true},
		{Name: "ExecutionOptimizedAndObfuscated", Optimize: true, InlineMagics: true, Obfuscate: true},
		{Name: "ExecutionOptimizedObfuscatedSmartLinked", Optimize: true, InlineMagics: true, SmartLink: true, Obfuscate: true, OptimizeForSize: true},
	}
	profiles := JavaScriptProfiles()
	if !slices.Equal(profiles, want) {
		t.Fatalf("profiles = %+v", profiles)
	}
	slices.Reverse(profiles)
	if !slices.Equal(JavaScriptProfiles(), want) {
		t.Fatal("profile order leaked to another run")
	}
	if _, ok := JavaScriptProfileByName("ExecutionNormal"); ok {
		t.Fatal("accepted unknown profile")
	}
	for _, rows := range [][]JavaScriptProfile{want, profiles} {
		for _, row := range rows {
			p, ok := JavaScriptProfileByName(row.Name)
			if !ok || p != row {
				t.Fatalf("lookup %s = %+v, %v", row.Name, p, ok)
			}
			t.Run(row.Name, func(t *testing.T) {
				checkJavaScriptProfile(t, p)
			})
		}
	}
}

func checkJavaScriptProfile(t *testing.T, p JavaScriptProfile) {
	t.Helper()
	root := t.TempDir()
	defines := checkJavaScriptDefines
	if !p.CompileOnly && p.InlineMagics {
		defines = strings.ReplaceAll(defines, "ifdef INLINE_MAGICS", "ifndef INLINE_MAGICS")
	}
	const unit = `unit Callbacks;
interface
procedure Invoke;
implementation
procedure Invoke;
begin
  var x := 7;
  var f := procedure begin PrintLn(x); end;
  f();
end;
end.`
	for name, content := range map[string]string{
		"SimpleScripts/check.inc":    defines + "{$include 'nested.inc'}",
		"BuildScripts/check.inc":     "{$error 'wrong include'}",
		"BuildScripts/nested.inc":    defines,
		"BuildScripts/Callbacks.dws": "{$error 'wrong unit extension'}",
		"BuildScripts/Callbacks.pas": "{$include 'check.inc'}" + unit,
		"BuildScripts/Invalid.pas": `unit Invalid; interface
implementation
procedure P(var i: Integer); begin i:=1; end;
initialization
var a:array of Integer; P(a[0]);
end.`,
	} {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, category := range []string{"Algorithms", "FunctionsString", "FunctionsTime", "FunctionsMath", "FunctionsVariant", "SimpleScripts", "BuildScripts"} {
		checkJavaScriptCategory(t, p, root, category)
	}
	r := p.Analyze(filepath.Join(root, "Algorithms", "main.pas"), "uses Invalid;")
	if !strings.Contains(strings.Join(r.DiagnosticStrings(), "\n"), "Only a variable can be be passed as Var-parameter") {
		t.Fatalf("var restriction missing in unit: %v", r.DiagnosticStrings())
	}
	native := AnalyzeSource("SimpleScripts/main.pas", "{$ifdef JS_CODEGEN}{$error 'leak'}{$endif} PrintLn(1);", false, HintsLevel("SimpleScripts"))
	if native.HasFatalDiagnostics() || native.SourceContexts != nil {
		t.Fatalf("configuration leaked: %v", native.DiagnosticStrings())
	}
}

func checkJavaScriptCategory(t *testing.T, p JavaScriptProfile, root, category string) {
	t.Helper()
	path := filepath.Join(root, category, "main"+SourceExtension(category))
	r := p.Analyze(path, `{$include 'check.inc'}{$undef CONDITION}{$undef INLINE_MAGICS}
uses Callbacks;
type T = class public First: Integer; public Second: Integer; end;
var MixedCase:=1; PrintLn(mixedcase); Invoke;
{$HINTS PEDANTIC}
procedure P; var Unused: Integer; begin end;
P;`)
	if !r.SemanticSuccessful || r.HasFatalDiagnostics() {
		t.Fatalf("%s: %v", category, r.DiagnosticStrings())
	}
	wantCase := p.CompileOnly || category == "SimpleScripts" || category == "BuildScripts"
	hints := strings.Join(r.HintStrings(), "\n")
	if !strings.Contains(hints, "Redundant specifier") || strings.Contains(hints, "does not match case") != wantCase ||
		!strings.Contains(hints, `Variable "Unused" declared but not used`) {
		t.Fatalf("%s: %q", category, hints)
	}
	u, ok := r.UnitRegistry.GetUnit("Callbacks")
	if !ok || r.SourceContexts[r.Program.Statements[0]] != r.Program || r.SourceContexts[u.Declaration.ImplementationSection] != u.Declaration {
		t.Fatalf("%s: missing main or unit context", category)
	}
	var captured bool
	ast.Inspect(u.Declaration, func(n ast.Node) bool {
		if lambda, ok := n.(*ast.LambdaExpression); ok {
			captured = slices.Contains(lambda.CapturedVars, "x") && r.SourceContexts[lambda.Body] == lambda
		}
		return true
	})
	if !captured {
		t.Fatalf("%s: missing capture or lambda context", category)
	}
}
