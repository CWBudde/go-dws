package interp

import (
	"os"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestArrayAddSubclass(t *testing.T) {
	t.Run("inferred metaclass receiver", func(t *testing.T) {
		const path = "../../testdata/fixtures/ArrayPass/array_add_subclass"
		source, err := os.ReadFile(path + ".pas")
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(path + ".txt")
		if err != nil {
			t.Fatal(err)
		}
		if got := runHelperScript(t, string(source)); got != string(want) {
			t.Errorf("got %q, want %q", got, want)
		}
	})
	t.Run("assigned metaclass receiver", func(t *testing.T) {
		const source = `type TItem = class end;
type TRef = class of TItem;
var c : TRef;
c := TRef;
PrintLn(c.Create().ClassName);`
		if got := runHelperScript(t, source); got != "TItem\n" {
			t.Errorf("got %q, want TItem", got)
		}
	})
	t.Run("built-in metaclass receiver", func(t *testing.T) {
		const source = `var c := TClass; PrintLn(c.Create().ClassName);`
		if got := runHelperScript(t, source); got != "TObject\n" {
			t.Errorf("got %q, want TObject", got)
		}
	})
	t.Run("ordinary type still requires cast", func(t *testing.T) {
		result := frontend.Compile("var c := Integer;", "", semantic.HintsLevelNormal)
		if got := strings.Join(result.DiagnosticStrings(), "\n"); got != `Syntax Error: "(" expected [line: 1, column: 17]` {
			t.Errorf("unexpected diagnostics %q", got)
		}
	})
}
