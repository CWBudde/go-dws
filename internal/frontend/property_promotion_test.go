package frontend

import "testing"

func TestCompile_PropertyPromotion(t *testing.T) {
	t.Run("bad declarations preserve inherited read", func(t *testing.T) {
		const name = "property_promotion"
		assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
	})
	t.Run("a promotion changes the visibility for descendants", func(t *testing.T) {
		assertDiagnostics(t, `type TBase = class
protected
  Field: Integer;
  property Value: Integer read Field write Field;
end;
type TPublic = class(TBase)
public
  property Value;
end;
type TChild = class(TPublic)
protected
  property Value;
end;
var obj := TChild.Create;
obj.Value := 1;
PrintLn(obj.Value);`, "promote.pas", []string{
			`Syntax Error: Cannot demote property visibility [line: 12, column: 12]`,
		})
	})
	t.Run("inaccessible property and declared spelling of field", func(t *testing.T) {
		assertDiagnostics(t, `type TBase = class
public
  Data: Integer;
private
  property Hidden: Integer read Data;
end;
type TChild = class(TBase)
  property Hidden;
  property data;
end;`, "members.pas", []string{
			`Syntax Error: There is no accessible member with name "Hidden" for type TChild [line: 8, column: 12]`,
			`Syntax Error: "Data" is not a property [line: 9, column: 12]`,
		})
	})
	t.Run("other inherited members are not properties", func(t *testing.T) {
		assertDiagnostics(t, `type TBase = class
  class var Shared: Integer;
  class const Answer = 42;
  procedure Run; empty;
  constructor Make; begin end;
end;
type TChild = class(TBase)
  property shared;
  property answer;
  property run;
  property make;
end;`, "other.pas", []string{
			`Syntax Error: "Shared" is not a property [line: 8, column: 12]`,
			`Syntax Error: "Answer" is not a property [line: 9, column: 12]`,
			`Syntax Error: "Run" is not a property [line: 10, column: 12]`,
			`Syntax Error: "Make" is not a property [line: 11, column: 12]`,
		})
	})
	t.Run("same visibility keeps both accessors", func(t *testing.T) {
		assertDiagnostics(t, `type TBase = class
  Field: Integer;
  property Value: Integer read Field write Field;
end;
type TChild = class(TBase)
  property Value;
end;
var obj := TChild.Create;
obj.Value := 1;
PrintLn(obj.Value);`, "same.pas", nil)
	})
}
