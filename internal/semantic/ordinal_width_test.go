package semantic

import (
	"strconv"
	"strings"
	"testing"
)

func TestOrdinalWidth_ConstantDiagnostics(t *testing.T) {
	for _, tt := range []struct{ name, source, want string }{
		{"upper index", `const I = 4294967296; var a: array[0..1] of Integer; a[I] := 0;`, "Upper bound exceeded! Index 4294967296"},
		{"lower index", `var a: array[0..1] of Integer; a[-4294967296] := 0;`, "Lower bound exceeded! Index -4294967296"},
		{"large range", `var a := [0..4294967296];`, "Range is too large"},
		{"descending range", `var a := [4294967296..0];`, "Range is too large"},
		{"full integer span", `var a := [Low(Integer)..High(Integer)];`, "Range is too large"},
		{"crossing sign bit", `var a := [2147483647..2147483648];`, ""},
		{"case order", `var i: Integer; case i of 4294967296..1: ; end;`, "Case range condition lower bound is greater than higher bound"},
		{"adjacent integers", `var i: Integer; case i of 9007199254740993..9007199254740992: ; end;`, "Case range condition lower bound is greater than higher bound"},
		{"set element", `type T = (Red, Blue); var c: set of T; c := c + [T(4294967296)];`, "Element is out of set bounds"},
		{"enum name", `type T = (Red, Blue); PrintLn(T(4294967296).Name);`, "Enumeration element is unnamed or out of range"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a, _ := analyzeSource(t, tt.source)
			got := a.Errors()
			if tt.want == "" {
				if len(got) != 0 {
					t.Fatalf("unexpected diagnostics: %v", got)
				}
				return
			}
			if len(got) != 1 || !strings.Contains(got[0], tt.want) {
				t.Fatalf("want %q, got %v", tt.want, got)
			}
		})
	}
}

func TestOrdinalWidth_FoldBeforeStorage(t *testing.T) {
	const source = `
		const Big = 4294967296;
		type T = (First = Big div 2147483648, Second);
		var a: array[2..Big div 2147483648] of Integer;
		a[2] := 0;
		const Last = High(T);
	`
	a, err := analyzeSource(t, source)
	if err != nil {
		t.Fatalf("analysis failed: %v", a.Errors())
	}
	if sym, ok := a.GetSymbolTable().Resolve("Last"); !ok || sym.Value != int64(3) {
		t.Fatalf("expected last ordinal 3, got %+v", sym)
	}
}

func TestOrdinalWidth_NativeStorage(t *testing.T) {
	for _, tt := range []struct{ name, source, want32 string }{
		{"array low", `type A = array[-2147483649..-2147483648] of Integer;`, "Array bound -2147483649 is out of native integer range"},
		{"subrange", `type T = 2147483647..2147483648;`, "subrange bounds 2147483647..2147483648 exceed native integer range"},
		{"array high", `type A = array[2147483647..2147483648] of Integer;`, "Array bound 2147483648 is out of native integer range"},
		{"explicit enum", `type T = (First = 4294967296);`, "Enumeration element overflow"},
		{"implicit enum", `type T = (First = 2147483647, Second);`, "Enumeration element overflow"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if strconv.IntSize == 32 {
				expectError(t, tt.source, tt.want32)
			} else {
				expectNoErrors(t, tt.source)
			}
		})
	}
}
