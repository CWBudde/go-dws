package dwscript

import "testing"

func TestEngine_VariantIndexLifetime(t *testing.T) {
	const common = `
 var outer:array[1..3] of Variant;
 var count:=0;
 function Slot:Integer;begin Inc(count);Result:=1 end;
 procedure Both(var x,y:Variant);
 begin
   y:=Null;
   PrintLn(VarIsNull(x));
   x:=Make();
   VarClear(y);
   PrintLn(VarIsEmpty(x))
 end;
 `
	const list = `
 var a:array of Variant;
 function Item:Integer;begin Inc(count);Result:=0 end;
 a.Add(Make());outer[1]:=a;a:=nil;
 `
	const dict = `
 var a:array[String] of Variant;
 function Item:String;begin Inc(count);Result:='key' end;
 a['key']:=Make();outer[1]:=a;a:=nil;
 `
	for _, container := range []struct{ name, setup string }{
		{"array", list},
		{"map", dict},
	} {
		for _, tc := range []struct{ name, write, want string }{
			{"overwrite", "outer[Slot()][Item()]:=Null;", "drop\n2\n"},
			{"clear", "VarClear(outer[Slot()][Item()]);", "drop\n2\n"},
			{"aliases", "Both(outer[Slot()][Item()],outer[Slot()][Item()]);", "drop\nTrue\ndrop\nTrue\n4\n"},
		} {
			t.Run(container.name+"/"+tc.name, func(t *testing.T) {
				source := common + container.setup + "PrintLn('held');" + tc.write + "PrintLn(count);PrintLn('done');"
				checkBindingLifetime(t, interfaceFixture+source, "held\n"+tc.want+"done\n")
			})
		}
	}
}

func TestEngine_VariantOverloadMapAlias(t *testing.T) {
	checkBindingLifetime(t, interfaceFixture+`
 var m:array[String] of Variant;
 var count:=0;
 function Key:String;begin Inc(count);Result:='x' end;
 procedure ReadBack(var x:Variant; tag:Integer); overload;
 begin
   m['x']:=Null;
   PrintLn(VarIsNull(x));
   x:=Make()
 end;
 procedure ReadBack(x:Variant; tag:String); overload; begin PrintLn('wrong') end;
 m['x']:=False; ReadBack(m[Key()],1); PrintLn(count); VarClear(m['x']); PrintLn('done');`,
		"True\n1\ndrop\ndone\n")
}

func TestEngine_VariantMemberIndexLifetime(t *testing.T) {
	checkBindingLifetime(t, interfaceFixture+`
 type THolder=class data:Variant; end;
 var h:=new THolder;
 var a:array of Variant;
 a.Add(Make());h.data:=a;a:=nil;
 PrintLn('held'); h.data[0]:=Null; PrintLn('done');`, "held\ndrop\ndone\n")
}

func TestEngine_VariantNestedMemberIndexLifetime(t *testing.T) {
	checkBindingLifetime(t, interfaceFixture+`
 type THolder=class data:array[1..3] of Variant; end;
 var h:=new THolder;
 var a:array of Variant;
 var count:=0;
 function Holder:THolder;begin Inc(count);Result:=h end;
 a.Add(Make());h.data[1]:=a;a:=nil;
 PrintLn('held'); Holder().data[1][0]:=Null; PrintLn(count);`, "held\ndrop\n1\n")
}

func TestEngine_VariantNestedFixedFieldLifetime(t *testing.T) {
	for _, tc := range []struct{ name, declaration, grid string }{
		{"class field", "type THolder=class grid:array[0..1,0..1] of Variant; end; var h:=new THolder;", "h.grid"},
		{"record field", "type THolder=record grid:array[0..1,0..1] of Variant; end; var h:THolder;", "h.grid"},
		{"class variable", "type THolder=class class var grid:array[0..1,0..1] of Variant; end;", "THolder.grid"},
		{"record in array", "type THolder=record grid:array[0..1,0..1] of Variant; end; var h:array of THolder; h.SetLength(2);", "h[1].grid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+tc.declaration+
				tc.grid+"[1,0]:=Make(); PrintLn('live');"+
				tc.grid+"[0][1]:="+tc.grid+"[1][0];"+tc.grid+"[1,0]:=Null; PrintLn('held');"+
				"VarClear("+tc.grid+"[0,1]); PrintLn('done');", "live\nheld\ndrop\ndone\n")
		})
	}
}

// Containers inside a fixed array field are storage, not throwaway zeros.
func TestEngine_NestedFixedFieldWrites(t *testing.T) {
	checkBindingLifetime(t, `
 type TRow=array[0..1] of Integer;
 type THolder=class
   rows:array[0..1] of TRow;
   maps:array[0..1] of array[String] of Integer;
   class var shared:array[0..1] of TRow;
   procedure Put; begin rows[0][1]:=4 end;
 end;
 var h:=new THolder;
 h.rows[1][0]:=5; h.Put; h.maps[1]['a']:=6; h.shared[1][1]:=7;
 var other:=new THolder;
 PrintLn(h.rows[1][0]); PrintLn(h.rows[0][1]); PrintLn(h.maps[1]['a']);
 PrintLn(THolder.shared[1][1]); PrintLn(other.rows[1][0]);`, "5\n4\n6\n7\n0\n")
}
