package bytecode

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil/backendcheck"
	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
)

func TestRegisterWritableArguments(t *testing.T) {
	backendcheck.CheckCases(t, Target(), equivalence.WritableArguments())
}

func TestRegisterRoutines(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{"defaults", `function Add(x:Integer; y:Integer=2):Integer; overload; begin Result:=x+y end;
 function Add(x:String):String; overload; begin Result:=x+'!' end;
 function Answer:Integer;
 begin
  function Forty:Integer; begin Result:=40 end;
  Result:=Add(Forty())
 end;
 PrintLn(Answer); PrintLn(Add('ok'));`, "42\nok!\n"},
		{"nested", `procedure P(var n:Integer);
 begin
  procedure IncN; begin Inc(n) end;
  procedure Relay; begin IncN end;
  Relay
 end;
 var n:=41; P(n); PrintLn(n);`, "42\n"},
		{"escaping", `type Fn = function: Integer;
 function Counter(n: Integer): Fn;
 begin
  function Add: Integer; begin n += 1; Result := n end;
  function Relay: Integer; begin Result := Add() end;
  Result := lambda Result := Relay(); end;
 end;
 var f := Counter(1); var g := Counter(7); Print(f()); Print(g()); Print(f());`, "283"},
		{"recursion", `function Fact(n:Integer):Integer;
 begin if n<=1 then exit(1); Result:=n*Fact(n-1) end;
 PrintLn(Fact(5));`, "120\n"},
		{"assigned", `type F=function:Integer; var cb:F; PrintLn(Assigned(cb)); cb:=lambda => 42; PrintLn(Assigned(cb)); PrintLn(cb());`, "False\nTrue\n42\n"},
		{"reference", `procedure IncN(var n:Integer); begin Inc(n) end;
 var fn:procedure(var x:Integer):=@IncN; var n:=41; fn(n); PrintLn(n);`, "42\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := compileSource(t, tc.source)
			for range 2 {
				checkOutput(t, p, tc.want)
			}
		})
	}
}

func TestRegisterRecursionLimit(t *testing.T) {
	p := compileSource(t, "procedure P(n:Integer); begin Print(n); if n<4 then P(n+1); end; P(1);")
	var out strings.Builder
	failure, err := p.Execute(t.Context(), Options{MaxRecursionDepth: 3, Output: &out})
	if err != nil || failure == nil || failure.Message != "Maximal recursion exceeded (3)" || out.String() != "123" {
		t.Fatalf("got %q, %+v, %v", out.String(), failure, err)
	}
	out.Reset()
	failure, err = p.Execute(t.Context(), Options{MaxRecursionDepth: 4, Output: &out})
	if err != nil || failure != nil || out.String() != "1234" {
		t.Fatalf("got %q, %+v, %v", out.String(), failure, err)
	}
}
