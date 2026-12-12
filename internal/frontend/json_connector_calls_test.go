package frontend

import "testing"

func TestCompile_JSONConnectorCalls(t *testing.T) {
	for _, name := range []string{"add_error", "parameters_check"} {
		t.Run(name, func(t *testing.T) {
			path := "../JSONConnectorFail/" + name
			assertDiagnostics(t, fixtureSource(t, path+".pas"), "", fixtureExpectation(t, path+".txt"))
		})
	}
	t.Run("case insensitive methods and dynamic properties", func(t *testing.T) {
		assertDiagnostics(t, `var v := JSON.NewArray;
v.aDd('text');
v.Push(1, true, nil);
v.Extend(JSON.NewArray);
v.ElementName(0);
PrintLn(v.Adds);`, "", nil)
	})
	t.Run("connector signatures", func(t *testing.T) {
		assertDiagnostics(t, `var v : JSONVariant;
v.Push(1, @Print);
v.AddFrom(1);
v.Delete(false);
v.Swap(0);
v.Swap(true, 0);
v.Unknown(1);`, "", []string{
			`Syntax Error: Parameter 1 - Type "JSONVariant" expected (instead of "procedure Print(Variant)") [line: 2, column: 7]`,
			`Syntax Error: Parameter 0 - Type "JSONVariant" expected (instead of "Integer") [line: 3, column: 10]`,
			`Syntax Error: Parameter 0 - Type "String or Integer" expected (instead of "Boolean") [line: 4, column: 9]`,
			`Syntax Error: Expected 2 parameters (instead of 1) [line: 5, column: 7]`,
			`Syntax Error: Parameter 0 - Type "Integer" expected (instead of "Boolean") [line: 6, column: 7]`,
			`Syntax Error: No parameters expected [line: 7, column: 10]`,
		})
	})
}
