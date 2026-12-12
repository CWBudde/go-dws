package interp

import (
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
)

func TestVarSectionEvent(t *testing.T) {
	for _, name := range []string{"func_ptr_property", "program", "programDot", "variable_initialization2"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(fixturesRoot, "SimpleScripts", name+".pas")
			if result, detail := runFixtureTest(path, false, fixtureconfig.HintsLevel("SimpleScripts")); result != testResultPassed {
				t.Fatal(detail)
			}
		})
	}
}

func TestVarSectionBoundaryInBlock(t *testing.T) {
	assertOutput(t, runQuickwinScript(t, "var n := 1; begin var\n x: Integer;\n n := 7; end; PrintLn(n);"), "7\n")
}
