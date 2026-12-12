package frontend

import "testing"

func TestCompile_MethodCompletion(t *testing.T) {
	for _, name := range []string{"new_class3", "constructor_no_name"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}

	t.Run("declaration order after recoverable error", func(t *testing.T) {
		assertDiagnostics(t, `type TZ = class
  procedure Zed;
  procedure Alpha;
end;
type TA = class
  constructor Create;
end;
new TA(1);`, "order.pas", []string{
			`Syntax Error: Too many arguments [line: 8, column: 5]`,
			`Syntax Error: Method "Zed" of class "TZ" not implemented [line: 2, column: 13]`,
			`Syntax Error: Method "Alpha" of class "TZ" not implemented [line: 3, column: 13]`,
			`Syntax Error: Method "Create" of class "TA" not implemented [line: 6, column: 15]`,
		})
	})
	t.Run("parser stop", func(t *testing.T) {
		assertDiagnostics(t, "type T = class constructor Create; end;\nnew T(1);\nPrintLn(1,);", "stop.pas", []string{
			`Syntax Error: Too many arguments [line: 2, column: 5]`,
			`Syntax Error: Expression expected [line: 3, column: 11]`,
		})
	})
}
