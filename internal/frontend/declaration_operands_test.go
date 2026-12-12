package frontend

import "testing"

func TestCompile_EmptyClassConstant(t *testing.T) {
	const name = "class_const4"
	assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
	assertDiagnostics(t, "type T = class const X = [  ]; end;", "empty.pas", []string{
		"Syntax Error: Constant Instruction - has no effect [line: 1, column: 30]",
	})
	assertDiagnostics(t, "type T = class const X = [1]; end;", "valid.pas", nil)
}

func TestCompile_JSONCoalesce(t *testing.T) {
	const name = "../JSONConnectorFail/coalesce_typ"
	assertDiagnostics(t, fixtureSource(t, name+".pas"), "coalesce_typ.pas", fixtureExpectation(t, name+".txt"))
}

func TestCompile_CoalesceOperands(t *testing.T) {
	assertDiagnostics(t, fixtureSource(t, "coalesce.pas"), "coalesce.pas", fixtureExpectation(t, "coalesce.txt"))
	assertDiagnostics(t, "var v: Variant; PrintLn(v ?? 1); PrintLn('abc' ?? Null);", "valid.pas", nil)
}
