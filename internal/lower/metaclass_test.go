package lower_test

import "testing"

func TestLower_ClassReferences(t *testing.T) {
	for _, tc := range []struct{ name, source, output string }{
		{"class property", `type TBase=class
 class property Kind:TClass read (Self.ClassType);
 end;
 type TChild=class(TBase);
 var c:TClass:=TChild.Kind; if c=TChild then Print(c.ClassName);`, "TChild"},
		{"class method", `type TBase=class
 class procedure Speak; virtual; begin Print('B'); end;
 class procedure Run; begin Print(ClassName); Speak; end; end;
 type TChild=class(TBase) class procedure Speak; override; begin Print('C'); end; end;
 var obj:TBase:=new TChild; obj.Run; TChild.Run; TBase.Run;`, "TChildCTChildCTBaseB"},
		{"virtual constructor", `type TBase=class
 constructor Create; virtual; begin Print('B'); end; end;
 type TChild=class(TBase) constructor Create; override; begin Print('C'); end; end;
 type TKind=class of TBase;
 var c:TKind:=TChild; var a:=c.Create; Print(a.ClassName); c:=TBase; var b:=new c; Print(b.ClassName);`, "CTChildBTBase"},
		{"property receiver", `type TBase=class
 class function GetTitle:String; virtual; begin Result:=ClassName; end;
 property Title:String read GetTitle;
 end;
 type TChild=class(TBase);
 var k:class of TBase:=TChild; Print(k.Title); Print(TChild.Title);`, "TChildTChild"},
		{"dynamic field defaults", `type TBase=class X:Integer=2; end;
 type TSub=class(TBase) Y:Integer=7; end;
 var c:class of TBase:=TSub; var obj:=c.Create; Print(obj.X); Print(TSub(obj).Y);`, "27"},
		{"explicit constructor", `type TBase=class constructor Build; default; begin Print('B'); end; end;
 new TBase; TBase.Create();`, "B"},
		{"default constructor", `type TBase=class constructor Build(n:Integer=7); default; begin Print(n); end; end;
 type TChild=class(TBase);
 type TKind=class of TBase;
 function GetKind:TKind; begin Print('K'); Result:=TChild; end;
 new TBase; var obj:=new (GetKind())(2); Print(obj.ClassName);`, "7K2TChild"},
		{"class overload named Create", `type TTest=class
 constructor Create(n:Integer); overload; begin Print(n); end;
 class procedure Create(x:Boolean); overload; begin Print(x); end; end;
 TTest.Create(True); TTest.Create(4);`, "True4"},
		{"class name overload", `type TTest=class
 function ClassName(n:Integer):String; overload; begin Result:=IntToStr(n); end;
 class function ClassName(s:String):String; overload; begin Result:=s+ClassName; end; end;
 var obj:=TTest.Create; Print(obj.ClassName); Print(obj.ClassName(3)); Print(obj.ClassName('!'));`, "TTest3!TTest"},
		{"class name hidden", `type TTest=class
 function ClassName:String; overload; begin Result:='My '+inherited ClassName; end; end;
 var o:=TTest.Create; Print(TTest.ClassName); Print(o.ClassName); Print(TObject(o).ClassName);`, "TTestMy TTestTTest"},
		{"sibling cast", `type TLeft=class end; type TRight=class end;
 var obj:=TLeft.Create; try (obj as TRight).Free; except Print('caught'); end;`, "caught"},
		{"record class method", `type TData=record
 class procedure Run(i:Integer); overload; static; begin Print(i); end;
 class procedure Run(s:String); overload; begin Print(s); end; end;
 TData.Run(3); TData.Run('r');`, "3r"},
		{"parent", `type TBase=class end; type TChild=class(TBase); var c:TClass:=TChild;
 while Assigned(c) do begin Print(c.ClassName); c:=c.ClassParent; end; if c=nil then Print('!');`, "TChildTBaseTObject!"},
	} {
		t.Run(tc.name, func(t *testing.T) { runUnitJS(t, checked(t, tc.source), tc.output, "") })
	}
}

func TestLower_ClassScope(t *testing.T) {
	for _, tc := range []struct{ name, source, output string }{
		{"class test", `type TBase=class end; type TSub=class(TBase);
 var x:TBase:=new TSub; if x is TBase then Print('B'); if x is TSub then Print('S');`, "BS"},
		{"implicit record result", `type TData=record
 X:Integer; function ReadX:Integer; begin Result:=X; end; end;
 function Make:TData; begin Result.X:=3; end;
 Print(Make.ReadX); var d:=Make; Print(d.ReadX);`, "33"},
		{"array constant", `type TArray=static class
 class const Values:array[1..2] of Integer=[3,4]; end; Print(TArray.Values[1]);`, "3"},
		{"constants", `const n=4;
 type TObj=class
 const n=2; const m=n+1;
 X:Integer=m;
 class procedure Show; begin Print(n); Print(m); end; end;
 Print(n); TObj.Show; Print(TObj.Create.X);`, "4233"},
		{"record class variable", `type TData=record
 class var n:Integer;
 property Value:Integer read n write n;
 end;
 TData.n:=1; Print(TData.Value); TData.Value:=2; var d:TData; Print(d.n);`, "12"},
		{"static receiver", `type TBase=class
 class procedure Run; static; begin Print(ClassName); end; end;
 type TSub=class(TBase);
 TSub.Run; var o:=new TSub; o.Run;`, "TBaseTBase"},
		{"reintroduction", `type TBase=class
 class procedure Run; virtual; begin Print('B'); end; end;
 type TSub=class(TBase) class procedure Run; reintroduce; begin Print('S'); end; end;
 var o:TBase:=new TSub; o.Run; TSub.Run;`, "BS"},
		{"reintroduced virtual slots", `type TBase=class
 class procedure Speak; virtual; begin Print('B'); end;
 procedure Go; virtual; begin Print('b'); end; end;
 type TMid=class(TBase)
 class procedure Speak; reintroduce; virtual; begin Print('M'); end;
 procedure Go; reintroduce; virtual; begin Print('m'); end; end;
 type TSub=class(TMid)
 class procedure Speak; override; begin Print('S'); end;
 procedure Go; override; begin Print('s'); end; end;
 var a:TBase:=TSub.Create; var b:TMid:=TSub.Create;
 a.Speak; a.Go; b.Speak; b.Go;`, "BbSs"},
		{"nested class", `type TOuter=class
 type TInner=class X:Integer; end;
 procedure Go; begin var i:=TInner.Create; i.X:=3; Print(i.X); end; end;
 TOuter.Create.Go;`, "3"},
	} {
		t.Run(tc.name, func(t *testing.T) { runUnitJS(t, checked(t, tc.source), tc.output, "") })
	}
}

func TestLower_QualifiedClass(t *testing.T) {
	r := checkedUnits(t, `uses U; var v:U.TTest; v:=U.TTest.Create; Print(U.TTest(v).ClassName);`,
		map[string]string{"U": `unit U; interface type TTest=class end; implementation end.`})
	runUnitJS(t, r, "TTest", "")
}

func TestLower_MethodResolution(t *testing.T) {
	for _, tc := range []struct{ name, source, output string }{
		{"omitted parameters", `type TBase=class procedure Run(s:String); virtual; end;
 type TSub=class(TBase) procedure Run(s:String); override; end;
 procedure TBase.Run; begin Print(s); end;
 procedure TSub.Run; begin Print('S'); inherited Run(s); end;
 var obj:TBase:=TSub.Create; obj.Run('x');`, "Sx"},
		{"structural parameters", `type TN= array of const;
 type TBase=class procedure Run(const a:TN); end;
 procedure TBase.Run(const a:array of const); begin Print(Length(a)); end;
 TBase.Create.Run([1,2]);`, "2"},
		{"method hides property", `type TBase=class X:Integer; property Value:Integer read X; end;
 type TSub=class(TBase) function Value:Integer; begin Result:=inherited Value+1; end; end;
 var obj:=TSub.Create; obj.X:=7; Print(obj.Value); Print(TBase(obj).Value);`, "87"},
		{"property hides property", `type TBase=class X:Integer; property Value:Integer read X; end;
 type TSub=class(TBase) Y:Integer; property Value:Integer read Y;
 function Sum:Integer; begin Result:=inherited Value+Value; end; end;
 var obj:=TSub.Create; obj.X:=3; obj.Y:=4; Print(obj.Sum);`, "7"},
	} {
		t.Run(tc.name, func(t *testing.T) { runUnitJS(t, checked(t, tc.source), tc.output, "") })
	}
}
