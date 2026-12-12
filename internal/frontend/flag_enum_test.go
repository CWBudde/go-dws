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
		assertDiagnostics(t, source+",\n  f63 = 1, f64);", "flags.pas", []string{
			"Syntax Error: Flags enumerations cannot have user values [line: 2, column: 7]",
		})
	})
}
