package frontend

import "testing"

func TestCompile_ClassAncestorAndOperator(t *testing.T) {
	for _, name := range []string{"class_error7", "class_error4", "class_operator1"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}

	t.Run("interface first with bare operator", func(t *testing.T) {
		assertDiagnostics(t, `type ITag = interface end;
type TBox = class(ITag)
   Value: Integer;
   procedure Add(i: Integer);
   begin Value += i; end;
   operator += Integer uses Add;
end;`, "bare.pas", nil)
	})

	t.Run("missing method stops at binding", func(t *testing.T) {
		assertDiagnostics(t, `type TBox = class
   class operator += Integer uses Missing;
end;
PrintLn(UnknownName);`, "missing.pas", []string{
			`Syntax Error: Procedure expected [line: 2, column: 35]`,
		})
	})
}
