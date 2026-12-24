package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

var (
	testCLIDir string
	sharedCLI  = sync.OnceValue(buildTestCLI)
)

func TestMain(m *testing.M) {
	code := m.Run()
	if testCLIDir != "" {
		if err := os.RemoveAll(testCLIDir); err != nil {
			fmt.Fprintf(os.Stderr, "remove CLI test directory: %v\n", err)
		}
	}
	os.Exit(code)
}

// testCLI builds only when a selected test needs the executable. Invalid
// selection flags and formatter subprocesses can exit without returning to TestMain.
func testCLI(t *testing.T) string {
	t.Helper()
	path := sharedCLI()
	if path == "" {
		// The build diagnostic was printed once for the whole process.
		t.FailNow()
	}
	return path
}

func buildTestCLI() string {
	dir, err := os.MkdirTemp("", "dwscript-test-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create CLI test directory: %v\n", err)
		return ""
	}
	testCLIDir = dir
	path := filepath.Join(dir, "dwscript")
	if runtime.GOOS == "windows" {
		path += ".exe"
	}
	build := exec.Command("go", "build", "-o", path, ".")
	if output, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build dwscript: %v\n%s", err, output)
		return ""
	}
	return path
}

func TestInvalidRunPatternLeavesNoCLIDirectory(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=[")
	cmd.Env = append(os.Environ(), "TMPDIR="+dir, "TMP="+dir, "TEMP="+dir, "GORACE=atexit_sleep_ms=0")
	output, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil {
		t.Fatalf("start test subprocess: %v", err)
	}
	if code := cmd.ProcessState.ExitCode(); code != 1 || !strings.Contains(string(output), "-test.run") {
		t.Fatalf("expected exit 1 and -test.run diagnostic, got exit %d: %s", code, output)
	}
	checkDirEntries(t, dir)
}
