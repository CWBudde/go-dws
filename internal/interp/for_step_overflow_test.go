package interp

import (
	"os"
	"testing"
)

func TestForStepOverflow(t *testing.T) {
	const fixture = "../../testdata/fixtures/SimpleScripts/for_step_overflow"
	src, err := os.ReadFile(fixture + ".pas")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(fixture + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	assertOutput(t, runQuickwinScript(t, string(src)), string(want))
}

func TestIntegerExpressionBounds(t *testing.T) {
	assertOutput(t, runQuickwinScript(t, `
function Next: Integer;
begin
  PrintLn('unexpected evaluation');
  Result := 1;
end;
PrintLn(Low(Next()));
PrintLn(High(Next()));`), "-9223372036854775808\n9223372036854775807\n")
}
