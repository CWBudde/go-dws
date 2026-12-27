package lower_test

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/encoding"
	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/lower"
)

// TestExecutionCorpus exercises the same inputs and frontend as the interpreter.
// A frontend rejection (including an expected BuildScripts diagnostic) is not
// a lowering failure. Once accepted, a source must continue to produce valid IR.
func TestExecutionCorpus(t *testing.T) {
	const root = "../../testdata/fixtures"
	data, err := os.ReadFile(filepath.Join(root, "interpreter-sources.json"))
	if err != nil {
		t.Fatal(err)
	}
	var suites map[string][]string
	if err := json.Unmarshal(data, &suites); err != nil {
		t.Fatal(err)
	}
	verified := map[string]bool{}
	gaps := map[string]int{}
	var diagnostics, unsupported int
	for _, suite := range slices.Sorted(maps.Keys(suites)) {
		if fixtureconfig.CompileOnly(suite) {
			continue
		}
		count := 0
		for _, name := range suites[suite] {
			path := filepath.Join(root, suite, name)
			key := suite + "/" + name
			outcome := lowerFixture(t, suite, path)
			switch outcome {
			case "verified":
				verified[key] = true
				count++
			case "frontend":
				diagnostics++
			case "unscored":
				continue
			default:
				unsupported++
				gaps[outcome]++
				if os.Getenv("DWS_LIST_NOT_LOWERED") == "1" {
					t.Logf("%s: %s", key, outcome)
				}
			}
		}
		t.Logf("%s: %d verified", suite, count)
	}
	t.Logf("Execution corpus: %d verified, %d unsupported, %d frontend diagnostics", len(verified), unsupported, diagnostics)
	for _, kind := range slices.Sorted(maps.Keys(gaps)) {
		t.Logf("%s: %d", kind, gaps[kind])
	}
	checkLoweredNames(t, verified)
}

func lowerFixture(t *testing.T, suite, path string) string {
	t.Helper()
	expectation := strings.TrimSuffix(path, filepath.Ext(path)) + ".txt"
	_, scored, err := fixtureconfig.ReadExpected(suite, expectation)
	if err != nil {
		t.Fatal(err)
	}
	if !scored {
		return "unscored"
	}
	source, err := encoding.DecodeFile(path)
	if err != nil {
		t.Fatal(err)
	}
	result := fixtureconfig.AnalyzeSource(path, source, false, fixtureconfig.HintsLevel(suite))
	if result.HasFatalDiagnostics() || !result.SemanticSuccessful {
		return "frontend"
	}
	m, err := lower.Lower(result)
	if err == nil {
		if err := ir.Verify(m); err != nil {
			t.Fatalf("%s: invalid lowered IR: %v", path, err)
		}
		return "verified"
	}
	var gap *lower.UnsupportedError
	if m != nil || !errors.As(err, &gap) || gap.Construct == "" {
		t.Fatalf("%s: expected a specific unsupported construct and no module, got %v, %v", path, m, err)
	}
	return gap.Construct
}

func checkLoweredNames(t *testing.T, verified map[string]bool) {
	t.Helper()
	data, err := os.ReadFile("testdata/lowered.txt")
	if err != nil {
		t.Fatal(err)
	}
	names := strings.Split(strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n")), "\n")
	if names[0] == "" || !slices.IsSorted(names) {
		t.Fatal("expected sorted list of verified programs")
	}
	for _, name := range names {
		if !verified[name] {
			t.Errorf("missing or duplicate verified fixture %s", name)
		}
		delete(verified, name)
	}
	for _, name := range slices.Sorted(maps.Keys(verified)) {
		t.Logf("newly lowered: %s", name)
	}
}
