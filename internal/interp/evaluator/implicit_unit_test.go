package evaluator_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestEngineExplicitDefaultUnit(t *testing.T) {
	for _, tc := range []struct{ name, unit, source, want string }{
		{"builtin", "", "uses Default, Default; Default.PrintLn(42);", "42\n"},
		{"file", "unit Default; interface const Marker = 23; implementation end.", "uses Default; var n: Integer := Default.Marker; PrintLn(n);", "23\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.unit != "" {
				if err := os.WriteFile(filepath.Join(dir, "Default.pas"), []byte(tc.unit), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var output bytes.Buffer
			engine, err := dwscript.New(dwscript.WithUnitSearchPaths(dir), dwscript.WithOutput(&output))
			if err != nil {
				t.Fatal(err)
			}
			program, err := engine.Compile(tc.source)
			if err != nil {
				t.Fatal(err)
			}
			result, err := engine.Run(program)
			if err != nil || !result.Success || output.String() != tc.want {
				t.Fatalf("run=%+v err=%v output=%q, want %q", result, err, output.String(), tc.want)
			}
		})
	}
}
