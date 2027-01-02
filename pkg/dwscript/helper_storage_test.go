package dwscript_test

import (
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestFunctionHelperStorage(t *testing.T) {
	const methods = `
procedure Change(var v:Integer; n:Integer=1); helper AddTo;
begin v:=v+n; end;
procedure Local(v:Integer; n:Integer); helper AddCopy;
begin v:=v+n; PrintLn(v); end;
`
	const source = `
var calls:=0;
function Index:Integer; begin Inc(calls); Result:=0; end;
var a:array [0..1] of Integer;
a[Index()].AddTo(7);
PrintLn(calls); PrintLn(a[0]);
var i:=3; i.AddTo(); i.AddCopy(2); PrintLn(i);
`
	for _, unit := range []bool{false, true} {
		e, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithCapabilities(dwscript.Capabilities{HostUnits: []string{"Helpers"}}))
		if err != nil {
			t.Fatal(err)
		}
		prefix := methods
		if unit {
			if err := e.RegisterUnit(dwscript.HostUnit{Name: "Helpers", Source: "unit Helpers;" + methods + "end.", Implicit: true}); err != nil {
				t.Fatal(err)
			}
			prefix = ""
		}
		r, err := e.Eval(prefix + source)
		if err != nil || r.Output != "1\n7\n6\n4\n" {
			t.Errorf("unit=%v: %+v, %v", unit, r, err)
		}
		if _, err := e.Compile(prefix + "(1+2).AddTo(3);"); err == nil {
			t.Errorf("unit=%v: accepted var helper on temporary", unit)
		}
	}
}

func TestFunctionHelperStorageAfterReturn(t *testing.T) {
	e, err := dwscript.New(dwscript.WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	r, err := e.Eval(`type P=procedure(d:Integer);
procedure Change(var v:Integer; d:Integer); helper Add;
begin v:=v+d; PrintLn(v); end;
function Make:P;
begin
   var v:=5;
   Result:=v.Add;
end;
var f:=Make();
f(7);
f(4);`)
	if err != nil || r.Output != "12\n16\n" {
		t.Fatalf("escaped receiver: %+v, %v", r, err)
	}
}
