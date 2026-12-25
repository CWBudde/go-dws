package dwscript

import "testing"

func TestEngine_ClosureLexicalLifetime(t *testing.T) {
	const prefix = interfaceFixture + `
 type Callback = procedure;
 var saved: Callback;
 `
	const invoke = ` PrintLn('live'); saved(); saved := nil; PrintLn('after');`
	for _, tc := range []struct{ name, source, want string }{
		{"block and local shadowing", `
 procedure Save(item, other: IInterface);
 begin
   saved := lambda() begin
     begin var ItEm := 42; PrintLn(item); end;
     var other := 13;
     PrintLn(other);
     PrintLn(ITEM);
   end;
 end;
 Save(Make(), Make());`, "drop\nlive\n42\n13\nTInterfaceSymbol\ndrop\nafter\n"},
		{"member label and unrelated local", `
 type TData = record key: Integer; end;
 procedure Save(item: IInterface);
 begin
   var key: IInterface := Make();
   var unused: IInterface := Make();
   var data: TData;
   data.key := 42;
   saved := lambda() begin PrintLn(data.key); PrintLn(item); end;
 end;
 Save(Make());`, "drop\ndrop\nlive\n42\nTInterfaceSymbol\ndrop\nafter\n"},
		{"handler shadows argument", `
 procedure Save(item, err: IInterface);
 begin
   saved := lambda() begin
     try raise Exception.Create('test') except on err: Exception do PrintLn(err.Message) end;
     PrintLn(item);
   end;
 end;
 Save(Make(), Make());`, "drop\nlive\ntest\nTInterfaceSymbol\ndrop\nafter\n"},
		{"write only", `
 procedure Save(item: IInterface);
 begin
   saved := lambda() begin PrintLn('writing'); item := nil; PrintLn('clear') end;
 end;
 Save(Make());`, "live\nwriting\ndrop\nclear\nafter\n"},
		{"lazy argument captures caller", `
 procedure Keep(lazy item: IInterface);
 begin
   saved := lambda() begin PrintLn(item) end;
 end;
 procedure Save;
 begin
   var original := Make();
   Keep(original);
 end;
 Save();`, "live\nTInterfaceSymbol\ndrop\nafter\n"},
		{"forwarded lazy expression stays unevaluated in caller scope", `
 function Probe(value: IInterface): Boolean;
 begin PrintLn('read'); Result := Assigned(value) end;
 procedure Keep(lazy item: Boolean);
 begin
   saved := lambda() begin
     var original := 42;
     PrintLn(item);
     PrintLn(item);
     PrintLn(original);
   end;
 end;
 procedure Relay(lazy item: Boolean);
 begin Keep(item) end;
 procedure Save;
 begin
   var original := Make();
   Relay(Probe(original));
 end;
 Save();`, "live\nread\nTrue\nread\nTrue\n42\ndrop\nafter\n"},
		{"recursive local reads declaration scope", `
 procedure Save(item: IInterface);
 begin
   procedure ReadIt(n: Integer);
   begin if n = 0 then PrintLn(item) else ReadIt(n - 1) end;
   saved := lambda() begin var item := 42; ReadIt(2); PrintLn(item) end;
 end;
 Save(Make());`, "live\nTInterfaceSymbol\n42\ndrop\nafter\n"},
		{"routine pointer through shadowing caller", `
 procedure Save(item: IInterface);
 begin
   procedure ReadIt; begin PrintLn(item) end;
   procedure Bind(item: Integer); begin saved := @ReadIt end;
   Bind(42);
 end;
 Save(Make());`, "live\nTInterfaceSymbol\ndrop\nafter\n"},
		{"only called local in lambda", `
 procedure Save(item, other: IInterface);
 begin
   saved := lambda() begin
     procedure ReadIt; begin PrintLn(item) end;
     procedure Unused; begin PrintLn(other) end;
     ReadIt();
   end;
 end;
 Save(Make(), Make());`, "drop\nlive\nTInterfaceSymbol\ndrop\nafter\n"},
		{"unused local overload", `
 procedure Save(item, other: IInterface);
 begin
   procedure ReadIt(n: Integer); overload; begin PrintLn(other) end;
   procedure ReadIt; overload; begin PrintLn(item) end;
   saved := lambda() begin ReadIt(); end;
 end;
 Save(Make(), Make());`, "drop\nlive\nTInterfaceSymbol\ndrop\nafter\n"},
		{"same arity overload", `
 procedure Save(item, other: IInterface);
 begin
   procedure ReadIt(n: Integer); overload; begin PrintLn(other) end;
   procedure ReadIt(n: String); overload; begin PrintLn(item) end;
   saved := lambda() begin ReadIt('text'); end;
 end;
 Save(Make(), Make());`, "drop\nlive\nTInterfaceSymbol\ndrop\nafter\n"},
		{"loop variables hide outer names", `
 procedure Save(i, j: IInterface);
 begin
   saved := lambda() begin
     for var i := 1 to 2 do PrintLn(i);
     for var j in [3, 4] do PrintLn(j);
   end;
 end;
 Save(Make(), Make());`, "drop\ndrop\nlive\n1\n2\n3\n4\nafter\n"},
		{"nested lambda parameter hides outer argument", `
 type Consumer = procedure(value: Integer);
 procedure Save(value, item: IInterface);
 begin
   saved := lambda() begin
     var show: Consumer := lambda(VALUE: Integer) begin PrintLn(value); PrintLn(item) end;
     show(42);
   end;
 end;
 Save(Make(), Make());`, "drop\nlive\n42\nTInterfaceSymbol\ndrop\nafter\n"},
		{"with declaration hides outer name after initializer", `
 procedure Save(item, other: IInterface);
 begin
   saved := lambda() begin
     with item := item, other := item do PrintLn(other);
   end;
 end;
 Save(Make(), Make());`, "drop\nlive\nTInterfaceSymbol\ndrop\nafter\n"},
		{"method without receiver access", `
 type ISource = interface procedure Save; end;
 type TSource = class(ISource)
   procedure Save;
   begin
     saved := lambda() begin PrintLn('ok') end;
   end;
   destructor Destroy; override; begin PrintLn('drop') end;
 end;
 var source: ISource := new TSource;
 source.Save();
 source := nil;`, "drop\nlive\nok\nafter\n"},
		{"implicit receiver", `
 type ISource = interface procedure Save; end;
 type TSource = class(ISource)
   n: Integer;
   procedure Save;
   begin
     n := 42;
     saved := lambda() begin PrintLn(n) end;
   end;
   destructor Destroy; override; begin PrintLn('drop') end;
 end;
 var source: ISource := new TSource;
 source.Save();
 source := nil;`, "live\n42\ndrop\nafter\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, prefix+tc.source+invoke, tc.want)
		})
	}
	t.Run("nested lambda", func(t *testing.T) {
		checkBindingLifetime(t, prefix+`
 var second: Callback;
 procedure Save(item: IInterface);
 begin
   saved := lambda() begin
     second := lambda() begin PrintLn(item); end;
   end;
 end;
 Save(Make());
 PrintLn('live'); saved(); saved := nil;
 PrintLn('first'); second(); second := nil; PrintLn('after');`,
			"live\nfirst\nTInterfaceSymbol\ndrop\nafter\n")
	})
}

func TestEngine_ClosureConditionalDeclarations(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"untaken if", "if False then var item := 42; PrintLn(item)"},
		{"sibling else", "if False then var item := 42; else PrintLn(item)"},
		{"untaken else", "if True then begin end else var item := 42; PrintLn(item)"},
		{"sibling case", "case 1 of 2: var item := 42; 1: PrintLn(item); end"},
		{"untaken case", "case 1 of 2: var item := 42; end; PrintLn(item)"},
		{"untaken case else", "case 1 of 1: PrintLn(item); else var item := 42; end"},
		{"zero iteration while", "while False do var item := 42; PrintLn(item)"},
		{"skipped handler", "try begin end except var item := 42; end; PrintLn(item)"},
		{"interrupted repeat", "repeat break; var item := 42; until True; PrintLn(item)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+`
 type Callback = procedure;
 var saved: Callback;
 procedure Save(item: IInterface);
 begin
   saved := lambda begin `+tc.body+`; end;
 end;
 Save(Make());
 PrintLn('live'); saved(); saved := nil; PrintLn('after');`,
				"live\nTInterfaceSymbol\ndrop\nafter\n")
		})
	}
}
