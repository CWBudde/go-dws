package interp

import (
	"os"
	"testing"
)

func TestVariantStringParameter(t *testing.T) {
	t.Run("params_autocast", func(t *testing.T) {
		source, err := os.ReadFile("../../testdata/fixtures/SimpleScripts/params_autocast.pas")
		if err != nil {
			t.Fatal(err)
		}
		assertOutput(t, runQuickwinScript(t, string(source)), "10\n2\n2\n20\n2\n22\n3\n3\n3\n9\n3\n33\n")
	})
	t.Run("alias and const preserve caller", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `type TText = String;
procedure RepeatText(const s: TText);
begin
  PrintLn(s+s);
end;
var v: Variant := 12;
RepeatText(v);
PrintLn(v+v);
v := 2.5;
RepeatText(v);
PrintLn(v+v);`), "1212\n24\n2.52.5\n5\n")
	})
}
