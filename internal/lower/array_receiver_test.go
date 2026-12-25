package lower_test

import "testing"

func TestLower_ArrayReceiverLifetime(t *testing.T) {
	const prefix = `type Item=class
  n: Integer;
  destructor Destroy; override; begin PrintLn('drop') end;
end;
var a: array of Item;
function ClearA: Integer;
begin a:=[]; PrintLn('finish'); Result:=0 end;
function Fail: Integer;
begin a:=nil; PrintLn('raise'); raise Exception.Create('stop') end;
a.Add(new Item); a[0].n:=42;
`
	for _, tc := range []struct{ name, source, want string }{
		{"copy", `var b:=a.Copy(ClearA());
PrintLn(b[0].n); b.Clear; PrintLn('end');`, "finish\n42\ndrop\nend\n"},
		{"unwind", `try a.Copy(Fail()) except PrintLn('caught') end;
PrintLn('end');`, "raise\ndrop\ncaught\nend\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runUnitJS(t, checked(t, prefix+tc.source), tc.want, "")
		})
	}
}

func TestLower_NestedInlineArgumentUnwind(t *testing.T) {
	const source = `type Item=class destructor Destroy; override; begin PrintLn('drop') end; end;
type R=record obj:Item; end;
type A=array[1..2] of R;
var x:A;
function Fail:Integer;
begin
  x[1].obj:=nil;
  PrintLn('raise');
  raise Exception.Create('fail')
end;
procedure P(y:A; i:Integer); begin PrintLn('unexpected'); end;
x[1].obj:=new Item;
try P(x,Fail()) except PrintLn('caught') end;
PrintLn('end');`
	runUnitJS(t, checked(t, source), "raise\ndrop\ncaught\nend\n", "")
}
