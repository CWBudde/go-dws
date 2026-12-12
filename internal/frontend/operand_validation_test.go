package frontend

import "testing"

func TestCompile_OperandValidation(t *testing.T) {
	for _, name := range []string{"string_set", "case_error6", "new_class1", "new_class2", "new_class4", "new_class5", "new_array", "external3"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}
}

func TestCompile_StringIndexSize(t *testing.T) {
	assertDiagnostics(t, "var s := 'abc';\ns[1] := 'é';\ns[1] := '';\ns[2] := '😀';", "<test>", []string{
		`Syntax Error: Input data of invalid size: 0 instead of 1 [line: 3, column: 2]`,
		`Syntax Error: Input data of invalid size: 2 instead of 1 [line: 4, column: 2]`,
	})
}

func TestCompile_DeclarationOperands(t *testing.T) {
	for _, name := range []string{"not_untyped", "const_3", "class_var_dyn1", "class_var_dyn2", "class_property3", "class_var_scope1"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}
}

func TestCompile_MemberValidation(t *testing.T) {
	for _, name := range []string{"../InterfacesFail/interface_inheritence1", "../AssociativeFail/delete", "class_const1", "class_const2", "class_field_type", "string_builtin_methods1", "../PropertyExpressionsFail/read_self", "../PropertyExpressionsFail/interface_property_auto_field"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}
}

func TestCompile_ExpectedTypePositions(t *testing.T) {
	for _, name := range []string{"default_func1", "open_array", "../HelpersFail/helper_error2", "unit_prefix4"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}
}
