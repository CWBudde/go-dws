package interp

import "testing"

func TestMetaclassHelperCalls(t *testing.T) {
	compileAndRunWithHelperTransfer(t, `
type T = class end;
type M = class of T;
type H = helper for M
   class function Echo(v: Integer): Integer; begin Result := v; end;
end;
type BaseHelper = helper for T
   class function Echo(v: Integer): Integer; begin Result := -v; end;
   class function Twice(v: Integer): Integer; begin Result := 2*v; end;
end;
var meta: M := T;
PrintLn(meta.Echo(2));
PrintLn(meta.Twice(3));
PrintLn(T.Create.Echo(4));
`, "metaclass_helper.dws", "2\n6\n-4\n")
}
