package dwscript

import "testing"

func TestEngine_ClosureLocalShadow(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"local inside lambda", `
    procedure Show; begin PrintLn(item) end;
    change := lambda begin var show := 42; PrintLn(Show) end;
  `, "drop\nlive\n42\ndone\n"},
		{"parameter outside lambda", `
    procedure Show; begin PrintLn(item) end;
    procedure Bind(show: Integer);
    begin
      change := lambda begin PrintLn(Show) end;
    end;
    Bind(42);
  `, "drop\nlive\n42\ndone\n"},
		{"var parameter aliases caller result", `
    procedure Show; begin PrintLn(item) end;
    procedure Bind(var show: TAct);
    begin
      change := lambda begin Show() end;
    end;
    function Supply: TAct;
    begin
      Result := lambda begin PrintLn(42) end;
      Bind(Result);
    end;
    var current: TAct := Supply();
  `, "drop\nlive\n42\ndone\n"},
		{"visible sibling and recursion", `
    function Recur(n: Integer): Integer;
    begin
      if n = 0 then Result := 1 else Result := 1 + Recur(n - 1);
    end;
    procedure Show;
    begin
      PrintLn(Assigned(item));
      PrintLn(Recur(2));
    end;
    change := lambda begin Show() end;
  `, "live\nTrue\n3\ndrop\ndone\n"},
		{"bare function result", `
    function ReadIt(n: Integer): Integer;
    begin
      ReadIt := n;
      Result := ReadIt + 1;
    end;
    change := lambda begin PrintLn(ReadIt(41)) end;
  `, "drop\nlive\n42\ndone\n"},
		{"address of current function", `
    function ReadIt: IInterface;
    begin
      if Assigned(change) then
        Result := item
      else
        change := lambda begin
          var callback: TGet := @ReadIt;
          PrintLn(Assigned(callback()));
        end;
    end;
    ReadIt();
  `, "live\nTrue\ndrop\ndone\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, closureFixture+`
    procedure Save(item: IInterface);
    begin
  `+tc.body+`
    end;
    Save(Make()); PrintLn('live'); change(); change := nil; PrintLn('done');
  `, tc.want)
		})
	}
}
