package lower_test

import "testing"

func TestLower_LexicalExecution(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"const record address", `type R=record Field:Integer; property Prop:Integer read Field write Field; end;
 procedure Update(const arg:R); begin arg.Prop:=arg.Prop+1; end;
 var a:R; a.Field:=2; Update(a); Print(a.Field);`, "3"},
		{"member position", `type T=class field:Integer; end; var x:T;
try x.field:=42; except on e:Exception do Print(e.Message); end;`, "Object not instantiated [line: 2, column: 7]"},
		{"bare callback position", `type T=procedure; var p:T;
try p; except on e:Exception do Print(e.Message); end;`, "Function pointer is nil [line: 2, column: 6]"},
		{"peek routine", `procedure PeekItem; begin var a:array of String;
try Print(a.Peek); except on e:Exception do Print(e.Message); end; end; PeekItem;`, "Upper bound exceeded! Index 0 in PeekItem [line: 2, column: 13]"},
		{"inner", `type Outer=class type Inner=class procedure Run; end; procedure Go; begin var obj:=new Inner; obj.Run; end; end; procedure Outer.Inner.Run; begin Print('inner'); end; type Inner=class end; Outer.Create.Go;`, "inner"},
		{"enum defaults", `type E=(first,second); type S=set of E; procedure Show(t:S=[first]);begin Print(Integer(t-[]));end; Show; Show(if False then [first] else []); Print(E(IntPower(1,1)) in [second]);`, "10True"},
		{"lexical defaults", `const K=2; procedure Show(n:Integer=K+1); begin Print(n); end; procedure Run; begin var K:=5; Show; end; Run;`, "3"},
		{"step", `var k:=2; for var i:=Low(Integer)+4 downto Low(Integer) step k do begin Print(i-Low(Integer)); k:=4; end;`, "420"},
		{"bad step", `var k:=0; try for var i:=1 to 5 step k do Print(i); except on e:Exception do Print(e.Message); end;`, "FOR loop STEP should be strictly positive: 0 [line: 1, column: 15]"},
		{"repeat", `var n:=1; repeat var prev:=n; n:=prev+1; until n>3; Print(n);`, "4"},
	} {
		t.Run(tc.name, func(t *testing.T) { runUnitJS(t, checked(t, tc.src), tc.want, "") })
	}
}
