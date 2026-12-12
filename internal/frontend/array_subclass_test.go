package frontend

import "testing"

func TestCompile_ArraySubclassArguments(t *testing.T) {
	t.Run("base array cannot stand in for descendants", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "array_assign_subclass.pas"), "", fixtureExpectation(t, "array_assign_subclass.txt"))
	})
	t.Run("descendant array fits base class parameter", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "../ArrayPass/array_assign_subclass.pas"), "", nil)
	})
	t.Run("aliases and class methods", func(t *testing.T) {
		assertDiagnostics(t, `type TBase = class end;
type TDerived = class(TBase) end;
type TAlias = TDerived;
type TList = array of TBase;
type TReader = class
  class procedure ReadItems(const items : TList); begin end;
end;
var values : array of TAlias;
TReader.ReadItems(values);`, "", nil)
	})
	t.Run("unrelated and reverse var arguments", func(t *testing.T) {
		assertDiagnostics(t, `type TBase = class end;
type TChild = class(TBase) end;
type TOther = class end;
type TList = array of TChild;
procedure Replace(var items : TList); begin end;
var unrelated : array of TOther;
var parents : array of TBase;
Replace(unrelated);
Replace(parents);`, "", []string{
			`Syntax Error: Argument 0 expects type "TList" instead of "array of TOther" [line: 8, column: 9]`,
			`Syntax Error: Argument 0 expects type "TList" instead of "array of TBase" [line: 9, column: 9]`,
		})
	})
	t.Run("strict parameter requires exact type", func(t *testing.T) {
		assertDiagnostics(t, `type TChild = class end;
type TList = array of TObject;
procedure RequireExact(items : type TList); begin end;
var children : array of TChild;
RequireExact(children);`, "", []string{
			`Syntax Error: Argument 0 expects type "TList" instead of "array of TChild" [line: 5, column: 14]`,
		})
	})
	t.Run("no static array or scalar widening", func(t *testing.T) {
		assertDiagnostics(t, `type TChild = class end;
type TList = array of TObject;
type TNumbers = array of Float;
procedure ReadItems(items : TList); begin end;
procedure ReadNumbers(items : TNumbers); begin end;
var fixed : array [1..2] of TChild;
var numbers : array of Integer;
ReadItems(fixed);
ReadNumbers(numbers);`, "", []string{
			`Syntax Error: Argument 0 expects type "TList" instead of "array [1..2] of TChild" [line: 8, column: 11]`,
			`Syntax Error: Argument 0 expects type "TNumbers" instead of "array of Integer" [line: 9, column: 13]`,
		})
	})
}
