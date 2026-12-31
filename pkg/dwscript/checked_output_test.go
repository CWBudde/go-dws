package dwscript

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
)

func checkBothModesCases(t *testing.T, cases []equivalence.Case, options ...Option) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			dir := t.TempDir()
			for name, source := range tc.Units {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			checkBothModesOutput(t, tc.Source, tc.Output, append([]Option{WithUnitSearchPaths(dir)}, options...)...)
		})
	}
}

func checkBothModesOutput(t *testing.T, source, want string, options ...Option) {
	t.Helper()
	for _, strict := range []bool{false, true} {
		t.Run(fmt.Sprintf("compatibility=%t", strict), func(t *testing.T) {
			engine, err := New(append([]Option{WithOutput(nil), WithDWScriptCompatibility(strict)}, options...)...)
			if err != nil {
				t.Fatal(err)
			}
			program, err := engine.Compile(source)
			if err != nil {
				t.Fatal(err)
			}
			result, err := engine.Run(program)
			if err != nil {
				t.Fatal(err)
			}
			if !result.Success || result.Output != want {
				t.Fatalf("run = %+v, want output %q", result, want)
			}
		})
	}
}
