package frontend

import (
	"fmt"
	"testing"
)

func TestCompile_CallbackNil(t *testing.T) {
	const proc = `type T = procedure; procedure P; begin end; var f: T;`
	const method = `type T = function: TObject of object; var f: T;`
	const function = `type T = function: Integer; var f: T;`
	const object = `type T = function: TObject; var f: T;`
	for _, tt := range []struct {
		name, decl, operand, left, right string
	}{
		{"empty procedure", proc, "f", "Invalid Operands", "Invalid Operands"},
		{"bound procedure", proc + " f := @P;", "f", "Invalid Operands", "Invalid Operands"},
		{"explicit procedure", proc, "f()", "Invalid Operands", "Invalid Operands"},
		{"scalar", function, "f", "Invalid Operands", "Interface expected"},
		{"scalar call", function, "f()", "Invalid Operands", "Interface expected"},
		{"object", object, "f", "", "Interface expected"},
		{"object call", object, "f()", "", "Interface expected"},
		{"method", method, "f", "", "Interface expected"},
		{"grouped method", method, "(f)", "", "Interface expected"},
		{"explicit reference", `function F: TObject; begin Result := nil end;`, "@F", "Invalid Operands", "Interface expected"},
	} {
		for _, op := range []string{"=", "<>"} {
			check := func(lhs, rhs, message string) {
				t.Helper()
				t.Run(tt.name+"/"+lhs+op+rhs, func(t *testing.T) {
					src := tt.decl + "\nPrint(" + lhs + " " + op + " " + rhs + ");"
					var want []string
					if tt.decl == method {
						want = append(want, "Hint: OF OBJECT modifier is legacy and ignored [line: 1, column: 31]")
					}
					if message != "" {
						want = append(want, fmt.Sprintf("Syntax Error: %s [line: 2, column: %d]", message, 8+len(lhs)))
					}
					assertDiagnostics(t, src, "", want)
				})
			}
			check(tt.operand, "nil", tt.left)
			check("nil", tt.operand, tt.right)
		}
	}
}

func TestCompile_CallbackNilArity(t *testing.T) {
	const decl = "var f: procedure(x: Integer);\n"
	assertDiagnostics(t, decl+"Print(f <> nil);", "", []string{
		"Syntax Error: More arguments expected [line: 2, column: 9]",
		"Syntax Error: Invalid Operands [line: 2, column: 9]",
	})
	assertDiagnostics(t, decl+"Print(nil <> f);", "", []string{
		"Syntax Error: More arguments expected [line: 2, column: 15]",
		"Syntax Error: Invalid Operands [line: 2, column: 11]",
	})
}
