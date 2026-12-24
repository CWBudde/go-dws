package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// testCLI is the shared executable for integration tests that launch dwscript.
var testCLI string

func TestMain(m *testing.M) {
	// The formatter helper re-enters this test binary to retain race instrumentation.
	// It calls main and exits directly, so it needs no separate CLI build.
	if len(os.Args) >= 4 && os.Args[1] == "-test.run=^TestFmtCLIProcess$" &&
		os.Args[2] == "--" && (os.Args[3] == "fmt" || os.Args[3] == "run") {
		os.Exit(m.Run())
	}
	os.Exit(runCLITests(m))
}

func runCLITests(m *testing.M) int {
	dir, err := os.MkdirTemp("", "dwscript-test-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create CLI test directory: %v\n", err)
		return 1
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			fmt.Fprintf(os.Stderr, "remove CLI test directory: %v\n", err)
		}
	}()

	testCLI = filepath.Join(dir, "dwscript")
	if runtime.GOOS == "windows" {
		testCLI += ".exe"
	}
	build := exec.Command("go", "build", "-o", testCLI, ".")
	if output, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build dwscript: %v\n%s", err, output)
		return 1
	}
	return m.Run()
}
