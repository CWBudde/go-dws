package frontend

import "testing"

func TestCompile_SizeOfOperands(t *testing.T) {
	for _, tt := range []struct{ source, want string }{
		{`var x:=SizeOf;`, `Syntax Error: "(" expected [line: 1, column: 14]`},
		{`System.SizeOf(Missing);`, `Syntax Error: Unknown name "System.SizeOf" [line: 1, column: 8]`},
		{`Print(SizeOf(Missing));`, `Syntax Error: Unknown name "Missing" [line: 1, column: 14]`},
		{`Print(SizeOf(Print(1)));`, `Syntax Error: Invalid Operands [line: 1, column: 14]`},
		{`Print(SizeOf());`, `Syntax Error: Expression expected [line: 1, column: 14]`},
		{`Print(SizeOf(1,Missing));`, `Syntax Error: ")" expected [line: 1, column: 15]`},
	} {
		t.Run(tt.source, func(t *testing.T) {
			assertDiagnostics(t, tt.source, "", []string{tt.want})
		})
	}
}
