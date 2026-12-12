package frontend

import "testing"

func TestCompile_BareRecordAndInterfaceCalls(t *testing.T) {
	for _, receiver := range []struct{ name, decl string }{
		{"record", "type T = record function ReadIt(v: Integer): Integer; begin Result := v; end; end;"},
		{"record class", "type T = record class function ReadIt(v: Integer): Integer; begin Result := v; end; end;"},
		{"interface", "type T = interface function ReadIt(v: Integer): Integer; end;"},
	} {
		for _, tc := range []struct {
			name, statement string
			want            []string
		}{
			{"statement", "obj.ReadIt;", []string{"Syntax Error: More arguments expected [line: 3, column: 5]"}},
			{"value", "PrintLn(obj.ReadIt);", []string{"Syntax Error: More arguments expected [line: 3, column: 13]"}},
			{"grouped", "PrintLn((obj.ReadIt)(Missing));", []string{"Syntax Error: More arguments expected [line: 3, column: 14]", "Syntax Error: Not a method [line: 3, column: 21]"}},
			{"excess", "obj.ReadIt(1,\n  obj.ReadIt);", []string{"Syntax Error: More arguments expected [line: 4, column: 7]", "Syntax Error: Too many arguments [line: 3, column: 5]"}},
			{"explicit", "PrintLn(obj.ReadIt(2));", nil},
		} {
			t.Run(receiver.name+"/"+tc.name, func(t *testing.T) {
				assertDiagnostics(t, receiver.decl+"\nvar obj: T;\n"+tc.statement, "", tc.want)
			})
		}
	}
}
