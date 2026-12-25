package dwscript

import "testing"

const closureFixture = interfaceFixture + `
 type TGet = function : IInterface;
 type TAct = procedure;
 var saved: TGet;
 var change: TAct;
`

func TestEngine_ClosureLifetime(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"escape on error", `
    procedure P(a:IInterface);
    begin
      saved:=function:IInterface begin Result:=a end;
      raise Exception.Create('fail');
    end;
    try P(Make()) except PrintLn('caught') end;
    var item:=saved(); saved:=nil; PrintLn('held'); item:=nil;
  `, "caught\nheld\ndrop\n"},
		{"captured exception", `
    type EBox = class(Exception)
      Item:IInterface;
      destructor Destroy;override;begin PrintLn('release '+Message) end;
    end;
    procedure Fail;
    begin
      var problem:=EBox.Create('original');
      problem.Item:=Make();
      raise problem;
    end;
    try Fail; except on E:EBox do
      change:=lambda begin PrintLn(E.Message);PrintLn(Assigned(E.Item)) end;
    end;
    PrintLn('saved');change();change:=nil;
  `, "saved\noriginal\nTrue\nrelease original\ndrop\n"},
		{"self clear", `
    procedure Setup;
    begin
      var item:=Make();
      change:=lambda begin change:=nil;PrintLn(Assigned(item));PrintLn('inside') end;
    end;
    Setup();PrintLn('outside');change();
  `, "outside\nTrue\ninside\ndrop\n"},
		{"siblings", `
    procedure Setup;
    begin
      var item:IInterface;
      saved:=function:IInterface begin Result:=iTeM end;
      change:=lambda begin item:=Make() end;
      item:=Make();
    end;
    Setup(); PrintLn('one');change(); PrintLn('two');
    var item:=saved(); change:=nil; saved:=nil;
    PrintLn(Assigned(item));item:=nil;
  `, "one\ndrop\ntwo\nTrue\ndrop\n"},
		{"late write", `
    procedure Setup;
    begin
      var item:IInterface;
      change:=lambda begin item:=Make() end;
    end;
    Setup();change(); PrintLn('live');change:=nil;
  `, "live\ndrop\n"},
		{"closure copies", `
    function Build:TGet;
    begin
      var item:=Make();
      Result:=function:IInterface begin Result:=item end;
    end;
    var first:=Build();
    var second:=first;
    first:=nil; PrintLn('held'); second:=nil;
  `, "held\ndrop\n"},
		{"closure in array", `
    procedure Setup;
    begin
      var item:=Make();
      saved:=function:IInterface begin Result:=item end;
    end;
    Setup();
    var items:array of TGet;
    items.Add(saved);
    saved:=nil; PrintLn('held');items.Clear();
  `, "held\ndrop\n"},
		{"failed result", `
    function Fail:TGet;
    begin
      var item:=Make();
      Result:=function:IInterface begin Result:=item end;
      PrintLn('set');raise Exception.Create('fail')
    end;
    try saved:=Fail() except PrintLn('caught') end;
  `, "set\ndrop\ncaught\n"},
		{"handler rethrow", `
    try
      try raise Exception.Create('boom')
      except on E:Exception do begin
        change:=lambda begin PrintLn(E.Message) end;raise
      end end
    except PrintLn('caught') end;
    change();change:=nil;
  `, "caught\nboom\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, closureFixture+tc.body+"PrintLn('done');", tc.want+"done\n")
		})
	}
}

func TestEngine_ClosureAlias(t *testing.T) {
	const save = `
   procedure Keep(var item:IInterface);
   begin
     saved:=function:IInterface begin Result:=item end;
     change:=lambda begin item:=nil end;
   end;`
	for _, tc := range []struct{ name, body string }{
		{"local", "var slot:=Make();Keep(slot);"},
		{"forward", "var slot:=Make();Relay(slot);"},
		{"record", "var row:TRow;row.item:=Make();Keep(row.item);"},
		{"object", "var h:=new THolder;h.item:=Make();Keep(h.item);"},
		{"array", "var items:array of IInterface;items.Add(Make());Keep(items[0]);"},
		{"map", "var dict:array[String] of IInterface;dict['key']:=Make();Keep(dict['key']);"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, closureFixture+save+`
      procedure Relay(var slot:IInterface);begin Keep(slot) end;
      type TRow=record item:IInterface;end;
      type THolder=class item:IInterface;end;
      procedure Setup;
      begin `+tc.body+` end;
      Setup(); PrintLn('live'); PrintLn(Assigned(saved()));
      change();PrintLn(Assigned(saved()));saved:=nil;change:=nil;
      PrintLn('done');`, "live\nTrue\ndrop\nFalse\ndone\n")
		})
	}
}

func TestEngine_ClosureResult(t *testing.T) {
	for _, name := range []string{"Result", "Build"} {
		t.Run(name, func(t *testing.T) {
			checkBindingLifetime(t, closureFixture+`
       function Build:IInterface;
       begin
         Result:=Make();
         change:=lambda begin PrintLn(Assigned(`+name+`)) end;
       end;
       var obj:=Build(); obj:=nil; PrintLn('live');
       change(); change:=nil; PrintLn('done');`, "live\nTrue\ndrop\ndone\n")
		})
	}
}

func TestEngine_ClosureNested(t *testing.T) {
	for _, tc := range []struct{ name, store string }{
		{"explicit", "saved:=@ReadIt;"},
		{"bare", "saved:=ReadIt;"},
		{"bare after clear", "saved:=nil;saved:=ReadIt;"},
		{"local declaration", "var tmp:TGet:=ReadIt; saved:=tmp;"},
		{"local return", "function Callback:TGet; begin Result:=ReadIt end; saved:=Callback();"},
		{"factory", "function Callback:TGet;begin Result:=@ReadIt end;saved:=Callback;"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, closureFixture+`
       procedure Setup(a:IInterface);
       begin
         function ReadIt:IInterface;begin Result:=a end;
         `+tc.store+`
       end;
       Setup(Make());
       var obj:=saved();saved:=nil;
       PrintLn(Assigned(obj));obj:=nil;PrintLn('done');`, "True\ndrop\ndone\n")
		})
	}
}

func TestEngine_ClosureArguments(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"method var", `
     type TH=class
       procedure Keep(var item:IInterface);
       begin saved:=function:IInterface begin Result:=item end;end;
     end;
     procedure Setup;
     begin var h:=new TH;var x:=Make();h.Keep(x) end;`},
		{"record implicit", `
     type TR=record
       item:IInterface;
       procedure Keep;
       begin saved:=function:IInterface begin Result:=item end;end;
     end;
     procedure Setup;
     begin var row:TR;row.item:=Make();row.Keep() end;`},
		{"object self", `
     type TH=class
       item:IInterface;
       procedure Keep;
       begin saved:=function:IInterface begin Result:=Self.item end;end;
     end;
     procedure Setup;
     begin var h:=new TH;h.item:=Make();h.Keep() end;`},
		{"var through field", `
     type TR=record item:IInterface;end;
     procedure Keep(var item:IInterface);
     begin saved:=function:IInterface begin Result:=item end;end;
     procedure Relay(var r:TR);begin Keep(r.item) end;
     procedure Setup;
     begin var row:TR;row.item:=Make();Relay(row) end;`},
		{"by-value second argument", `
     function Clear:Integer;begin saved:=nil; Result:=0 end;
     procedure Keep(cb:TGet; dummy:Integer);begin saved:=cb end;
     procedure Setup;
     begin
       var item:=Make();
       saved:=function:IInterface begin Result:=item end;
       Keep(saved,Clear());
     end;`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, closureFixture+tc.body+`
       Setup();PrintLn('live');
       var obj:=saved();saved:=nil;
       PrintLn(Assigned(obj));obj:=nil; PrintLn('done');`, "live\nTrue\ndrop\ndone\n")
		})
	}
}

func TestEngine_ClosureWritableArguments(t *testing.T) {
	const address = `
   procedure Save(item:IInterface);
   begin
     procedure ReadIt;begin PrintLn(Assigned(item)) end;
     Keep(@ReadIt)
   end;
   Save(Make());`
	for _, tc := range []struct{ name, body, want string }{
		{"address temporary", `
   procedure Keep(var cb:TAct);
   begin change:=lambda begin cb() end; end;` + address, "live\nTrue\ndrop\nafter\n"},
		{"replace address temporary", `
   procedure Keep(var cb:TAct);
   begin change:=lambda begin cb();cb:=nil;PrintLn('cleared') end; end;` + address, "live\nTrue\ndrop\ncleared\nafter\n"},
		{"replace lambda in temporary", `
   procedure Keep(var cb:TAct);
   begin
     var local:=Make();
     procedure Show;begin PrintLn(Assigned(local)) end;
     cb:=lambda begin PrintLn('before') end;
     cb:=Show;
     change:=lambda begin cb() end;
   end;` + address, "drop\nlive\nTrue\ndrop\nafter\n"},
		{"lambda var parameter", `
   type Keeper=procedure(var arg:IInterface);
   procedure Save;
   begin
     var keep:Keeper:=lambda(var arg:IInterface) begin
       change:=lambda begin PrintLn(Assigned(arg)) end;
     end;
     var slot:=Make();
     keep(slot);slot:=nil
   end;
   Save();`, "drop\nlive\nFalse\nafter\n"},
		{"nested routine var parameter", `
   type Keeper=procedure(var arg:IInterface);
   procedure Save;
   begin
     procedure Keep(var arg:IInterface);
     begin change:=lambda begin PrintLn(Assigned(arg)) end; end;
     var cb:Keeper:=Keep;
     var slot:=Make();
     cb(slot);slot:=nil
   end;
   Save();`, "drop\nlive\nFalse\nafter\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, closureFixture+tc.body+`
   PrintLn('live');change();change:=nil;PrintLn('after');`, tc.want)
		})
	}
}

func TestEngine_ClosureCallbackDestination(t *testing.T) {
	for _, tc := range []struct{ name, prefix, body, call string }{
		{"parameter", "procedure Keep(cb:TAct);begin change:=cb end;", "Keep(Show);", "change();change:=nil;"},
		{"parameter through pointer", "type TKeep=procedure(cb:TAct);procedure Keep(cb:TAct);begin change:=cb end;", "var cb:TKeep:=@Keep;cb(Show);", "change();change:=nil;"},
		{"array", "var actions:array of TAct;", "actions.Add(Show);", "actions[0]();actions.Clear();"},
		{"writable alias", "", "slot:=Show;", "change();change:=nil;"},
		{"after lambda", "", "change:=lambda begin PrintLn('before') end; change:=Show;", "change();change:=nil;"},
		{"after clearing lambda", "", "change:=lambda begin PrintLn('before') end; change:=nil;change:=Show;", "change();change:=nil;"},
		{"typed nil", "", "var cb:TAct:=nil;cb:=Show;change:=cb;", "change();change:=nil;"},
		{"typed lambda", "", "var cb:TAct:=lambda begin PrintLn('before') end;cb:=Show;change:=cb;", "change();change:=nil;"},
		{"field", "type TH=class action:TAct;end;var h:=new TH;", "h.action:=Show;", "h.action();h.action:=nil;"},
		{"record", "type TR=record action:TAct;end;var h:TR;", "h.action:=Show;", "h.action();h.action:=nil;"},
		{"array element", "var actions:array of TAct;actions.SetLength(1);", "actions[0]:=Show;", "actions[0]();actions.Clear();"},
		{"map entry", "var actions:array[String] of TAct;", "actions['key']:=Show;", "actions['key']();actions.Clear();"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, closureFixture+tc.prefix+`
     procedure Save(var slot:TAct; item:IInterface);
     begin
       procedure Show;begin PrintLn(Assigned(item)) end;
       `+tc.body+`
     end;
     Save(change,Make());PrintLn('live');`+tc.call+`PrintLn('done');`, "live\nTrue\ndrop\ndone\n")
		})
	}
}

func TestEngine_ClosureVariant(t *testing.T) {
	checkBindingLifetime(t, closureFixture+`
   var v:Variant;
   procedure Setup;
   begin
     var box:Variant:=Make();
     change:=lambda begin PrintLn(Assigned(box));VarClear(box) end;
     v:=change;
     change:=nil;
   end;
   Setup();
   PrintLn('held');
   VarClear(v);
   PrintLn('done');`, "held\ndrop\ndone\n")
}
