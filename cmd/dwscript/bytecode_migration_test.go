package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestBytecodeVarArguments(t *testing.T) {
	checkBytecodeOperations(t, equivalence.WritableArguments())
}

func TestBytecodeCheckedOnly(t *testing.T) {
	dir := t.TempDir()
	src := writeCompileFile(t, dir, "test.dws", equivalence.WritableArguments()[0].Source)
	out := writeCompileFile(t, dir, "test.dwc", "previous")
	for _, tc := range []struct {
		flag string
		args []string
	}{
		{"--skip-type-check", []string{"compile", "--skip-type-check", src}},
		{"--type-check=false", []string{"run", "--bytecode", "--type-check=false", src}},
		{"--type-check=false", []string{"run", "--type-check=false", out}},
	} {
		stderr := checkCompileCLI(t, 1, "", tc.args...)
		if !strings.Contains(stderr, "remove "+tc.flag) || strings.Contains(stderr, "Usage:") {
			t.Errorf("%v stderr = %q", tc.args, stderr)
		}
		if data, err := os.ReadFile(out); err != nil || string(data) != "previous" {
			t.Errorf("overwrote previous artifact: %v", err)
		}
	}
}

func TestBytecodeStringCharacters(t *testing.T) {
	for _, tc := range []struct{ name, source, output, failure string }{
		{"length", "var s := 'é'; PrintLn(Length(s)); PrintLn(Length('😌')); PrintLn(Length(''));", "1\n1\n0\n", ""},
		{"index", "var s := 'é😌abc'; PrintLn(s[1]); PrintLn(s[2]); PrintLn(s[5]);", "é\n😌\nc\n", ""},
		{"copy", "var s := 'é😌abc'; PrintLn(Copy(s, 2, 2)); PrintLn(Copy(s, 2)); PrintLn(Copy(s, 0, 3));", "😌a\n😌abc\n\n", ""},
		{"low", "var s := 'é'; PrintLn(s[0]);", "", "Lower bound exceeded! Index 0"},
		{"high", "var s := 'é'; PrintLn(s[2]);", "", "Upper bound exceeded! Index 2"},
		{"empty", "var s := ''; PrintLn(s[1]);", "", "Upper bound exceeded! Index 1"},
		{"array control", "var a: array of Integer := [10, 20]; PrintLn(a[0]); PrintLn(Length(a));", "10\n2\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src := writeCompileFile(t, dir, "test.dws", tc.source)
			out := filepath.Join(dir, "test.dwc")
			if stderr := checkCompileCLI(t, 0, "Compiled "+src+" -> "+out+"\n", "compile", src); stderr != "" {
				t.Fatal(stderr)
			}
			code := 0
			if tc.failure != "" {
				code = 1
			}
			for _, args := range [][]string{{"run", src}, {"run", "--bytecode", src}, {"run", out}} {
				stderr := checkCompileCLI(t, code, tc.output, args...)
				if (tc.failure == "" && stderr != "") || !strings.Contains(stderr, tc.failure) {
					t.Errorf("%v stderr: %s", args, stderr)
				}
			}
			e, err := dwscript.New(dwscript.WithCompileMode(dwscript.CompileModeBytecode), dwscript.WithOutput(nil))
			if err != nil {
				t.Fatal(err)
			}
			got, err := e.Eval(tc.source)
			if got == nil || got.Output != tc.output || got.Success != (code == 0) || (err != nil) != (code == 1) || err != nil && !strings.Contains(err.Error(), tc.failure) {
				t.Errorf("Eval returned %#v, %v", got, err)
			}
		})
	}
}

// v1.dwc was compiled from "PrintLn(42);" in v1.dws with compiler cda62114.
// Keep the original bytes so a new writer cannot mask a reader incompatibility.
func TestBytecodeVersionOne(t *testing.T) {
	stderr := checkCompileCLI(t, 1, "", "run", "--trace", filepath.Join("testdata", "v1.dwc"))
	if !strings.Contains(stderr, "unsupported bytecode version 1.0.0") || !strings.Contains(stderr, "recompile from source") ||
		strings.Contains(stderr, "Usage:") || strings.Contains(stderr, "Disassembled") {
		t.Errorf("old version: %s", stderr)
	}
}

func TestBytecodeTraceAndValidation(t *testing.T) {
	t.Chdir(t.TempDir())
	writeCompileFile(t, ".", "main.dws", "SaveTextToFile('effect', 'ran'); PrintLn(42);")
	listing := checkCompileCLI(t, 0, "Compiled main.dws -> main.dwc\n", "compile", "--disassemble", "main.dws")
	if !strings.Contains(listing, "Disassembled Bytecode (DWC 2.0)") {
		t.Errorf("missing disassembly in %q", listing)
	}
	for _, args := range [][]string{{"run", "--bytecode", "--trace", "main.dws"}, {"run", "--trace", "main.dwc"}} {
		if got := checkCompileCLI(t, 0, "42\n", args...); got != listing {
			t.Errorf("%v listing = %q, want %q", args, got, listing)
		}
	}
	data, err := os.ReadFile("main.dwc")
	if err != nil {
		t.Fatal(err)
	}
	writeCompileFile(t, ".", "effect", "untouched")
	writeCompileFile(t, ".", "main.dwc", string(data)+"x")
	stderr := checkCompileCLI(t, 1, "", "run", "--trace", "main.dwc")
	if !strings.Contains(stderr, "trailing bytes") || strings.Contains(stderr, "Disassembled") || strings.Contains(stderr, "Usage:") {
		t.Errorf("bad artifact: %q", stderr)
	}
	if data, err := os.ReadFile("effect"); err != nil || string(data) != "untouched" {
		t.Errorf("invalid artifact produced a side effect %q, %v", data, err)
	}
}

func TestBytecodeAtomicReplace(t *testing.T) {
	dir := t.TempDir()
	src := writeCompileFile(t, dir, "app.dws", "PrintLn(42);")
	dst := writeCompileFile(t, dir, "app.dwc", "previous")
	previous := filepath.Join(dir, "previous")
	if err := os.Link(dst, previous); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	checkCompileCLI(t, 0, "Compiled "+src+" -> "+dst+"\n", "compile", src)
	if data, err := os.ReadFile(previous); err != nil || string(data) != "previous" {
		t.Errorf("existing file was modified in place: %d bytes, %v", len(data), err)
	}
	if got := checkCompileCLI(t, 0, "42\n", "run", dst); got != "" {
		t.Error(got)
	}
	old, err := os.Stat(previous)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dst)
	if err != nil || info.Mode().Perm() != old.Mode().Perm() {
		t.Errorf("output permissions changed: %v, %v", info, err)
	}
	checkCompileCLI(t, 1, "", "compile", "-o", dir, src)
	checkDirEntries(t, dir, "app.dwc", "app.dws", "previous")
}

func TestBytecodePublicRecursionLimit(t *testing.T) {
	dir := t.TempDir()
	src := writeCompileFile(t, dir, "main.dws", "procedure P(n:Integer); begin Print(n); if n<4 then P(n+1); end; P(1);")
	out := filepath.Join(dir, "main.dwc")
	checkCompileCLI(t, 0, "Compiled "+src+" -> "+out+"\n", "compile", src)
	for _, args := range [][]string{{"run", "--bytecode", src}, {"run", out}} {
		if got := checkCompileCLI(t, 1, "123", append(args, "--max-recursion=3")...); !strings.Contains(got, "Maximal recursion exceeded (3)") {
			t.Errorf("%v: %q", args, got)
		}
		if got := checkCompileCLI(t, 0, "1234", append(args, "--max-recursion=4")...); got != "" {
			t.Error(got)
		}
	}
}

// These older examples call constants as functions. Both checked engines
// must preserve the frontend diagnostics before attempting to execute them.
func TestBytecodeMathDiagnostics(t *testing.T) {
	for _, name := range []string{"test_math_medium_bytecode", "test_math_medium_bytecode_simple"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile("../../testdata/" + name + ".dws")
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			path := writeCompileFile(t, dir, "main.dws", string(data))
			want := checkCompileCLI(t, 1, "", "run", "--diagnostics=plain", path)
			if !strings.HasPrefix(want, "Syntax Error: 'Infinity' is not a function [line: 4, column: ") {
				t.Fatalf("unexpected control: %q", want)
			}
			if got := checkCompileCLI(t, 1, "", "run", "--diagnostics=plain", "--bytecode", path); got != want {
				t.Errorf("live diagnostics %q, want %q", got, want)
			}
			pretty := checkCompileCLI(t, 1, "", "run", path)
			if got := checkCompileCLI(t, 1, "", "compile", path); got != pretty {
				t.Errorf("compile diagnostics %q, want %q", got, pretty)
			}
			checkDirEntries(t, dir, "main.dws")
			engine, err := dwscript.New(dwscript.WithCompileMode(dwscript.CompileModeBytecode))
			if err != nil {
				t.Fatal(err)
			}
			program, err := engine.Compile(string(data))
			var failure *dwscript.CompileError
			if program != nil || !errors.As(err, &failure) || failure.Stage != "type checking" || len(failure.Errors) == 0 || failure.Errors[0].Line != 4 || failure.Errors[0].Message != "'Infinity' is not a function" {
				t.Errorf("Go Compile returned %v, %v", program, err)
			}
		})
	}
}
