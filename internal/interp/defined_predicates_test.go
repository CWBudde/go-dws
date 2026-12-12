package interp

import (
	"os"
	"testing"
)

func TestDefinedPredicates(t *testing.T) {
	t.Run("final symbols and runtime values", func(t *testing.T) {
		const fixture = "../../testdata/fixtures/SimpleScripts/defined"
		src, err := os.ReadFile(fixture + ".pas")
		if err != nil {
			t.Fatal(err)
		}
		assertOutput(t, runQuickwinScript(t, string(src)), "BETA 1\nAlpha not defined\nAlpha defined\nBETA 2\nBETA 3\nBETA 4\nAlpha not defined\nFalseTrueFalse\n")
	})
	t.Run("defined tests unassigned only", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `var v: Variant;
PrintLn(Defined(v));
v := Null;
PrintLn(Defined(v));
v := 0;
PrintLn(Defined(v));
VarClear(v);
PrintLn(Defined(v));
PrintLn(Defined(''));`), "False\nTrue\nTrue\nFalse\nTrue\n")
	})
	t.Run("dynamic names use final defines", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `var sym := 'late';
PrintLn(ConditionalDefined(sym));
{$define LATE}
sym := 'gone';
{$define GONE}
PrintLn(ConditionalDefined(sym));
{$undef GONE}
PrintLn(ConditionalDefined('dwscript'));`), "True\nFalse\nTrue\n")
	})
}
