package dwscript

import "testing"

func TestEngine_VariantOwnership(t *testing.T) {
	for _, tc := range []struct{ name, setup, release string }{
		{"initialize", "var box:Variant:=x;", "VarClear(box)"},
		{"assign", "var box:Variant; box:=x;", "box:=Null"},
		{"initialize then clear", "var box:Variant:=x;", "box:=Unassigned"},
		{"explicit cast", "var box:=Variant(x);", "VarClear(box)"},
		{"overwrite", "var box:Variant:=x;", "box:=17"},
		{"copy", "var other:Variant:=x; var box:=other; VarClear(other);", "VarClear(box)"},
		{"replace copy", "var other:Variant:=x; var box:Variant; box:=other; other:=False;", "box:=nil"},
		{"self assignment", "var box:Variant:=x; box:=box;", "VarClear(box)"},
		{"var parameter", "procedure SetBox(var dest:Variant); begin dest:=x end; var box:Variant;SetBox(box);", "VarClear(box)"},
		{"forwarded var", "procedure Clear(var dest:Variant);begin VarClear(dest) end;var box:Variant:=x;", "Clear(box)"},
		{"value parameter", "procedure Clear(dest:Variant);begin VarClear(dest) end;var box:Variant:=x;Clear(box);", "box:=Unassigned"},
		{"explicit return", "function Get:Variant; begin Result:=x end;var box:=Get();", "VarClear(box)"},
		{"exit value", "function Get:Variant; begin Exit(x) end;var box:=Get();", "VarClear(box)"},
		{"return parameter", "function Get(a:Variant):Variant;begin Result:=a end;var box:=Get(x);", "VarClear(box)"},
		{"failed result", "var box:Variant:=x;function Fail:Variant;begin Result:=box; raise Exception.Create('fail') end;try Fail() except end;", "VarClear(box)"},
		{"record", "type TRow=record item:Variant;end; var row:TRow;row.item:=x;", "VarClear(row.item)"},
		{"copied record", "type TRow=record item:Variant;end; var row:TRow;row.item:=x;var other:=row;VarClear(row.item);", "other.item:=False"},
		{"field", "type TRow=class item:Variant;end;var row:=new TRow;row.item:=x;", "VarClear(row.item)"},
		{"field through var", "type TRow=class item:Variant;end; procedure SetBox(var dest:Variant);begin dest:=x end;var row:=new TRow;SetBox(row.item);", "row.item:=Null"},
		{"clear static class", "type TRow=class class var item:Variant;end;TRow.item:=x;", "VarClear(TRow.item)"},
		{"clear static record", "type TRow=record class var item:Variant;end;TRow.item:=x;", "VarClear(TRow.item)"},
		{"static", "type TRow=class class var item:Variant;end;TRow.item:=x;", "TRow.item:=False"},
		{"dynamic array", "var a:array of Variant; a.Add(x);", "a.Clear()"},
		{"array alias", "var a:array of Variant; a.Add(x); var other:=a; a:=nil;", "VarClear(other[0])"},
		{"static array", "var a:array[1..3] of Variant; a[2]:=x;", "a[2]:=Unassigned"},
		{"map", "var m:array[String] of Variant; m['one']:=x;", "m['one']:=True"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+"var x:IInterface:=Make();"+tc.setup+"x:=nil;PrintLn('held');"+tc.release+"; PrintLn('done');", "held\ndrop\ndone\n")
		})
	}
}

func TestEngine_VariantLifetime(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"temporary", "var held:Variant:=Make(); PrintLn('held');VarClear(held); PrintLn('done');", "held\ndrop\ndone\n"},
		{"object", "var a:=new TBox;var held:Variant:=a;a:=nil;PrintLn('held');VarClear(held); PrintLn('done');", "held\ndrop\ndone\n"},
		{"cast and copy", "var a:=Variant(Make());var b:=a;VarClear(a);PrintLn('held');VarClear(b); PrintLn('done');", "held\ndrop\ndone\n"},
		{"class end", "type TRow=class class var item:Variant;end;TRow.item:=Variant(Make());PrintLn('held');", "held\ndrop\n"},
		{"initialized class end", "type TRow=class class var item:Variant:=Unassigned;end;TRow.item:=Variant(Make());PrintLn('held');", "held\ndrop\n"},
		{"initialized record end", "type TRow=record class var item:Variant:=Variant(nil);end;TRow.item:=Variant(Make());PrintLn('held');", "held\ndrop\n"},
		{"record end", "type TRow=record class var item:Variant;end;TRow.item:=Variant(Make());PrintLn('held');", "held\ndrop\n"},
		{"reentrant", `var v:Variant; type TWatch=class(IInterface)
 destructor Destroy;override;begin PrintLn('watch'); VarClear(v) end;end;
 var i:IInterface:=new TWatch; v:=Variant(i); i:=nil;
 v:=Variant(Make()); PrintLn('live'); VarClear(v);PrintLn('after');`, "watch\nlive\ndrop\nafter\n"},
		{"program end", "var held:Variant:=Make();PrintLn('held');", "held\ndrop\n"},
		{"discarded result", "function Get:Variant; begin Result:=Make() end; Get(); PrintLn('done');", "drop\ndone\n"},
		{"replace", "var held:Variant:=Make();PrintLn('one');held:=Make();PrintLn('two');VarClear(held);PrintLn('done');", "one\ndrop\ntwo\ndrop\ndone\n"},
		{"handle", `procedure Fail; begin var x:IInterface:=new TBox;var held:Variant:=x;x:=nil; PrintLn('held');raise Exception.Create('fail') end;
 try Fail except PrintLn('caught') end; PrintLn('end');`, "held\ndrop\ncaught\nend\n"},
		{"escape handler", `var held:Variant;
 procedure Fail; begin var x:IInterface:=new TBox;held:=x;raise Exception.Create('fail') end;
 try Fail except PrintLn('caught') end; VarClear(held);PrintLn('end');`, "caught\ndrop\nend\n"},
		{"reference during call", `var held:Variant:=Make();
 function Clear:Integer;begin VarClear(held);Result:=1 end;
 procedure Both(v:Variant;b:Integer);begin PrintLn('both') end;
 Both(held,Clear());PrintLn('done');`, "both\ndrop\ndone\n"},
		{"aggregate inside Variant", `var items:array of IInterface;items.Add(Make());
 var held:Variant:=items;items:=nil;PrintLn('held'); VarClear(held);PrintLn('done');`, "held\ndrop\ndone\n"},
		{"cycle", `type TLoop=class(IInterface) item:Variant; destructor Destroy;override;begin PrintLn('drop') end; end;
 var a:=new TLoop;a.item:=Variant(a);a:=nil;PrintLn('end');`, "end\ndrop\n"},
	} {
		t.Run(tc.name, func(t *testing.T) { checkBindingLifetime(t, interfaceFixture+tc.body, tc.want) })
	}
}

func TestEngine_VariantInterfaceRoundTrip(t *testing.T) {
	const decl = `type IX=interface procedure Run; end;
 type TX=class(IX)
  procedure Run; begin PrintLn('run') end;
  destructor Destroy;override;begin PrintLn('drop') end;
 end;
 var i:IX:=new TX;`
	for _, tc := range []struct{ name, store string }{
		{"initialize", "var v:Variant:=i;var j:IX:=v;"},
		{"assignment", "var v:Variant;v:=i;var j:IX; j:=v;"},
		{"via var", "var v:Variant:=i;procedure SetIt(var a:IX);begin a:=v end;var j:IX;SetIt(j);"},
		{"return", "var v:Variant:=i;function Get:IX;begin Result:=v end;var j:=Get();"},
		{"nil then reassign", "var v:Variant;v:=i;var j:IX:=v; j:=nil;j:=v;"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, decl+tc.store+"i:=nil; VarClear(v); j.Run; j:=nil;PrintLn('done');", "run\ndrop\ndone\n")
		})
	}
}

func TestEngine_VariantScalarOverwrite(t *testing.T) {
	checkBindingLifetime(t, interfaceFixture+`
 procedure Show(var v:Variant);
 begin PrintLn(LeftStr(v,2)) end;
 var a:array of Variant;
 a.Add(Make());
 PrintLn('held');
 a[0]:='word';
 Show(a[0]);
 a[0]:=42;
 PrintLn(IntToStr(a[0]));
 a[0]:=1.5;
 PrintLn(FloatToStr(a[0]));
 a[0]:=True;
 PrintLn(BoolToStr(a[0]));
 `, "held\ndrop\nwo\n42\n1.5\nTrue\n")
}

func TestEngine_VariantInterfaceAssignment(t *testing.T) {
	const decl = `type IX=interface procedure Run; end;
 type TX=class(IX)
  procedure Run;begin PrintLn('ok') end;
  destructor Destroy;override;begin PrintLn('drop') end;
 end;
 type TWrong=class
  procedure Run;begin PrintLn('wrong!') end;
 end;
 function NewX:IX;begin Result:=new TX end;`
	for _, empty := range []string{"VarClear(v)", "v:=nil", "v:=Unassigned", "v:=Null"} {
		t.Run(empty, func(t *testing.T) {
			checkBindingLifetime(t, decl+"var v:Variant:=NewX; var i:IX;"+empty+"; i:=v;PrintLn(Assigned(i));i:=NewX;i.Run;i:=nil;", "drop\nFalse\nok\ndrop\n")
		})
	}
	for _, tc := range []struct{ name, decl, assign, use string }{
		{"initialize", "", "var j:IX:=v;j.Run", ""},
		{"value parameter", "procedure Use(a:IX);begin a.Run end;", "Use(v)", ""},
		{"result", "function Bad:IX;begin Result:=v end;", "var j:=Bad();j.Run", ""},
		{"class variable", "type TRow=class class var x:IX;end;TRow.x:=NewX;", "TRow.x:=v", "TRow.x.Run;TRow.x:=nil;"},
		{"record class variable", "type TRow=record class var x:IX;end;TRow.x:=NewX;", "TRow.x:=v", "TRow.x.Run;TRow.x:=nil;"},
		{"implicit", "type TRow=class x:IX; procedure SetIt;begin x:=v end;end;var row:=new TRow;row.x:=NewX;", "row.SetIt()", "row.x.Run;row.x:=nil;"},
		{"array add", "var arr:array of IX;", "arr.Add(v)", ""},
		{"record property", `type TRow=record
			item:IX;
			property X:IX read item write item;
			procedure Init; begin X:=v end;
		end;var row:TRow;row.item:=NewX;`, "row.Init()", "row.item.Run;row.item:=nil;"},
		{"array literal", "", "var arr:array of IX:=[v];arr[0].Run", ""},
		{"variable", "var j:IX:=NewX;", "j:=v", "j.Run;j:=nil;"},
		{"var parameter", "procedure Put(var x:IX);begin x:=v end; var j:IX:=NewX;", "Put(j)", "j.Run;j:=nil;"},
		{"exit value", "function Bad:IX;begin Exit(v) end;", "var j:=Bad();j.Run", ""},
		{"field", "type TRow=class x:IX;end;var row:=new TRow;row.x:=NewX;", "row.x:=v", "row.x.Run;row.x:=nil;"},
		{"record", "type TRow=record x:IX;end;var row:TRow;row.x:=NewX;", "row.x:=v", "row.x.Run;row.x:=nil;"},
		{"array", "var arr:array of IX;arr.Add(NewX());", "arr[0]:=v", "arr[0].Run;arr[0]:=nil;"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := "caught\n"
			if tc.use != "" {
				want += "ok\ndrop\n"
			}
			checkBindingLifetime(t, decl+"var v:Variant:=new TWrong;"+tc.decl+"try "+tc.assign+" except PrintLn('caught') end;"+tc.use+"PrintLn('done');", want+"done\n")
		})
	}
}

func TestEngine_VariantMapAlias(t *testing.T) {
	checkBindingLifetime(t, interfaceFixture+`
 var m:array[String] of Variant;
 var count:=0;
 function Key:String;begin Inc(count);Result:='x' end;
 procedure Both(var a,b: Variant);
 begin
   b:=Null;
   PrintLn(VarIsNull(a));
   a:=Make();
   VarClear(b);
   PrintLn(VarIsEmpty(a));
 end;
 m['x']:=Make(); Both(m[Key()],m[Key()]);PrintLn(count);PrintLn('done');`,
		"drop\nTrue\ndrop\nTrue\n2\ndone\n")
}

func TestEngine_VariantInlineStorage(t *testing.T) {
	for _, tc := range []struct{ name, decl, field string }{
		{"record", "type TRow=record item:IInterface;end;var row:TRow;", "row.item"},
		{"fixed array", "var row:array[1..3] of IInterface;", "row[1]"},
	} {
		for _, store := range []string{"var v:Variant:=row;", "var v:Variant;v:=row;", "var v:=Variant(row);"} {
			t.Run(tc.name+"/"+store, func(t *testing.T) {
				checkBindingLifetime(t, interfaceFixture+tc.decl+tc.field+":=Make();"+store+tc.field+":=nil; PrintLn('held'); VarClear(v);PrintLn('done');", "held\ndrop\ndone\n")
			})
		}
	}
	checkBindingLifetime(t, interfaceFixture+`
 var row:array of IInterface;row.Add(Make());
 var v:Variant:=row; row[0]:=nil; PrintLn('shared');VarClear(v);
 `, "drop\nshared\n")
}

func TestEngine_VariantRecordInitializer(t *testing.T) {
	checkBindingLifetime(t, interfaceFixture+`
    function NewItem:Variant;
    begin
        PrintLn('init');
        Result:=Make()
    end;
    type TRow=record item:Variant:=NewItem();end;
    var row:TRow;
    PrintLn('held');
    VarClear(row.item);
    PrintLn('done');`, "init\nheld\ndrop\ndone\n")
}

func TestEngine_VariantArrayLiteralSnapshot(t *testing.T) {
	for _, tc := range []struct{ name, store string }{
		{"unboxed", "var a:array of Variant:=[row]; row[1]:=nil;"},
		{"assignment", "var a:array of Variant; a:=[row]; row[1]:=nil;"},
		{"boxed", "var v:Variant:=row; row[1]:=nil; var a:array of Variant:=[v]; v[1]:=nil;"},
		{"append", "var v:Variant:=row; row[1]:=nil; var a:array of Variant; a.Add(v); v[1]:=nil;"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+`
				var row:array[1..3] of IInterface;
				row[1]:=Make();`+tc.store+`
				PrintLn('held');
				var i:IInterface:=a[0][1];
				VarClear(a[0]);
				PrintLn(Assigned(i));
				i:=nil;
				PrintLn('done');`, "held\nTrue\ndrop\ndone\n")
		})
	}
}

func TestEngine_VariantSnapshotBeforeSibling(t *testing.T) {
	const setup = `
		var row:array[1..3] of IInterface;
		row[1]:=Make();
		var v:Variant:=row;
		row[1]:=nil;
		function Clear:Integer; begin v[1]:=nil; Result:=0 end;
	`
	for _, tc := range []struct{ name, action string }{
		{"argument", `
			procedure Check(x:Variant;b:Integer);
			begin PrintLn(Assigned(x[1])) end;
			Check(v, Clear());`},
		{"index", `
			var a:array[0..1] of Variant;
			a[Clear()]:=v;
			PrintLn(Assigned(a[0][1])); VarClear(a[0]);`},
		{"receiver", `
			type TH=class item:Variant;end;
			var h:=new TH;
			function Holder:TH;begin Clear();Result:=h end;
			Holder().item:=v;
			PrintLn(Assigned(h.item[1]));VarClear(h.item);`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+setup+tc.action+"PrintLn('done');", "True\ndrop\ndone\n")
		})
	}
}

func TestEngine_VariantImplicitCopy(t *testing.T) {
	for _, tc := range []struct{ name, decl, set string }{
		{"field", "item:Variant;", "item:=row"},
		{"property", "item:Variant;property X:Variant read item write item;", "X:=row"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+`
				var row:array[1..3] of IInterface;
				row[1]:=Make();
				type TH=class `+tc.decl+`
					procedure Init;begin `+tc.set+` end;
				end;
				var h:=new TH;
				h.Init();row[1]:=nil;
				PrintLn('held');VarClear(h.item);PrintLn('done');`, "held\ndrop\ndone\n")
		})
	}
}
