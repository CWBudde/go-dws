package dwscript

import "testing"

func TestEngine_VariantMemberLifetime(t *testing.T) {
	const wipe = `procedure Wipe(var v:Variant); begin VarClear(v) end;`
	for _, tc := range []struct{ name, body string }{
		{"class method", `
 type TRow=class class var item:Variant;
   class procedure Clear; begin VarClear(ITEM) end;
 end;
 TRow.item:=Make(); PrintLn('live'); TRow.Clear;`},
		{"class method var", `
 type TRow=class class var item:Variant;
   class procedure Clear; begin Wipe(item) end;
 end;
 TRow.item:=Make(); PrintLn('live'); TRow.Clear;`},
		{"instance method", `
 type TRow=class class var item:Variant;
   procedure Clear; begin VarClear(item) end;
 end;
 var row:=new TRow; TRow.item:=Make(); PrintLn('live'); row.Clear;`},
		{"inherited static var", `
 type TBase=class class var item:Variant; end;
 type TRow=class(TBase)
   procedure Clear; begin Wipe(ITEM) end;
 end;
 var row:=new TRow; TBase.item:=Make(); PrintLn('live'); row.Clear;`},
		{"instance field var", `
 type TRow=class item:Variant;
   procedure Clear; begin Wipe(item) end;
 end;
 var row:=new TRow; row.item:=Make(); PrintLn('live'); row.Clear;`},
		{"record instance", `
 type TRow=record class var item:Variant; end;
 var row:TRow; TRow.item:=Make(); PrintLn('live'); VarClear(row.item);`},
		{"record instance var", `
 type TRow=record class var item:Variant; end;
 var row:TRow; TRow.item:=Make(); PrintLn('live'); Wipe(row.item);`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+wipe+tc.body+"PrintLn('done');", "live\ndrop\ndone\n")
		})
	}
}

func TestEngine_VariantMemberAlias(t *testing.T) {
	for _, tc := range []struct{ name, declaration string }{
		{"class", "type TRow=class class var item:Variant; end; var row:=new TRow;"},
		{"record", "type TRow=record class var item:Variant; end; var row:TRow;"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+tc.declaration+`
 procedure Clear(var v:Variant);
 begin TRow.item:=Null; PrintLn(VarIsNull(v)) end;
 TRow.item:=Make(); Clear(row.item); PrintLn('done');`, "drop\nTrue\ndone\n")
		})
	}
}

func TestEngine_VariantImplicitMemberAlias(t *testing.T) {
	checkBindingLifetime(t, interfaceFixture+`
 procedure Clear(var first, second:Variant);
 begin first:=Null; PrintLn(VarIsNull(second)) end;
 type TRow=class item:Variant;
   procedure Test; begin Clear(item, item) end;
 end;
 var row:=new TRow; row.item:=Make(); PrintLn('live'); row.Test; PrintLn('done');`, "live\ndrop\nTrue\ndone\n")
}

func TestEngine_VariantMemberShadowing(t *testing.T) {
	checkBindingLifetime(t, interfaceFixture+`
 procedure Wipe(var v:Variant); begin VarClear(v) end;
 type TRow=class class var item:Variant;
   class procedure Clear;
   begin var item:Variant:=1; Wipe(item); PrintLn('local'); VarClear(TRow.item) end;
 end;
 TRow.item:=Make(); TRow.Clear; PrintLn('done');`, "local\ndrop\ndone\n")
}

func TestEngine_VariantMethodArgumentLifetime(t *testing.T) {
	for _, tc := range []struct{ name, write, want string }{
		{"clear", "VarClear(v)", "live\ndrop\ncleared\ndone\n"},
		{"replace", "v:=Make()", "live\ndrop\ncleared\ndrop\ndone\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+`
 type TRow=class
   procedure Update(var v:Variant); begin `+tc.write+` end;
 end;
 var row:=new TRow;
 var a:array of Variant;
 var x:=Make(); a.Add(x); row.Update(a[0]);
 PrintLn('live'); x:=nil; PrintLn('cleared'); a.Clear(); PrintLn('done');`, tc.want)
		})
	}
}

func TestEngine_VariantInheritedFieldLifetime(t *testing.T) {
	checkBindingLifetime(t, interfaceFixture+`
 procedure Wipe(var v:Variant); begin VarClear(v) end;
 type TBase=class item:Variant;
   procedure Init; begin item:=Make() end;
   procedure Clear; begin Wipe(item) end;
 end;
 type TRow=class(TBase) item:Variant; end;
 var row:=new TRow; row.Init; row.item:=1;
 PrintLn('live'); row.Clear; PrintLn('done');`, "live\ndrop\ndone\n")
}
