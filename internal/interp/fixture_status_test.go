package interp

import (
	"os"
	"strings"
	"testing"
)

func TestWriteFixtureStatus_ScoredPassRates(t *testing.T) {
	t.Chdir(fixtureTestDir(t))
	outcomes := []categoryOutcome{
		{category: fixtureCategory{name: "SimpleScripts"}, total: 443, passed: 441, failed: 2},
		{category: fixtureCategory{name: "Other"}, total: 1353, passed: 1352, skipped: 1},
		{category: fixtureCategory{name: "Unscored"}, total: 10, skipped: 10},
	}
	if err := writeFixtureStatus(outcomes, 1793, 2, 11, 1806); err != nil {
		t.Fatal(err)
	}
	status, err := os.ReadFile(fixtureStatusPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"| SimpleScripts | 443 | 441 | 2 | 0 | 99.5% |",
		"| Other | 1353 | 1352 | 0 | 1 | 100% |",
		"| Unscored | 10 | 0 | 0 | 10 | N/A |",
		"| **Scored pass rate** | **99.9%** (1793/1795) |",
	} {
		if !strings.Contains(string(status), want) {
			t.Errorf("missing %q in status:\n%s", want, status)
		}
	}
}
