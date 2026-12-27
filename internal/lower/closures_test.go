package lower_test

import "testing"

func TestLower_TransitiveCaptures(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"sibling", `procedure P;
begin
  var n := 1;
  procedure Add; begin n += 1 end;
  procedure Relay; begin Add end;
  Relay; Print(n)
end;
P;`, "2"},
		{"shadowed parameter and var", `procedure P(var value: Integer);
begin
  var n := 1;
  procedure Add; begin n += 1; value += n end;
  procedure Relay(n: Integer); begin Add; Print(n) end;
  procedure Outer; begin Relay(7); Relay(8) end;
  Outer; Print(n)
end;
var x := 1; P(x); Print(x);`, "7836"},
		{"receiver", `type T = class
  n: Integer;
  procedure Run;
  begin
    procedure Add; begin n += 1 end;
    procedure Relay; begin Add; Print(n) end;
    Relay
  end;
end;
var obj := new T; obj.Run;`, "1"},
		{"boxed local", `type Fn = function: Integer;
function Counter: Fn;
begin
  var n := 1;
  procedure Add; begin n += 1 end;
  Result := lambda Add; Result := n; end;
end;
var f := Counter(); Print(f()); Print(f());`, "23"},
		{"escaping indirect local", `type Fn = function: Integer;
function Counter(n: Integer): Fn;
begin
  function Add: Integer; begin n += 1; Result := n end;
  function Relay: Integer; begin Result := Add() end;
  Result := lambda Result := Relay(); end;
end;
var f := Counter(1); var g := Counter(7); Print(f()); Print(g()); Print(f());`, "283"},
		{"lazy indirect local", `procedure Twice(lazy n: Integer); begin Print(n); Print(n) end;
procedure P;
begin
  var x := 3;
  function Add: Integer; begin x += 2; Result := x end;
  Twice(Add()); Print(x)
end;
P;`, "577"},
	} {
		t.Run(tc.name, func(t *testing.T) { runUnitJS(t, checked(t, tc.src), tc.want, "") })
	}
}

func TestLower_Callbacks(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"lambda", `var f:function(x:Integer):Integer; f:=lambda(a)=>a*2; Print(f(3)); f:=lambda(a)=>a+2; Print(f(3));`, "65"},
		{"pointer", `type Fn=function(x:Integer):Integer; function F(x:Integer):Integer;begin Result:=x+1;end; function Apply(op:Fn):Integer; begin Result:=op(3);end; Print(Apply(F)); Print(Apply(@F));`, "44"},
		{"captured", `type Fn=function:Integer; function Counter:Fn; begin var n:=1; Result:=lambda Inc(n); Result:=n; end; n:=7; end; var f:=Counter(); Print(f()); Print(f());`, "89"},
		{"nested", `procedure P(var value:Integer); begin var n:=1; procedure Add; begin n+=1; value+=n; end; Add; Add; end; var x:=1; P(x); Print(x);`, "6"},
		{"interface", `type I=interface procedure Run; end; type C=class(I) procedure Run; begin Print('ok'); end; end; var obj:I:=new C; var cb:procedure:=obj.Run; obj:=nil; cb();`, "ok"},
		{"callback var", `procedure Incr(var x:Integer); begin x+=1;end; var f:procedure(var y:Integer):=@Incr; var n:=4; f(n); Print(n);`, "5"},
		{"array", `var a:array of Integer:=[1,3,2]; var b:=a.Map(lambda (v)=>v+1); for var n in b do Print(n);`, "243"},
	} {
		t.Run(tc.name, func(t *testing.T) { runUnitJS(t, checked(t, tc.src), tc.want, "") })
	}
}
