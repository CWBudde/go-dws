package frontend

import "testing"

func TestCompile_NestedClassTypeCollisions(t *testing.T) {
	t.Run("nested class shadows owner and collides with field", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "class_duplicate_subtype.pas"), "class_duplicate_subtype.pas",
			fixtureExpectation(t, "class_duplicate_subtype.txt"))
	})
	t.Run("aliases share the member namespace in declaration order", func(t *testing.T) {
		assertDiagnostics(t, `type TOuter = class
  First: Integer;
  type FIRST = String;
  type Second = String;
  second: Integer;
  type SECOND = Integer;
end;`, "alias.pas", []string{
			`Syntax Error: Name "FIRST" already exists [line: 3, column: 8]`,
			`Syntax Error: Name "Second" already exists [line: 5, column: 3]`,
			`Syntax Error: Name "SECOND" already exists [line: 6, column: 8]`,
		})
	})
	t.Run("nested class can complete a forward", func(t *testing.T) {
		assertDiagnostics(t, `type TOuter = class
  type TInner = class;
  type TInner = class end;
  Field: TInner;
end;`, "forward.pas", nil)
	})
	t.Run("only program forwards are checked at end of program", func(t *testing.T) {
		assertDiagnostics(t, `type TOuter = class
  type TInner = class;
end;
type TGlobal = class;`, "forward.pas", []string{
			`Syntax Error: Class "TGlobal" isn't defined completely [line: 4, column: 21]`,
		})
	})
}
