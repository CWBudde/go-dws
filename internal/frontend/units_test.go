package frontend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestCompile_UnitDependencies(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"Numbers.pas": `unit Numbers; interface type TNumber = Integer; const Offset = 2; function Twice(x: TNumber): TNumber; implementation function Twice(x: TNumber): TNumber; begin Result := x * 2; end; end.`,
		"Facade.pas":  `unit Facade; interface function Answer: Integer; implementation uses Numbers; var Secret: Integer := 1; function Answer: Integer; begin Result := Twice(20) + Offset; end; end.`,
	}
	for name, source := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ name, source, want string }{
		{"dependency order", `uses Facade; PrintLn(Answer());`, ""},
		{"exported types and constants", `uses Numbers; var n: TNumber := Offset; PrintLn(Twice(n));`, ""},
		{"qualified function", `uses Numbers; PrintLn(Numbers.Twice(21));`, ""},
		{"program type error", `uses Numbers; var n: Integer := 'bad';`, "Cannot assign String to Integer"},
		{"private declaration", `uses Facade; PrintLn(Secret);`, `Unknown name "Secret"`},
		{"unimported transitive declaration", `uses Facade; PrintLn(Offset);`, `Unknown name "Offset"`},
		{"missing unit", `uses Missing;`, `Unknown unit "Missing"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := Compile(tc.source, filepath.Join(dir, "Main.pas"), semantic.HintsLevelDisabled)
			got := strings.Join(res.DiagnosticStrings(), "\n")
			if tc.want == "" {
				if !res.SemanticSuccessful || res.HasFatalDiagnostics() {
					t.Fatalf("compile failed: %s", got)
				}
			} else if !res.HasFatalDiagnostics() || !strings.Contains(got, tc.want) {
				t.Fatalf("want error %q, got %s", tc.want, got)
			}
		})
	}
}

func TestCompile_UnitBodyError(t *testing.T) {
	dir := t.TempDir()
	source := `unit Broken; interface function Value: Integer; implementation function Value: Integer; begin Result := 'bad'; end; end.`
	if err := os.WriteFile(filepath.Join(dir, "Broken.pas"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	res := Compile(`uses Broken; PrintLn(Value());`, filepath.Join(dir, "Main.pas"), semantic.HintsLevelDisabled)
	if !res.HasFatalDiagnostics() || !strings.Contains(strings.Join(res.DiagnosticStrings(), "\n"), `Cannot assign "String" to "Integer"`) {
		t.Fatalf("unit body error missing: %v", res.DiagnosticStrings())
	}
}

func TestCompileWithOptions_UnitSearchPathsAndIncludes(t *testing.T) {
	dir := t.TempDir()
	for name, source := range map[string]string{
		"U.dws":   "unit U; interface {$INCLUDE api.inc} implementation end.",
		"api.inc": "const Answer = 42;",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	res := CompileWithOptions("uses U; PrintLn(Answer);", Options{UnitSearchPaths: []string{dir}, HintsLevel: semantic.HintsLevelDisabled})
	if res.HasFatalDiagnostics() || !res.SemanticSuccessful {
		t.Fatalf("compile failed: %v", res.DiagnosticStrings())
	}
	if err := os.Remove(filepath.Join(dir, "api.inc")); err != nil {
		t.Fatal(err)
	}
	res = CompileWithOptions("uses U;", Options{UnitSearchPaths: []string{dir}})
	if !res.HasFatalDiagnostics() {
		t.Fatalf("missing include should fail: %v", res.DiagnosticStrings())
	}
}

func TestCompileWithOptions_ExcludesDriverAndPassesDefinesToUnit(t *testing.T) {
	dir := t.TempDir()
	driver := filepath.Join(dir, "Same.dws")
	unit := filepath.Join(dir, "Same.pas")
	source := "uses Same; {$ifdef CONDITION} PrintLn(Answer); {$else} Missing; {$endif}"
	unitSource := "unit Same; interface {$ifdef CONDITION} const Answer = 7; {$endif} implementation end."
	for path, contents := range map[string]string{driver: source, unit: unitSource} {
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	result := CompileWithOptions(source, Options{Filename: driver, UnitSearchPaths: []string{dir}, Defines: []string{"CONDITION"}})
	if result.HasFatalDiagnostics() || !result.SemanticSuccessful {
		t.Fatalf("driver and Pascal unit did not compile: %v", result.DiagnosticStrings())
	}
	loaded, ok := result.UnitRegistry.GetUnit("Same")
	if !ok || loaded.FilePath != unit {
		t.Fatalf("loaded unit = %#v, want %s", loaded, unit)
	}
	if clone := result.UnitRegistry.CloneForExecution(); clone == nil {
		t.Fatal("execution registry unavailable")
	}
}

func TestCompile_UnitCircularDependency(t *testing.T) {
	dir := t.TempDir()
	for name, source := range map[string]string{
		"A.dws": "unit A; interface uses B; implementation end.",
		"B.dws": "unit B; interface uses A; implementation end.",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	res := CompileWithOptions("uses A;", Options{UnitSearchPaths: []string{dir}})
	want := "Syntax Error: Circular referencing units detected [line: 1, column: 24, file: B]"
	if !res.HasFatalDiagnostics() || strings.Join(res.DiagnosticStrings(), "\n") != want {
		t.Fatalf("expected cycle diagnostic: %v", res.DiagnosticStrings())
	}
	for _, name := range []string{"a", "b"} {
		if _, ok := res.UnitRegistry.GetUnit(name); ok {
			t.Errorf("registered cyclic unit %s", name)
		}
		if _, ok := res.UnitRegistry.GetCache().Get(name); ok {
			t.Errorf("cached cyclic unit %s", name)
		}
	}
}

// TestCompile_UsesUnitUnimplementedForwards checks that a unit loaded through
// a program's uses clause reports its unimplemented interface routines and
// implementation-section forwards with DWScript's forward sentence, after the
// unit's other errors, in name order (overloads latest first), exempting
// externals (fixture BuildScripts/sections_test).
func TestCompile_UsesUnitUnimplementedForwards(t *testing.T) {
	dir := t.TempDir()
	source := `unit Fwd;

interface

procedure Zeta;
procedure Test; overload;
procedure Test(s : String); overload;
function Test(i : Integer) : String; overload;
function Ext(v : Variant) : Integer; external;

implementation

procedure Hidden; forward;

procedure Test;
var i : Integer;
begin
   i := 'bad';
end;

end.`
	if err := os.WriteFile(filepath.Join(dir, "Fwd.pas"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	res := Compile(`uses Fwd;`, filepath.Join(dir, "Main.pas"), semantic.HintsLevelDisabled)
	got := res.DiagnosticStrings()
	want := []string{
		`Cannot assign "String" to "Integer"`,
		`The function "Hidden" was forward declared but not implemented [line: 13, column: 11`,
		`The function "Test" was forward declared but not implemented [line: 8, column: 10`,
		`The function "Test" was forward declared but not implemented [line: 7, column: 11`,
		`The function "Zeta" was forward declared but not implemented [line: 5, column: 11`,
	}
	if len(got) != len(want) {
		t.Fatalf("diagnostics mismatch\n got: %q\nwant: %q", got, want)
	}
	for i := range want {
		if !strings.Contains(got[i], want[i]) {
			t.Fatalf("diagnostic %d mismatch\n got: %q\nwant: %q", i, got, want)
		}
	}
}

// TestCompile_UnitConstantErrorKeepsItsPosition checks that a malformed string or char
// constant in a used unit is reported as the normalized constant diagnostic with its own
// position, not wrapped in the positionless "compiler directive error" load failure. The
// lexer surfaces constant errors through the directive channel, so the unit loader has to
// tell the two apart.
func TestCompile_UnitConstantErrorKeepsItsPosition(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"BadConst.pas": "unit BadConst;\ninterface\nfunction Foo: String;\nimplementation\nfunction Foo: String;\nbegin\n  Result := 'unterminated;\nend;\nend.\n",
		"BadDir.pas":   "unit BadDir;\n{$ERROR 'nope'}\ninterface\nimplementation\nend.\n",
	}
	for name, source := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ name, source, want string }{
		{
			name:   "malformed constant is positioned",
			source: "uses BadConst;\nPrintLn(Foo);",
			want:   `Syntax Error: End of string constant not found (end of line) [line: 7, column: 13]`,
		},
		{
			// A real directive still fails the load, as {$FATAL} truncation requires.
			name:   "directive error still fails the load",
			source: "uses BadDir;\nPrintLn(1);",
			want:   `compiler directive error in unit "BadDir": nope`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := Compile(tc.source, filepath.Join(dir, "Main.pas"), semantic.HintsLevelPedantic)
			got := res.DiagnosticStrings()
			if len(got) != 1 || got[0] != tc.want {
				t.Fatalf("diagnostics = %q, want [%q]", got, tc.want)
			}
			if !res.HasFatalDiagnostics() {
				t.Fatalf("expected a fatal diagnostic")
			}
		})
	}
}

// TestCompile_UnitDirectivesCutAtStop pins that a unit's own directive
// diagnostics end at its earliest compiler stop, as the main file's do: upstream
// never reads a directive after the stop.
func TestCompile_UnitDirectivesCutAtStop(t *testing.T) {
	dir := t.TempDir()
	source := "unit Stopped;\ninterface\nimplementation\n{$WARNING 'early'}\nvar I := Low;\n{$WARNING 'late'}\nend.\n"
	if err := os.WriteFile(filepath.Join(dir, "Stopped.pas"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	res := Compile("uses Stopped;", filepath.Join(dir, "Main.pas"), semantic.HintsLevelDisabled)
	got := strings.Join(res.DiagnosticStrings(), "\n")
	if !strings.Contains(got, "early") || !strings.Contains(got, `"(" expected`) || strings.Contains(got, "late") {
		t.Fatalf("diagnostics = %s", got)
	}
}

func TestCompile_MissingUnitTraversal(t *testing.T) {
	dir := t.TempDir()
	for name, source := range map[string]string{
		"Facade": "unit Facade; interface uses Inner; implementation end.",
		"Inner":  "unit Inner;\ninterface\nuses Absent; implementation uses Other; end.",
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".pas"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	res := Compile("uses Facade, Dummy;", filepath.Join(dir, "Main.dws"), semantic.HintsLevelDisabled)
	want := `Syntax Error: Unit "Absent" referenced in unit "Inner" not found [line: 3, column: 6, file: Inner]
Syntax Error: Unit "Other" referenced in unit "Inner" not found [line: 3, column: 34, file: Inner]
Syntax Error: Unknown unit "Dummy" [line: 1, column: 14]`
	if got := strings.Join(res.DiagnosticStrings(), "\n"); got != want || res.SemanticSuccessful {
		t.Errorf("missing import diagnostics:\n%s", got)
	}
	for _, name := range []string{"inner", "facade"} {
		if _, ok := res.UnitRegistry.GetUnit(name); ok {
			t.Errorf("registered incomplete %s", name)
		}
		if _, ok := res.UnitRegistry.GetCache().Get(name); ok {
			t.Errorf("cached incomplete %s", name)
		}
	}
}

func TestCompile_MixedCaseUnitFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "overloadA.pas"), []byte("unit OverloadA; interface const Value = 1; implementation end."), 0600); err != nil {
		t.Fatal(err)
	}
	res := Compile("uses OverloadA; PrintLn(Value);", filepath.Join(dir, "Main.dws"), semantic.HintsLevelDisabled)
	if !res.SemanticSuccessful {
		t.Fatal(res.DiagnosticStrings())
	}
}

func TestCompile_InvalidUnitName(t *testing.T) {
	for _, source := range []string{"unit foo.+bar;", "uses foo.+bar;"} {
		res := CompileWithOptions(source, Options{})
		if got := strings.Join(res.DiagnosticStrings(), "\n"); got != "Syntax Error: Name expected [line: 1, column: 10]" {
			t.Errorf("%s: %s", source, got)
		}
	}
}

func TestCompile_UnitSearchFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Broken.pas")
	if err := os.Symlink(path, path); err != nil {
		t.Skip(err)
	}
	res := Compile("uses Broken;", filepath.Join(dir, "Main.dws"), semantic.HintsLevelDisabled)
	if got := strings.Join(res.DiagnosticStrings(), "\n"); !strings.Contains(got, "cannot load unit") || strings.Contains(got, "Unknown unit") {
		t.Fatalf("search failure classified as missing: %s", got)
	}
}

func TestCompile_ContextualUnitName(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"Empty", "Lib"} {
		if err := os.WriteFile(filepath.Join(dir, name+".pas"), []byte("unit "+name+";"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, source := range []string{"uses Empty;", "uses Lib, Empty;"} {
		res := Compile(source, filepath.Join(dir, "Main.dws"), semantic.HintsLevelDisabled)
		if !res.SemanticSuccessful || res.HasFatalDiagnostics() {
			t.Errorf("%s: %v", source, res.DiagnosticStrings())
		}
	}
}

func TestCompile_UnitNamespace(t *testing.T) {
	dir := t.TempDir()
	for name, source := range map[string]string{
		"Lib.Value":   "unit Lib.Value; interface const Answer = 42; implementation end.",
		"Lib.All":     "unit namespace Lib.All; uses Lib.Value;",
		"Lib.Other":   "unit namespace Lib.Other; uses Lib.Value;",
		"Lib.Diamond": "unit namespace Lib.Diamond; uses Lib.All, Lib.Other;",
		"Old":         "unit namespace Old deprecated 'Use Lib.All'; uses Lib.All;",
		"Plain":       "unit Plain; interface uses Lib.Value; implementation end.",
		"PrivateLib":  "unit namespace PrivateLib; interface implementation uses Lib.Value; end.",
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".pas"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ source, want string }{
		{"uses Lib.All; PrintLn(Answer);", ""},
		{"uses Lib.Diamond; PrintLn(Answer);", ""},
		{"uses Old; PrintLn(Answer);", `Warning: "Old" has been deprecated: Use Lib.All [line: 1, column: 6]`},
		{"uses Lib.All;\nuses Lib.Missing;", `Syntax Error: Unknown unit "Lib.Missing" [line: 2, column: 6]`},
		{"uses Plain; PrintLn(Answer);", `Syntax Error: Unknown name "Answer" [line: 1, column: 21]`},
		{"uses PrivateLib; PrintLn(Answer);", `Syntax Error: Unknown name "Answer" [line: 1, column: 26]`},
	} {
		res := Compile(tc.source, filepath.Join(dir, "Driver.dws"), semantic.HintsLevelDisabled)
		if got := strings.Join(res.DiagnosticStrings(), "\n"); got != tc.want {
			t.Errorf("%s: got %q want %q", tc.source, got, tc.want)
		}
	}
}

func TestCompile_UnitInterfaceForwardHint(t *testing.T) {
	dir := t.TempDir()
	const source = `unit Helpers;
interface
procedure Show; forward;
procedure Host; external; forward;
procedure Other;
implementation
procedure Show; begin end;
procedure Other; begin end;
end.`
	if err := os.WriteFile(filepath.Join(dir, "Helpers.pas"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	for _, driver := range []string{"uses Helpers; Show;", "unit Driver; interface uses Helpers; implementation initialization Show; end.", "unit Driver; interface implementation uses Helpers; initialization Show; end."} {
		for _, level := range []semantic.HintsLevel{semantic.HintsLevelDisabled, semantic.HintsLevelNormal} {
			res := Compile(driver, filepath.Join(dir, "Driver.dws"), level)
			want := ""
			if level != semantic.HintsLevelDisabled {
				want = `Hint: "forward" is implicit here [line: 3, column: 17, file: Helpers]
Hint: "forward" is implicit here [line: 4, column: 27, file: Helpers]`
			}
			if got := strings.Join(res.DiagnosticStrings(), "\n"); got != want || !res.SemanticSuccessful {
				t.Errorf("%s level %v: got %q want %q", driver, level, got, want)
			}
		}
	}
}

func TestCompile_UnitRecoveryDiagnostics(t *testing.T) {
	dir := filepath.Join("..", "..", "testdata", "fixtures", "BuildScripts")
	for _, name := range []string{"use_unfinished_directive", "sections_test", "circular_dependency1", "ImplementInWrongUnit"} {
		t.Run(name, func(t *testing.T) {
			read := func(ext string) string {
				t.Helper()
				data, err := os.ReadFile(filepath.Join(dir, name+ext))
				if err != nil {
					t.Fatal(err)
				}
				return strings.ReplaceAll(string(data), "\r\n", "\n")
			}
			result := Compile(read(".dws"), filepath.Join(dir, name+".dws"), semantic.HintsLevelPedantic)
			want := strings.TrimSuffix(strings.TrimPrefix(read(".txt"), "Errors >>>>\n"), "\n")
			if got := strings.Join(result.DiagnosticStrings(), "\n"); got != want || !result.HasFatalDiagnostics() {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}
}

func TestCompile_UnitSwitchAtImport(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Inner.pas"), []byte("unit Inner;\ninterface\n\n\n\n{$UNKNOWN}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Outer.pas"), []byte("unit Outer; uses Inner;"), 0600); err != nil {
		t.Fatal(err)
	}
	result := Compile("{$WARNING 'first'}\nuses Outer;\n!invalid", filepath.Join(dir, "Main.dws"), semantic.HintsLevelPedantic)
	want := `Warning: first [line: 1, column: 3]
Syntax Error: Compiler switch "UNKNOWN" unknown [line: 6, column: 3, file: Inner]
Syntax Error: Unknown name "!" [line: 3, column: 1]`
	if got := strings.Join(result.DiagnosticStrings(), "\n"); got != want || !result.HasFatalDiagnostics() {
		t.Fatalf("got %q, want %q", got, want)
	}
	if _, cached := result.UnitRegistry.GetCache().Get("Outer"); cached {
		t.Fatal("cached importer of invalid unit")
	}
}

func TestCompile_UnitRecoveryWithValidDriver(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct{ name, source, want string }{
		{"SwitchError", "unit SwitchError; interface {$BADSWITCH}", `Compiler switch "BADSWITCH" unknown`},
		{"Extra", "unit Extra; interface implementation implementation end.", `Unexpected section declaration "implementation"`},
		{"Statement", "unit Statement; interface PrintLn(1); implementation end.", "Unexpected statement"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(dir, tc.name+".pas"), []byte(tc.source), 0600); err != nil {
				t.Fatal(err)
			}
			result := Compile("uses "+tc.name+"; PrintLn(42);", filepath.Join(dir, "Main.dws"), semantic.HintsLevelDisabled)
			if result.SemanticSuccessful || !result.HasFatalDiagnostics() || len(result.Diagnostics) != 1 || result.Diagnostics[0].Message != tc.want {
				t.Fatalf("unexpected recovery result: %v", result.DiagnosticStrings())
			}
			if _, cached := result.UnitRegistry.GetCache().Get(tc.name); cached {
				t.Fatal("cached unit with source errors")
			}
			if _, err := result.UnitRegistry.LoadUnit(tc.name, nil); err == nil {
				t.Fatal("strict load accepted unit with source errors")
			}
		})
	}
}

func TestCompile_RecoveryAcrossImplementationCycle(t *testing.T) {
	dir := t.TempDir()
	for name, source := range map[string]string{
		"A.pas": "unit A; interface {$BADSWITCH} implementation uses B; end.",
		"B.pas": "unit B; interface uses A; implementation end.",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	res := CompileWithOptions("uses A;", Options{UnitSearchPaths: []string{dir}})
	if len(res.Diagnostics) != 1 || res.Diagnostics[0].Message != `Compiler switch "BADSWITCH" unknown` {
		t.Fatalf("unexpected diagnostics: %v", res.DiagnosticStrings())
	}
	for _, name := range []string{"a", "b"} {
		if _, cached := res.UnitRegistry.GetCache().Get(name); cached {
			t.Errorf("cached invalid unit %s", name)
		}
		if _, err := res.UnitRegistry.LoadUnit(name, nil); err == nil {
			t.Errorf("strict load accepted %s", name)
		}
	}
}

func TestCompile_ImportedMethodOwnerDot(t *testing.T) {
	dir := t.TempDir()
	for name, source := range map[string]string{
		"A.pas": "unit A; interface type TTest = class procedure Hello; end; implementation procedure TTest.Hello; begin end; end.",
		"B.pas": "unit B; interface uses A; implementation\nprocedure TTest  .Hello; begin end; end.",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	res := CompileWithOptions("uses B;", Options{UnitSearchPaths: []string{dir}})
	want := "Warning: \";\" expected [line: 2, column: 18, file: B]\nSyntax Error: BEGIN expected [line: 2, column: 18, file: B]"
	if got := strings.Join(res.DiagnosticStrings(), "\n"); got != want || !res.HasFatalDiagnostics() {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRejectedUnitOverloadBody(t *testing.T) {
	const source = `unit U;
interface
procedure P; overload;
procedure P(n: Integer); overload;
implementation
procedure P(s: String);
begin
  PrintLn(IntToHex(s, 'bad'));
end;
initialization
  P('bad');
end.`
	res := Compile(source, "U.pas", semantic.HintsLevelPedantic)
	const want = `Syntax Error: Overloaded procedure "P" must be marked with the "overload" directive [line: 6, column: 1]
Syntax Error: Argument 0 expects type "Integer" instead of "String" [line: 8, column: 20]
Syntax Error: Argument 1 expects type "Integer" instead of "String" [line: 8, column: 23]
Syntax Error: There is no overloaded version of "P" that can be called with these arguments [line: 11, column: 3]
Syntax Error: The function "P" was forward declared but not implemented [line: 4, column: 11]
Syntax Error: The function "P" was forward declared but not implemented [line: 3, column: 11]`
	if got := strings.Join(res.DiagnosticStrings(), "\n"); got != want || !res.HasFatalDiagnostics() {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestCompile_ImportedUnitTerminator(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Factory.pas")
	if err := os.WriteFile(path, []byte("unit Factory; interface implementation\nfinalization\nend;"), 0600); err != nil {
		t.Fatal(err)
	}
	r := Compile("uses Factory;", filepath.Join(dir, "Main.pas"), semantic.HintsLevelDisabled)
	if r.HasFatalDiagnostics() || len(r.Diagnostics) != 1 || r.Diagnostics[0].SourceFile() != path ||
		r.Diagnostics[0].Severity != SeverityWarning || r.Diagnostics[0].Line != 3 || r.Diagnostics[0].Column != 4 {
		t.Fatalf("got %+v", r.Diagnostics)
	}
}
