package interp

import (
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
)

func TestClassSelf(t *testing.T) {
	t.Run("virtual calls and nil instance", func(t *testing.T) {
		path := filepath.Join(fixturesRoot, "SimpleScripts", "class_self.pas")
		if got, detail := runFixtureTest(path, false, fixtureconfig.HintsLevel("SimpleScripts")); got != testResultPassed {
			t.Fatal(detail)
		}
	})
	t.Run("inherited inline method sees dynamic class", func(t *testing.T) {
		got := runQuickwinScript(t, `type TBase = class
  class function Name: String;
  begin Result := Self.ClassName; end;
end;
type TDerived = class(TBase) end;
var x: TBase := TDerived.Create;
PrintLn(x.Name());
PrintLn(TDerived.Name());
PrintLn(TBase.Name());`)
		assertOutput(t, got, "TDerived\nTDerived\nTBase\n")
	})
	t.Run("static prototype has no receiver", func(t *testing.T) {
		assertCompileError(t, `type TBase = class
  class procedure P; static;
end;
class procedure TBase.P;
begin PrintLn(Self.ClassName); end;`, `Unknown name "Self"`)
	})
	t.Run("instance fields require an object", func(t *testing.T) {
		assertCompileError(t, `type TBase = class
  F: Integer;
  class procedure P;
  begin PrintLn(Self.F); end;
end;`, "Class method or constructor expected")
	})
}
