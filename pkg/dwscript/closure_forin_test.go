package dwscript

import "testing"

func TestEngine_ClosureForEach(t *testing.T) {
	checkBindingLifetime(t, interfaceFixture+`
		type TCall=procedure;
		var saved:TCall;
		procedure Setup;
		begin
			var items:array of IInterface;
			items.Add(Make());
			items.Add(Make());
			for var item in items do begin
				if not Assigned(saved) then
					saved:=lambda begin PrintLn(Assigned(item));item:=nil end;
			end;
			items.Clear();
			PrintLn('held');
		end;
		Setup();
		saved();PrintLn('released');saved:=nil;
		PrintLn('done');`, "drop\nheld\nTrue\ndrop\nreleased\ndone\n")
}
