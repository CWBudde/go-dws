package frontend

import "testing"

func TestCompile_SizeOfOperands(t *testing.T) {
	for _, tt := range []struct{ source, want string }{
		{`var x:=SizeOf;`, `Syntax Error: "(" expected [line: 1, column: 14]`},
		{`System.SizeOf(Missing);`, `Syntax Error: Unknown name "System.SizeOf" [line: 1, column: 8]`},
		{`Print(SizeOf(Missing));`, `Syntax Error: Unknown name "Missing" [line: 1, column: 14]`},
		{`Print(SizeOf(Print(1)));`, `Syntax Error: Invalid Operands [line: 1, column: 14]`},
		{`type T = procedure; var p: T; Print(SizeOf(p));`, `Syntax Error: Invalid Operands [line: 1, column: 44]`},
		{`type T = function(i: Integer): Integer; var f: T;
Print(SizeOf(f));`, `Syntax Error: More arguments expected [line: 2, column: 14]`},
		{`Print(SizeOf());`, `Syntax Error: Expression expected [line: 1, column: 14]`},
		{`Print(SizeOf(1,Missing));`, `Syntax Error: ")" expected [line: 1, column: 15]`},
	} {
		t.Run(tt.source, func(t *testing.T) {
			assertDiagnostics(t, tt.source, "", []string{tt.want})
		})
	}
}

func TestCompile_SizeOfLayout(t *testing.T) {
	assertDiagnostics(t, `type TEmpty = record end; var x: TEmpty; Print(SizeOf(x));`, "", []string{
		`Syntax Error: Record has no field members [line: 1, column: 22]`,
	})
	// ReadSpecialFunction reads a value expression for SizeOf, unlike High
	// and Low which also accept a bare scalar type name.
	assertDiagnostics(t, `Print(SizeOf(Integer));`, "", []string{
		`Syntax Error: "(" expected [line: 1, column: 21]`,
	})
	assertDiagnostics(t, `var x: Integer; Print(SizeOf(x));`, "", nil)
	const huge = `type T1 = array [1..65536] of Integer;
type T2 = array [1..65536] of T1;
type T3 = array [1..65536] of T2;
type T4 = array [1..65536] of T3;
var x: T4;
Print(SizeOf(x));`
	assertDiagnostics(t, huge, "", []string{`Syntax Error: Invalid Operands [line: 6, column: 14]`})
}

func TestCompile_SizeOfConstant(t *testing.T) {
	assertDiagnostics(t, `var a: array [1..3] of Integer;
const N = SizeOf(a);
var b: array [1..N] of Integer;
Print(Length(b));`, "", nil)
	assertDiagnostics(t, `function F: Integer; begin Result := 1 end;
SizeOf(F());`, "", []string{
		`Hint: Constant Instruction - has no effect [line: 2, column: 1]`,
	})
	for _, value := range []string{"1", "SizeOf(1)", "SizeOf(1) + 1"} {
		assertDiagnostics(t, "const s: String = "+value+";", "", []string{
			`Syntax Error: Incompatible types: "String" and "Integer" [line: 1, column: 17]`,
		})
	}
}
