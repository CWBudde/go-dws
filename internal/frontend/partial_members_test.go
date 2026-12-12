package frontend

import "testing"

func TestCompile_PartialMembers(t *testing.T) {
	for _, name := range []string{"method_duplicate_override", "partial_class1", "partial_class2", "partial_class3", "member_duplicates"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), "", fixtureExpectation(t, name+".txt"))
		})
	}

	t.Run("inherited override and qualified body", func(t *testing.T) {
		assertDiagnostics(t, `type TBase = class
  procedure Run; virtual; abstract;
end;
type TChild = class(TBase)
  procedure Run; override;
end;
procedure TChild.Run; begin end;`, "", nil)
	})

	t.Run("local overloads keep separate bodies", func(t *testing.T) {
		assertDiagnostics(t, `type T = class
  procedure Run(i: Integer);
  procedure Run(s: String);
end;
procedure T.Run(s: String); begin end;
procedure T.Run(i: Integer); begin end;`, "", []string{
			`Hint: Overloaded method "Run" should be marked with the "overload" directive [line: 3, column: 13]`,
		})
	})

	t.Run("local field collision ignores case", func(t *testing.T) {
		assertDiagnostics(t, `type T = partial class
  Value: Integer;
end;
type T = partial class
  vALue: String;
  Extra: Integer;
end;
var O := T.Create;
O.Value := O.Extra;`, "", []string{
			`Syntax Error: There is already a field with name "Value" [line: 5, column: 3]`,
		})
	})
}

func TestCompile_PartialMemberRecovery(t *testing.T) {
	assertDiagnostics(t, `type T = partial class
  procedure Run;
  procedure Other;
end;
type T = partial class
  RUN: Integer;
end;`, "", []string{
		`Syntax Error: There is already a method with name "Run" [line: 6, column: 3]`,
		`Syntax Error: Method "Other" of class "T" not implemented [line: 3, column: 13]`,
	})
}

func TestCompile_PartialAncestorHintOrder(t *testing.T) {
	assertDiagnostics(t, `type TA = class end;
type TB = class end;
type TTest = partial class(TA) end;
type TTest = class(TB) end;`, "", []string{
		`Hint: Previous declaration of class was "partial" [line: 4, column: 19]`,
		`Syntax Error: Class ancestor does not match with previous declaration [line: 4, column: 22]`,
	})
}
