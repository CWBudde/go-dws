package dwscript

import (
	"errors"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
)

func TestPropertyCallReads(t *testing.T) {
	checkBothModesCases(t, equivalence.PropertyCallReads())
}

func TestPropertyCallDirectives(t *testing.T) {
	checkBothModesCases(t, equivalence.PropertyCallDirectives())
}

func TestPropertyCallWrites(t *testing.T) {
	checkBothModesCases(t, equivalence.PropertyCallWrites())
}

func TestPropertyCallCompounds(t *testing.T) {
	for _, tc := range equivalence.PropertyCallCompounds() {
		t.Run(tc.Name, func(t *testing.T) { runPropertyIndexProgram(t, tc.Source, tc.Output, true) })
	}
}

func TestPropertyCallVisibility(t *testing.T) {
	checkBothModesCases(t, equivalence.PropertyCallVisibility())
}

// The same acceptance cases drive checked execution and the compiled
// backends. Skipping checks must preserve grouping, effects and identity.
func TestUncheckedPropertyForms(t *testing.T) {
	checkBothModesCases(t, equivalence.PropertyCases(), WithTypeCheck(false))
	for _, tc := range equivalence.PropertyCompounds() {
		t.Run(tc.Name, func(t *testing.T) { runPropertyIndexProgram(t, tc.Source, tc.Output, false) })
	}
}

func TestUncheckedPropertyErrors(t *testing.T) {
	const record = `type T = record
 function Fetch(var i: Integer): Integer; begin Print('G'); Inc(i); Result := i; end;
 property P[var slot: Integer]: Integer read Fetch; default;
end;
var r: T; var x := 3;
function V: Integer; begin Print('V'); Result:=9; end;
`
	const object = `type T = class
 function Get(i: Integer): Integer; begin Print('G'); Result := i; end;
 function Value: Integer; begin Print('V'); Result:=2; end;
 procedure SetIt(i,v: Integer); begin Print('S'); end;
 property P[i: Integer]: Integer read Get reintroduce;
 property Plain: Integer read Value;
 property WriteOnly[i: Integer]: Integer write SetIt reintroduce;
end;
var obj := new T;
function V: Integer; begin Print('V'); Result:=9; end;
`
	const hidden = `type T=class
 function Get(i:Integer):Integer; begin Print('G'); Result:=i; end;
 procedure Put(i,v:Integer); begin Print('S'); end;
 private property P[i:Integer]:Integer read Get write Put reintroduce; default;
end;
var obj:=new T;
function V:Integer; begin Print('V'); Result:=9; end;
`
	for _, tc := range []struct{ name, source, output, message string }{
		{"record-arity", record + "Print(r.P[x, V()]);", "", "expects 1 index argument(s), got 2"},
		{"record-reference", record + "Print(r.P[3]);", "", "var parameter requires a variable"},
		{"record-setter-reference", `type T=record
 procedure SetX(i:Integer; var v:Integer); begin Inc(v); Print(v); end;
 property P[i:Integer]:Integer write SetX;
end; var r:T; var x:=1; r.P[2]:=3;`, "", "var parameter requires a variable"},
		{"record-read-only", record + "r[x] := V();", "", "read-only property"},
		{"record-method", `type T = record property P[i: Integer]: Integer read Missing; end; var r: T; Print(r.P[3]);`, "", "getter method 'Missing' not found"},
		{"record-cycle", `type T = record property P[i: Integer]: Integer read Q; property Q[j: Integer]: Integer read P; end; var r: T; Print(r.P[3]);`, "", "circular property reference"},
		{"private", hidden + "Print(obj.P[V()]);", "", "is not visible"},
		{"private-default", hidden + "Print(obj[V()]);", "", "is not visible"},
		{"private-write", hidden + "obj.P[V()]:=V();", "", "is not visible"},
		{"private-default-write", hidden + "obj[V()]:=V();", "", "is not visible"},
		{"metaclass-read", object + "Print(T.P()[V()]);", "", "instance required"},
		{"metaclass-write", object + "T.WriteOnly[V()]:=V();", "", "instance required"},
		{"class-arity", object + "Print(obj.P()[V(), V()]);", "", "wrong number of arguments"},
		{"class-missing-index", object + "Print(obj.P());", "", "requires index arguments"},
		{"class-read-only", object + "obj.P()[1] := V();", "", "read-only property"},
		{"class-write-only", object + "Print(obj.WriteOnly()[1]);", "", "is write-only"},
		{"class-plain-call", object + "Print(obj.Plain());", "", "Not a method"},
		{"callback-nonempty", `type TFunc = function(n: Integer): Integer;
function Double(n: Integer): Integer; begin Print('C'); Result := n*2; end;
type T = class
 function Get: TFunc; begin Print('G'); Result := @Double; end;
 property Prop: TFunc read Get reintroduce;
 property Plain: TFunc read Get;
end;
var Obj := new T;
function I: Integer; begin Print('I'); Result := 3; end;
Print(Obj.Prop(I()));`, "", "takes no call arguments"},
		{"class-method", `type T = class property P[i: Integer]: Integer read Missing reintroduce; end; var o:=new T; Print(o.P()[3]);`, "", "getter method 'Missing' not found"},
		{"class-directive", `function Side: Integer; begin Print('X'); Result := 1; end;
 type T=class function Get(n:Integer):Integer; begin Print('G'); Result:=n;end;
 property P: Integer index Side() read Get; end; var o:=new T; Print(o.P);`, "", "unsupported index directive"},
		{"callback-after-failure", `type T=class function Get(i: Integer): Integer; begin Print('G'); Result:=i; end;
 property P[i: Integer]: Integer read Get reintroduce; end; var obj:=new T; Print(obj.P()[2]());`, "G", "expression is not callable"},
		{"record-missing-get", `type T=record property P[i:Integer]:Integer read Missing; end; var r:T; function V:Integer; begin Print('V'); Result:=9; end; Print(r.P[V()]);`, "", "getter method 'Missing' not found"},
		{"record-missing-put", `type T=record property P[i:Integer]:Integer write Missing; end; var r:T; function V:Integer; begin Print('V'); Result:=9; end; r.P[V()]:=V();`, "", "setter method 'Missing' not found"},
		{"record-bad-writer", `type T=record procedure SetIt(a,b,c:Integer); begin Print('S'); end; property P[i:Integer]:Integer write SetIt; end; var r:T; function V:Integer; begin Print('V'); Result:=9; end; r.P[V()]:=V();`, "", "incompatible parameters"},
		{"record-private", `type T=record function Get(i:Integer):Integer; begin Print('G'); Result:=i; end; private property P[i:Integer]:Integer read Get; end; var r:T; Print(r.P[3]);`, "", "is not visible"},
		{"record-bad-mode", `type T=record function Fetch(v:Integer):Integer; begin Print('G'); Inc(v); Result:=v; end; property P[var j:Integer]:Integer read Fetch; end; var r:T;var x:=3; Print(r.P[x]); Print(x);`, "", "incompatible parameters"},
		{"class-missing-put", `type T=class property P[i:Integer]:Integer write Missing; end; var r:=new T; function V:Integer; begin Print('V'); Result:=9; end; r.P[V()]:=V();`, "", "setter method 'Missing' not found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, compat := range []bool{false, true} {
				engine, err := New(WithTypeCheck(false), WithOutput(nil), WithDWScriptCompatibility(compat))
				if err != nil {
					t.Fatal(err)
				}
				program, err := engine.Compile(tc.source)
				if err != nil {
					t.Fatalf("compile with compatibility=%t: %v", compat, err)
				}
				for run := 1; run <= 2; run++ {
					res, err := engine.Run(program)
					var failure *RuntimeError
					if !errors.As(err, &failure) || !strings.Contains(failure.Message, tc.message) ||
						!strings.Contains(failure.Message, "[line: ") || strings.Contains(failure.Message, "panic") ||
						res == nil || res.Success || res.Output != tc.output {
						t.Fatalf("compatibility=%t run %d returned %+v, %v, want runtime error containing %q and output %q", compat, run, res, err, tc.message, tc.output)
					}
				}
			}
		})
	}
}
