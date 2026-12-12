package frontend

import (
	"fmt"
	"strings"
	"testing"
)

func TestCompile_FlagEnumeration(t *testing.T) {
	for _, name := range []string{"enum_scoped2", "enum_flags_overflow"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}

	t.Run("explicit powers of two", func(t *testing.T) {
		assertDiagnostics(t, "type T = flags(A = 1, B = 2);", "flags.pas", []string{
			"Syntax Error: Flags enumerations cannot have user values [line: 1, column: 18]",
			"Syntax Error: Flags enumerations cannot have user values [line: 1, column: 25]",
		})
	})

	t.Run("signed ordinal limit", func(t *testing.T) {
		var names []string
		for i := range 63 {
			names = append(names, fmt.Sprintf("f%d", i))
		}
		source := "type T = flags(" + strings.Join(names, ", ")
		assertDiagnostics(t, source+");", "flags.pas", nil)
		// A duplicate consumes a bit before the next flag is checked.
		withDuplicate := strings.Join(names[:62], ",\n") + ",\nf0,\noverflow"
		assertDiagnostics(t, "type T = flags("+withDuplicate+");", "flags.pas", []string{
			`Syntax Error: Name "f0" already exists [line: 63, column: 1]`,
			"Syntax Error: Enumeration element overflow [line: 64, column: 1]",
		})
		assertDiagnostics(t, source+",\n  f63 = 1, f64);", "flags.pas", []string{
			"Syntax Error: Flags enumerations cannot have user values [line: 2, column: 7]",
		})
	})
}

func TestCompile_FlagEnumerationDuplicate(t *testing.T) {
	assertDiagnostics(t, "type T = flags(A, a\n  = 1);", "flags.pas", []string{
		"Syntax Error: Flags enumerations cannot have user values [line: 2, column: 3]",
		`Syntax Error: Name "a" already exists [line: 1, column: 19]`,
	})
	assertDiagnostics(t, "type T = flags(A, a = 1);", "flags.pas", []string{
		"Syntax Error: Flags enumerations cannot have user values [line: 1, column: 21]",
		`Syntax Error: Name "a" already exists [line: 1, column: 19]`,
	})
}
