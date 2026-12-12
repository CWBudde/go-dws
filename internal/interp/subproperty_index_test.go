package interp

import (
	"os"
	"testing"
)

func TestIndexedSubpropertySetter(t *testing.T) {
	t.Run("nil subproperty named and default", func(t *testing.T) {
		const fixture = "../../testdata/fixtures/SimpleScripts/property_sub_default"
		source, err := os.ReadFile(fixture + ".pas")
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(fixture + ".txt")
		if err != nil {
			t.Fatal(err)
		}
		assertOutput(t, runQuickwinScript(t, string(source)), string(want))
	})

	t.Run("receiver once before index and value", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `
type TSub = class
   procedure Put(k, v: Integer);
   begin PrintLn(k + v); end;
   property Values[k: Integer]: Integer write Put; default;
end;
type TOuter = class
   function GetSub: TSub;
   begin PrintLn('receiver'); Result := new TSub; end;
   property Sub: TSub read GetSub;
end;
function Mark(i: Integer): Integer;
begin PrintLn(i); Result := i; end;
var data := new TOuter;
data.Sub[Mark(2)] := Mark(3);`), "receiver\n2\n3\n5\n")
	})

	t.Run("nonvirtual setter dereferences nil inside body", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `
type TSub = class
   N: Integer;
   procedure Put(k, v: Integer);
   begin PrintLn(Self = nil); PrintLn(N); end;
   property Values[k: Integer]: Integer write Put;
end;
var obj: TSub;
try obj.Values[1] := 2; except on E: Exception do PrintLn(Pos('Object not instantiated', E.Message)); end;`), "True\n1\n")
	})

	t.Run("virtual setter still requires instance", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `
type TSub = class
   procedure Put(k, v: Integer); virtual;
   begin PrintLn('unexpected'); end;
   property Values[k: Integer]: Integer write Put; default;
end;
var obj: TSub;
try obj[1] := 2; except on E: Exception do PrintLn(E.Message); end;`), "Object not instantiated [line: 8, column: 5]\n")
	})
}
