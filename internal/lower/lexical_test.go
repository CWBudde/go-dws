package lower_test

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
	"github.com/cwbudde/go-dws/internal/testutil/jsexec"
	"github.com/cwbudde/go-dws/internal/testutil/wasmexec"
)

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

func TestLower_BuiltinBeforeUserRoutine(t *testing.T) {
	const user = "function IntToStr(i: Integer): String; begin Result := 'user' end;\n"
	checkNativeOutputs(t, []equivalence.Case{
		{
			Name:   "call",
			Source: "PrintLn(IntToStr(1));\n" + user + "PrintLn(IntToStr(1));",
			Output: "1\nuser\n",
		},
		{
			Name:   "parameterless",
			Source: "PrintLn(Pi > 3); PrintLn(Now > 5);\nfunction Pi: Float; begin Result := 1 end;\nfunction Now: Float; begin Result := 2 end;\nPrintLn(Pi()); PrintLn(Now());",
			Output: "True\nTrue\n1\n2\n",
		},
		{
			Name: "reference",
			Source: `type TF = function(i: Integer): String;
procedure Use(f: TF); begin PrintLn(f(3)) end;
var f: TF := IntToStr;
Use(f); Use(IntToStr); Use(@IntToStr);
` + user + "Use(f); Use(IntToStr); Use(@IntToStr);",
			Output: "3\n3\n3\n3\nuser\nuser\n",
		},
	}, jsexec.DWScriptTarget(), wasmexec.Target())
}

// ReadRepeat closes the body's symbol table before it reads the condition.
func TestLower_RepeatConditionScope(t *testing.T) {
	checkNativeOutputs(t, []equivalence.Case{
		{
			Name: "shadowed variable",
			Source: `var n := 0; var stop := False;
repeat var stop := True; n += 1; if n > 5 then break; until stop;
PrintLn(n); PrintLn(stop);`,
			Output: "6\nFalse\n",
		},
		{
			Name: "single declaration",
			Source: `var stop := True;
repeat var stop := 5; until stop;
PrintLn(stop);`,
			Output: "True\n",
		},
	}, jsexec.DWScriptTarget(), wasmexec.Target())
}
