package frontend

import "testing"

func TestCompile_PropertyVarStorage(t *testing.T) {
	for _, name := range []string{"passing_prop_var", "passing_prop_var2"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}
	t.Run("property assignment and field mutation remain valid", func(t *testing.T) {
		assertDiagnostics(t, `type TBase = class
  Value: Integer;
  property P: Integer read Value write Value;
end;
type TChild = class(TBase) end;
var child := TChild.Create;
child.P := 1;
Dec(child.Value);
Dec(child.P);
Dec(child);`, "property.pas", []string{
			`Syntax Error: Invalid Instruction - function or assignment expected [line: 9, column: 11]`,
			`Syntax Error: Argument 0 (a) cannot be passed as Var-parameter [line: 9, column: 5]`,
			`Syntax Error: Integer expected [line: 10, column: 5]`,
		})
	})
	t.Run("a field sharing a constructor name is still storage", func(t *testing.T) {
		assertDiagnostics(t, `type TTarget = class
  Value: Integer;
  constructor Init; begin end;
  property P: Integer read Value write Value;
end;
type THolder = class Init: TTarget; end;
var holder: THolder;
Inc(holder.Init.P);`, "field.pas", []string{
			`Syntax Error: Invalid Instruction - function or assignment expected [line: 8, column: 17]`,
			`Syntax Error: Argument 0 (a) cannot be passed as Var-parameter [line: 8, column: 5]`,
		})
	})
}
