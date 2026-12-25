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
