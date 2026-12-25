package lower_test

import "testing"

func TestLower_ReentrantRelease(t *testing.T) {
	const src = `type T=class
 n:Integer;
 constructor Create(i:Integer); begin n:=i; end;
 destructor Destroy; override;
 end;
 var active:T;
 destructor T.Destroy; begin Print(n); active:=nil; end;
 active:=new T(1); active:=active;
 active:=new T(2); Print(active.n); active:=nil; Print(3);`
	runUnitJS(t, checked(t, src), "1223", "")
}

func TestLower_Ownership(t *testing.T) {
	const base = `type IThing=interface end; type TThing=class(IThing)
 name:String; constructor Create(s:String); begin name:=s; end;
 destructor Destroy; override; begin Print(name); end; end;`
	for _, tc := range []struct{ name, src, want string }{
		{"method in constructor", `type T=class procedure Init; begin Print(1); end;
 constructor Create; begin Init; Print(2); end;
 destructor Destroy; override; begin Print('drop'); end; end;
 var x:=new T; Print(x.ClassName); x:=nil;`, "12Tdrop"},
		{"failed constructor", `type T=class constructor Create; begin raise Exception.Create('fail'); end;
 destructor Destroy; override; begin Print('drop'); end; end;
 try var x:=new T; except Print(1); end;`, "drop1"},
		{"argument", `function Build:TThing; begin Result:=new TThing('a'); end;
 procedure Use(x:TThing); begin Print(1); end; Use(Build()); Print(2);`, "1a2"},
		{"throwing call", `function Build:TThing; begin Result:=new TThing('a'); end;
 procedure Use(x:TThing); begin raise Exception.Create('fail'); end;
 try Use(Build()); except Print(1); end;`, "a1"},
		{"later argument throws", `function Build:TThing; begin Result:=new TThing('a'); end;
 function Fail:Integer; begin raise Exception.Create('fail'); end;
 procedure Use(x:TThing; n:Integer); begin Print(n); end;
 try Use(Build(),Fail()); except Print(1); end;`, "a1"},
		{"temporary receiver", `function Build:TThing; begin Result:=new TThing('a'); end;
 Print(Build().name); Print(2);`, "aa2"},
		{"converted return", `function Build:TThing; begin Result:=new TThing('a'); end;
 var i:IThing:=Build; i:=nil; Print(2);`, "a2"},
		{"conditional", `function Build:TThing; begin Result:=new TThing('a'); end;
 var ok:=True; var x:=if ok then Build() else new TThing('b'); Print(1); x:=nil; Print(2);`, "1a2"},
		{"variant", `var x:=new TThing('a'); var y:Variant:=x; x:=nil; var z:=TThing(y); Print(z.ClassName); z:=nil; VarClear(y); Print(2);`, "TThinga2"},
		{"inline", `type R=record obj:TThing; end; procedure P; begin var r:R; r.obj:=new TThing('a'); var q:=r; r.obj:=nil; Print(1); end; P; Print(2);`, "1a2"},
		{"assert path", `function Build:TThing; begin Result:=new TThing('a'); end;
 Assert(True,Build().name); Print(2);`, "2"},
		{"record swap", `type Rec=record obj:TThing; end; var a,b:Rec; a.obj:=new TThing('a'); Swap(a,b); b.obj:=nil; Print(2);`, "a2"},
		{"record literal", `type Rec=record obj:TThing; end; var r:Rec:=(obj:new TThing('a')); r.obj:=nil; Print(2);`, "a2"},
		{"static literal", `var a:array [0..0] of TThing:=[new TThing('a')]; a[0]:=nil; Print(2);`, "a2"},
		{"map results", `var a:array of String:=['a','b']; var b:=a.Map(lambda (v)=>new TThing(v)); Print(b.Length); b.Clear; Print(3);`, "2ab3"},
		{"borrowed argument", `var x:=new TThing('a');
 function Clear:Integer; begin x:=nil; Result:=0 end;
 procedure Use(a:TThing; n:Integer); begin Print(a.name) end; Use(x,Clear()); Print(2);`, "aa2"},
		{"receiver", `type Item=class procedure Use(n:Integer); begin Print(Self.ClassName); end;
 destructor Destroy;override;begin Print('d') end; end;
 var x:=new Item; function Clear:Integer; begin x:=nil; Result:=0 end; x.Use(Clear()); Print(2);`, "Itemd2"},
		{"return", `function Build:IThing; begin var a:IThing:=new TThing('a'); Result:=a; end;
 var i:=Build; Print(1); i:=nil; Print(2);`, "1a2"},
		{"temporary", `function Build:TThing; begin Result:=new TThing('a'); end; Build; Print(2);`, "a2"},
		{"class", `var a:=new TThing('o'); var b:=a; a:=nil; Print(1); b:=nil; Print(2);`, "1o2"},
		{"interface plus class", `var a:=new TThing('o'); var b:IThing:=a; b:=nil; Print(1); a:=nil; Print(2);`, "1o2"},
		{"unwind", `procedure P; begin var a:=new TThing('a'); raise Exception.Create('fail'); end; try P; except Print(1); end;`, "a1"},
		{"loop", `for var i:=1 to 3 do begin var a:=new TThing(i.ToString); if i=1 then continue; break; end; Print(3);`, "123"},
		{"var", `procedure Drop(var v:TThing); begin v:=nil; end; var a:=new TThing('a'); Drop(a); Print(1);`, "a1"},
		{"map", `var a:array [String] of TThing; a['a']:=new TThing('a'); a['a']:=new TThing('b'); Print(1); a.Clear; Print(2);`, "a1b2"},
	} {
		t.Run(tc.name, func(t *testing.T) { runUnitJS(t, checked(t, base+tc.src), tc.want, "") })
	}
}

func TestLower_InlineArguments(t *testing.T) {
	const record = `type R=record n:Integer; end;
var x:R;
function Change:Integer; begin x.n:=2; Result:=3 end;`
	for _, tc := range []struct{ name, src, want string }{
		{"managed argument", `type Item=class n:Integer; destructor Destroy; override; begin PrintLn('drop') end; end;
var x:Item; var a:array of Item;
function B:Item; begin x:=nil; PrintLn('finish'); Result:=nil; end;
x:=new Item; x.n:=42; a.Add(x,B()); PrintLn(a[0].n); a.Clear;`, "finish\n42\ndrop\n"},
		{"managed receiver", `type Item=class n:Integer; destructor Destroy; override; begin PrintLn('drop') end; end;
var a:array of Item;
function B:Integer; begin a:=[]; PrintLn('finish'); Result:=1; end;
a.Add(new Item); a.SetLength(B()); PrintLn(a.Length);`, "finish\ndrop\n0\n"},
		{"record value", record + `
procedure P(a:R; b:Integer); begin Print(a.n,b) end;
x.n:=1; P(x,Change()); Print(x.n);`, "132"},
		{"static array through closure", `type Pair=array[1..2] of Integer;
type Proc=procedure(a:Pair; b:Integer);
var x:Pair;
function Change:Integer; begin x[1]:=2; Result:=3 end;
procedure P(a:Pair; b:Integer); begin Print(a[1],b) end;
var f:Proc:=@P; x[1]:=1; f(x,Change()); Print(x[1]);`, "132"},
		{"append record", `type R=record n:Integer; end;
var rec:R; var a:array of R;
function B:R; begin rec.n:=2; Result.n:=3 end;
rec.n:=1; a.Add(rec,B()); Print(a[0].n,a[1].n,rec.n);`, "132"},
		{"append unwinds", `type Item=class destructor Destroy; override; begin Print('drop') end; end;
type R=record obj:Item; end;
var rec:R; var a:array of R;
function B:R; begin rec.obj:=nil; Print('raise'); raise Exception.Create('fail') end;
rec.obj:=new Item; try a.Add(rec,B()) except Print(a.Length) end;`, "raisedrop0"},
		{"var record", record + `
procedure P(var a:R; b:Integer); begin Print(a.n); a.n:=b end;
x.n:=1; P(x,Change()); Print(x.n);`, "23"},
		{"open array", `var x:array of Integer:=[1];
function Change:Integer; begin x[0]:=2; Result:=3 end;
procedure P(const a:array of Integer; b:Integer); begin Print(a[0],b) end;
P(x,Change());`, "23"},
		{"static receiver", `var x:array[0..1] of Integer:=[3,2];
function Compare(a,b:Integer):Integer; begin Result:=a-b end;
x.Sort(@Compare); Print(x[0],x[1]);`, "23"},
	} {
		t.Run(tc.name, func(t *testing.T) { runUnitJS(t, checked(t, tc.src), tc.want, "") })
	}
}
