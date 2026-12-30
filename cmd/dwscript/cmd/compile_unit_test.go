package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompileScript_UnitSemantics(t *testing.T) {
	const (
		header    = "unit Probe;\ninterface\nprocedure P(x: Integer);\nimplementation\n"
		valid     = "procedure P(x: Integer); begin PrintLn(x); end;"
		mismatch  = "procedure P(var x: Integer); begin PrintLn(x); end;"
		loop      = "procedure P(x: Integer); begin for var i := 1 to x do PrintLn(i); end;"
		malformed = "procedure P(x: Integer); begin PrintLn('a'#99999999'b'); end;"
		call      = "uses Probe; var n := 1; P(n);"
	)
	for _, tc := range []struct {
		name, body, main, wantErr string
		skip                      bool
	}{
		{"unit signature", mismatch, call, "compilation failed with", false},
		{"caller type", valid, "uses Probe; P('bad');", "compilation failed with", false},
		{"supported", valid, call, "", false},
		{"explicit skip", valid, call, "", true},
		{"unsafe implementation despite skip", mismatch, call, `var parameter "x" is not supported`, true},
		{"unsupported lowering", loop, call, "unsupported statement type *ast.ForStatement", false},
		{"malformed literal", malformed, call, "compilation failed with", false},
		{"malformed literal despite skip", malformed, call, `Invalid char constant "99999999"`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "main.dws")
			out := filepath.Join(dir, "main.dwc")
			if err := os.WriteFile(path, []byte(tc.main), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "Probe.pas"), []byte(header+tc.body+"\nend."), 0600); err != nil {
				t.Fatal(err)
			}
			savedOutput, savedSkip, savedPaths := outputFile, skipTypeCheck, unitSearchPaths
			t.Cleanup(func() {
				outputFile, skipTypeCheck, unitSearchPaths = savedOutput, savedSkip, savedPaths
			})
			outputFile, skipTypeCheck, unitSearchPaths = "", tc.skip, nil
			err := compileScript(nil, []string{path})
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("compile error = %v, want %q", err, tc.wantErr)
				}
				if _, err := os.Stat(out); !os.IsNotExist(err) {
					t.Errorf("expected no bytecode, stat error = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			output, err := captureRun(t, "", []string{out}, nil)
			if err != nil || output != "1\n" {
				t.Fatalf("run compiled unit: output %q, error %v", output, err)
			}
		})
	}
}
