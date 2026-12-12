package interp

import (
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
)

func TestDefaultConstructorReceiver(t *testing.T) {
	path := filepath.Join(fixturesRoot, "SimpleScripts", "default_parameters.pas")
	if result, detail := runFixtureTest(path, false, fixtureconfig.HintsLevel("SimpleScripts")); result != testResultPassed {
		t.Error(detail)
	}
	assertOutput(t, runQuickwinScript(t, `
type TBox = class
 Value: Integer;
 constructor Make(i: Integer = 42);
end;
constructor TBox.Make(i: Integer = 42);
begin
 PrintLn('make');
 Value := i;
end;
PrintLn(TBox.Make.Value);
PrintLn(TBox.Make(7).Value);`), "make\n42\nmake\n7\n")
}
