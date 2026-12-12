package frontend

import "testing"

func TestCompile_MembershipList(t *testing.T) {
	for _, name := range []string{"case_range_typecheck", "in_typecheck1", "in_operator_order", "in_operator8"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), "", fixtureExpectation(t, name+".txt"))
		})
	}
	t.Run("scalar positions across comments", func(t *testing.T) {
		assertDiagnostics(t, `if 1 in [ {first} 'a', 2, {later}
  'b'] then PrintLn(1);`, "", []string{
			`Syntax Error: Incompatible types: "Integer" and "String" [line: 1, column: 19]`,
			`Syntax Error: Incompatible types: "Integer" and "String" [line: 1, column: 25]`,
		})
	})
}
