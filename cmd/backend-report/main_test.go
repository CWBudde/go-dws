package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/testutil/backendcheck"
	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
)

func TestBackendOperations(t *testing.T) {
	for _, target := range targets() {
		t.Run(target.Name, func(t *testing.T) {
			if target.Name == "ir" {
				backendcheck.CheckCases(t, target, equivalence.ScalarCases())
				return
			}
			backendcheck.CheckOperations(t, target, nil)
		})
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
	// The harness supports b's external binding, but cannot await async routines.
	write(filepath.Join(suite, "d.pas"), "async procedure Later; begin PrintLn('late'); end; Later;")
	js := invoke(0, "--category", "Sample", "--target", "js", "--list-fails")
	if !strings.Contains(js, "js/Sample") || !strings.Contains(js, "Passing executions 3") ||
		!strings.Contains(js, "d.pas [lower]") {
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

func TestBytecodeReportTimeZone(t *testing.T) {
	const child = "GO_DWS_TEST_BACKEND_REPORT_TIME_ZONE"
	if os.Getenv(child) == "1" {
		// The host location may have been used before the command starts.
		_ = time.Now().Location().String()
		os.Args = []string{"backend-report", "--target", "bytecode", "--category", "FunctionsTime", "--check", "--list-fails"}
		main()
		return
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"UTC", "America/New_York"} {
		t.Run(host, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestBytecodeReportTimeZone$")
			cmd.Dir = filepath.Join("..", "..")
			cmd.Env = append(cmd.Environ(), child+"=1", "TZ="+host)
			out, err := cmd.CombinedOutput()
			if err != nil || !bytes.Contains(out, []byte("bytecode/FunctionsTime")) ||
				!bytes.Contains(out, []byte("bytecode-reload/FunctionsTime")) || bytes.Count(out, []byte("Fail 0")) != 2 {
				t.Fatalf("backend-report under %s: %v\n%s", host, err, out)
			}
		})
	}
}

func TestBytecodeReport(t *testing.T) {
	t.Chdir(t.TempDir())
	dir := filepath.Join("testdata", "fixtures", "Sample")
	floors := filepath.Join("testdata", "backend", "bytecode")
	for _, path := range []string{dir, floors} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(name, value string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dir, "main.pas"), "PrintLn(42);")
	write(filepath.Join(dir, "main.txt"), "42\n")
	write(filepath.Join(dir, "main.jstxt"), "wrong\n")
	invoke := func(target, flag string, want int) string {
		t.Helper()
		var out, diagnostics bytes.Buffer
		code := run(t.Context(), []string{"--category", "Sample", "--target", target, flag}, &out, &diagnostics)
		if code != want {
			t.Fatalf("%s %s exited %d: %s\n%s", target, flag, code, &out, &diagnostics)
		}
		return out.String() + diagnostics.String()
	}
	floor := invoke("bytecode", "--print-floor", 0)
	if got := invoke("bytecode-reload", "--print-floor", 0); got != floor {
		t.Fatalf("reload floor:\n%s\nwant:\n%s", got, floor)
	}
	write(filepath.Join(floors, "Sample.json"), floor)
	if got := invoke("bytecode", "--check", 0); !strings.Contains(got, "bytecode/Sample") || !strings.Contains(got, "bytecode-reload/Sample") || strings.Count(got, "Passing executions 1") != 2 {
		t.Fatal(got)
	}
	write(filepath.Join(dir, "limit.pas"), "var ext:Integer external;")
	if got := invoke("bytecode", "--check", 1); strings.Count(got, "90%") != 2 {
		t.Fatal(got)
	}
	if got := invoke("bytecode-reload", "--list-fails", 0); !strings.Contains(got, "limit.pas [lower]") {
		t.Fatal(got)
	}
}
