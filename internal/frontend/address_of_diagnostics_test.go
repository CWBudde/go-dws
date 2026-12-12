package frontend

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestCompile_AddressOfDiagnostics(t *testing.T) {
	for _, name := range []string{"field_init1", "dyn_array3", "func_ptr6", "at_integer"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}

	t.Run("nested address operator stops at the second token", func(t *testing.T) {
		result := Compile("var p := @  @IntToStr; Missing;", "nested.pas", semantic.HintsLevelPedantic)
		if len(result.Diagnostics) != 1 || !result.Diagnostics[0].Stop || result.Diagnostics[0].Column != 13 {
			t.Fatalf("want a single stop at the second @, got %v", result.DiagnosticStrings())
		}
	})

	t.Run("routine values remain valid array elements", func(t *testing.T) {
		assertDiagnostics(t, `type TProc = procedure;
procedure Work; begin end;
var a: array of TProc;
var p: TProc := @Work;
a.Add(@Work);
a.Add(p);
a.Add(nil);`, "callbacks.pas", nil)
	})
}
