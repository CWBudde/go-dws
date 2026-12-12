package frontend

import "testing"

func TestCompile_InheritedMethods(t *testing.T) {
	for _, name := range []string{"inherited2", "inherited7"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}
}

func TestCompile_InheritedMethodLookup(t *testing.T) {
	t.Run("a matching name alone does not override", func(t *testing.T) {
		assertDiagnostics(t, `type TBase = class
   procedure Run; begin end;
end;
type TChild = class(TBase)
   procedure Run;
   begin
      inherited {comment}
         ;
   end;
end;`, "hidden.pas", []string{
			`Syntax Error: Name expected after "inherited" [line: 8, column: 10]`,
		})
	})
	t.Run("class reference without indexing", func(t *testing.T) {
		assertDiagnostics(t, `type TBase = class
   function GetType: TClass;
   begin Result := inherited ClassType; end;
end;`, "classtype.pas", nil)
	})
	t.Run("named abstract method", func(t *testing.T) {
		assertDiagnostics(t, `type TBase = class
   procedure Run; virtual; abstract;
end;
type TChild = class(TBase)
   procedure Run; override;
   begin
      inherited Run();
   end;
end;`, "abstract.pas", []string{
			`Syntax Error: Trying to call an abstract method [line: 7, column: 20]`,
		})
	})
}
