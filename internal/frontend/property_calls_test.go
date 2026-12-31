package frontend

import (
	"strings"
	"testing"
)

func TestCompile_PropertyCallReads(t *testing.T) {
	const script = `type TBase = class
 function Get(i: Integer): Integer; begin Print('G'); Result := 10+i; end;
 property Prop[i: Integer]: Integer read Get reintroduce; default;
end;
type T = class(TBase)
 function Read: Integer;
end;
function T.Read: Integer;
begin Result := EXPR; end;
var Obj := new T;
Print(Obj.Read);`
	for _, tc := range []struct{ expr, want string }{
		{"Prop[3]", ""},
		{"Prop()[3]", `Hint: Property "Prop" reintroduced a method, you should remove empty brackets () [line: 9, column: 21]`},
		{"Self.Prop[3]", ""},
		{"inherited Prop[3]", ""},
		{"Prop[True]", `Syntax Error: Argument 0 expects type "Integer" instead of "Boolean" [line: 9, column: 21]`},
		{"Prop[1,2]", `Syntax Error: Too many arguments [line: 9, column: 21]`},
		{"Prop[3]()", `Syntax Error: Not a method [line: 9, column: 24]`},
	} {
		t.Run(tc.expr, func(t *testing.T) {
			checkPropertyDiagnostics(t, strings.Replace(script, "EXPR", tc.expr, 1), tc.want)
		})
	}
	const grid = `type TInts = array of Integer;
type T = class
 function Pair(i,j: Integer): Integer; begin Print('P'); Result := i*10+j; end;
 function Row(i: Integer): TInts; begin Print('R'); Result := [i+1, i+2]; end;
 property Grid[i,j: Integer]: Integer read Pair reintroduce; default;
 property Rows[i: Integer]: TInts read Row reintroduce;
end;
var Obj := new T;
function I: Integer; begin Print('I'); Result := 3; end;
function J: Integer; begin Print('J'); Result := 1; end;
`
	for _, tc := range []struct{ expr, want string }{
		{"Obj[I(),J()]", ""},
		{"Obj()[I(),J()]", "Syntax Error: Not a method [line: 11, column: 10]"},
		{"Obj.Grid[I(),J()]", ""},
		{"Obj.Rows[I()][J()]", ""},
		{"Obj.Rows[I(),J()]", "Syntax Error: Too many arguments [line: 11, column: 15]"},
		{"Obj.Grid[I()][J()]", `Syntax Error: More arguments expected [line: 11, column: 15]
Syntax Error: Array expected [line: 11, column: 20]`},
		{"Obj.Grid()[I()][J()]", `Hint: Property "Grid" reintroduced a method, you should remove empty brackets () [line: 11, column: 15]
Syntax Error: More arguments expected [line: 11, column: 16]
Syntax Error: Array expected [line: 11, column: 22]`},
	} {
		t.Run(tc.expr, func(t *testing.T) {
			checkPropertyDiagnostics(t, grid+"Print("+tc.expr+");", tc.want)
		})
	}
}
