package frontend

import "testing"

func TestExternalOverload(t *testing.T) {
	const name = "external_overload"
	assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
}

func TestExternalOverloadInheritance(t *testing.T) {
	const source = "type TBase = class external end;\n" +
		"type TMid = class(TBase) end;\n" +
		"type TChild = class(TMid)\n  procedure P; overload; begin end;\nend;"
	assertDiagnostics(t, source, "", []string{
		"Syntax Error: Overload not allowed [line: 4, column: 3]",
	})
	assertDiagnostics(t, "type TBase = class external procedure P; overload; end;", "", nil)
}
