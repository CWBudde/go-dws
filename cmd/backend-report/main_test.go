package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil/backendcheck"
)

func TestBackendOperations(t *testing.T) {
	for _, target := range targets() {
		// Exact migration gaps. Remove entries as each operation lands.
		var gaps map[string]string
		if target.Name == "bytecode" {
			gaps = map[string]string{
				"copy/global":              "backend: $program 1:7: call \"copy\" with this signature",
				"copy/method":              "backend: $program 1:14: call \"string.copy\" with this signature",
				"counter/script":           "backend: $program 0:0: global",
				"counter/unit":             "backend: $program 0:0: call \"$declare_Counter\" with this signature",
				"storage/unit":             "backend: $program 0:0: call \"$declare_LastUnit\" with this signature",
				"storage/unit-initializer": "backend: $program 0:0: call \"$declare_SeedUnit\" with this signature",
				"var/direct":               "backend: $program 0:0: global",
				"var/boxed":                "backend: $program 2:19: convert",
				"output/before-error":      "backend: $program 0:0: global",
			}
		}
		t.Run(target.Name, func(t *testing.T) { backendcheck.CheckOperations(t, target, gaps) })
	}
}

func TestBackendReport(t *testing.T) {
	wd := t.TempDir()
	t.Chdir(wd)
	suite := filepath.Join("testdata", "fixtures", "Sample")
	floors := filepath.Join("testdata", "backend", "ir")
	for _, dir := range []string{suite, floors} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(name, value string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(suite, "a.pas"), "PrintLn(42);")
	write(filepath.Join(suite, "a.txt"), "42\n")
	write(filepath.Join(suite, "b.pas"), "var ext: Integer external;")
	write(filepath.Join(suite, "c.pas"), "Print(3); var zero:=0; Print(1 div zero);")
	write(filepath.Join(suite, "c.txt"), "Errors >>>>\nRuntime Error: Division by zero [line: 1, column: 32]\nResult >>>>\n3")
	invoke := func(expect int, args ...string) string {
		t.Helper()
		var out, diagnostics bytes.Buffer
		code := run(t.Context(), args, &out, &diagnostics)
		if code != expect {
			t.Fatalf("%v: got exit %d, want %d\n%s\n%s", args, code, expect, out.String(), diagnostics.String())
		}
		return out.String() + diagnostics.String()
	}
	for _, args := range [][]string{{"--category", "Unknown"}, {"--target", "does-not-exist"}, {"--category", "Sample", "--check"}, {"--category", "Sample", "--timeout=0s"}, {"--check", "--print-floor"}, {"Sample"}} {
		invoke(2, args...)
	}
	args := []string{"--category", "Sample", "--target", "ir"}
	report := invoke(0, append(args, "--list-fails")...)
	if !strings.Contains(report, "66.7%") || !strings.Contains(report, "b.pas") {
		t.Fatalf("report: %s", report)
	}
	floor := invoke(0, append(args, "--print-floor")...)
	write(filepath.Join(floors, "Sample.json"), floor)
	invoke(0, append(args, "--check")...)
	write(filepath.Join(suite, "a.txt"), "wrong")
	if got := invoke(1, append(args, "--check")...); !strings.Contains(got, "a.pas") {
		t.Errorf("missing regression name: %s", got)
	}

	checkWasmReport(t, suite, write, invoke)

	// JS selects the .jstxt override for a and falls back to .txt for c,
	// including partial output from the failing script.
	write(filepath.Join(suite, "a.txt"), "wrong")
	write(filepath.Join(suite, "a.jstxt"), "42\n")
	write(filepath.Join(suite, "c.txt"), "Errors >>>>\nRuntime Error: Division by zero\nResult >>>>\n3\n")
	write(filepath.Join(suite, "c.pas"), "PrintLn(3); var zero:=0; Print(1 div zero);")
	js := invoke(0, "--category", "Sample", "--target", "js", "--list-fails")
	if !strings.Contains(js, "js/Sample") || !strings.Contains(js, "Passing executions 2") ||
		!strings.Contains(js, "b.pas [lower]") {
		t.Fatalf("JS report: %s", js)
	}
}

func checkWasmReport(t *testing.T, suite string, write func(string, string), invoke func(int, ...string) string) {
	t.Helper()
	// Wasm uses native .txt expectations, including the fault location and
	// output produced before the runtime error. Ignore JS-specific overrides.
	write(filepath.Join(suite, "a.txt"), "42\n")
	write(filepath.Join(suite, "a.jstxt"), "wrong")
	wasm := invoke(0, "--category", "Sample", "--target", "wasm", "--list-fails")
	if !strings.Contains(wasm, "wasm/Sample") || !strings.Contains(wasm, "Passing executions 2") ||
		!strings.Contains(wasm, "b.pas [lower]") {
		t.Fatalf("wasm report: %s", wasm)
	}
	floors := filepath.Join("testdata", "backend", "wasm")
	if err := os.MkdirAll(floors, 0700); err != nil {
		t.Fatal(err)
	}
	args := []string{"--target", "wasm", "--category", "Sample"}
	write(filepath.Join(floors, "Sample.json"), invoke(0, append(args, "--print-floor")...))
	if got := invoke(1, append(args, "--check")...); !strings.Contains(got, "90%") {
		t.Errorf("missing threshold diagnostic for two of three matches: %s", got)
	}
}

func TestLLVMArchiveBuildFailure(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native toolchain requires Linux on amd64")
	}
	// A missing Go tool invalidates the run before scoring starts.
	// The extracted archive sources must be cleaned even on this path.
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	t.Setenv("PATH", t.TempDir())
	var out bytes.Buffer
	code := run(t.Context(), []string{"--target", "llvm", "--category", "Sample"}, &out, &out)
	if code != 2 || !strings.Contains(out.String(), "building Go runtime archive") {
		t.Fatalf("exit %d: %s", code, out.String())
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("runner left %v, %v", files, err)
	}
}
