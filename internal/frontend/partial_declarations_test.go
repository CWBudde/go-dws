package frontend

import "testing"

func TestCompile_PartialDeclarationDiagnostics(t *testing.T) {
	for _, name := range []string{"partial_class2", "../InterfacesFail/partial_declaration2", "../InterfacesFail/partial_declaration3", "class_error4"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}

	t.Run("compatible declarations", func(t *testing.T) {
		assertDiagnostics(t, "type T = partial class end; type T = partial class end; type I = interface(IInterface) end;", "partial.pas", nil)
	})

	t.Run("ancestry after partial class", func(t *testing.T) {
		assertDiagnostics(t, "type T = class end;\ntype T = partial class(TObject) end;", "partial.pas", []string{
			`Syntax Error: Class "T" already defined [line: 2, column: 18]`,
			`Syntax Error: Previous declaration of class was not "partial" [line: 2, column: 23]`,
		})
	})
}
