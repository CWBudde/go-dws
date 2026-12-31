package frontend

import (
	"fmt"
	"strings"
	"testing"
)

func TestCompile_EarlyConstruction(t *testing.T) {
	const (
		use        = "var c := TC.Create;"
		base       = "type TB = class procedure Go; virtual; abstract; end;"
		child      = "type TC = class(TB) end;"
		override   = "type TC = class(TB) procedure Go; override; begin end; end;"
		partial    = "type TC = partial class(TB) end;"
		complete   = "type TC = partial class procedure Go; override; begin end; end;"
		abstract   = "type TC = class abstract end;"
		abstractCT = "type TB = class constructor Create; virtual; abstract; end;"
	)
	rejected := func(line, col int) string {
		return fmt.Sprintf("Error: Trying to create an instance of an abstract class [line: %d, column: %d]", line, col)
	}
	for _, tt := range []struct {
		name  string
		lines []string
		want  []string
	}{
		{"before both", []string{use, base, child}, []string{rejected(1, 13)}},
		{"before child", []string{base, use, child}, []string{rejected(2, 13)}},
		{"before parent", []string{child, use, base}, []string{rejected(2, 13)}},
		{"after both", []string{base, child, use}, []string{rejected(3, 13)}},
		{"parentheses", []string{"var c := TC.Create();", child, base}, []string{rejected(1, 10)}},
		{"new", []string{"var c := new TC;", child, base}, []string{rejected(1, 10)}},
		{"metaclass name", []string{"type TM = class of TC; var c := TM.Create;", child, base}, []string{rejected(1, 36)}},
		{"explicit", []string{use, abstract}, []string{rejected(1, 13)}},
		{"explicit base only", []string{use, "type TB = class abstract end;", child}, nil},
		{"own abstract", []string{use, "type TC = class procedure Go; virtual; abstract; end;"}, []string{rejected(1, 13)}},
		{"concrete before parent", []string{use, override, base}, nil},
		{"concrete after parent", []string{base, use, override}, nil},
		{"concrete after both", []string{base, override, use}, nil},
		{"reintroduced", []string{use, "type TC = class(TB) procedure Go; reintroduce; begin end; end;", base}, []string{rejected(1, 13)}},
		{"abstract constructor", []string{use, child, abstractCT}, []string{rejected(1, 13)}},
		{"concrete constructor", []string{use, "type TC = class(TB) constructor Create; override; begin end; end;", abstractCT}, nil},
		{"between parts", []string{base, partial, use, complete}, nil},
		{"after parts", []string{base, partial, complete, use}, nil},
		{"later parent part", []string{
			"type TB = partial class end;", child, use,
			"type TB = partial class procedure Go; virtual; abstract; end;",
		}, []string{rejected(3, 13)}},
		{"forward parent", []string{"type TB = class;", child, use, base}, []string{rejected(3, 13)}},
		{"before forward", []string{use, "type TC = class;", child, base}, []string{rejected(1, 13)}},
		{"incomplete forward", []string{"type TC = class;", use, child, base}, []string{
			`Syntax Error: Class "TC" isn't defined completely [line: 2, column: 10]`,
			`Syntax Error: There is no accessible member with name "Create" for type class of TC [line: 2, column: 13]`,
		}},
		{"cycle", []string{use, child, "type TB=class(TC) procedure Go; virtual; abstract; end;"}, []string{
			`Syntax Error: Class "TC" isn't defined completely [line: 3, column: 15]`,
		}},
		{"self cycle", []string{use, "type TC=class(TC) end;"}, []string{
			`Syntax Error: Class "TC" isn't defined completely [line: 2, column: 15]`,
		}},
		{"distinct sites", []string{use, "var b := TC.Create;", base, child}, []string{rejected(1, 13), rejected(2, 13)}},
		{"case and hint order", []string{"Println(1);", "var c := tc.create;", "Println(2);", child, base}, []string{
			`Hint: "Println" does not match case of declaration ("PrintLn") [line: 1, column: 1]`,
			`Hint: "tc" does not match case of declaration ("TC") [line: 2, column: 10]`,
			rejected(2, 13),
			`Hint: "Println" does not match case of declaration ("PrintLn") [line: 3, column: 1]`,
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assertDiagnostics(t, strings.Join(tt.lines, "\n"), "", tt.want)
		})
	}
}

func TestCompile_EarlyConstructionScopeAndStops(t *testing.T) {
	const (
		use   = "var c := TC.Create;"
		base  = "type TB = class procedure Go; virtual; abstract; end;"
		child = "type TC = class(TB) X: Integer; class procedure Act; begin end; end;"
		stop  = "SizeOf(Print(1));"
		body  = "procedure P; begin SizeOf(Print(1)); end;"
	)
	for _, tt := range []struct {
		name  string
		lines []string
		want  []string
	}{
		{"field still hidden", []string{use, "Print(c.X);", child, base}, []string{
			`Syntax Error: There is no accessible member with name "X" for type TC [line: 2, column: 9]`,
		}},
		{"class method still hidden", []string{use, "TC.Act;", child, base}, []string{
			`Syntax Error: There is no accessible member with name "Act" for type class of TC [line: 2, column: 4]`,
		}},
		{"before use", []string{stop, use, base, child}, []string{
			"Syntax Error: Invalid Operands [line: 1, column: 8]",
		}},
		{"before declaration", []string{use, stop, base, child}, []string{
			"Syntax Error: Invalid Operands [line: 2, column: 8]",
		}},
		{"deferred stop before use", []string{body, use, base, child}, []string{
			"Syntax Error: Invalid Operands [line: 1, column: 27]",
		}},
		{"deferred stop before declaration", []string{use, body, base, child}, []string{
			"Syntax Error: Invalid Operands [line: 2, column: 27]",
		}},
		{"after declarations", []string{use, child, base, stop}, []string{
			"Error: Trying to create an instance of an abstract class [line: 1, column: 13]",
			"Syntax Error: Invalid Operands [line: 4, column: 8]",
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assertDiagnostics(t, strings.Join(tt.lines, "\n"), "", tt.want)
		})
	}
}

func TestCompile_EarlyConstructionVirtualSlots(t *testing.T) {
	const (
		use      = "var c := TC.Create;"
		base     = "type TB = class procedure Go; virtual; abstract; end;"
		two      = "type TB = class procedure Go; overload; virtual; abstract; procedure Go(i:Integer); overload; virtual; abstract; end;"
		partial  = "type TC = class(TB) procedure Go; overload; override; begin end; end;"
		complete = "type TC = class(TB) procedure Go; overload; override; begin end; procedure Go(i:Integer); overload; override; begin end; end;"
	)
	for _, tt := range []struct {
		name          string
		parent, child string
		abstract      bool
	}{
		{"unrelated overload", base, "type TC = class(TB) procedure Go(i:Integer); overload; begin end; end;", true},
		{"unimplemented overload", two, partial, true},
		{"complete overloads", two, complete, false},
		{"inherited implementation", base, "type TD = class(TB) procedure Go; override; begin end; end; TC = class(TD) end;", false},
		{"override of a new slot", base, "type TD = class(TB) procedure Go; reintroduce; virtual; begin end; end; TC = class(TD) procedure Go; override; begin end; end;", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, early := range []bool{true, false} {
				lines, line := []string{tt.parent, tt.child, use}, 3
				if early {
					lines, line = []string{use, tt.child, tt.parent}, 1
				}
				var want []string
				if tt.abstract {
					want = []string{fmt.Sprintf("Error: Trying to create an instance of an abstract class [line: %d, column: 13]", line)}
				}
				assertDiagnostics(t, strings.Join(lines, "\n"), "", want)
			}
		})
	}
	assertDiagnostics(t, strings.Join([]string{base, "type TC=class(TB) procedure Go; begin end; end;", use}, "\n"), "", []string{
		`Warning: Method "Go" overlaps a virtual method [line: 2, column: 29]`,
		"Error: Trying to create an instance of an abstract class [line: 3, column: 13]",
	})
}
