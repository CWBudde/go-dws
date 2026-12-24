package interp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeCoverageFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, fixturesRoot, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func checkCoverageGate(t *testing.T, dir string, update bool, filter string, wantExit int, messages ...string) {
	t.Helper()
	output, code := runFixtureGate(t, dir, update, filter)
	if code != wantExit {
		t.Fatalf("gate exited %d, want %d:\n%s", code, wantExit, output)
	}
	for _, message := range messages {
		if !strings.Contains(output, message) {
			t.Errorf("missing %q in gate output:\n%s", message, output)
		}
	}
}

func TestFixtureCoverageRemovedCategory(t *testing.T) {
	dir := fixtureTestDir(t)
	writeCoverageFile(t, dir, "SimpleScripts/old.pas", "var x := 1;")
	writeCoverageFile(t, dir, "Algorithms/keep.pas", "var x := 1;")
	checkCoverageGate(t, dir, true, "", 0, "Category SimpleScripts: 1 passed")

	if err := os.RemoveAll(filepath.Join(dir, fixturesRoot, "SimpleScripts")); err != nil {
		t.Fatal(err)
	}
	checkCoverageGate(t, dir, false, "", 1, "missing category SimpleScripts", "just fixture-update")
	checkCoverageGate(t, dir, false, "^SimpleScripts$", 1, "missing category SimpleScripts")
	checkCoverageGate(t, dir, false, "^Algorithms$", 0, "Category Algorithms: 1 passed")
	checkCoverageGate(t, dir, true, "", 0)
	checkCoverageGate(t, dir, false, "", 0, "Category Algorithms: 1 passed")
}

func TestFixtureCoverageMissingSources(t *testing.T) {
	dir := fixtureTestDir(t)
	writeCoverageFile(t, dir, "AutoFormat/skip.pas", "")
	writeCoverageFile(t, dir, "AutoFormat/keep.pas", "")
	writeCoverageFile(t, dir, "SimpleScripts/fail.pas", "PrintLn('unexpected');")
	writeCoverageFile(t, dir, "SimpleScripts/keep.pas", "var x := 1;")
	writeCoverageFile(t, dir, "BuildScripts/driver.dws", "")
	writeCoverageFile(t, dir, "BuildScripts/unit.pas", "")
	checkCoverageGate(t, dir, true, "", 0,
		"Category SimpleScripts: 1 passed, 1 failed", "Category AutoFormat: 0 passed, 0 failed, 2 skipped")

	for _, name := range []string{"AutoFormat/skip.pas", "SimpleScripts/fail.pas", "BuildScripts/driver.dws"} {
		if err := os.Remove(filepath.Join(dir, fixturesRoot, name)); err != nil {
			t.Fatal(err)
		}
	}
	writeCoverageFile(t, dir, "SimpleScripts/other.pas", "PrintLn('also unexpected');")
	checkCoverageGate(t, dir, false, "", 1, "AutoFormat: missing sources [skip.pas]",
		"SimpleScripts: missing sources [fail.pas]", "BuildScripts: no eligible sources")
}

func TestFixtureCoverageBaselineKeys(t *testing.T) {
	for _, path := range []string{"baselines.json", "interpreter-passes.json", "interpreter-sources.json"} {
		t.Run(path, func(t *testing.T) {
			dir := fixtureTestDir(t)
			writeCoverageFile(t, dir, "AutoFormat/skip.pas", "")
			checkCoverageGate(t, dir, true, "", 0)
			writeCoverageFile(t, dir, path, "{}")
			checkCoverageGate(t, dir, false, "", 1, "AutoFormat: missing baseline key in "+path)
		})
	}
}

func TestFixtureCoverageUndiscoveredKeys(t *testing.T) {
	dir := fixtureTestDir(t)
	writeCoverageFile(t, dir, "baselines.json", `{"ZeroFloor":0}`)
	writeCoverageFile(t, dir, "interpreter-passes.json", `{"NoPasses":[]}`)
	writeCoverageFile(t, dir, "interpreter-sources.json", `{"Empty":["old.pas"]}`)
	if err := os.Mkdir(filepath.Join(dir, fixturesRoot, "Empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	checkCoverageGate(t, dir, false, "", 1,
		"missing category ZeroFloor", "missing category NoPasses", "Empty: no eligible sources")
}

func TestFixtureCoverageNewCategory(t *testing.T) {
	dir := fixtureTestDir(t)
	writeCoverageFile(t, dir, "Algorithms/keep.pas", "var x := 1;")
	checkCoverageGate(t, dir, true, "", 0)
	writeCoverageFile(t, dir, "Data/support.txt", "")
	writeCoverageFile(t, dir, "Data/nested.pas/unit.pas", "")
	writeCoverageFile(t, dir, "Algorithms/added.pas", "var x := 1;")
	checkCoverageGate(t, dir, false, "", 0, "Category Algorithms: 2 passed")

	writeCoverageFile(t, dir, "NewSuite/new.pas", "var x := 1;")
	checkCoverageGate(t, dir, false, "", 1, "new category NewSuite", "just fixture-update")
	checkCoverageGate(t, dir, true, "", 0)
	checkCoverageGate(t, dir, false, "", 0, "Category NewSuite: 1 passed")
}
