package frontend

import "testing"

func TestCompile_MethodNames(t *testing.T) {
	for _, name := range []string{"method1", "method2", "member_of_void1"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}
	t.Run("unknown target stops before right side", func(t *testing.T) {
		assertDiagnostics(t, "Missing := Other; Later;", "", []string{
			`Syntax Error: Unknown name "Missing" [line: 1, column: 1]`,
		})
	})
	t.Run("qualified implementation and empty call", func(t *testing.T) {
		assertDiagnostics(t, "type T = class method F: Integer; end; method T.F: Integer; begin Result := 1; end; PrintLn(T.Create.F());", "", nil)
	})
}
