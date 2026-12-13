package interp

import (
	"fmt"
	"testing"
)

func TestLazyCallback(t *testing.T) {
	for _, entry := range []string{"Take", "Relay"} {
		for _, tc := range []struct{ arg, want string }{
			{"Hello", "start\nhello\nhello\n"},
			{"@Hello", "start\nhello\nhello\n"},
			{"p", "start\nhello\nhello\n"},
			{"Supply", "start\nsupply\nhello\nsupply\nhello\n"},
			{"Supply()", "start\nsupply\nhello\nsupply\nhello\n"},
		} {
			t.Run(entry+"/"+tc.arg, func(t *testing.T) {
				source := fmt.Sprintf(`
type TProc = procedure;
procedure Hello; begin PrintLn('hello'); end;
function Supply: TProc; begin PrintLn('supply'); Result := Hello; end;
procedure Take(lazy action: TProc);
begin
 PrintLn('start');
 action;
 action();
end;
procedure Relay(lazy passed: TProc); begin Take(passed); end;
var p: TProc := Hello;
%s(%s);`, entry, tc.arg)
				assertOutput(t, runQuickwinScript(t, source), tc.want)
			})
		}
	}
}

func TestLazyCallbackWithArguments(t *testing.T) {
	assertOutput(t, runQuickwinScript(t, `
type Callback = function(x: Integer): Integer;
function DoubleIt(x: Integer): Integer; begin Result:=x*2; end;
procedure Take(lazy action: Callback); begin PrintLn(action(3)); end;
Take(DoubleIt);`), "6\n")
}

func TestLazyCallbackSupplierException(t *testing.T) {
	assertOutput(t, runQuickwinScript(t, `
type TProc = procedure;
function Fail: TProc; begin raise Exception.Create('supplier failed'); end;
procedure Take(lazy action: TProc);
begin
 try action(); except on E: Exception do PrintLn(E.Message); end;
end;
procedure Relay(lazy passed: TProc); begin Take(passed); end;
Relay(Fail());`), "supplier failed\n")
}

func TestLazyCallbackRebinding(t *testing.T) {
	assertOutput(t, runQuickwinScript(t, `
type TProc = procedure;
procedure First; begin PrintLn('first'); end;
procedure Second; begin PrintLn('second'); end;
var p: TProc := First;
procedure Take(lazy action: TProc);
begin
 action();
 p := Second;
 action();
end;
Take(p);`), "first\nsecond\n")
}

func TestLazyCallbackRejectsWrongSignature(t *testing.T) {
	assertCompileError(t, `type TProc = procedure;
procedure Take(lazy action: TProc); begin action(); end;
procedure Wrong(x: Integer); begin end;
Take(Wrong);`, "More arguments expected [line: 4, column: 6]")
}
