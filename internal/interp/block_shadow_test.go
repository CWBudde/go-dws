package interp

import (
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
)

func TestBlockShadowing(t *testing.T) {
	t.Run("constant controls successive branches", func(t *testing.T) {
		path := filepath.Join(fixturesRoot, "SimpleScripts", "ifthenelse_optimize3.pas")
		if result, detail := runFixtureTest(path, false, fixtureconfig.HintsLevel("SimpleScripts")); result != testResultPassed {
			t.Fatal(detail)
		}
	})
	t.Run("nested declarations and outer writes", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `var x := 10;
var total := 0;
begin
  var x := x + 1;
  begin
    var x := x + 1;
    total += x;
  end;
  PrintLn(x);
end;
PrintLn(x);
PrintLn(total);`), "11\n10\n12\n")
	})
}

func TestBlockShadowing_InterfaceEscapes(t *testing.T) {
	const declarations = `type IValue = interface
  procedure Show;
end;
type TItem = class(TObject, IValue)
  procedure Show; begin PrintLn('alive'); end;
  destructor Destroy; override; begin PrintLn('released'); end;
end;
`
	const check = `
saved.Show;
saved := nil;
PrintLn('done');`
	for _, tc := range []struct{ name, body string }{
		{"outer binding", `var saved: IValue;
begin
  var local: IValue;
  local := TItem.Create;
  saved := local;
end;`},
		{"function result", `function Make: IValue;
begin
  begin
    var local: IValue;
    local := TItem.Create;
    Result := (local);
  end;
end;
var saved: IValue;
saved := Make();`},
		{"early exit", `function Make: IValue;
begin
  begin
    var local: IValue;
    local := TItem.Create;
    Exit(local);
  end;
end;
var saved: IValue;
saved := Make();`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertOutput(t, runQuickwinScript(t, declarations+tc.body+check), "alive\nreleased\ndone\n")
		})
	}
}
