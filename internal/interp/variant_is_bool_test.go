package interp

import (
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
)

func TestVariantIsBool(t *testing.T) {
	path := filepath.Join(fixturesRoot, "SimpleScripts", "variants_is_bool.pas")
	if result, detail := runFixtureTest(path, false, fixtureconfig.HintsLevel("SimpleScripts")); result != testResultPassed {
		t.Fatal(detail)
	}
}

func TestVariantFloatConcat(t *testing.T) {
	assertOutput(t, runQuickwinScript(t, `
var v: Variant := 1.5;
PrintLn('x' + v);
PrintLn(v + 'x');
PrintLn(v + 2);
PrintLn(v + 0.25);
`), "x1.5\n1.5x\n3.5\n1.75\n")
}
