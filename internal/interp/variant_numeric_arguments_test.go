package interp

import (
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
)

func TestVariantNumericArguments(t *testing.T) {
	t.Run("upstream", func(t *testing.T) {
		path := filepath.Join(fixturesRoot, "SimpleScripts", "variants_casts.pas")
		if result, detail := runFixtureTest(path, false, fixtureconfig.HintsLevel("SimpleScripts")); result != testResultPassed {
			t.Fatal(detail)
		}
	})
	t.Run("typed parameters leave original value intact", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `
procedure Show(f: Float);
begin PrintLn(FloatToStr(f)); end;
var v: Variant := ' -1,25 ';
Show(v);
PrintLn(v);
v := '3.5';
Show(v);`), "-1.25\n -1,25 \n3.5\n")
	})
	t.Run("null and false", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `
var v: Variant := Null;
PrintLn(IntToStr(v));
PrintLn(FloatToStr(v));
v := False;
PrintLn(IntToStr(v));`), "0\n0\n0\n")
	})
	t.Run("malformed numbers", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `
procedure Check(v: Variant);
begin
 try
  PrintLn(FloatToStr(v));
 except
  on E: Exception do PrintLn('invalid');
 end;
end;
Check('1,2,3');
Check('1.2,3');
Check('1,2.3');
Check('a,b');
Check('0x1,2p3');
Check('1_2,3');`), "invalid\ninvalid\ninvalid\ninvalid\ninvalid\ninvalid\n")
	})
}
