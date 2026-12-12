package interp

import (
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
)

func TestAbbreviatedMethodImplementation(t *testing.T) {
	t.Run("virtual and inherited dispatch", func(t *testing.T) {
		path := filepath.Join(fixturesRoot, "SimpleScripts", "oop.pas")
		if result, detail := runFixtureTest(path, false, fixtureconfig.HintsLevel("SimpleScripts")); result != testResultPassed {
			t.Fatal(detail)
		}
	})
	t.Run("parameter names modes defaults and result", func(t *testing.T) {
		got := runQuickwinScript(t, `type TCounter = class
  function Bump(var count: Integer; delta: Integer = 2): Integer;
end;
function TCounter.Bump;
begin
  count += delta;
  Result := count;
end;
var c := TCounter.Create;
var n := 40;
PrintLn(c.Bump(n));
PrintLn(n);`)
		assertOutput(t, got, "42\n42\n")
	})
	t.Run("explicit empty list is a signature", func(t *testing.T) {
		assertCompileError(t, `type T = class procedure Run(i: Integer); end;
procedure T.Run(); begin end;`, "not declared")
	})
	t.Run("overload requires exact parameters", func(t *testing.T) {
		assertCompileError(t, `type T = class procedure Run(i: Integer); overload; end;
procedure T.Run; begin end;`, "There is no overloaded version")
	})
}
