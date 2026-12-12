package interp

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
)

func TestArrayOfConstClassOperator(t *testing.T) {
	path := filepath.Join(fixturesRoot, "SimpleScripts", "class_operator3.pas")
	if result, detail := runFixtureTest(path, false, fixtureconfig.HintsLevel("SimpleScripts")); result != testResultPassed {
		t.Fatal(detail)
	}
}

func TestStringAppendRejectsIntegerArrayElement(t *testing.T) {
	// Bypass the analyzer to exercise the runtime's operand check directly.
	result := testEval(`var items := [12]; var s := ''; s += items[0];`)
	if !isError(result) || !strings.Contains(result.String(), "cannot add INTEGER to String") {
		t.Fatalf("expected a String += Integer type mismatch, got %v", result)
	}
}

func TestArrayOfConstTypedArgument(t *testing.T) {
	runScriptTestWithSemantic(t, `
procedure P(const a: array of const);
begin
  var s := '';
  s += a[0];
  PrintLn(s);
end;
var items := [12];
P(items);
PrintLn(items[0] + 1);
`, "12\n13")
}
