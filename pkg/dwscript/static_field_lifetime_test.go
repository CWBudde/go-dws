package dwscript

import (
	"fmt"
	"strings"
	"testing"
)

func TestEngine_StaticFieldLifetime(t *testing.T) {
	const class = "type TH = class class var Item: IInterface; end; "
	const record = "type TR = record class var Item: IInterface; end; "
	const helper = "type TS = helper for String class var Item: IInterface; end; "
	const put = "procedure Put(var x:IInterface); begin x:=Make() end; "
	for _, tc := range []struct{ name, source, want string }{
		{"class", class + "TH.Item:=Make(); TH.Item:=TH.Item; PrintLn('live'); TH.Item:=nil; PrintLn('after');", "live\ndrop\nafter\n"},
		{"record", record + "TR.Item:=Make(); TR.Item:=TR.Item; PrintLn('live'); TR.Item:=nil; PrintLn('after');", "live\ndrop\nafter\n"},
		{"record instance", record + "var r:TR; r.Item:=Make(); PrintLn('live'); TR.Item:=nil; PrintLn('after');", "live\ndrop\nafter\n"},
		{"inherited class", class + "type TC=class(TH) end; var c:=new TC; c.Item:=Make(); PrintLn('live'); TH.Item:=nil; PrintLn('after');", "live\ndrop\nafter\n"},
		{"alias", class + record + "TH.Item:=Make(); TR.Item:=TH.Item; TH.Item:=nil; PrintLn('live'); TR.Item:=nil; PrintLn('after');", "live\ndrop\nafter\n"},
		{"class initializer", "type TH=class class var Item:IInterface:=Make(); end; PrintLn('live'); TH.Item:=nil; PrintLn('after');", "live\ndrop\nafter\n"},
		{"class finalization", class + "TH.Item:=Make(); PrintLn('live');", "live\ndrop\n"},
		{"record finalization", record + "TR.Item:=Make(); PrintLn('live');", "live\ndrop\n"},
		{"routine class", "procedure Fill; begin " + class + "TH.Item:=Make() end; Fill; PrintLn('live');", "live\ndrop\n"},
		{"routine record", "procedure Fill; begin " + record + "TR.Item:=Make() end; Fill; PrintLn('live');", "live\ndrop\n"},
		{"reentrant finalization", class + `
			type TWatch=class(IInterface)
				destructor Destroy; override;
				begin PrintLn(Assigned(TH.Item)); TH.Item:=Make() end;
			end;
			TH.Item:=new TWatch; PrintLn('live');`, "live\nFalse\ndrop\n"},
		{"class writable", class + put + "Put(TH.Item); PrintLn('live'); TH.Item:=nil; PrintLn('after');", "live\ndrop\nafter\n"},
		{"record writable", record + put + "Put(TR.Item); PrintLn('live'); TR.Item:=nil; PrintLn('after');", "live\ndrop\nafter\n"},
		{"class array", "type TH=class class var Items:array of IInterface; end; TH.Items.Add(Make()); PrintLn('live'); TH.Items.Clear(); PrintLn('after');", "live\ndrop\nafter\n"},
		{"class method", `type TH=class
			class var Item:IInterface;
			class procedure Fill; begin Item:=Make() end;
		end;
		TH.Fill(); PrintLn('live'); TH.Item:=nil; PrintLn('after');`, "live\ndrop\nafter\n"},
		{"record method", `type TR=record
			class var Item:IInterface;
			class procedure Fill; begin Item:=Make() end;
		end;
		TR.Fill(); PrintLn('live'); TR.Item:=nil; PrintLn('after');`, "live\ndrop\nafter\n"},
		{"class property", `type TH=class
			class var Item:IInterface;
			class property Value:IInterface read Item write Item;
		end;
		TH.Value:=Make(); PrintLn('live'); TH.Value:=nil; PrintLn('after');`, "live\ndrop\nafter\n"},
		{"record property", `type TR=record
			class var Item:IInterface;
			class property Value:IInterface read Item write Item;
		end;
		TR.Value:=Make(); PrintLn('live'); TR.Value:=nil; PrintLn('after');`, "live\ndrop\nafter\n"},
		{"helper", helper + "String.Item:=Make(); PrintLn(Assigned(String.Item)); PrintLn('live'); String.Item:=String.Item; String.Item:=nil; PrintLn('after');", "True\nlive\ndrop\nafter\n"},
		{"helper alias", helper + "var i:=Make(); String.Item:=i; i:=nil; PrintLn('live'); String.Item:=nil; PrintLn('after');", "live\ndrop\nafter\n"},
		{"helper initializer", "type TS=helper for String class var Item:IInterface:=Make(); end; PrintLn('live'); String.Item:=nil; PrintLn('after');", "live\ndrop\nafter\n"},
		{"helper array", "type TS=helper for String class var Items:array of IInterface; end; String.Items.Add(Make()); PrintLn('live'); String.Items.Clear(); PrintLn('after');", "live\ndrop\nafter\n"},
		{"helper finalization", helper + "String.Item:=Make(); PrintLn('live');", "live\ndrop\n"},
		{"helper method", `type TS=helper for String
			class var Item:IInterface;
			class procedure Fill; static; begin Item:=Make() end;
		end;
		String.Fill(); PrintLn('live'); String.Item:=nil; PrintLn('after');`, "live\ndrop\nafter\n"},
		{"reentrant write", class + `
			type TWatch=class(IInterface)
				destructor Destroy; override;
				begin PrintLn(Assigned(TH.Item)); TH.Item:=Make() end;
			end;
			TH.Item:=new TWatch; TH.Item:=nil; PrintLn('live'); TH.Item:=nil;`, "False\nlive\ndrop\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+tc.source, tc.want)
		})
	}
}

func TestEngine_ProgramTeardown(t *testing.T) {
	const variables = `
		type TH=class class var Item:IInterface; end;
		var i:IInterface;
		var j:IInterface;
		var k:IInterface;
	`
	for _, tc := range []struct{ name, destroy, setup, want string }{
		{"same variable", "PrintLn(Assigned(i)); i:=Make();", "i:=new TWatch;", "False\ndrop\n"},
		{"earlier release", "k:=Make();", "i:=new TWatch;", "drop\n"},
		{"shared variable", "k:=nil; PrintLn('held');", "i:=Make(); j:=new TWatch; k:=i;", "held\ndrop\n"},
		{"shared static", "k:=nil; PrintLn('held');", "TH.Item:=Make(); j:=new TWatch; k:=TH.Item;", "held\ndrop\n"},
		{"static to variable", "i:=Make();", "TH.Item:=new TWatch;", "drop\n"},
		{"alternating", `
			if Assigned(TH.Item) then PrintLn('stale');
			if n=1 then TH.Item:=new TWatch else if n=2 then i:=new TWatch else TH.Item:=Make();
		`, "i:=new TWatch;", "drop\n"},
		{"typed program slot", "i:=new TBox; PrintLn(i);", "i:=new TWatch;", "TInterfaceSymbol\ndrop\n"},
		{"typed static slot", "TH.Item:=new TBox; PrintLn(TH.Item);", "TH.Item:=new TWatch;", "TInterfaceSymbol\ndrop\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := interfaceFixture + variables + `
				var n:=0;
				type TWatch=class(IInterface)
					destructor Destroy; override;
					begin Inc(n); ` + tc.destroy + ` end;
				end;
			` + tc.setup
			checkBindingLifetime(t, source, tc.want)
		})
	}
}

func TestEngine_ProgramTeardownLimit(t *testing.T) {
	const code = `
 var n:=0;
 var held:IInterface;
 type TWatch=class(IInterface)
   destructor Destroy;override;
 end;
 destructor TWatch.Destroy;
 begin
   Inc(n);
   if n<12 then held:=new TWatch else PrintLn(n);
 end;
 held:=new TWatch;`
	// Finite reentrant cleanup succeeds when it fits in the configured depth.
	checkBindingLifetime(t, code, "12\n")
	engine, err := New(WithMaxRecursionDepth(8), WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	program, err := engine.Compile(code)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Run(program); err == nil || !strings.Contains(err.Error(), "recursion") || !strings.Contains(err.Error(), "finalization") {
		t.Fatalf("run error %v, want finalization recursion limit", err)
	}
}

func TestEngine_CycleTeardownDepth(t *testing.T) {
	const source = `
   type TLink = class(IInterface)
     Me: IInterface;
     Child: TLink;
     procedure Ping; begin end;
     destructor Destroy; override;
   end;
   var n := 0;
   destructor TLink.Destroy;
   begin
     Inc(n);
     PrintLn('drop');
     %s
   end;
   %s`
	const chain = `
   var head: TLink;
   for var i := 1 to 25 do begin
     var node := new TLink;
     node.Me := node;
     node.Child := head;
     head := node
   end;
 `
	for _, tc := range []struct {
		name, destroy, build string
		wantLimit            bool
	}{
		{"existing chain", "", chain, false},
		{"temporary child reference", "if Assigned(Child) then Child.Ping;", chain, false},
		{"new cycles", "if n<25 then begin var next:=new TLink; next.Me:=next end;", "var h:=new TLink; h.Me:=h;", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine, err := New(WithMaxRecursionDepth(8), WithOutput(nil))
			if err != nil {
				t.Fatal(err)
			}
			program, err := engine.Compile(fmt.Sprintf(source, tc.destroy, tc.build))
			if err != nil {
				t.Fatal(err)
			}
			result, err := engine.Run(program)
			if tc.wantLimit {
				if err == nil || !strings.Contains(err.Error(), "recursion") || !strings.Contains(err.Error(), "finalization") {
					t.Fatalf("error %v, want finalization recursion limit", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got, want := result.Output, strings.Repeat("drop\n", 25); got != want {
				t.Fatalf("output %q, want %q", got, want)
			}
		})
	}
}

func TestEngine_AggregateTeardown(t *testing.T) {
	for _, tc := range []struct{ name, decl, fill, write string }{
		{"array", "var a:array of IInterface;", "a.Add(Make());", "a.Add(Make()); PrintLn(a.Length);"},
		{"static array", "var a:array[1..3] of IInterface;", "a[2]:=Make();", "a[2]:=Make(); PrintLn(Ord(Assigned(a[2])));"},
		{"record", "type TRow=record item:IInterface;end; var a:TRow;", "a.item:=Make();", "a.item:=Make(); PrintLn(Ord(Assigned(a.item)));"},
		{"map", "var a:array[String] of IInterface;", "a['key']:=Make();", "a['key']:=Make(); PrintLn(a.Count);"},
		{"nested", "type TRow=record items:array of IInterface;end; var a:array[1..1] of TRow;", "a[1].items.Add(Make());", "a[1].items.Add(Make()); PrintLn(a[1].items.Length);"},
		{"class variable", "type TList=class class var Items:array of IInterface;end;", "TList.Items.Add(Make());", "TList.Items.Add(Make()); PrintLn(TList.Items.Length);"},
	} {
		for _, fill := range []string{"", tc.fill} {
			t.Run(tc.name+"/"+fill, func(t *testing.T) {
				holder := "var h:TWatch;"
				setup := "h:=new TWatch;"
				if tc.name == "class variable" {
					holder = "type TH=class class var h:TWatch;end;"
					setup = "TH.h:=new TWatch;"
				}
				source := interfaceFixture + `
       type TWatch=class destructor Destroy;override;end;
     ` + holder + tc.decl + `
       destructor TWatch.Destroy;
       begin
         PrintLn('watch');
         ` + tc.write + `
         PrintLn('done')
       end;
     ` + setup + fill + " PrintLn('end');"
				want := "end\n"
				if fill != "" {
					want += "drop\n"
				}
				checkBindingLifetime(t, source, want+"watch\n1\ndone\ndrop\n")
			})
		}
	}
}
