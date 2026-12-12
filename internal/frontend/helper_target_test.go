package frontend

import "testing"

func TestCompile_HelperTargets(t *testing.T) {
	for _, name := range []string{"mixed_helper", "helper_of_delegate", "helper_as_type"} {
		t.Run(name, func(t *testing.T) {
			path := "../HelpersFail/" + name
			assertDiagnostics(t, fixtureSource(t, path+".pas"), "", fixtureExpectation(t, path+".txt"))
		})
	}
	t.Run("qualified targets", func(t *testing.T) {
		assertDiagnostics(t, `type I = interface end;
type H = interface helper for I end;
type R = record helper for Integer end;
type C = class helper for class of TObject end;`, "", nil)
	})
	t.Run("delegate alias with separated target", func(t *testing.T) {
		assertDiagnostics(t, `type P = procedure;
type A = P;
type H = helper for {comment}
 A end;`, "", []string{
			"Syntax Error: Helpers not allowed for delegates or function pointers [line: 3, column: 17]",
		})
	})
}
