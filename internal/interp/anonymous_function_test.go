package interp

import "testing"

func TestAnonymousFunction(t *testing.T) {
	assertOutput(t, runQuickwinScript(t, `
var pf: function: Integer;
pf := function: Integer begin Result:=1; end;
PrintLn(pf());
pf := lambda => 2;
PrintLn(pf());
var pp: function(i: Integer): Integer;
pp := function(i: Integer): Integer begin Result:=i+i; end;
PrintLn(pp(3));
pp := lambda (i) => i+1;
PrintLn(pp(3));`), "1\n2\n6\n4\n")
}

func TestAnonymousFunctionEnclosingBlock(t *testing.T) {
	assertOutput(t, runQuickwinScript(t, `
var f: function: Integer;
procedure SetValue;
begin
 f := function: Integer begin Result:=7 end
end;
SetValue;
PrintLn(f());`), "7\n")
}

func TestAnonymousFunctionArrowResult(t *testing.T) {
	assertOutput(t, runQuickwinScript(t, `
type Callback = function: Integer;
var calls := 0;
function GetVal: Integer; begin Inc(calls); Result:=123 end;
var f: Callback;
f := lambda => GetVal;
PrintLn(calls);
PrintLn(f());
PrintLn(calls);
var makeCallback: function: Callback;
makeCallback := lambda => GetVal;
var g: Callback := makeCallback();
PrintLn(calls);
PrintLn(g());
PrintLn(calls);`), "0\n123\n1\n1\n123\n2\n")
}

func TestAnonymousFunctionLocalArrowResult(t *testing.T) {
	assertOutput(t, runQuickwinScript(t, `
var f: function: Integer;
procedure Proc;
begin
 function Test456: Integer;
 begin Result := 456; end;
 f := lambda => Test456;
 PrintLn(f());
end;
Proc;
PrintLn(f());`), "456\n456\n")
}

func TestAnonymousFunctionArray(t *testing.T) {
	assertOutput(t, runQuickwinScript(t, `
type TIntMapper = function(x: Integer): Integer;
procedure ApplyAll(const funcs: array of TIntMapper);
begin
 PrintLn(funcs[0](3));
 PrintLn(funcs[1](3));
end;
ApplyAll([
 function(x: Integer): Integer begin Result := x * 2; end,
 function(x: Integer): Integer begin Result := x + 1; end
]);`), "6\n4\n")
}
