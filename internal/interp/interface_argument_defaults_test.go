package interp

import (
	"fmt"
	"testing"
)

func TestInterfaceArgumentDefaults(t *testing.T) {
	const decl = `
const D = 7;
type IBase = interface
 function ReadIt(x: Integer = D): Integer;
end;
type IChild = interface(IBase) end;
type T = class(TObject,%[1]s)
 function ReadIt(x: Integer): Integer;
 begin Result := x; end;
end;
var obj: %[1]s := T.Create;
procedure Check;
const D = 42;
begin
 PrintLn(obj.ReadIt());
 PrintLn(obj.ReadIt(9));
 PrintLn(obj.ReadIt);
 PrintLn(D);
end;
Check;`
	for _, receiver := range []string{"IBase", "IChild"} {
		t.Run(receiver, func(t *testing.T) {
			assertOutput(t, runQuickwinScript(t, fmt.Sprintf(decl, receiver)), "7\n9\n7\n42\n")
		})
	}
	t.Run("interface determines defaults", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `
type I = interface
 function ReadIt(x: Integer = 7): Integer;
end;
type T = class(TObject,I)
 function ReadIt(x: Integer = 8): Integer;
 begin Result:=x; end;
end;
var obj := T.Create;
var item: I := obj;
PrintLn(item.ReadIt());
PrintLn(obj.ReadIt());`), "7\n8\n")
	})
	t.Run("evaluate receiver and supplied arguments once", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `
type I = interface function Sum(x: Integer; y: Integer = 7): Integer; end;
type T = class(TObject,I)
 function Sum(x,y: Integer): Integer; begin Result:=x+y; end;
end;
function Receiver: I; begin PrintLn('receiver'); Result:=T.Create; end;
function Next: Integer; begin PrintLn('next'); Result:=2; end;
PrintLn(Receiver().Sum(Next()));`), "receiver\nnext\n9\n")
	})
	t.Run("omitted default after reference", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `
type I = interface procedure Add(var x: Integer; delta: Integer = 7); end;
type T = class(TObject,I)
 procedure Add(var x: Integer; delta: Integer); begin Inc(x,delta); end;
end;
var obj: I := T.Create;
var n := 2;
obj.Add(n);
PrintLn(n);`), "9\n")
	})
	t.Run("nonconstant default", func(t *testing.T) {
		assertCompileError(t, `var n:=1; type I = interface procedure Run(x: Integer = n); end;`, "Constant expression expected")
	})
	t.Run("missing required argument", func(t *testing.T) {
		assertCompileError(t, `type I = interface procedure Run(x: Integer; y: Integer = 7); end;
var obj: I; obj.Run();`, "More arguments expected")
	})
}
