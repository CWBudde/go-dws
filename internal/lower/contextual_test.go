package lower_test

import "testing"

func TestLower_ContextualValues(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"boolean is", `var v:Variant:=1; Print(v is True); Print(v is False); Print(False is not True);`, "TrueFalseTrue"},
		{"strict", `var v:Variant:=1; var s:Variant:='1'; Print(v==s); Print(v===s); Print(-v); Print(not v);`, "TrueFalse-1False"},
		{"variant nil", `var v:Variant; Print(v=nil); v:=0; Print(v<>nil); Print(v??3);`, "TrueTrue3"},
		{"class", `type T=class end; var a:T; var b:=a??new T; Print(b.ClassName);`, "T"},
		{"callback property", `type Fn=function(i:Integer):String; type T=class f:Fn; property P:Fn read f write f; end; var o:=new T; o.P:=IntToStr; Print(o.f(1)); Print(o.P(2));`, "12"},
		{"builtins", `type P=procedure(v:Variant); var f:P:=Print; f(123); f:=PrintLn; f('x');`, "123x\n"},
	} {
		t.Run(tc.name, func(t *testing.T) { runUnitJS(t, checked(t, tc.src), tc.want, "") })
	}
}
