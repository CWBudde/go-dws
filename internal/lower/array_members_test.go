package lower_test

import "testing"

func TestLower_ArrayMembers(t *testing.T) {
	t.Run("stack of procedures", func(t *testing.T) { runRuntimeFixture(t, "stack_of_proc") })
	for _, tc := range []struct{ name, source, want string }{
		{"filter record", `type TRec = record x,y: Integer end;
var a: array of TRec;
a.SetLength(2); a[0].x:=3; a[0].y:=4; a[1].x:=6;
Print(a.Filter(lambda(e)
  Result := (e.x > 2) and (e.y > 1);
  if Result then Print(e.x.ToString + ',' + e.y.ToString);
end).Length);
Print(a.Filter(lambda(e) => Odd(e.x)).Filter(lambda(e) => not Odd(e.y)).Length);`, "3,411"},
		{"anonymous record", `var i := 3;
function GetPair: array[1..2] of Integer; begin Result := [4,5] end;
var r := record
  n := i * 2;
  pair := GetPair;
  property Value: Integer read n;
  function Text: String; begin Result := '[' + IntToStr(Value) + ']' end;
end;
var saved := r; r.n := 7; r.pair[1] := 9;
Print(r.Text, saved.Text, r.pair[1], saved.pair[1], saved.pair[2]);`, "[7][6]945"},
		{"anonymous field evaluation order", `var i := 1;
function Next: Integer; begin Result := i; Inc(i) end;
var r := record z := Next(); a := Next() end;
Print(r.z, r.a, i);`, "123"},
		{"procedure pop captured receiver", `type C = class
  procedure Run; begin Print(1) end;
  destructor Destroy; override; begin Print(2) end;
end;
var s: array of procedure;
var obj := new C; s.Push(obj.Run); obj := nil;
s.Pop(); Print(3);`, "123"},
	} {
		t.Run(tc.name, func(t *testing.T) { runUnitJS(t, checked(t, tc.source), tc.want, "") })
	}
}
