package dwscript

import "testing"

func TestClassInvariantExtension(t *testing.T) {
	// The pin has a token for invariants, but no class contract reader.
	// go-dws retains the clause for AST consumers only.
	for _, clause := range []string{"", "invariants False;", "invariants 42 : Missing();", "invariants Missing();"} {
		t.Run(clause, func(t *testing.T) {
			checkBothModesOutput(t, "type T = class\n  "+clause+"\nend;\nvar o := T.Create; Print(Assigned(o));", "True")
		})
	}

	const src = `var checks := 0;
var messages := 0;
function Explain: String; begin Inc(messages); Result := "broken"; end;
type TBase = class
  function ReadOK: Boolean;
  property OK: Boolean read ReadOK;
  procedure Step; virtual;
  procedure Fail;
  invariants
    OK : Explain();
end;
type TChild = class(TBase)
  procedure Step; override;
end;
function TBase.ReadOK: Boolean; begin Inc(checks); Result := False; end;
procedure TBase.Step; begin Print('B'); end;
procedure TChild.Step; begin inherited; Print('C'); end;
procedure TBase.Fail; begin raise Exception.Create('fail'); end;
var x := TChild.Create;
Print(checks); Print(messages);
x.Step;
try x.Fail; except on E: Exception do Print(E.Message); end;
Print(checks); Print(messages);
Print(x.OK); Print(checks); Print(Explain()); Print(messages);`
	t.Run("entry exits and explicit getter", func(t *testing.T) {
		checkBothModesOutput(t, src, "00BCfail00False1broken1")
	})
}

func TestInvariantsIdentifier(t *testing.T) {
	for _, field := range []string{"Invariants: Integer", "Invariants, Other: Integer", "Other, Invariants: Integer", "Invariants := 3", "Invariants = 3"} {
		t.Run(field, func(t *testing.T) {
			checkBothModesOutput(t, "type T = class\n  "+field+`;
  procedure Bump;
end;
procedure T.Bump; begin Invariants := Invariants + 1; end;
var x := T.Create;
x.Invariants := 41; x.Bump; Print(x.Invariants);`, "42")
		})
	}
}
