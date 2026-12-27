package dwscript

import "testing"

func TestEngine_PropertyReceiverLifetime(t *testing.T) {
	const holder = `
		type IHolder = interface
			procedure Put(v: IInterface);
			procedure PutAt(n: Integer; v: IInterface);
			function GetAt(n: Integer): Integer;
			property Item: IInterface write Put;
			property Items[n: Integer]: Integer read GetAt; default;
			property Slots[n: Integer]: IInterface write PutAt;
		end;
		type THolder = class(IHolder)
			F: IInterface;
			procedure Put(v: IInterface); begin PrintLn('put'); F := v end;
			procedure PutAt(n: Integer; v: IInterface); begin PrintLn(n); F := v end;
			function GetAt(n: Integer): Integer; begin PrintLn('get'); Result := n end;
			property Item: IInterface write Put;
			property Items[n: Integer]: Integer read GetAt; default;
			property Slots[n: Integer]: IInterface write PutAt;
			destructor Destroy; override; begin PrintLn('destroy') end;
		end;
	`
	const erase = `
		function Remove: Integer; begin h := nil; PrintLn('erase'); Result := 7 end;
		function Replace: IInterface; begin Remove(); Result := Make() end;
	`
	for _, receiver := range []string{"THolder", "IHolder"} {
		source := interfaceFixture + holder + "var h: " + receiver + " := new THolder;" + erase
		if receiver == "THolder" {
			t.Run("cast setter", func(t *testing.T) {
				checkBindingLifetime(t, source+"THolder(h).Item := Replace(); PrintLn('after');", "erase\nput\ndestroy\ndrop\nafter\n")
			})
		}
		for _, tc := range []struct{ name, body, want string }{
			{"setter", "h.Item := Replace();", "erase\nput\ndestroy\ndrop\n"},
			{"setter rhs", "h.Slots[3] := Replace();", "erase\n3\ndestroy\ndrop\n"},
			{"setter index", "h.Slots[Remove()] := Make();", "erase\n7\ndestroy\ndrop\n"},
			{"getter index", "PrintLn(h.Items[Remove()]);", "erase\nget\n7\ndestroy\n"},
			{"default getter", "PrintLn(h[Remove()]);", "erase\nget\n7\ndestroy\n"},
		} {
			t.Run(receiver+"/"+tc.name, func(t *testing.T) {
				checkBindingLifetime(t, source+tc.body+" PrintLn('after');", tc.want+"after\n")
			})
		}
	}

	const record = `
		type TRow = record
			F: IInterface;
			function GetAt(n: Integer): Integer; begin PrintLn(F); Result := n end;
			property Items[n: Integer]: Integer read GetAt; default;
			procedure Put(n: Integer); begin PrintLn(F); PrintLn(n) end;
			property Item: Integer write Put;
		end;
		var row, empty: TRow;
		function Remove: Integer; begin row := empty; PrintLn('erase'); Result := 7 end;
		row.F := Make();
	`
	for _, body := range []string{"PrintLn(row[Remove()]);", "row.Item := Remove();"} {
		t.Run("record/"+body, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+record+body+" PrintLn('after');", "erase\nTInterfaceSymbol\n7\ndrop\nafter\n")
		})
	}
}

func TestEngine_CompoundPropertyReceiverLifetime(t *testing.T) {
	const source = `
		type THolder = class
			function Get: Integer; begin Result := 2 end;
			procedure Put(v: Integer); begin PrintLn(v) end;
			function GetAt(n: Integer): Integer; begin Result := n end;
			procedure PutAt(n, v: Integer); begin PrintLn(v) end;
			property Item: Integer read Get write Put;
			property Items[n: Integer]: Integer read GetAt write PutAt; default;
			destructor Destroy; override; begin PrintLn('destroy') end;
		end;
		var h := new THolder;
		function Remove: Integer; begin h := nil; PrintLn('erase'); Result := 7 end;
	`
	for _, body := range []string{"h.Item += Remove();", "h.Items[2] += Remove();", "h[Remove()] += 2;"} {
		t.Run(body, func(t *testing.T) {
			checkBindingLifetime(t, source+body+" PrintLn('after');", "erase\n9\ndestroy\nafter\n")
		})
	}
}
