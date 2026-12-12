package interp

import "testing"

func TestConstructorReceivers(t *testing.T) {
	tests := []struct{ name, source, want string }{
		{"existing receiver", `type T = class
    N : Integer;
    constructor Init(v: Integer); begin N := v end;
end;
var o := T.Init(1);
var again := o.Init(2);
PrintLn(again = o);
PrintLn(o.N);`, "True\n2\n"},
		{"virtual constructor", `type A = class
    N : Integer;
    constructor Init; virtual;
end;
type B = class(A)
    constructor Init; override;
end;
constructor A.Init; begin N := 1 end;
constructor B.Init; begin N := 2 end;
var o : A := B.Init;
o.N := 0;
var again := o.Init;
PrintLn(again.N);`, "2\n"},
		{"cast class method captures receiver once", `type A = class
    class procedure Ping; begin PrintLn('ok') end;
end;
function Factory : TObject; begin PrintLn('once'); Result := A.Create end;
A(Factory()).Ping;`, "once\nok\n"},
		{"class references preserve identity", `type A = class end;
type B = class(A) end;
procedure Test(p : array of class of A);
begin
    for var c in p do PrintLn(c.ClassName);
end;
Test([A, B]);`, "A\nB\n"},
		{"nil metaclass array element", `procedure Test(p : array of TClass);
begin PrintLn(p[0]=nil) end;
Test([nil]);`, "True\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := runHelperScript(t, tt.source); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
