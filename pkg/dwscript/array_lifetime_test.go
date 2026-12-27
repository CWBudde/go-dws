package dwscript

import "testing"

func TestEngine_ArrayReceiverOwnership(t *testing.T) {
	const prelude = interfaceFixture + `
		type TSlots = array of IInterface;
		var a: TSlots;
		function Erase: Integer;
		begin
			a := [];
			PrintLn('erase');
			Result := 0;
		end;
		procedure See(var x: IInterface; n: Integer);
		begin
			PrintLn(x);
		end;
	`
	const overloads = `
		procedure Pick(var x: IInterface; n: Integer); overload;
		begin PrintLn(x) end;
		procedure Pick(x: String; n: String); overload;
		begin PrintLn('wrong') end;
	`
	const member = `
		type THolder = class items: TSlots; end;
		var h := new THolder;
		h.items.Add(Make());
		function ClearField: Integer;
		begin h.items := a; PrintLn('erase'); Result := 0 end;
	`
	const nested = `
		var rows: array of TSlots;
		rows.SetLength(1);
		rows[0].Add(Make());
		function ClearRows: Integer;
		begin rows := []; PrintLn('erase'); Result := 0 end;
	`
	const read = "erase\nTInterfaceSymbol\ndrop\nafter\n"
	const write = "erase\ndrop\nafter\n"
	for _, tc := range []struct{ name, body, want string }{
		{"read", "a.Add(Make()); var y := a[Erase()]; PrintLn(y); y := nil;", read},
		{"var index", "a.Add(Make()); See(a[Erase()], 0);", read},
		{"var later argument", "a.Add(Make()); See(a[0], Erase());", read},
		{"var write", `procedure ClearSlot(var x: IInterface; n: Integer);
			begin PrintLn('inside'); x := nil; PrintLn('cleared') end;
			a.Add(Make()); ClearSlot(a[0], Erase());`, "erase\ninside\ndrop\ncleared\nafter\n"},
		{"in-place clear", `procedure Probe(var x: IInterface; n: Integer);
			begin try PrintLn(x) except PrintLn('stale') end end;
			function Resize: Integer; begin a.Clear(); PrintLn('clear'); Result := 0 end;
			a.Add(Make()); Probe(a[0], Resize());`, "drop\nclear\nstale\nafter\n"},
		{"var through alias", "procedure F(var b: TSlots); begin See(b[Erase()], 0) end; a.Add(Make()); F(a);", read},
		{"overload", overloads + "a.Add(Make()); Pick(a[Erase()], 0);", read},
		{"write", "a.Add(Make()); a[Erase()] := nil;", write},
		{"swap", "a.Add(Make()); var y: IInterface; Swap(a[Erase()], y); PrintLn(y); y := nil;", read},
		{"member read", member + "var y := h.items[ClearField()]; PrintLn(y); y := nil;", read},
		{"member write", member + "h.items[ClearField()] := nil;", write},
		{"nested read", nested + "var y := rows[ClearRows()][0]; PrintLn(y); y := nil;", read},
		{"nested var", nested + "See(rows[0][ClearRows()], 0);", read},
		{"nested overload", overloads + nested + "Pick(rows[ClearRows()][0], 0);", read},
		{"nested resize", nested + "SetLength(rows[ClearRows()], 0);", write},
		{"compound", nested + "rows[ClearRows()] += a;", write},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, prelude+tc.body+" PrintLn('after');", tc.want)
		})
	}
}

func TestEngine_ArrayForInOwnership(t *testing.T) {
	const prelude = interfaceFixture + "type TSlots = array of IInterface; var a: TSlots; "
	for _, tc := range []struct{ name, body, want string }{
		{"existing", "var q: IInterface; a.Add(Make()); for q in a do PrintLn('inside'); a.Clear(); PrintLn('live'); q := nil;", "inside\nlive\ndrop\n"},
		{"replace", "var q := Make(); a.Add(Make(), Make()); for q in a do PrintLn('inside'); a.Clear(); PrintLn('live'); q := nil;", "drop\ninside\ninside\ndrop\nlive\ndrop\n"},
		{"empty", "var q := Make(); for q in a do PrintLn('inside'); PrintLn('live'); q := nil;", "live\ndrop\n"},
		{"nil slot", "SetLength(a, 1); var q := Make(); for q in a do PrintLn(q); PrintLn('live'); q := Make(); q := nil;", "drop\nnil\nlive\ndrop\n"},
		{"inline", "a.Add(Make()); for var q in a do begin a.Clear(); PrintLn('live') end;", "live\ndrop\n"},
		{"implicit", "a.Add(Make()); for q in a do begin a.Clear(); PrintLn('live') end;", "live\ndrop\n"},
		{"body write", "a.Add(Make()); for var q in a do begin a.Clear(); PrintLn('live'); q := Make(); PrintLn('new') end;", "live\ndrop\nnew\ndrop\n"},
		{"shadow", "var q := Make(); procedure Each; begin for var q in a do begin a.Clear(); PrintLn('inside') end end; a.Add(Make()); Each(); PrintLn('live'); q := nil;", "inside\ndrop\nlive\ndrop\n"},
		{"break", "a.Add(Make()); for var q in a do begin a.Clear(); PrintLn('live'); break end;", "live\ndrop\n"},
		{"continue", "a.Add(Make(), Make()); var i := 0; for var q in a do begin a[i] := nil; PrintLn(i); Inc(i); continue end;", "0\ndrop\n1\ndrop\n"},
		{"exit", "procedure Each; begin for var q in a do begin a.Clear(); PrintLn('live'); Exit end; PrintLn('bad') end; a.Add(Make()); Each();", "live\ndrop\n"},
		{"return", "function First: IInterface; begin for var q in a do begin a.Clear(); Exit(q) end end; a.Add(Make()); var i := First(); PrintLn('live'); i := nil;", "live\ndrop\n"},
		{"writable", "procedure Each(var q: IInterface); begin for q in a do PrintLn('inside') end; a.Add(Make()); var i: IInterface; Each(i); a.Clear(); PrintLn('live'); i := nil;", "inside\nlive\ndrop\n"},
		{"writable slot", "procedure Each(var q: IInterface); begin for q in a do PrintLn('inside') end; a.Add(Make()); var b: TSlots; b.SetLength(1); Each(b[0]); a.Clear(); PrintLn('live'); b.Clear();", "inside\nlive\ndrop\n"},
		{"record", "type TRow = record item: IInterface; end; var rows: array of TRow; rows.SetLength(1); rows[0].item := Make(); for var row in rows do begin rows.Clear(); PrintLn('live') end;", "live\ndrop\n"},
		{"static", "type TRow = array[1..1] of IInterface; var rows: array of TRow; rows.SetLength(1); rows[0][1] := Make(); for var row in rows do begin rows.Clear(); PrintLn('live') end;", "live\ndrop\n"},
		{"dynamic", "var rows: array of TSlots; rows.SetLength(1); rows[0].Add(Make()); for var row in rows do begin rows.Clear(); PrintLn('live') end;", "live\ndrop\n"},
		{"rebind source", "a.Add(Make(), Make()); for var q in a do begin a := []; PrintLn('live') end;", "live\nlive\ndrop\ndrop\n"},
		{"rebind in step", "function Stride: Integer; begin a := []; Result := 1 end; a.Add(Make()); for var q in a step Stride() do PrintLn('live');", "live\ndrop\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, prelude+tc.body+" PrintLn('after');", tc.want+"after\n")
		})
	}
}

func TestEngine_ForInWritableOrdinal(t *testing.T) {
	const source = `
		procedure Each(var n: Integer);
		begin
			for n in 'Az' do PrintLn(n);
		end;
		var i := 0;
		Each(i);
		PrintLn(i);
	`
	checkBindingLifetime(t, source, "65\n122\n122\n")
}

func TestEngine_ArrayForInExitCleanup(t *testing.T) {
	const source = `
		var a: array of IInterface;
		type TBox = class(IInterface)
			destructor Destroy; override;
			begin
				PrintLn('first');
				PrintLn('second');
			end;
		end;
		procedure Each;
		begin
			for var q in a do begin a.Clear(); PrintLn('live'); Exit end;
			PrintLn('bad');
		end;
		a.Add(new TBox);
		Each();
		PrintLn('after');
	`
	checkBindingLifetime(t, source, "live\nfirst\nsecond\nafter\n")
}

func TestEngine_ArrayForInRaiseCleanup(t *testing.T) {
	checkBindingLifetime(t, interfaceFixture+"var a: array of IInterface; a.Add(Make()); try for var q in a do begin a.Clear(); PrintLn('live'); raise Exception.Create('x') end; except PrintLn('caught') end; PrintLn('after');", "live\ndrop\ncaught\nafter\n")
}

func TestEngine_ArrayElementOwnership(t *testing.T) {
	const dynamic = "type TSlots = array of IInterface; var a: TSlots; "
	for _, tc := range []struct{ name, setup, release string }{
		{"indexed", "SetLength(a, 1); a[0] := Make(); a[0] := a[0];", "a[0] := nil;"},
		{"writable", "procedure Put(var x: IInterface); begin x := Make() end; a.SetLength(1); Put(a[0]);", "a[0] := nil;"},
		{"writable clear", "procedure Erase(var x: IInterface); begin x := nil end; a.Add(Make());", "Erase(a[0]);"},
		{"alias", "a.Add(Make()); var b := a; a := [];", "b.Clear();"},
		{"copy", "a.Add(Make()); var b := a.Copy(); a.Clear();", "b.Clear();"},
		{"replace with copy", "a.Add(Make()); a := a.Copy();", "a.Clear();"},
		{"duplicate", "a.Add(Make()); a.Add(a); a.Delete(0);", "a.Clear();"},
		{"insert", "a.Insert(0, Make());", "a.Delete(0);"},
		{"remove", "a.Add(Make());", "a.Remove(a[0]);"},
		{"resize", "a.Add(Make()); a.SetLength(2);", "a.SetLength(0);"},
		{"builtin resize", "a.Add(Make()); SetLength(a, 2);", "SetLength(a, 0);"},
		{"discard pop", "a.Push(Make());", "a.Pop();"},
		{"capture pop", "a.Push(Make()); var i: IInterface := a.Pop();", "i := nil;"},
		{"reinsert pop", "a.Push(Make()); a.Push(a.Pop());", "a.Clear();"},
		{"outer slot", "var rows: array of TSlots; rows.SetLength(1); rows[0] := a; a.Add(Make()); a := [];", "rows.Clear();"},
		{"inner slot", "var rows: array of TSlots; rows.SetLength(1); rows[0].Add(Make());", "rows[0].Clear();"},
		{"builtin inner slot", "var rows: array of TSlots; SetLength(rows, 1); SetLength(rows[0], 1); rows[0][0] := Make();", "SetLength(rows, 0);"},
		{"nested pop", "var rows: array of TSlots; rows.SetLength(1); rows[0].Add(Make()); var b: TSlots := rows.Pop();", "b.Clear();"},
		{"static slot copy", "type TFixed = array[1..1] of IInterface; var x: TFixed; x[1] := Make(); var rows: array of TFixed; rows.Add(x); x[1] := nil;", "rows.Clear();"},
		{"static slot literal", "type TFixed = array[1..1] of IInterface; var x: TFixed; x[1] := Make(); var rows: array of TFixed := [(x)]; x[1] := nil;", "rows.Clear();"},
		{"record slot literal", "type TRow = record item: IInterface; end; var x: TRow; x.item := Make(); var rows: array of TRow := [(x)]; x.item := nil;", "rows.Clear();"},
		{"builtin record slot", "type TRow = record item: IInterface; end; var rows: array of TRow; SetLength(rows, 1); rows[0].item := Make();", "rows.Clear();"},
		{"static read", "type TFixed = array[1..1] of IInterface; var rows: array of TFixed; rows.SetLength(1); rows[0][1] := Make(); var x: TFixed; x := rows[0]; rows[0][1] := nil;", "x[1] := nil;"},
		{"static copy", "type TFixed = array[1..1] of IInterface; var x: TFixed; x[1] := Make(); var y: TFixed := x; x[1] := nil;", "y[1] := nil;"},
		{"literal", "var b: TSlots := [Make()];", "b.Clear();"},
		{"return", "function NewArray: TSlots; begin Result.Add(Make()) end; var b := NewArray();", "b.Clear();"},
		{"move", "a.Add(Make(), nil); a.Move(0, 1); a.Swap(0, 1); a.Reverse(); a.Delete(0, 0);", "a.Clear();"},
		{"swap", "a.Add(Make(), nil); Swap(a[0], a[1]);", "a.Clear();"},
		{"failed insert", "a.Add(Make()); try a.Insert(3, a[0]); except end;", "a.Clear();"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+dynamic+tc.setup+" PrintLn('live'); "+tc.release+" PrintLn('after');", "live\ndrop\nafter\n")
		})
	}
}

func TestEngine_ArrayInterfaceLifetimeConversion(t *testing.T) {
	for _, tc := range []struct{ name, setup string }{
		{"literal", "var a: array of IInterface := [new TBox];"},
		{"indexed", "var a: array of IInterface; a.SetLength(1); a[0] := new TBox;"},
		{"insert", "var a: array of IInterface; a.Insert(0, new TBox);"},
		{"add", "var a: array of IInterface; a.Add(new TBox);"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+tc.setup+" PrintLn(a[0]); a.Clear(); PrintLn('after');", "TInterfaceSymbol\ndrop\nafter\n")
		})
	}
}

func TestEngine_ArrayReleaseDuringMutation(t *testing.T) {
	const source = `
		var a: array of IInterface;
		type TReenter = class(IInterface)
			destructor Destroy; override;
			begin
				PrintLn(a.Length);
				a.Add(nil);
			end;
		end;
		function Make: IInterface; begin Result := new TReenter end;
		a.Add(Make(), Make(), Make());
		a.Delete(0, 2);
		PrintLn(a.Length);
		a.Clear();
		PrintLn(a.Length);
	`
	checkBindingLifetime(t, source, "1\n2\n3\n0\n1\n")
}

func TestEngine_ArrayInterfaceLifetimeRebind(t *testing.T) {
	const source = `
		var a: array of IInterface;
		type TRebind = class(IInterface)
			destructor Destroy; override;
			begin
				PrintLn(a.Length);
				a := [];
			end;
		end;
		a.Add(new TRebind, new TRebind);
		PrintLn('clear');
		a.Clear();
		PrintLn('after');
	`
	checkBindingLifetime(t, source, "clear\n0\n0\nafter\n")
}

func TestEngine_ArrayInterfaceLifetimeReplace(t *testing.T) {
	const source = `
		var a: array of IInterface;
		type TReenter = class(IInterface)
			destructor Destroy; override;
			begin
				PrintLn(a.Length);
				a.Clear();
			end;
		end;
		a.Add(new TReenter);
		a[0] := Make();
		PrintLn(a.Length);
	`
	checkBindingLifetime(t, interfaceFixture+source, "1\ndrop\n0\n")
}
