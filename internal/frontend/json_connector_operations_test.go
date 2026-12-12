package frontend

import "testing"

func TestCompile_JSONConnectorOperations(t *testing.T) {
	t.Run("ordinary writes", func(t *testing.T) {
		assertDiagnostics(t, `var v := JSON.NewObject;
v.child := JSON.NewObject;
v.child.num := 42;
var n := 1;
n += 2;
PrintLn(v.child.num, n);`, "", nil)
	})
	t.Run("nested compound write", func(t *testing.T) {
		assertDiagnostics(t, `var v : JSONVariant;
v.child.num -= 1;`, "", []string{
			"Syntax Error: Cannot assign a value to the left-side argument [line: 2, column: 13]",
		})
	})
	for _, name := range []string{"create_static", "plus_assign_field", "extend"} {
		t.Run(name, func(t *testing.T) {
			base := "../JSONConnectorFail/" + name
			assertDiagnostics(t, fixtureSource(t, base+".pas"), "", fixtureExpectation(t, base+".txt"))
		})
	}
}
