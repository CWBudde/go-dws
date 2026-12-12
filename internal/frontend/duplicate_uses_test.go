package frontend

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestCompile_DuplicateUses(t *testing.T) {
	assertDiagnostics(t, fixtureSource(t, "duplicate_uses.pas"), "", fixtureExpectation(t, "duplicate_uses.txt"))

	dir := t.TempDir()
	main := filepath.Join(dir, "Main.dws")
	assertDiagnostics(t, "uses Default, System, Internal; Default.PrintLn(42);", main, nil)
	assertDiagnostics(t, "uses Default; uses Default;", main, nil)
	assertDiagnostics(t, "uses Default, default;", main, nil)
	assertDiagnostics(t, "uses Default, Missing;", main, []string{
		`Syntax Error: Unknown unit "Missing" [line: 1, column: 15]`,
	})
	assertDiagnostics(t, "uses Default, {$HINTS OFF} Default;", main, nil)
	assertDiagnostics(t, "uses Default, Default;", main, []string{
		`Hint: Unit "Default" redeclared [line: 1, column: 15]`,
	})
	if res := Compile("uses Default, Default;", main, semantic.HintsLevelDisabled); !res.SemanticSuccessful || len(res.Diagnostics) != 0 {
		t.Fatalf("disabled hints: %v", res.DiagnosticStrings())
	}
}

func TestCompile_DuplicateUsesFromFile(t *testing.T) {
	dir := t.TempDir()
	main := filepath.Join(dir, "Main.dws")
	for name, source := range map[string]string{
		"Counter":  "unit Counter; interface const Count = 2; implementation end.",
		"Indirect": "unit Indirect; interface uses Internal; implementation uses Internal; end.",
		"Facade":   "unit Facade;\ninterface uses Counter, Counter;\nimplementation uses counter, Counter; end.",
		"Default":  "unit Default; interface const Marker = 42; implementation end.",
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".pas"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	assertDiagnostics(t, "uses Indirect;", main, []string{
		`Hint: Unit "Internal" already declared in interface section [line: 1, column: 61, file: Indirect]`,
	})
	assertDiagnostics(t, "uses Facade;", main, []string{
		`Hint: Unit "Counter" redeclared [line: 2, column: 25, file: Facade]`,
		`Hint: Unit "counter" already declared in interface section [line: 3, column: 21, file: Facade]`,
		`Hint: Unit "Counter" already declared in interface section [line: 3, column: 30, file: Facade]`,
	})
	assertDiagnostics(t, "uses Default; PrintLn(Default.Marker);", main, nil)
}
