package dwscript

import "testing"

func TestEngine_ObjectFieldLifetime(t *testing.T) {
	const holder = `
		type THolder = class
			FItem: IInterface;
			function Get: IInterface; begin Result := FItem end;
			procedure SetItem(x: IInterface); begin FItem := x end;
			property Item: IInterface read Get write FItem;
			property Other: IInterface read FItem write SetItem;
		end;
		var h := THolder.Create;
	`
	for _, tc := range []struct{ name, source, want string }{
		{"field", holder + `
			h.FItem := Make();
			h.FItem := h.FItem;
			PrintLn('held');
			h.FItem := nil;
		`, "held\ndrop\n"},
		{"property getter alias", holder + `
			h.Item := Make();
			var alias := h.Item;
			h.Item := nil;
			PrintLn('held');
			alias := nil;
		`, "held\ndrop\n"},
		{"method setter", holder + `
			h.Other := Make();
			PrintLn('held');
			h.Other := nil;
		`, "held\ndrop\n"},
		{"typed stores", holder + `
			h.FItem := new TBox;
			PrintLn(h.FItem);
			h.Item := nil;
			h.Item := new TBox;
			PrintLn(h.Other);
			h := nil;
		`, "TInterfaceSymbol\ndrop\nTInterfaceSymbol\ndrop\n"},
		{"object getter", `
			type THolder = class
				FItem: TBox;
				function Get: TBox; begin Result := FItem end;
				property Item: TBox read Get write FItem;
			end;
			var h := new THolder;
			h.Item := new TBox;
			PrintLn(h.Item.ClassName);
			PrintLn('held');
			h := nil;
		`, "TBox\nheld\ndrop\n"},
		{"initializer", `
			type THolder = class
				Item: IInterface := Make();
				destructor Destroy; override; begin PrintLn(Item) end;
			end;
			var h := new THolder;
			PrintLn('held');
			h := nil;
		`, "held\nTInterfaceSymbol\ndrop\n"},
		{"explicit free", `
			type THolder = class
				Item: IInterface := new TBox;
				destructor Destroy; override; begin PrintLn(Item) end;
			end;
			var h := THolder.Create;
			PrintLn('held');
			h.Free();
			PrintLn('freed');
			h := nil;
		`, "held\nTInterfaceSymbol\ndrop\nfreed\n"},
		{"raising destructor", `
			type THolder = class
				Item: IInterface;
				destructor Destroy; override; begin raise Exception.Create('fail') end;
			end;
			var h := new THolder;
			h.Item := Make();
			PrintLn('held');
			try h.Free() except on e: Exception do PrintLn(e.Message) end;
			h := nil;
		`, "held\ndrop\nfail\n"},
		{"raising destructor with alias", `
			type THolder = class
				Item: IInterface;
				destructor Destroy; override; begin raise Exception.Create('fail') end;
			end;
			var h := new THolder;
			var alias := Make();
			h.Item := alias;
			try h.Free() except on e: Exception do PrintLn(e.Message) end;
			alias := nil;
			PrintLn('freed');
			h := nil;
		`, "fail\ndrop\nfreed\n"},
		{"raising constructor with alias", `
			var alias := Make();
			type THolder = class
				Item: IInterface := alias;
				constructor Create; begin raise Exception.Create('fail') end;
			end;
			try var h := new THolder; except on e: Exception do PrintLn(e.Message) end;
			alias := nil;
		`, "fail\ndrop\n"},
		{"raising initializer with alias", `
			var alias := Make();
			function Fail: Integer; begin raise Exception.Create('fail') end;
			type TParent = class Item: IInterface := alias; end;
			type THolder = class(TParent) Later: Integer := Fail(); end;
			try var h := new THolder; except on e: Exception do PrintLn(e.Message) end;
			alias := nil;
		`, "fail\ndrop\n"},
		{"inherited destructor", `
			type TParent = class
				Item: IInterface := Make();
				destructor Destroy; override; begin PrintLn('parent') end;
			end;
			type TChild = class(TParent)
				destructor Destroy; override; begin inherited Destroy; PrintLn(Item) end;
			end;
			var h := new TChild;
			h.Destroy();
			PrintLn('freed');
			h := nil;
		`, "parent\nTInterfaceSymbol\ndrop\nfreed\n"},
		{"writable field", holder + `
			procedure Put(var x: IInterface); begin x := Make() end;
			procedure Clear(var x: IInterface); begin x := nil end;
			Put(h.FItem);
			PrintLn('held');
			Clear(h.FItem);
		`, "held\ndrop\n"},
		{"result alias during call", holder + `
			function Clear: Integer; begin h.FItem := nil; PrintLn('cleared'); Result := 0 end;
			procedure Use(item: IInterface; n: Integer); begin PrintLn(item) end;
			h.FItem := Make();
			Use(h.Item, Clear());
		`, "cleared\nTInterfaceSymbol\ndrop\n"},
		{"shadowed fields", `
			type TParent = class
				FItem: IInterface;
				procedure SetParent; begin FItem := Make() end;
			end;
			type TChild = class(TParent)
				FItem: IInterface;
			end;
			var h := new TChild;
			h.SetParent();
			h.FItem := Make();
			PrintLn('both');
			h.FItem := nil;
			PrintLn('one');
			h := nil;
		`, "both\ndrop\none\ndrop\n"},
		{"reentrant store retains incoming", holder + `
			var incoming := Make();
			type TWatch = class(IInterface)
				destructor Destroy; override;
				begin
					if h.FItem = incoming then PrintLn('published');
					incoming := nil;
				end;
			end;
			h.FItem := new TWatch;
			h.FItem := incoming;
			PrintLn('held');
			h.FItem := nil;
		`, "published\nheld\ndrop\n"},
		{"reentrant teardown", `
			type THolder = class FItem, Watch: IInterface; end;
			var h := new THolder;
			type TWatch = class(IInterface)
				destructor Destroy; override;
				begin
					PrintLn('watch');
					h.FItem := nil;
				end;
			end;
			h.FItem := Make();
			h.Watch := new TWatch;
			h.Free();
			PrintLn('freed');
		`, "watch\ndrop\nfreed\n"},
		{"reentrant replacement", holder + `
			type TWatch = class(IInterface)
				destructor Destroy; override;
				begin
					if not Assigned(h.FItem) then PrintLn('cleared');
					h.FItem := Make();
				end;
			end;
			h.FItem := new TWatch;
			h.FItem := nil;
			PrintLn('held');
			h := nil;
		`, "cleared\nheld\ndrop\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+tc.source+" PrintLn('after');", tc.want+"after\n")
		})
	}
}
