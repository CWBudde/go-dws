//go:build llvm

package cmd

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCompileLLVM_Executable(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	cli := filepath.Join(t.TempDir(), "dwscript")
	build := exec.CommandContext(ctx, "go", "build", "-o", cli, "..")
	if log, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building dwscript: %v\n%s", err, log)
	}

	dir := t.TempDir()
	path := llvmTestFile(t, dir, "test program.dws", "\uFEFF{$INCLUDE loop.inc}")
	llvmTestFile(t, dir, "loop.inc", "uses Seed; for var i:=1 to 3 do PrintLn(i*i);")
	llvmTestFile(t, dir, "Seed.pas", "unit Seed; interface implementation initialization PrintLn('init'); end.")
	output := filepath.Join(dir, "test program.native")
	custom := llvmTestFile(t, dir, "custom output", "replace me")
	work := t.TempDir()
	for _, tc := range []struct {
		dst, stdout, verbose string
		flags                []string
	}{
		{output, "Compiled " + path + " -> " + output + "\n", "", []string{"--target=llvm"}},
		{custom, "", "Native executable written to " + custom, []string{"--target", "llvm", "-v", "-o", custom}},
	} {
		compile := exec.CommandContext(ctx, cli, append([]string{"compile", path}, tc.flags...)...)
		compile.Dir = work
		var stderr bytes.Buffer
		compile.Stderr = &stderr
		stdout, err := compile.Output()
		if err != nil || string(stdout) != tc.stdout || !strings.Contains(stderr.String(), tc.verbose) || (tc.verbose == "" && stderr.Len() != 0) {
			t.Fatalf("compiling %s: %v, stdout %q, stderr %q", tc.dst, err, stdout, stderr.String())
		}
		run := exec.CommandContext(ctx, tc.dst)
		run.Dir = work
		if got, err := run.CombinedOutput(); err != nil || string(got) != "init\n1\n4\n9\n" {
			t.Fatalf("native execution: %v %q", err, got)
		}
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 5 {
		t.Fatalf("unexpected files: %v %v", files, err)
	}
}
