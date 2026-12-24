package main

import (
	"bytes"
	"os"
	"os/exec"
	"testing"
)

// TestArrayFunctions tests the CLI with array function scripts
func TestArrayFunctions(t *testing.T) {
	tests := []struct {
		name         string
		scriptFile   string
		expectedFile string
	}{
		{
			name:         "Copy Function",
			scriptFile:   "../../testdata/array_functions/copy.dws",
			expectedFile: "../../testdata/array_functions/copy.out",
		},
		{
			name:         "Search Functions (IndexOf and Contains)",
			scriptFile:   "../../testdata/array_functions/search.dws",
			expectedFile: "../../testdata/array_functions/search.out",
		},
		{
			name:         "Reverse Function",
			scriptFile:   "../../testdata/array_functions/reverse.dws",
			expectedFile: "../../testdata/array_functions/reverse.out",
		},
		{
			name:         "Sort Function",
			scriptFile:   "../../testdata/array_functions/sort.dws",
			expectedFile: "../../testdata/array_functions/sort.out",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want, err := os.ReadFile(tt.expectedFile)
			if err != nil {
				t.Fatal(err)
			}

			cmd := exec.Command(testCLI(t), "run", "--type-check=false", tt.scriptFile)
			got, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("run %s: %v\n%s", tt.scriptFile, err, got)
			}

			if !bytes.Equal(got, want) {
				t.Errorf("output mismatch:\nwant %q\n got %q", want, got)
			}
		})
	}
}

// TestArrayFunctionsParsing tests that array function scripts parse correctly
func TestArrayFunctionsParsing(t *testing.T) {
	scripts := []string{
		"../../testdata/array_functions/copy.dws",
		"../../testdata/array_functions/search.dws",
		"../../testdata/array_functions/reverse.dws",
		"../../testdata/array_functions/sort.dws",
	}

	for _, scriptFile := range scripts {
		t.Run(scriptFile, func(t *testing.T) {
			cmd := exec.Command(testCLI(t), "parse", scriptFile)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("parse %s: %v\n%s", scriptFile, err, output)
			}
		})
	}
}
