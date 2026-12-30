package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestBytecodeVarArguments(t *testing.T) {
	for _, tc := range equivalence.WritableArguments() {
		t.Run(tc.Name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.Units["U.pas"] != "" {
				writeCompileFile(t, dir, "U.pas", tc.Units["U.pas"])
			}
			src := writeCompileFile(t, dir, "test.dws", tc.Source)
			out := writeCompileFile(t, dir, "test.dwc", "previous")
			if stderr := checkCompileCLI(t, 0, tc.Output, "run", src); stderr != "" {
				t.Fatal(stderr)
			}
			for _, checked := range []bool{true, false} {
				for _, args := range [][]string{
					{"run", "--bytecode", fmt.Sprintf("--type-check=%t", checked), src},
					{"compile", fmt.Sprintf("--skip-type-check=%t", !checked), src},
				} {
					if stderr := checkCompileCLI(t, 1, "", args...); !strings.Contains(stderr, "var parameter") {
						t.Errorf("%v: %s", args, stderr)
					}
				}
				if data, err := os.ReadFile(out); err != nil || string(data) != "previous" {
					t.Errorf("overwrote previous artifact: %v", err)
				}
				diagnostic := goCompileFailure(t, tc.Source, dwscript.WithTypeCheck(checked), dwscript.WithCompileMode(dwscript.CompileModeBytecode), dwscript.WithUnitSearchPaths(dir))
				if tc.Units["U.pas"] == "" && !strings.Contains(diagnostic.Message, "var parameter") {
					t.Error(diagnostic.Message)
				}
			}
		})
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
	if stderr := checkCompileCLI(t, 0, "42\n", "run", filepath.Join("testdata", "v1.dwc")); stderr != "" {
		t.Fatal(stderr)
	}
}
