package frontend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestCompile_UnitCaseHint(t *testing.T) {
	dir := t.TempDir()
	for filename, source := range map[string]string{
		"overloadA.pas": "unit OverloadA;",
		"overloadB.pas": "unit OverloadB; uses overloadA;",
		"overloadC.pas": "unit OverloadC; uses overloadA;",
		"SubProc.pas":   "unit SubProc;",
		"Muted.pas":     "{$HINTS OFF}\nunit Muted;",
		"Enabled.pas":   "{$HINTS NORMAL}\nunit Enabled;",
	} {
		if err := os.WriteFile(filepath.Join(dir, filename), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const (
		chain  = "Hint: Unit name case does not match file name [line: 1, column: 6, file: overloadA]"
		direct = "Hint: Unit name case does not match file name [line: 1, column: 6, file: subproc]"
	)
	for _, tc := range []struct {
		name, source, want string
		level              semantic.HintsLevel
	}{
		{"direct first", "uses OverloadA, OverloadB, OverloadC;", "", semantic.HintsLevelPedantic},
		{"shared transitive", "uses OverloadB, OverloadC;", chain, semantic.HintsLevelStrict},
		{"transitive first", "uses OverloadC, OverloadA;", chain, semantic.HintsLevelNormal},
		{"direct", "uses subproc;", direct, semantic.HintsLevelStrict},
		{"disabled", "uses subproc;", "", semantic.HintsLevelDisabled},
		{"unit suppresses", "uses muted;", "", semantic.HintsLevelStrict},
		{"unit enables", "uses enabled;", "Hint: Unit name case does not match file name [line: 2, column: 6, file: enabled]", semantic.HintsLevelDisabled},
		{"before main error", "uses OverloadB, OverloadC;\nUnknown;", chain + "\nSyntax Error: Unknown name \"Unknown\" [line: 2, column: 1]", semantic.HintsLevelStrict},
		{"between directives", "\n{$WARNING 'first'}\nuses subproc;\n{$WARNING 'last'}", "Warning: first [line: 2, column: 3]\n" + direct + "\nWarning: last [line: 4, column: 3]", semantic.HintsLevelStrict},
		{"two uses", "uses subproc;\n{$WARNING 'middle'}\nuses OverloadB;", direct + "\nWarning: middle [line: 2, column: 3]\n" + chain, semantic.HintsLevelStrict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := Compile(tc.source, filepath.Join(dir, "Main.dws"), tc.level)
			if got := strings.Join(res.DiagnosticStrings(), "\n"); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
