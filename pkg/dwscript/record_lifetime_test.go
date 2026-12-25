package dwscript

import "testing"

func TestEngine_RecordInterfaceOwnership(t *testing.T) {
	const prelude = interfaceFixture + `
 type TPair = record
    item: IInterface;
    procedure Clear; begin item := nil; end;
 end;
 function Pair: TPair; begin Result.item := Make(); end;
 procedure Fill(var p:IInterface); begin p:=Make() end;
 `
	for _, tc := range []struct{ name, body string }{
		{"overwrite", "var p:TPair; p.item:=Make(); PrintLn('live'); p.item:=nil;"},
		{"copy", "var p:TPair; p.item:=Make(); var q:=p; p.item:=nil; PrintLn('live'); q.item:=nil;"},
		{"copied through parameter", "procedure Consume(p:TPair); begin p.item:=nil end; var p:TPair; p.item:=Make(); Consume(p); PrintLn('live'); p.item:=nil;"},
		{"method", "var p:TPair; p.item:=Make(); PrintLn('live'); p.Clear();"},
		{"return", "var p:=Pair(); PrintLn('live'); p.item:=nil;"},
		{"argument", "var p:TPair; Fill(p.item); PrintLn('live'); p.item:=nil;"},
		{"replace record", "var p:TPair; var q:TPair; p.item:=Make(); PrintLn('live'); p:=q;"},
		{"last owner", "begin var p:TPair; p.item:=Make(); PrintLn('live') end;"},
		{"return field", "function ReadItem(p:TPair):IInterface; begin Result:=p.item end; var p:TPair; p.item:=Make(); var i:=ReadItem(p); p.item:=nil; PrintLn('live'); i:=nil;"},
		{"nested static cells", "var a:array[1..2] of TPair; a[1].item:=Make(); var b:=a; a[1].item:=nil; PrintLn('live'); b[1].item:=nil;"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, prelude+tc.body+" PrintLn('after');", "live\ndrop\nafter\n")
		})
	}
}

func TestEngine_RecordValueStorage(t *testing.T) {
	const prelude = interfaceFixture + `
		type TPair = record Item: IInterface; end;
		var a: TPair;
		a.Item := Make();
	`
	for _, tc := range []struct{ name, body, want string }{
		{"class initializer", `
			type THolder = class Field: TPair := a; end;
			var h := new THolder;
			a.Item := nil;
			PrintLn(Assigned(h.Field.Item));
			h := nil;
		`, "True\ndrop\n"},
		{"instance method", `
			type TRunner = record
				procedure Change(p: TPair); begin p.Item := nil end;
			end;
			var runner: TRunner;
			runner.Change(a);
			PrintLn(Assigned(a.Item));
			a.Item := nil;
		`, "True\ndrop\n"},
		{"static method", `
			type TRunner = record
				class procedure Change(p: TPair); begin p.Item := nil end;
			end;
			TRunner.Change(a);
			PrintLn(Assigned(a.Item));
			a.Item := nil;
		`, "True\ndrop\n"},
		{"reference and const", `
			type TRunner = record
				procedure Change(var p: TPair; const alias: TPair);
				begin
					p.Item := nil;
					PrintLn(Assigned(alias.Item));
				end;
			end;
			var runner: TRunner;
			runner.Change(a, a);
			PrintLn(Assigned(a.Item));
		`, "drop\nFalse\nFalse\n"},
		{"parameter shadows field", `
			type TRunner = record
				Item: IInterface;
				procedure Observe(item: IInterface); begin PrintLn(Assigned(item)) end;
			end;
			var runner: TRunner;
			runner.Item := a.Item;
			a.Item := nil;
			runner.Observe(nil);
			PrintLn(Assigned(runner.Item));
			runner.Item := nil;
		`, "False\nTrue\ndrop\n"},
		{"setter value shadows field", `
			type TRunner = record
				Value: IInterface;
				F: Integer;
				property P: Integer write (F := Value);
			end;
			var runner: TRunner;
			runner.Value := a.Item;
			a.Item := nil;
			runner.P := 7;
			PrintLn(runner.F);
			PrintLn(Assigned(runner.Value));
			runner.Value := nil;
		`, "7\nTrue\ndrop\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, prelude+tc.body+" PrintLn('after');", tc.want+"after\n")
		})
	}
}
