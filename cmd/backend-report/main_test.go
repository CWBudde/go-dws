package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil/backendcheck"
)

func TestBackendOperations(t *testing.T) {
	for _, target := range targets() {
		t.Run(target.Name, func(t *testing.T) { backendcheck.CheckOperations(t, target, nil) })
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

	// JS selects the .jstxt override for a and falls back to .txt for c,
	// including partial output from the failing script.
	write(filepath.Join(suite, "a.jstxt"), "42\n")
	write(filepath.Join(suite, "c.txt"), "Errors >>>>\nRuntime Error: Division by zero\nResult >>>>\n3\n")
	write(filepath.Join(suite, "c.pas"), "PrintLn(3); var zero:=0; Print(1 div zero);")
	js := invoke(0, "--category", "Sample", "--target", "js", "--list-fails")
	if !strings.Contains(js, "js/Sample") || !strings.Contains(js, "Passing executions 2") ||
		!strings.Contains(js, "b.pas [lower]") {
		t.Fatalf("JS report: %s", js)
	}
}
