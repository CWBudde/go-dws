package interp

import (
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
)

func TestAmbiguousSignsFixture(t *testing.T) {
	path := filepath.Join(fixturesRoot, "SimpleScripts", "plus_plus_minus_minus.pas")
	if got, detail := runFixtureTest(path, false, fixtureconfig.HintsLevel("SimpleScripts")); got != testResultPassed {
		t.Fatal(detail)
	}
}

func TestAmbiguousSignsDoNotMutate(t *testing.T) {
	runScriptTestWithSemantic(t, `
		var j := 3;
		PrintLn(++j);
		PrintLn(--j);
		PrintLn(10++j * 2);
		PrintLn(10--j * 2);
		PrintLn(j);
		PrintLn(10 - -j);
		PrintLn(10 + -j);
	`, "3\n3\n16\n16\n3\n13\n7")
}
