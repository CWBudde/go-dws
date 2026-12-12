package interp

import "testing"

func TestPointerVarArguments(t *testing.T) {
	assertOutput(t, runQuickwinScript(t, `
procedure Take(var x: Integer); begin Inc(x); end;
type P = procedure(var Target: Integer);
var cb: P := @Take;
var n := 3;
cb(n);
PrintLn(n);`), "4\n")
}
