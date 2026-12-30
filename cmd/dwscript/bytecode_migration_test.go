package main

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestBytecodeVarArguments(t *testing.T) {
	const write = "procedure P(var n: Integer); begin n := 42; end; "
	for _, tc := range []struct{ name, unit, source, want string }{
		{"local", "", write + "var x := 1; P(x); PrintLn(x);", "42\n"},
		{"lambda", "", "var P := lambda(var n: Integer) begin n := 42; end; var x := 1; P(x); PrintLn(x);", "42\n"},
		{"aliases", "", "procedure P(var x, y: Integer); begin x := 20; y := x + 22; end; var n := 1; P(n,n); PrintLn(n);", "42\n"},
		{"index", "", write + "var a: array of Integer := [1,2]; P(a[1]); PrintLn(a[1]);", "42\n"},
		{"import", "unit U; interface procedure P(var n: Integer); implementation " + write + "end.", "uses U; var x := 1; P(x); PrintLn(x);", "42\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.unit != "" {
				writeCompileFile(t, dir, "U.pas", tc.unit)
			}
			src := writeCompileFile(t, dir, "test.dws", tc.source)
			out := writeCompileFile(t, dir, "test.dwc", "previous")
			if stderr := checkCompileCLI(t, 0, tc.want, "run", src); stderr != "" {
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
				diagnostic := goCompileFailure(t, tc.source, dwscript.WithTypeCheck(checked), dwscript.WithCompileMode(dwscript.CompileModeBytecode), dwscript.WithUnitSearchPaths(dir))
				if tc.unit == "" && !strings.Contains(diagnostic.Message, "var parameter") {
					t.Error(diagnostic.Message)
				}
			}
		})
	}
}
