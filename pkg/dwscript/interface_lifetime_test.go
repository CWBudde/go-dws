package dwscript

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

const interfaceFixture = `
 type TBox = class(IInterface)
   destructor Destroy; override; begin PrintLn('drop') end;
 end;
 function Make: IInterface; begin Result := new TBox end;
`

func checkBindingLifetime(t *testing.T, source, want string) {
	t.Helper()
	for _, checked := range []bool{true, false} {
		t.Run(fmt.Sprintf("checked=%t", checked), func(t *testing.T) {
			engine, err := New(WithOutput(nil), WithTypeCheck(checked))
			if err != nil {
				t.Fatal(err)
			}
			program, err := engine.Compile(source)
			if err != nil {
				t.Fatal(err)
			}
			for run := 1; run <= 2; run++ {
				result, err := engine.Run(program)
				if err != nil {
					t.Fatal(err)
				}
				if got := result.Output; got != want {
					t.Fatalf("run %d output %q, want %q", run, got, want)
				}
			}
		})
	}
}

func TestEngine_InterfaceOwnership(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"separate assignment", "var i: IInterface; i := new TBox;"},
		{"declaration", "var i: IInterface := new TBox;"},
		{"alias", "type View = IInterface; var i: View := new TBox;"},
		{"typed nil", "var i: IInterface := nil; i := new TBox;"},
		{"object alias", "var o := new TBox; var i: IInterface := o; o := nil;"},
		{"interface alias", "var a: IInterface; a := new TBox; var i: IInterface := (a); a := nil;"},
		{"self assignment", "var i: IInterface; i := new TBox; i := (i);"},
		{"cast", "var i := new TBox as IInterface;"},
		{"nested cast", "var i: IInterface; i := (new TBox as IInterface) as IInterface;"},
		{"implicit call", "var i := Make;"},
		{"call", "var i: IInterface := Make();"},
		{"exit", "function F: IInterface; begin var a: IInterface := new TBox; Exit(a); end; var i := F();"},
		{"routine alias", "function F: IInterface; begin F := Make; end; var i: IInterface; i := F();"},
		{"writable target", "procedure SetBox(var x: IInterface); begin x := Make() end; var i: IInterface; SetBox(i);"},
		{"writable source", "function F(var x: IInterface): IInterface; begin Result := x; end; var a: IInterface; a := new TBox; var i: IInterface; i := F(a); a := nil;"},
		{"conditional borrow", "var b := False; var a: IInterface; a := new TBox; var i: IInterface; i := if b then Make() else a; a := nil;"},
		{"conditional call", "var b := True; var i: IInterface := if b then Make() else nil;"},
		{"class property", `type TFactory = class
    function Get: IInterface; begin Result := new TBox end;
    property Item: IInterface read Get;
   end; var f:=new TFactory; var i:IInterface:=f.Item;`},
		{"record", `type TRec=record function Get:IInterface; begin Result:=new TBox end; end;
   var r:TRec; var i:IInterface:=r.Get();`},
		{"lambda", `type TFactory=function:IInterface;
    var f:TFactory:=function:IInterface begin Result:=new TBox end; var i:IInterface:=f();`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+tc.body+" PrintLn('live'); i := nil; PrintLn('after');", "live\ndrop\nafter\n")
		})
	}
}

func TestEngine_InterfaceResult(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"discard", "Make(); Make;", "drop\ndrop\n"},
		{"discard shared", "var i:IInterface; i:=new TBox; function Get:IInterface; begin Result:=i end; Get(); PrintLn('held'); i:=nil;", "held\ndrop\n"},
		{"pass result", "procedure Take(x:IInterface); begin PrintLn('take') end; Take(Make);", "take\ndrop\n"},
		{"pass cast", "procedure Take(x:IInterface); begin PrintLn('take') end; Take(new TBox as IInterface);", "take\ndrop\n"},
		{"pass object", "procedure Take(x:IInterface); begin PrintLn('take') end; Take(new TBox);", "take\ndrop\n"},
		{"loop", "for var k:=1 to 2 do begin var i:IInterface:=new TBox; PrintLn(k) end;", "1\ndrop\n2\ndrop\n"},
		{"pass object type", "procedure Take(x:IInterface); begin PrintLn(x) end; Take(new TBox);", "TInterfaceSymbol\ndrop\n"},
		{"print result", "PrintLn(Make());", "TInterfaceSymbol\ndrop\n"},
		{"print cast", "PrintLn(new TBox as IInterface);", "TInterfaceSymbol\ndrop\n"},
		{"exit type", "function F:IInterface; begin Exit(new TBox) end; PrintLn(F());", "TInterfaceSymbol\ndrop\n"},
		{"name type", "function F:IInterface; begin F:=new TBox end; PrintLn(F());", "TInterfaceSymbol\ndrop\n"},
		{"writable self", "procedure P(var i:IInterface); begin i:=i; PrintLn('in') end; var j:IInterface; j:=new TBox; P(j); PrintLn('out'); j:=nil;", "in\nout\ndrop\n"},
		{"hold until call", `var i:IInterface; i:=new TBox;
   function Get:IInterface; begin Result:=i end;
   function Erase:Integer; begin i:=nil; PrintLn('erase'); Result:=1 end;
   procedure Use(a:IInterface; b:Integer); begin PrintLn('use') end;
   Use(Get(), Erase());`, "erase\nuse\ndrop\n"},
		{"while condition", `var n:=0; function More(x:IInterface):Boolean; begin Inc(n); Result:=n<3 end;
   while More(Make()) do PrintLn(n);`, "drop\n1\ndrop\n2\ndrop\n"},
		{"repeat condition", `var n:=0; function Done(x:IInterface):Boolean; begin Result:=n>=2 end;
   repeat Inc(n); PrintLn(n) until Done(Make());`, "1\ndrop\n2\ndrop\n"},
		{"block", "begin var i:IInterface:=new TBox; PrintLn('scope') end;", "scope\ndrop\n"},
		{"local", "procedure P; begin var i:IInterface:=new TBox; PrintLn('scope') end; P;", "scope\ndrop\n"},
		{"return to owner", "var i:IInterface; i:=new TBox; function Echo(x:IInterface):IInterface; begin Result:=x; end; i:=Echo(i); PrintLn('held'); i:=nil;", "held\ndrop\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+tc.body+" PrintLn('after');", tc.want+"after\n")
		})
	}
}

func TestEngine_InterfaceStorage(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{"active receiver", `type I = interface procedure Run; end;
 type T=class(I)
  procedure Run;
  destructor Destroy;override;begin PrintLn('drop') end;
 end;
 var iref:I;
 procedure T.Run; begin iref:=nil;PrintLn('inside') end;
 iref:=new T; iref.Run;`, "inside\ndrop\n"},
		{"swap elements", interfaceFixture + `var a:array of IInterface;
 a.SetLength(2); a[0]:=Make(); Swap(a[0],a[1]); PrintLn('held'); a[1]:=nil;`, "held\ndrop\n"},
		{"swap variable", interfaceFixture + `var a:array of IInterface; var x:IInterface;
 a.SetLength(1); a[0]:=Make(); Swap(x,a[0]); PrintLn('held'); x:=nil;`, "held\ndrop\n"},
		{"swap writable storage", interfaceFixture + `var a:array of IInterface; var x:IInterface;
 procedure Change(var slot:IInterface); begin Swap(a[0],slot) end;
 a.SetLength(1); a[0]:=Make(); Change(x); PrintLn('held'); x:=nil;`, "held\ndrop\n"},
		{"method temporary", `type I = interface procedure Run; end;
 type T=class(I)
  procedure Run; begin PrintLn('inside') end;
  destructor Destroy;override;begin PrintLn('drop') end;
 end;
 function CreateI:I; begin Result:=new T end;
 CreateI().Run;`, "inside\ndrop\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, tc.source+" PrintLn('after');", tc.want+"after\n")
		})
	}
}

func TestEngine_CapturedValues(t *testing.T) {
	const use = `procedure Use(item:IInterface; n:Integer); begin PrintLn(item) end;`
	const erase = `function Erase:Integer; begin item:=nil; PrintLn('erase'); Result:=1 end;`
	const holding = `var item:IInterface:=Make();`
	const receiver = `type IX=interface procedure Run(x:Integer); end;
 type TX=class(IX)
  procedure Run(x:Integer); begin PrintLn('run') end;
  destructor Destroy;override;begin PrintLn('drop') end;
 end;`
	const want = "erase\nTInterfaceSymbol\ndrop\n"
	for _, tc := range []struct{ name, source, want string }{
		{"variable", holding + erase + use + ` Use(item,Erase());`, want},
		{"field", `type TH=class item:IInterface; end; var h:=new TH;
 function Erase:Integer; begin h.item:=nil; PrintLn('erase'); Result:=1 end;` + use + `
 h.item:=Make(); Use(h.item,Erase());`, want},
		{"element", `var a:array of IInterface;
 function Erase:Integer; begin a.Clear(); PrintLn('erase'); Result:=1 end;` + use + `
 a.Add(Make()); Use(a[0],Erase());`, want},
		{"var receiver", `type TH=class item:IInterface; end; var h:=new TH;
 function Erase:Integer; begin h:=nil; PrintLn('erase'); Result:=1 end;
 procedure ReadItem(var v:IInterface; n:Integer); begin PrintLn(v) end;
 h.item:=Make(); ReadItem(h.item,Erase());`, want},
		{"method", holding + erase + `type TH=class
 procedure Take(x:IInterface;n:Integer); begin PrintLn(x) end; end;
 var h:=new TH; h.Take(item,Erase());`, want},
		{"constructor", holding + erase + `type TH=class
 constructor Create(x:IInterface;n:Integer); begin PrintLn(x) end; end;
 var h:=new TH(item,Erase());`, want},
		{"callback", holding + erase + use + `type Callback=procedure(x:IInterface;n:Integer);
 var p:Callback:=@Use; p(item,Erase());`, want},
		{"interface receiver", receiver + `var item:IX:=new TX;` + erase + ` item.Run(Erase());`, "erase\nrun\ndrop\n"},
		{"cast receiver", receiver + `var item:=new TX;` + erase + ` TX(item).Run(Erase());`, "erase\nrun\ndrop\n"},
		{"object receiver", receiver + `var item:=new TX;` + erase + ` item.Run(Erase());`, "erase\nrun\ndrop\n"},
		{"literal", holding + `function ClearItem:IInterface; begin item:=nil; PrintLn('erase'); Result:=nil end;
 var a:array of IInterface:=[item,ClearItem()]; PrintLn(a[0]); a.Clear();`, want},
		{"add", holding + `function ClearItem:IInterface; begin item:=nil; PrintLn('erase'); Result:=nil end;
 var a:array of IInterface; a.Add(item,ClearItem()); PrintLn(a[0]); a.Clear();`, want},
		{"record value", `type TRec=record value:IInterface; end;
 var r:TRec; function ClearItem:Integer; begin r.value:=nil; PrintLn('erase'); Result:=1 end;
 procedure Take(r:TRec;n:Integer); begin PrintLn(r.value) end;
 r.value:=Make(); Take(r,ClearItem());`, want},
		{"static array value", `type TList=array[0..0] of IInterface;
 var a:TList; function ClearItem:Integer; begin a[0]:=nil; PrintLn('erase'); Result:=1 end;
 procedure Take(a:TList;n:Integer); begin PrintLn(a[0]) end;
 a[0]:=Make(); Take(a,ClearItem());`, want},
		{"dynamic array storage", `type TList=array of IInterface;
 var a:TList; function ClearList:Integer; begin a:=nil; PrintLn('erase'); Result:=1 end;
 procedure Take(a:TList;n:Integer); begin PrintLn(a[0]) end;
 a.Add(Make()); Take(a,ClearList());`, want},
		{"var observes write", holding + erase + `procedure See(var v:IInterface;n:Integer); begin PrintLn(Assigned(v)) end;
 See(item,Erase());`, "drop\nerase\nFalse\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+tc.source+" PrintLn('after');", tc.want+"after\n")
		})
	}
}

func TestEngine_DiscardedConstructor(t *testing.T) {
	for _, expr := range []string{"TH.Create;", "new TH;", "var i:=TH.Create.item; i:=nil;", "var i:=(new TH).item; i:=nil;"} {
		t.Run(expr, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+`
 var held:IInterface; held:=new TBox;
 type TH=class item:IInterface:=held; end;`+expr+`
 PrintLn('created'); held:=nil; PrintLn('after');`, "created\ndrop\nafter\n")
		})
	}
}

func TestEngine_ReentrantAssignment(t *testing.T) {
	const source = interfaceFixture + `
 var i:IInterface;
 type TWatch=class(IInterface)
  destructor Destroy;override;begin PrintLn('watch'); i:=Make(); end;
 end;
 procedure Clear(var x:IInterface); begin x:=nil end;
 i:=new TWatch;`
	for _, write := range []string{"i:=nil;", "Clear(i);"} {
		t.Run(write, func(t *testing.T) {
			checkBindingLifetime(t, source+write+` PrintLn(Assigned(i)); i:=nil;`, "watch\ndrop\nFalse\n")
		})
	}
}

func TestEngine_InterfaceContainers(t *testing.T) {
	const list = `var a:array[String] of IInterface;`
	const fill = `a['x']:=Make();`
	const callback = `type TCallback = procedure;
 type IX=interface procedure Run; end;
 type TX=class(IX)
  procedure Run; begin PrintLn('in') end;
  destructor Destroy;override;begin PrintLn('drop') end;
 end;
 var i:=new TX; var held:IX:=i; held:=nil;`
	const held = "live\ndrop\nafter\n"
	const borrowed = `var i:=Make();`
	for _, tc := range []struct{ name, source, want string }{
		{"map key rebind", list + fill + ` function Key:String;begin a:=nil;PrintLn('erase'); Result:='x' end;
 var v:=a[Key()]; PrintLn(v);v:=nil;`, "erase\nTInterfaceSymbol\ndrop\nafter\n"},
		{"map clear", list + fill + ` PrintLn('live'); a.Clear;`, held},
		{"map rebind", list + fill + ` PrintLn('live'); a:=nil;`, held},
		{"map alias", list + fill + ` var b:=a; a:=nil; PrintLn('live'); b:=nil;`, held},
		{"map return", list + `function Get:array[String] of IInterface;begin Result['x']:=Make() end;
 a:=Get();PrintLn('live');a:=nil;`, held},
		{"map as field", list + `type T=class items:array[String] of IInterface; end; var h:=new T;
 h.items['x']:=Make(); PrintLn('live'); h:=nil;`, held},
		{"map entry through var", list + `procedure Put(var x:IInterface); begin x:=Make() end;
 Put(a['x']);PrintLn('live');a.Clear;`, held},
		{"map nested field", `type TRec=record value:IInterface;end; var a:array[String] of TRec;
 a['x'].value:=Make();PrintLn('live');a.Clear;`, held},
		{"record alias", `type TRec=record value:IInterface;end; var r:TRec;
 procedure Check(var a,b:IInterface);begin a:=nil; PrintLn(b) end;
 r.value:=Make(); Check(r.value,r.value);`, "drop\nnil\nafter\n"},
		{"record literal", borrowed + `type TR=record item:IInterface; n:Integer; end;
 function Erase:Integer; begin i:=nil;PrintLn('erase');Result:=1 end;
 var r:TR:=(item:i; n:Erase());PrintLn(r.item);r.item:=nil;`, "erase\nTInterfaceSymbol\ndrop\nafter\n"},
		{"index target", borrowed + `var a:array of IInterface;
 function Erase:Integer; begin i:=nil;PrintLn('erase');Result:=0 end;
 a.SetLength(1); a[Erase()]:=i; PrintLn(a[0]); a.Clear();`, "erase\nTInterfaceSymbol\ndrop\nafter\n"},
		{"member target", borrowed + `type TH=class item:IInterface; end; var h:=new TH;
 function Erase:TH; begin i:=nil;PrintLn('erase');Result:=h end;
 Erase().item:=i;PrintLn(h.item); h.item:=nil;`, "erase\nTInterfaceSymbol\ndrop\nafter\n"},
		{"method pointer", callback + `var p:TCallback:=@i.Run; i:=nil; p();PrintLn('live'); p:=nil;`, "in\nlive\ndrop\nafter\n"},
		{"method pointer field", callback + `type TH=class p:TCallback;end;var h:=new TH;
 h.p:=@i.Run; i:=nil; PrintLn('live'); h:=nil;`, held},
		{"method pointer return", callback + `function Get:TCallback;begin Result:=@i.Run end;
 var p:=Get(); i:=nil; p();PrintLn('live');p:=nil;`, "in\nlive\ndrop\nafter\n"},
	} {
		t.Run(tc.name, func(t *testing.T) { checkBindingLifetime(t, interfaceFixture+tc.source+" PrintLn('after');", tc.want) })
	}
}

func TestEngine_ActiveConstructor(t *testing.T) {
	for _, expr := range []string{"new TX", "TX.Create"} {
		t.Run(expr, func(t *testing.T) {
			checkBindingLifetime(t, `
 type TX=class(IInterface)
  procedure P(n:integer);begin PrintLn('in') end;
  constructor Create;begin Self.P(1);PrintLn('exit ctor') end;
  destructor Destroy;override;begin PrintLn('destroy') end;
 end;
 var x:=`+expr+`; PrintLn('held');x:=nil;`, "in\nexit ctor\nheld\ndestroy\n")
		})
	}
}

func TestEngine_InterfaceArrayReturn(t *testing.T) {
	const types = `type TFixed=array[0..0] of IInterface;
 type TDyn=array of IInterface;
 function F:TDyn;begin var x:TFixed;x[0]:=Make();`
	for _, stmt := range []string{"Exit(x)", "Result:=x", "F:=x"} {
		t.Run(stmt, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+types+stmt+` end;
 var y:=F();PrintLn(y[0]);y.Clear();PrintLn('after');`, "TInterfaceSymbol\ndrop\nafter\n")
		})
	}
}

func TestEngine_RecordReceiverOwnership(t *testing.T) {
	checkBindingLifetime(t, interfaceFixture+`
 type TRec=record value:IInterface; procedure Run; end;
 var a:array of TRec;
 procedure TRec.Run;begin a.Clear();PrintLn(value) end;
 a.SetLength(1);a[0].value:=Make();a[0].Run;PrintLn('after');`, "TInterfaceSymbol\ndrop\nafter\n")
}

func TestEngine_InterfaceCycleLifetime(t *testing.T) {
	const code = `
 type TBox = class(IInterface)
   Ref: IInterface;
   destructor Destroy; override; begin PrintLn('drop') end;
 end;
 `
	for _, tc := range []struct{ name, body, want string }{
		{"self", `var a:=new TBox; a.Ref:=a;`, "end\ndrop\n"},
		{"local", `procedure P; begin var a:=new TBox; a.Ref:=a end; P;`, "end\ndrop\n"},
		{"pair", `var a,b:TBox; a:=new TBox; b:=new TBox; a.Ref:=b;b.Ref:=a;`, "end\ndrop\ndrop\n"},
		{"explicit break", `var a:=new TBox; a.Ref:=a; a.Ref:=nil; a:=nil;`, "drop\nend\n"},
		{"explicit free", `var a:=new TBox; a.Ref:=a; a.Free;`, "drop\nend\n"},
		{"array", `type TH=class(TBox) items:array of IInterface;end;
 var a:=new TH; a.items.Add(a); var b:=a.items;`, "end\ndrop\n"},
		{"record", `type R=record item:IInterface;end;type TH=class(TBox) nested:R;end;
 var a:=new TH; a.nested.item:=a;`, "end\ndrop\n"},
		{"method", `type Handler=procedure;type TH=class(TBox)
 cb:Handler; procedure Invoke;begin end; end;
 var a:=new TH; a.cb:=@a.Invoke;`, "end\ndrop\n"},
		{"map", `type TH=class(TBox) refs:array[String] of IInterface;end;
 var a:=new TH; a.refs['one']:=a;`, "end\ndrop\n"},
	} {
		t.Run(tc.name, func(t *testing.T) { checkBindingLifetime(t, code+tc.body+" PrintLn('end');", tc.want) })
	}
}

func TestEngine_CycleChildLifetime(t *testing.T) {
	const code = `
 type TChild=class(IInterface)
   link:IInterface;
   n:Integer;
   procedure Ping; begin PrintLn(n) end;
   destructor Destroy;override;begin n:=0;PrintLn('child') end;
 end;
 type TParent=class(IInterface)
   me:IInterface;
   kid:TChild;
   destructor Destroy;override;begin PrintLn('parent');kid.Ping;PrintLn('done') end;
 end;`
	for _, tc := range []struct{ name, setup string }{
		{"child tracked first", "var c:=new TChild; var p:=new TParent; p.me:=p; p.kid:=c;"},
		{"parent tracked first", "var p:=new TParent; p.me:=p; p.kid:=new TChild;"},
		{"dependent cycles", "var p:=new TParent; p.me:=p; p.kid:=new TChild; p.kid.link:=p.kid;"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, code+tc.setup+`p.kid.n:=123; PrintLn('main');`, "main\nparent\n123\ndone\nchild\n")
		})
	}
}

func TestEngine_DestructorLocalLifetime(t *testing.T) {
	for _, end := range []string{"h := nil", "h.Free", "h.Destroy"} {
		t.Run(end, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+`
       type THolder = class
         destructor Destroy; override;
         begin
           var i := Make();
           PrintLn('in');
           inherited Destroy
         end;
       end;
       var h := new THolder;
       `+end+`;
       PrintLn('after');
     `, "in\ndrop\nafter\n")
		})
	}
}

func TestEngine_ExplicitDestructorLifetime(t *testing.T) {
	for _, call := range []string{"h.Free", "h.Destroy", "h.Kill", "var p:=@h.Destroy; p(); p:=nil"} {
		t.Run(call, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+`
     type TParent=class
       item:IInterface:=new TBox;
       destructor Destroy;override;begin PrintLn('parent');inherited Destroy end;
     end;
     type TH=class(TParent)
       destructor Destroy;override;begin PrintLn('destroy'); inherited Destroy end;
       procedure Kill;begin Destroy end;
     end;
     var h:=new TH;
     `+call+`;
     PrintLn('end');
     h:=nil;`, "destroy\nparent\ndrop\nend\n")
		})
	}
}

func TestEngine_CalleeLifetime(t *testing.T) {
	const fixture = `
   type TCallback=procedure(n:Integer);
   type TBox=class(IInterface)
     nField:Integer;
     procedure Run(n:Integer);begin PrintLn(nField) end;
     destructor Destroy;override;begin PrintLn('drop'); nField:=42 end;
   end;
   var i:=new TBox;
 `
	for _, tc := range []struct{ name, decl, target, call string }{
		{"variable", "var p:TCallback;", "p", "p(Erase())"},
		{"index", "var a:array of TCallback; a.SetLength(1);", "a[0]", "a[0](Erase())"},
		{"explicit field", "type TH=class cb:TCallback;end; var h:=new TH;", "h.cb", "h.cb(Erase())"},
		{"implicit field", `type TH=class
       cb:TCallback;
       function Clear:Integer;begin cb:=nil; PrintLn('erase'); Result:=1 end;
       procedure Invoke;begin cb(Clear()) end;
    end; var h:=new TH;`, "h.cb", "h.Invoke"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, fixture+tc.decl+`
     function Erase:Integer;begin `+tc.target+`:=nil; PrintLn('erase'); Result:=1 end;
     `+tc.target+`:=@i.Run;
     i:=nil;
     `+tc.call+`;
     PrintLn('after');
   `, "erase\n0\ndrop\nafter\n")
		})
	}
}

func TestEngine_UnitInterfaceLifetime(t *testing.T) {
	dir := t.TempDir()
	for name, src := range map[string]string{
		"Bases": `unit Bases; interface
     type IFoo=interface procedure Hi;end;
     type TBase=class(IFoo)
       procedure Hi;
       destructor Destroy;override;
     end;
     implementation
     procedure TBase.Hi;begin PrintLn('base') end;
     destructor TBase.Destroy;begin PrintLn('drop') end;
     end.`,
		"Lib": `unit Lib; interface uses Bases;
     type TBox=class(TBase) end;
     procedure Use(foo:IFoo);
     procedure UseCast(box:TBox);
     implementation
     procedure Use(foo:IFoo);begin foo.Hi end;
     procedure UseCast(box:TBox);begin var view:=box as IFoo; view.Hi end;
     end.`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".pas"), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, checked := range []bool{true, false} {
		t.Run(fmt.Sprintf("checked=%v", checked), func(t *testing.T) {
			engine, err := New(WithUnitSearchPaths(dir), WithTypeCheck(checked), WithOutput(nil))
			if err != nil {
				t.Fatal(err)
			}
			result, err := engine.Eval(`uses Lib;
      type IFoo=interface procedure Other;end;
      var x:=new TBox;
      Use(x);
      UseCast(x);
      x:=nil;
      PrintLn('end');`)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := result.Output, "base\nbase\ndrop\nend\n"; got != want {
				t.Fatalf("output %q, want %q", got, want)
			}
		})
	}
}
