package lower_test

import "testing"

func TestLower_LazyArguments(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"read per use", `procedure Twice(lazy n:Integer); begin Print(n); Print(n); end; procedure Go; begin var i:=2; Twice(Inc(i)); Print(i); end; Go;`, "344"},
		{"forward", `procedure Loop(n:Integer; lazy s:Integer); begin if n>0 then begin Print(s); Loop(n-1,s); end; end; var x:=1; Loop(3,Inc(x));`, "234"},
		{"skip", `procedure Test(cond:Boolean; lazy n:Integer); begin if cond then Print(n); end; var i:=0; Test(False,1 div i); Print(i);`, "0"},
		{"exit", `function F:Integer; begin try Exit(2); Print(0); finally Result+=1; end; end; Print(F); Exit; Print(2);`, "3"},
		{"step variant", `var a,b:Variant; a:=1; b:=3; for var i:=a to b do Print(i);`, "123"},
		{"shift", `Print(-4 sar 1); Print(-1 sar 128);`, "-2-1"},
		{"mod", `Print(5.5 mod 2); Print(-4.5 mod 2.0);`, "1.5-0.5"},
	} {
		t.Run(tc.name, func(t *testing.T) { runUnitJS(t, checked(t, tc.src), tc.want, "") })
	}
}
