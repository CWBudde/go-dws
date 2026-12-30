package bytecode

import "testing"

func TestRegisterDispatch(t *testing.T) {
	const objects = `type IValue = interface function Value: Integer; end;
type TBase = class(IValue)
  F: Integer;
  constructor Create(n:Integer); begin F:=n end;
  property Count:Integer read F write F;
  function Value:Integer; virtual; begin Result:=F end;
  destructor Destroy; override; begin PrintLn('drop') end;
end;
type TChild = class(TBase)
  function Value:Integer; override; begin Result:=F+1 end;
end;
`
	for _, tc := range []struct{ name, source, want string }{
		{"virtual and interface", objects + `var a:TBase:=TChild.Create(40);
PrintLn(a.Count); a.Count:=41; PrintLn(a.Value());
var i:IValue:=a; a:=nil; PrintLn(i.Value()); i:=nil; PrintLn('done');`,
			"40\n42\n42\ndrop\ndone\n"},
		{"class reference", objects + `var c: class of TBase:=TChild;
var a:=c.Create(41); PrintLn(a.ClassName); PrintLn(a.ClassType=TChild); PrintLn(a.Value()); a:=nil;`,
			"TChild\nTrue\n42\ndrop\n"},
		{"nil class", objects + `var c: class of TBase; try c.Create(42) except PrintLn('caught') end;`,
			"caught\n"},
		{"receiver lifetime", `type Item=class procedure Use(n:Integer); begin Print(Self.ClassName); end;
destructor Destroy; override; begin Print('d') end; end;
var x:=new Item; function Clear:Integer; begin x:=nil; Result:=0 end; x.Use(Clear()); Print(2);`, "Itemd2"},
		{"unwind", objects + `procedure P; begin var a:=TChild.Create(1); var b:IValue:=a;
PrintLn(b.Value()); PrintLn(1 div 0); end; try P; except PrintLn('caught'); end;`, "2\ndrop\ncaught\n"},
		{"alias helper", `type TTest=class Value:Integer; function Meth:Integer; begin Result:=-Value end; end;
type ATest=TTest;
type TAHelper=helper for ATest function Meth:Integer; begin Result:=10*Self.Value end; end;
var a:array of ATest; a.Add(ATest.Create()); a[0].Value:=123;
PrintLn(a[0].Meth); PrintLn(TTest(a[0]).Meth);`, "1230\n-123\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := compileSource(t, tc.source)
			for range 2 {
				checkOutput(t, p, tc.want)
			}
		})
	}
}
