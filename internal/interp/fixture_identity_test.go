package interp

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFixturePassIdentity(t *testing.T) {
	for _, tt := range []struct {
		name      string
		results   map[string]testResult
		wantError string
	}{
		{"unchanged", map[string]testResult{"old.pas": testResultPassed, "new.pas": testResultFailed}, ""},
		{"gain only", map[string]testResult{"old.pas": testResultPassed, "new.pas": testResultPassed}, ""},
		{"swap", map[string]testResult{"old.pas": testResultFailed, "new.pas": testResultPassed},
			"REGRESSION in Scripts: lost passes [old.pas], new passes [new.pas]"},
		{"pass to skip", map[string]testResult{"old.pas": testResultSkipped},
			"REGRESSION in Scripts: lost passes [old.pas]"},
		{"rename", map[string]testResult{"Old.pas": testResultPassed},
			"REGRESSION in Scripts: lost passes [old.pas], new passes [Old.pas]"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			category := fixtureCategory{name: "Scripts"}
			results := make(map[string]fixtureResponse)
			for name, verdict := range tt.results {
				source := filepath.Join("Scripts", name)
				category.sourceFiles = append(category.sourceFiles, source)
				results[source] = fixtureResponse{Result: int(verdict)}
			}
			outcome := tallyCategory(category, results)
			err := outcome.checkPasses([]string{"old.pas"})
			if tt.wantError == "" && err != nil {
				t.Fatal(err)
			}
			if tt.wantError != "" && (err == nil || !strings.Contains(err.Error(), tt.wantError)) {
				t.Fatalf("got %v, want error containing %q", err, tt.wantError)
			}
		})
	}
}

func fixtureTestDir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "internal", "interp")
	for _, path := range []string{dir, filepath.Join(root, "testdata", "fixtures")} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func runFixtureGate(t *testing.T, dir string, update bool, filter string) (string, int) {
	t.Helper()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	pattern := "^TestDWScriptFixtures$"
	if filter != "" {
		pattern += "/" + filter
	}
	cmd := exec.CommandContext(t.Context(), binary, "-test.run="+pattern, "-test.v")
	cmd.Dir = dir
	mode := "0"
	if update {
		mode = "1"
	}
	cmd.Env = append(cmd.Environ(), fixtureUpdateEnv+"="+mode)
	output, err := cmd.CombinedOutput()
	if err != nil && cmd.ProcessState == nil {
		t.Fatal(err)
	}
	return string(output), cmd.ProcessState.ExitCode()
}

func TestFixturePassIdentityGate(t *testing.T) {
	dir := fixtureTestDir(t)
	category := filepath.Join(dir, fixturesRoot, "SimpleScripts")
	if err := os.Mkdir(category, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"old.pas", "new.pas"} {
		if err := os.WriteFile(filepath.Join(category, name), []byte("PrintLn('hello');"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// A missing expectation requires silence. Only the script with the .txt passes.
	old := filepath.Join(category, "old.txt")
	if err := os.WriteFile(old, []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	const score = "Category SimpleScripts: 1 passed, 1 failed, 0 skipped"
	if output, code := runFixtureGate(t, dir, true, ""); code != 0 || !strings.Contains(output, score) {
		t.Fatalf("baseline update exited %d:\n%s", code, output)
	}

	if err := os.Rename(old, filepath.Join(category, "new.txt")); err != nil {
		t.Fatal(err)
	}
	output, code := runFixtureGate(t, dir, false, "")
	const regression = "REGRESSION in SimpleScripts: lost passes [old.pas], new passes [new.pas]"
	if code != 1 || !strings.Contains(output, score) || !strings.Contains(output, regression) {
		t.Fatalf("expected the equal-count swap to fail and name both changes, exit %d:\n%s", code, output)
	}
}

func TestFixturePassIdentityUpdate(t *testing.T) {
	t.Chdir(fixtureTestDir(t))

	outcomes := []categoryOutcome{
		tallyCategory(fixtureCategory{name: "Empty"}, nil),
		tallyCategory(fixtureCategory{name: "BuildScripts", sourceFiles: []string{
			"BuildScripts/z.dws", "BuildScripts/b.dws", "BuildScripts/a.dws",
		}}, map[string]fixtureResponse{
			"BuildScripts/z.dws": {Result: int(testResultPassed)},
			"BuildScripts/b.dws": {Result: int(testResultSkipped)},
			"BuildScripts/a.dws": {Result: int(testResultPassed)},
		}),
	}
	if err := writeFixtureBaselines(outcomes); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		fixtureBaselinePath: "{\n  \"BuildScripts\": 2,\n  \"Empty\": 0\n}\n",
		fixturePassesPath: `{
  "BuildScripts": [
    "a.dws",
    "z.dws"
  ],
  "Empty": []
}
`,
		fixtureSourcesPath: `{
  "BuildScripts": [
    "a.dws",
    "b.dws",
    "z.dws"
  ],
  "Empty": []
}
`,
	} {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%s = %s, want %s", path, got, want)
		}
	}
}
