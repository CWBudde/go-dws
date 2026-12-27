package cmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func llvmCLI(t *testing.T, output string) *cobra.Command {
	t.Helper()
	oldTarget, oldOutput, oldSkip, oldDisassemble, oldVerbose := compileTarget, outputFile, skipTypeCheck, disassemble, compileVerbose
	t.Cleanup(func() {
		compileTarget, outputFile, skipTypeCheck, disassemble, compileVerbose = oldTarget, oldOutput, oldSkip, oldDisassemble, oldVerbose
	})
	compileTarget, outputFile, skipTypeCheck, disassemble, compileVerbose = "llvm", output, false, false, false
	c := new(cobra.Command)
	c.SetContext(t.Context())
	return c
}

func llvmTestFile(t *testing.T, dir, name, contents string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func llvmCheckFile(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != want {
		t.Fatalf("%s changed, got %q: %v", path, data, err)
	}
}

func TestCompileLLVM_Target(t *testing.T) {
	llvmCLI(t, "")
	format, err := selectCompileFormat()
	if err != nil || format.extension != ".native" {
		t.Fatalf("LLVM extension %q: %v", format.extension, err)
	}
	for _, want := range []string{"--target llvm", ".native", "Clang", "Linux"} {
		if !strings.Contains(compileCmd.Long, want) {
			t.Errorf("compile help missing %q", want)
		}
	}
	for _, flag := range []string{"target", "output"} {
		text := compileCmd.Flags().Lookup(flag).Usage
		if !strings.Contains(text, "llvm") && !strings.Contains(text, ".native") {
			t.Errorf("--%s help: %s", flag, text)
		}
	}
}

func TestCompileLLVM_RejectsInvalidInput(t *testing.T) {
	for _, tc := range []struct {
		name, source, message string
		skip, disasm          bool
	}{
		{"skip", "PrintLn(42);", "--skip-type-check requires --target bytecode", true, false},
		{"disassemble", "PrintLn(42);", "--disassemble requires --target bytecode", false, true},
		{"semantic", "PrintLn(missing);", "compilation failed", false, false},
		{"lower", "PrintLn(1);\nvar externalValue: Integer external;", "program.dws:2:1: external variable not lowered", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("PATH", dir)
			path := llvmTestFile(t, dir, "program.dws", tc.source)
			out := llvmTestFile(t, dir, "previous", "previous output")
			cmd := llvmCLI(t, out)
			skipTypeCheck, disassemble = tc.skip, tc.disasm
			if err := compileScript(cmd, []string{path}); err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Errorf("want %q got %v", tc.message, err)
			}
			llvmCheckFile(t, out, "previous output")
		})
	}
}

func TestCompileLLVM_ProtectsSource(t *testing.T) {
	for _, tc := range []struct {
		link                func(string, string) error
		name, input, output string
	}{
		{nil, "inferred", "program.native", ""},
		{nil, "explicit", "program.dws", "program.dws"},
		{os.Link, "hard link", "program.dws", "alias"},
		{os.Symlink, "inferred symlink", "program.dws", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("PATH", dir)
			const source = "PrintLn(42);"
			path := llvmTestFile(t, dir, tc.input, source)
			var output string
			if tc.output != "" {
				output = filepath.Join(dir, tc.output)
			}
			if tc.link != nil {
				link := output
				if link == "" {
					link = filepath.Join(dir, "program.native")
				}
				if err := tc.link(path, link); err != nil {
					t.Skipf("cannot create link: %v", err)
				}
			}
			if err := compileScript(llvmCLI(t, output), []string{path}); err == nil || !strings.Contains(err.Error(), "overwrite source") {
				t.Errorf("source protection: %v", err)
			}
			llvmCheckFile(t, path, source)
		})
	}
}

func TestCompileLLVM_RejectsOutputDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	path := llvmTestFile(t, dir, "input.dws", "PrintLn(42);")
	if err := compileScript(llvmCLI(t, dir), []string{path}); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("output directory: %v", err)
	}
}

func TestCompileLLVM_ChecksBeforeToolchain(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if _, err := linkNative(t.Context(), nil, filepath.Join(dir, "bad")); err == nil || !strings.Contains(err.Error(), "invalid IR") {
		t.Fatalf("expected IR diagnostic before starting the native tools, got %v", err)
	}
}

func TestCompileLLVM_FailedBuild(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux/amd64 native build")
	}
	dir := t.TempDir()
	source := llvmTestFile(t, dir, "program.dws", "PrintLn(42);")
	out := llvmTestFile(t, dir, "program.native", "previous executable")
	work := t.TempDir()
	t.Setenv("TMPDIR", work)
	t.Setenv("PATH", work)
	cmd := llvmCLI(t, "")
	if err := compileScript(cmd, []string{source}); err == nil || !strings.Contains(err.Error(), "building Go runtime archive") {
		t.Errorf("missing toolchain: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cmd.SetContext(ctx)
	cancel()
	if err := compileScript(cmd, []string{source}); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled build: %v", err)
	}
	llvmCheckFile(t, out, "previous executable")
	if files, err := os.ReadDir(work); err != nil || len(files) != 0 {
		t.Errorf("build directory not empty: %v %v", files, err)
	}
}

func TestInstallNative_Atomic(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux filesystem semantics")
	}
	dir := t.TempDir()
	out := llvmTestFile(t, dir, "output", "old")
	alias := filepath.Join(dir, "alias")
	if err := os.Link(out, alias); err != nil {
		t.Skipf("cannot create hard link: %v", err)
	}
	built := llvmTestFile(t, t.TempDir(), "program", "new executable")
	n, err := installNative(t.Context(), built, out)
	if err != nil || n != int64(len("new executable")) {
		t.Fatalf("installed %d bytes: %v", n, err)
	}
	info, err := os.Stat(out)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0100 == 0 {
		t.Fatalf("not executable: %v %v", info, err)
	}
	llvmCheckFile(t, out, "new executable")
	llvmCheckFile(t, alias, "old")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := installNative(ctx, built, alias); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled install: %v", err)
	}
	if _, err := installNative(t.Context(), built, dir); err == nil {
		t.Error("replaced directory")
	}
	if _, err := installNative(t.Context(), dir, out); err == nil {
		t.Error("installed a directory")
	}
	llvmCheckFile(t, out, "new executable")
	llvmCheckFile(t, alias, "old")
	if files, err := os.ReadDir(dir); err != nil || len(files) != 2 {
		t.Errorf("left temporary files: %v %v", files, err)
	}
}
