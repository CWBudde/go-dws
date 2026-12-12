package interp

import (
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
)

func TestImplicitBuiltinArgument(t *testing.T) {
	t.Run("exception stack", func(t *testing.T) {
		path := filepath.Join(fixturesRoot, "SimpleScripts", "exception_nested_call2.pas")
		if got, detail := runFixtureTest(path, false, fixtureconfig.HintsLevel("SimpleScripts")); got != testResultPassed {
			t.Fatal(detail)
		}
	})
	t.Run("called once", func(t *testing.T) {
		got := runQuickwinScript(t, `
var calls := 0;
function Fetch: String;
begin Inc(calls); Result := '17'; end;
PrintLn(StrToInt(Fetch));
PrintLn(calls);`)
		assertOutput(t, got, "17\n1\n")
	})
	t.Run("raising supplier skips later arguments", func(t *testing.T) {
		got := runQuickwinScript(t, `
function Fetch: String;
begin raise Exception.Create('stop'); end;
function Base: Integer;
begin PrintLn('unexpected'); Result := 10; end;
try
	PrintLn(StrToInt(Fetch, Base()));
except
	on E: Exception do PrintLn(E.Message);
end;`)
		assertOutput(t, got, "stop\n")
	})
	t.Run("address remains a reference", func(t *testing.T) {
		assertCompileError(t, `function Fetch: String; begin Result := '17'; end; PrintLn(StrToInt(@Fetch));`, "expects String as first argument")
	})
}
