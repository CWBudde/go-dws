package interp

import "testing"

func TestBareRecordAndInterfaceCalls(t *testing.T) {
	t.Run("record default", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `
type R = record function ReadIt(x: Integer = 7): Integer; begin Result:=x; end; end;
var obj: R;
PrintLn(obj.ReadIt);
PrintLn(obj.ReadIt(3));`), "7\n3\n")
	})
	t.Run("bound interface method", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `
type Callback = function(x: Integer): Integer of object;
type I = interface function ReadIt(x: Integer): Integer; end;
type T = class(TObject,I)
 function ReadIt(x: Integer): Integer; begin Result:=x; end;
end;
var obj: I := T.Create;
var f: Callback := obj.ReadIt;
PrintLn(f(3));`), "3\n")
	})
}
