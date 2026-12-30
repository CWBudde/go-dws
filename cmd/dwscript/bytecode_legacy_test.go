package main

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
	"github.com/cwbudde/go-dws/pkg/dwscript"
)

// Pin the specific v1 differences observed by TestBytecodeOperations. Delete
// this adapter when both public paths switch to the checked backend.
func checkV1Difference(t *testing.T, tc equivalence.Case, route string) bool {
	t.Helper()
	const varErr = "var parameter \"v\" is not supported in bytecode mode at 1:17"
	reject := map[string]string{
		"counter/script":           "unknown identifier \"Inc\" at 2:31",
		"counter/unit":             "unknown identifier \"Inc\" at 3:31",
		"storage/unit":             "var parameter \"a\" is not supported in bytecode mode at 2:19",
		"storage/unit-initializer": "unknown identifier \"SeedUnit\" at 1:16",
		"var/direct":               varErr, "var/boxed": varErr,
		"output/host-write":              "unknown identifier \"SaveTextToFile\" at 1:1",
		"output/host-write-before-error": "unknown identifier \"SaveTextToFile\" at 1:11",
		"implicit call":                  "implicit call to \"Q\" is not supported in bytecode mode at 1:38",
		"nested call":                    "direct call to \"Q\" inside a routine is not supported in bytecode mode at 1:57",
	}[tc.Name]
	if route == "API" && len(tc.Units) > 0 {
		reject = "unsupported statement type *ast.UsesClause at 1:1"
	}
	if reject != "" {
		verify := seedOperation(t, tc, "before rejection", false)
		defer verify()
		if route == "API" {
			diagnostic := goCompileFailure(t, tc.Source, dwscript.WithCompileMode(dwscript.CompileModeBytecode), dwscript.WithUnitSearchPaths("units"))
			if diagnostic.Message != "bytecode compile error: "+reject {
				t.Error(diagnostic.Message)
			}
		} else {
			args := []string{"compile", "-I", "units", "main.dws"}
			if route == "bytecode" {
				args = []string{"run", "--bytecode", "-I", "units", "main.dws"}
			}
			if got := checkCompileCLI(t, 1, "", args...); got != "Error: bytecode compilation failed: bytecode compile error: "+reject+"\n" {
				t.Errorf("v1 diagnostic: %s", got)
			}
		}
		return true
	}
	var message string
	switch tc.Name {
	case "copy/global", "copy/method":
		message = "built-in function \"high\" not found"
		tc.Output = ""
	case "output/before-error", "position":
		message = "integer division by zero"
	default:
		return false
	}
	if route == "API" {
		engine, err := dwscript.New(dwscript.WithCompileMode(dwscript.CompileModeBytecode), dwscript.WithOutput(nil))
		if err != nil {
			t.Fatal(err)
		}
		p, err := engine.Compile(tc.Source)
		if err != nil {
			t.Fatal(err)
		}
		for range 2 {
			got, err := engine.Run(p)
			if got == nil || got.Output != tc.Output || got.Success || err == nil || !strings.Contains(err.Error(), message+"\nStack trace:\ndwscript [line: 1, column: 1]") {
				t.Fatalf("%v %v", got, err)
			}
		}
	} else {
		args := []string{"run", "--bytecode", "main.dws"}
		if route == "dwc" {
			checkCompileCLI(t, 0, "Compiled main.dws -> main.dwc\n", "compile", "main.dws")
			args = []string{"run", "main.dwc"}
		}
		for range 2 {
			if got := checkCompileCLI(t, 1, tc.Output, args...); !strings.HasPrefix(got, "Bytecode runtime error: vm: "+message+"\nmain.dws [line: 1, column: 1]\n") {
				t.Fatal(got)
			}
		}
	}
	return true
}
