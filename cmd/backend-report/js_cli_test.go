package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
)

func jsReportInputs(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	dir := filepath.Join("testdata", "fixtures", "SimpleScripts")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for name, source := range map[string]string{
		"a.pas": "PrintLn(42);", "a.jstxt": "wrong", "a.optimized.jstxt": "42\n",
		"b.pas": "PrintLn(bad);", "b.txt": "Errors >>>>\nSyntax Error: Unknown name \"bad\" [line: 1, column: 9]\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestJSProfileCLI(t *testing.T) {
	jsReportInputs(t)
	for _, p := range fixtureconfig.JavaScriptProfiles() {
		t.Run(p.Name, func(t *testing.T) {
			want := "Passing executions 1"
			if p.CompileOnly {
				t.Setenv("PATH", t.TempDir())
				want = "Verified emissions 1"
			} else if !p.Optimize {
				want = "Passing executions 0"
			}
			var out, diag bytes.Buffer
			status := run(t.Context(), []string{"--target=js", "--js-profile", p.Name, "--list-fails"}, &out, &diag)
			text := out.String()
			if status != 0 || diag.Len() != 0 || !strings.HasPrefix(text, "JavaScript profile "+p.Name+"\n") {
				t.Fatalf("status=%d stdout=%s stderr=%s", status, text, diag.String())
			}
			if !strings.Contains(text, want+"   Matching compiler diagnostics 1") || strings.Contains(text, "a.pas [output]") == p.Optimize {
				t.Errorf("unexpected comparison: %s", text)
			}
			if p.CompileOnly && (!strings.Contains(text, "Total 2   Pass 2   Fail 0") || strings.Contains(text, "Passing executions")) {
				t.Errorf("wrong compile-only counts: %s", text)
			}
		})
	}
}

func TestJSProfileCLIInvalid(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, tc := range []struct{ target, profile, problem string }{
		{"js", "executionoptimized", "unknown JavaScript profile"},
		{"js", "", "unknown JavaScript profile"},
		{"js-dwscript", "ExecutionOptimized", "--js-profile requires --target js"},
		{"wasm", "CompilationNormal", "--js-profile requires --target js"},
		{"llvm", "CompilationNormal", "--js-profile requires --target js"},
		{"ir", "ExecutionNonOptimized", "--js-profile requires --target js"},
	} {
		var out, diag bytes.Buffer
		status := run(t.Context(), []string{"--target", tc.target, "--js-profile=" + tc.profile, "--corpus"}, &out, &diag)
		if status != 2 || out.Len() != 0 || !strings.Contains(diag.String(), tc.problem) {
			t.Errorf("%s/%s status=%d stdout=%s stderr=%s", tc.target, tc.profile, status, &out, &diag)
		}
	}
}
