package interp

import "testing"

func TestRoutineReferenceSlot(t *testing.T) {
	const prefix = `
type F = function: Integer;
function Get: Integer; begin Result := 1; end;
function Other: Integer; begin Result := 2; end;
procedure Change(var callback: F);
begin
 PrintLn(callback());
 callback := @Other;
 PrintLn(callback());
end;
`
	t.Run("temporary per argument", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, prefix+`
Change(@Get);
Change(@Get);
PrintLn(Get());`), "1\n2\n1\n2\n1\n")
	})
	t.Run("variable retains writes", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, prefix+`
var fptr: F := @Get;
Change(fptr);
PrintLn(fptr());`), "1\n2\n2\n")
	})
	t.Run("two separate temporary slots", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, prefix+`
procedure Pair(var left, right: F);
begin
 left := @Other;
 PrintLn(left());
 PrintLn(right());
end;
Pair(@Get, (@Get));`), "2\n1\n")
	})
	t.Run("incompatible reference", func(t *testing.T) {
		assertCompileError(t, prefix+`
function Wrong: String; begin Result:=''; end;
Change(@Wrong);`, "Argument 0 expects type")
	})
}
