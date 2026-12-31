package dwscript

import "testing"

func TestCallbackNil(t *testing.T) {
	const get = `type T = function: TObject;
var calls := 0;
function Get: TObject; begin Inc(calls); Result := nil; end;
`
	for _, tt := range []struct{ name, source, want string }{
		{"procedure control", `type T = procedure; var calls := 0;
procedure P; begin Inc(calls); end;
var f: T; Print(Assigned(f));
f := @P; Print(Assigned(f)); Print(calls); f(); Print(calls);
f := nil; Print(Assigned(f));`, "FalseTrue01False"},
		{"one invocation", get + `var f: T := @Get;
Print(Assigned(f)); Print(calls); Print(((f)) = (nil)); Print(calls);
Print(f <> nil); Print(calls); Print(f() = nil); Print(calls);
f := nil; Print(Assigned(f));`, "True0True1False2True3False"},
		{"field and element", get + `type R = record Fetch: T; end;
var data: R; data.Fetch := @Get;
var a: array of T := [@Get];
Print(data.Fetch = nil); Print(calls); Print(a[0] <> nil); Print(calls);`, "True1False2"},
		{"bound method", `type T = function: TObject of object;
type A = class calls: Integer; function Get: TObject; end;
function A.Get: TObject; begin Inc(calls); Result := Self end;
var o := A.Create; var f: T := @o.Get;
Print(Assigned(f)); Print(o.calls); Print(f = nil); Print(o.calls);
Print(f <> nil); Print(o.calls); Print(f() = nil); Print(o.calls);
f := nil; Print(Assigned(f));`, "True0False1True2False3False"},
		{"unassigned", `var f: function: TObject;
try Print(f = nil); except on E: Exception do Print(E.Message); end;
try Print(f() <> nil); except on E: Exception do Print(E.Message); end;`,
			"Function pointer is nil [line: 2, column: 13]Function pointer is nil [line: 3, column: 12]"},
		{"array control", `var a: array of Integer := [42];
Print(nil = a); Print(a <> nil); a.SetLength(0);
Print(a = nil); Print(nil <> a);`, "FalseTrueTrueFalse"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			checkBothModesOutput(t, tt.source, tt.want)
		})
	}
}
