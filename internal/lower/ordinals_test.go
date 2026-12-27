package lower_test

import "testing"

func TestLower_Ordinals(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{"wide range at negative lower bound", `
			var a: array[-2..-1] of Integer := [4294967296..4294967297];
			PrintLn(a[-2]);
			PrintLn(a[-1]);
		`, "4294967296\n4294967297\n"},
		{"enum range and built-in ordinal", `
			type E = (red=3, green, blue);
			var a: array of E := [red..blue];
			for var x in a do Print(x.Value);
			Print(DateTimeZone.UTC);
		`, "3452"},
		{"static bounds", "type E=enum(High,Low,last=8); Print(E.Low,E.Low(),E.High,E.High());", "1008"},
		{"member lookup", "type E=enum(red=1,blue=3,other=3); Print(E.ByName('e.blUE'),E.ByName('OTHER'),E.ByName('x'));", "330"},
		{"enum reflection returns integers", "type E=enum(red=1,blue=3); Print(E.ByName('blue')+1,E.High()+2,E.Low()-1);", "450"},
		{"step bounds", "type E=(red=1,blue=3); var a:E:=blue; try Inc(a); except Print(a.Name); end; try Print(Pred(red)); except Print('low'); end;", "bluelow"},
		{"qualified name", "type E=(red=1,blue=3); var a:E:=blue; Print(a.Value,a.QualifiedName,E(2).QualifiedName);", "3E.blueE.?"},
		{"integer argument", "type E=(red=65,blue); Print(Chr(red),IntToStr(blue));", "A66"},
		{"flags", "type E=flags(red,blue,green); Print(E.red or E.green,E.blue xor E.green,E.blue and E.red);", "560"},
		{"step", "type E=(red=1,blue=3,last=8); var a:E:=blue; Print(Succ(a),Pred(a)); Inc(a); Print(a); Dec(a); Print(Pred(a));", "8181"},
		{"case range", "type E=(red,blue,green); for var a:=Low(E) to High(E) do case a of blue..green: Print(a.Name); end;", "bluegreen"},
		{"sparse ordinal iteration", "type E=enum(first=2,last=5); for var n in E do Print(n.Value); for var i:=E.first to E.High step E.first do Print(i);", "234524"},
		{"variant iteration", "var lo:Variant:=1; var hi:Variant:=3; for var i:=lo to hi do Print(i);", "123"},
		{"unicode iteration", "var s:=#$1D538'A'; var c:Integer; for c in s do Print(c); for var x in s do Print(Length(x)); Print(Ord(s[1]));", "120120652155349"},
		{"record method on pop", "type R=record n:Integer; procedure Show; begin Print(n) end; end; var a:array of R; var x:R; x.n:=9; a.Add(x); a.Pop.Show; Print(a.Length);", "90"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runUnitJS(t, checked(t, tc.source), tc.want, "")
		})
	}
}
