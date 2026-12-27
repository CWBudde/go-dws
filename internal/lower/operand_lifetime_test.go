package lower_test

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/ir"
)

// Evaluating a later operand can release the last reference to an earlier
// one. The earlier operand must survive until the operation has used it.
func TestLower_OperandLifetime(t *testing.T) {
	const prefix = `type Item=class
  n:Integer;
  constructor Create(i:Integer); begin n:=i end;
  destructor Destroy; override; begin PrintLn('drop'+n.ToString) end;
  function Get(i:Integer):Integer; begin Result:=n+i end;
  procedure Put(i,v:Integer); begin PrintLn(n+i+v) end;
  procedure SetN(v:Integer); begin PrintLn(n); n:=v end;
  property P[i:Integer]:Integer read Get write Put; default;
  property V:Integer read n write SetN;
end;
type Items=array of Item;
type ItemHelper=helper for Item
  function Plus(i:Integer):Integer; begin Result:=Self.n+i end;
end;
`
	const object = `var x:=new Item(5);
function ClearX:Integer; begin x:=nil; Result:=1 end;
`
	const array = `var a:Items; a.Add(new Item(7));
function ClearA:Integer; begin a:=nil; Result:=0 end;
`
	for _, tc := range []struct{ name, source, want string }{
		{"array literal", object + `function Next:Item; begin x:=nil; Result:=new Item(6) end;
var b:Items:=[x,Next()]; PrintLn(b[0].n+b[1].n); b:=nil;`, "11\ndrop5\ndrop6\n"},
		{"array literal unwinds", object + `function Fail:Item; begin x:=nil; PrintLn('raise'); raise Exception.Create('stop') end;
try var b:Items:=[x,Fail()]; except PrintLn('caught') end;`, "raise\ndrop5\ncaught\n"},
		{"concatenation", array + `function Next:Items; begin a:=nil; Result:=[new Item(6)] end;
var b:=a+Next(); PrintLn(b[0].n+b[1].n); b:=nil;`, "13\ndrop7\ndrop6\n"},
		{"array index", array + `PrintLn(a[ClearA()].n);`, "7\ndrop7\n"},
		{"map index", `var m:array[Integer] of Item; m[1]:=new Item(8);
function ClearM:Integer; begin m:=nil; Result:=1 end;
PrintLn(m[ClearM()].n);`, "8\ndrop8\n"},
		{"for in", array + `a.Add(new Item(8)); for var o in a do begin a:=nil; PrintLn(o.n) end;`, "7\n8\ndrop7\ndrop8\n"},
		{"indexed property read", object + `PrintLn(x.P[ClearX()]);`, "6\ndrop5\n"},
		{"indexed property write", object + `x.P[1]:=ClearX();`, "7\ndrop5\n"},
		{"default property write", object + `x[ClearX()]:=2;`, "8\ndrop5\n"},
		{"property write", object + `x.V:=ClearX();`, "5\ndrop1\n"},
		{"helper receiver", object + `PrintLn(x.Plus(ClearX()));`, "6\ndrop5\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runUnitJS(t, checked(t, prefix+tc.source+"\nPrintLn('end');"), tc.want+"end\n", "")
		})
	}
}

// An operand of a string element assignment can replace the whole string.
func TestLower_StringIndexReassignment(t *testing.T) {
	const prefix = `var s:='abc';
function Change:Integer; begin s:='xyz'; Result:=2 end;
`
	for _, tc := range []struct{ name, source, want string }{
		{"index", `s[Change()]:='-'; PrintLn(s);`, "x-z\n"},
		{"value", `s[1]:=IntToStr(Change()); PrintLn(s);`, "2yz\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runUnitJS(t, checked(t, prefix+tc.source), tc.want, "")
		})
	}
}

// Operands that cannot run user code need no unwind handler.
func TestLower_InertOperandsAddNoRegions(t *testing.T) {
	const source = `type Box=class
  Data:array of Integer; Pos:Integer;
  function Peek:Integer; begin Result:=Data[Pos-1]+Data[Data[Pos]] end;
end;`
	m := verified(t, checked(t, source))
	for _, fn := range m.Functions {
		if fn.Name != "Box.Peek" {
			continue
		}
		// The callee retains only its receiver.
		if len(fn.Regions) != 1 {
			t.Fatalf("got %d regions, want 1\n%s", len(fn.Regions), ir.Dump(m))
		}
		return
	}
	t.Fatal("missing Box.Peek")
}

// A temporary belongs only to the path that created it. Its cleanup must
// not extend to sibling branches or to the code after a join.
func TestLower_ConditionalTemporaries(t *testing.T) {
	const prefix = `type Item=class
  n:Integer;
  constructor Create(i:Integer); begin n:=i end;
  destructor Destroy; override; begin PrintLn('drop'+n.ToString) end;
end;
function Make(i:Integer):Item; begin Result:=new Item(i) end;
`
	for _, tc := range []struct{ name, source, want string }{
		{"exit value", `function F(b:Boolean):Integer; begin
  if b then exit(Make(1).n);
  PrintLn('skip'); Result:=2
end;
PrintLn(F(True)); PrintLn(F(False));`, "drop1\n1\nskip\n2\n"},
		{"exit from loop and case", `function F(i:Integer):Integer; begin
  while True do case i of
    1: exit(Make(1).n);
    2: break;
  else exit(3) end;
  Result:=2
end;
PrintLn(F(1)); PrintLn(F(2)); PrintLn(F(3));`, "drop1\n1\n2\n3\n"},
		{"raise", `procedure P(b:Boolean); begin
  if b then raise Exception.Create(Make(1).ClassName);
  PrintLn('skip')
end;
P(False); try P(True); except on e:Exception do PrintLn(e.Message) end;`, "skip\ndrop1\nItem\n"},
		{"membership labels", `if 2 in [Make(1).n,Make(2).n,Make(3).n] then PrintLn('hit');`, "drop1\ndrop2\nhit\n"},
		{"case selector", `case Make(1).n of 1: PrintLn('one'); else PrintLn('other') end;`, "one\ndrop1\n"},
		{"contract message", `procedure P(i:Integer); require i>0 : Make(1).ClassName; begin PrintLn(i) end;
P(1); try P(0); except PrintLn('failed') end;`, "1\ndrop1\nfailed\n"},
		{"vector operand", `var a:array of Float:=[1.5];
a.Offset(Make(2).n); PrintLn(a[0]); a.Clear; a.Offset(Make(3).n);`, "drop2\n3.5\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runUnitJS(t, checked(t, prefix+tc.source+"\nPrintLn('end');"), tc.want+"end\n", "")
		})
	}
}
