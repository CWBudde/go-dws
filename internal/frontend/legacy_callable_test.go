package frontend

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestCompile_LegacyCallableModifiers(t *testing.T) {
	t.Run("fixture", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "legacy_proc_of_object.pas"), "", fixtureExpectation(t, "legacy_proc_of_object.txt"))
	})
	const source = `type F = ReFeRenCe {gap}
 To function: Integer;
var p: procedure of {gap}
 object;
var f1: F;
var reference := 1;
PrintLn(reference);`
	t.Run("keyword anchors", func(t *testing.T) {
		assertDiagnostics(t, source, "", []string{
			"Hint: REFERENCE TO modifier is legacy and ignored [line: 2, column: 2]",
			"Hint: OF OBJECT modifier is legacy and ignored [line: 4, column: 2]",
		})
	})
	t.Run("pedantic only", func(t *testing.T) {
		if got := Compile(source, "", semantic.HintsLevelNormal).DiagnosticStrings(); len(got) != 0 {
			t.Fatal(got)
		}
	})
}
