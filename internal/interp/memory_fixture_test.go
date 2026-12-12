package interp

import (
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
)

func TestMemoryFixtureHost(t *testing.T) {
	for _, name := range []string{"external", "external_selfref", "external_cycle", "external_bidicycle", "external_constructor_exception", "external_constructor_exception2"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(fixturesRoot, "Memory", name+".pas")
			if got, detail := runFixtureTest(path, false, fixtureconfig.HintsLevel("Memory")); got != testResultPassed {
				t.Fatal(detail)
			}
		})
	}
}

func TestTryLocalScope(t *testing.T) {
	got := runQuickwinScript(t, `
 var n := 5;
 try var n := 1; finally PrintLn(n); end;
 try var n := 2; except PrintLn('unexpected'); end;
 PrintLn(n);`)
	if got != "5\n5\n" {
		t.Fatalf("outer value after shadowing: %q", got)
	}
}
