package frontend

import "testing"

func TestCompile_NonVirtualAbstract(t *testing.T) {
	t.Run("missing methods in declaration order", func(t *testing.T) {
		const name = "missing_member1"
		assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
	})
	t.Run("implementation satisfies recovered declaration", func(t *testing.T) {
		assertDiagnostics(t, `type T = class
  procedure Run; abstract;
end;
procedure T.Run; begin end;`, "implemented.pas", []string{
			`Syntax Error: "abstract" is only valid for virtual methods [line: 2, column: 18]`,
		})
	})
	t.Run("explicit abstract class shorthand", func(t *testing.T) {
		assertDiagnostics(t, `type T = class abstract
  procedure Run; abstract;
end;`, "abstract.pas", nil)
	})
}

func TestCompile_MissingOverrideBeforeParserStop(t *testing.T) {
	const name = "virtual2"
	assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
}
