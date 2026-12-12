package frontend

import "testing"

func TestCompile_HelperVarArguments(t *testing.T) {
	const preamble = "const n = 3; var obj := 1;\n"
	const member = "procedure Take(var Value: Integer); begin Inc(Value); end;"
	const helper = "type H = helper for Integer " + member + " end;\n"
	for _, tc := range []struct {
		name, source, want string
	}{
		{"bound", helper + "obj.Take(n);", "Argument 1 (Value) cannot be passed as Var-parameter [line: 3, column: 5]"},
		{"explicit", helper + "H.Take(obj, n);", "Argument 1 (Value) cannot be passed as Var-parameter [line: 3, column: 13]"},
		{"explicit literal", helper + "H.Take(obj, 1);", "Argument 1 (Value) cannot be passed as Var-parameter [line: 3, column: 13]"},
		{"returned pointer", "type P = procedure(var Value: Integer);\n" + member + "\ntype H = helper for Integer function Factory: P; begin Result := @Take; end; end;\n(obj.Factory)(n);", "Argument 0 (Value) cannot be passed as Var-parameter [line: 5, column: 15]"},
		{"shift to next argument", "type H = helper for Integer procedure Take(var Value: Integer; count: Integer); begin end; end;\nobj.Take(n,\n  2);", "Argument 1 (Value) cannot be passed as Var-parameter [line: 4, column: 3]"},
		{"primitive class helper", "type H = helper for Integer class " + member + " end;\nInteger.Take(n);", "Argument 0 (Value) cannot be passed as Var-parameter [line: 3, column: 14]"},
		{"bound inside helper", "type H = helper for Integer " + member + "\nprocedure Run; begin Take(n); end; end;", "Argument 1 (Value) cannot be passed as Var-parameter [line: 3, column: 22]"},
		{"function helper", "procedure Take(item: Integer; var Value: Integer); helper; begin Inc(Value); end;\nobj.Take(n);", "Argument 1 (Value) cannot be passed as Var-parameter [line: 3, column: 5]"},
		{"selected overload", "type H = helper for Integer procedure Take(var Value: Integer); overload; begin end; procedure Take(s: String); overload; begin end; end;\nobj.Take(n);", "Argument 1 (Value) cannot be passed as Var-parameter [line: 3, column: 5]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertHelperCallDiagnostics(t, preamble+tc.source, []string{"Syntax Error: " + tc.want})
		})
	}
	assertHelperCallDiagnostics(t, preamble+helper+"var v := 3; obj.Take(v); H.Take(obj, v);", nil)
}
