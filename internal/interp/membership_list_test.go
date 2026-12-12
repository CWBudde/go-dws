package interp

import "testing"

func TestMembershipList_NumericConditions(t *testing.T) {
	assertOutput(t, runQuickwinScript(t, `
var calls := 0;
function Next: Integer;
begin Inc(calls); Result := 3; end;
PrintLn(Next() in [2.5..3.5, Next()]);
PrintLn(calls);
PrintLn(1.5 in [1..2]);
PrintLn(2 in [2.0]);
PrintLn(4.0 in [2, 4]);
PrintLn(2.5 not in [1..2, 3.0]);
PrintLn(4 in []);
`), "True\n1\nTrue\nTrue\nTrue\nTrue\nFalse\n")
}

func TestMembershipList_MixedNumericCaseRange(t *testing.T) {
	assertOutput(t, runQuickwinScript(t, `
case 3 of 2.5..3.5: PrintLn('match'); end;
case 1.5 of 1..2: PrintLn('match'); end;
`), "match\nmatch\n")
}
