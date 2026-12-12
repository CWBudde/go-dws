package frontend

import "testing"

func TestCompile_PointerVarArguments(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		want         []string
	}{
		{"pointer declaration owns parameter name", `const n = 3;
procedure Take(var x: Integer); begin Inc(x); end;
type P = procedure(var Target: Integer);
var cb: P := @Take;
cb(n);`, []string{`Syntax Error: Argument 0 (Target) cannot be passed as Var-parameter [line: 5, column: 4]`}},
		{"inferred signature", `procedure Take(var Data: Integer); begin Inc(Data); end;
var cb := @Take;
cb(1);`, []string{`Syntax Error: Argument 0 (Data) cannot be passed as Var-parameter [line: 3, column: 4]`}},
		{"read only binding", `procedure Call(cb: procedure(v: Integer; var MiXeD: Integer); const n: Integer);
begin
 cb(1, n);
end;`, []string{`Syntax Error: Argument 1 (MiXeD) cannot be passed as Var-parameter [line: 3, column: 8]`}},
		{"member pointer", `type P = procedure(var x, y: Integer);
type T = class Run: P; end;
var obj: T;
var n := 0;
obj.Run(n, 2);`, []string{`Syntax Error: Argument 1 (y) cannot be passed as Var-parameter [line: 5, column: 12]`}},
		{"incompatible type", `var cb: procedure(var n: Integer);
cb(True);`, []string{`Syntax Error: Argument 0 expects type "Integer" instead of "Boolean" [line: 2, column: 4]`}},
		{"temporary class", `type A = class end;
type B = class(A) end;
var cb: procedure(var item: A);
cb(B.Create);`, []string{`Syntax Error: Argument 0 expects type "A" instead of "B" [line: 4, column: 4]`, `Syntax Error: Argument 0 (item) cannot be passed as Var-parameter [line: 4, column: 4]`}},
		{"writable bindings", `var cb: procedure(var n: Integer);
var n := 1;
var a: array [0..1] of Integer;
cb(n);
cb(a[0]);`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) { assertDiagnostics(t, tc.source, "", tc.want) })
	}
}
