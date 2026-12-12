package frontend

import "testing"

func TestCompile_RequiredParameterDefault(t *testing.T) {
	for _, name := range []string{"default_params1", "params1"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), "", fixtureExpectation(t, name+".txt"))
		})
	}
	t.Run("one error per group", func(t *testing.T) {
		assertDiagnostics(t, "procedure P(a: Integer = 1; b, c: String; d: Integer); external;", "", []string{
			"Syntax Error: Default value required [line: 1, column: 41]",
			"Syntax Error: Default value required [line: 1, column: 53]",
		})
	})
	t.Run("rejected default still starts optional groups", func(t *testing.T) {
		assertDiagnostics(t, "procedure P(var a: Integer = 1; b: String); external;", "", []string{
			"Syntax Error: var parameter cannot have a default value [line: 1, column: 28]",
			"Syntax Error: Default value required [line: 1, column: 42]",
		})
	})
	t.Run("valid grouped defaults", func(t *testing.T) {
		assertDiagnostics(t, "procedure P(a: Integer; b, c: String = ''); external;", "", nil)
	})
}
