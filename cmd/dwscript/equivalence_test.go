package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestOperationEquivalence(t *testing.T) {
	cli := testCLI(t)
	for _, tc := range equivalence.Cases() {
		t.Run(tc.Name, func(t *testing.T) {
			t.Run("API", func(t *testing.T) {
				prepareOperation(t, tc)
				checkOperationAPI(t, tc, dwscript.CompileModeAST)
			})
			t.Run("CLI", func(t *testing.T) {
				prepareOperation(t, tc)
				writeOperationFile(t, "main.dws", tc.Source)
				checkOperationCLI(t, cli, tc)
			})
		})
	}
}

// Use separate working directories so neither path can inherit the other's writes.
func prepareOperation(t *testing.T, tc equivalence.Case) {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.Mkdir("units", 0o700); err != nil {
		t.Fatal(err)
	}
	for name, source := range tc.Units {
		writeOperationFile(t, filepath.Join("units", name), source)
	}
}

func writeOperationFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Seed before each step so a missed second write cannot pass on stale contents.
func seedOperation(t *testing.T, tc equivalence.Case, seed string, execute bool) func() {
	t.Helper()
	if tc.Write == nil {
		return func() {}
	}
	writeOperationFile(t, tc.Write.Name, seed)
	want := seed
	if execute {
		want = tc.Write.Contents
	}
	return func() {
		t.Helper()
		got, err := os.ReadFile(tc.Write.Name)
		if err != nil || string(got) != want {
			t.Errorf("%s: read %q, %v, want %q", seed, got, err, want)
		}
	}
}

func checkOperationAPI(t *testing.T, tc equivalence.Case, mode dwscript.CompileMode) {
	var output bytes.Buffer
	engine, err := dwscript.New(dwscript.WithCompileMode(mode), dwscript.WithOutput(&output), dwscript.WithUnitSearchPaths("units"))
	if err != nil {
		t.Fatal(err)
	}
	checkFile := seedOperation(t, tc, "compile", false)
	program, err := engine.Compile(tc.Source)
	checkFile()
	if output.Len() != 0 {
		t.Errorf("compile wrote %q", output.String())
	}
	if tc.Failure != nil && tc.Failure.Phase != equivalence.Runtime {
		if program != nil {
			t.Error("rejected source returned a program")
		}
		checkOperationDiagnostic(t, err, *tc.Failure)
		return
	}
	if err != nil || program == nil {
		t.Fatalf("compile returned program %v, error %v", program, err)
	}

	want := dwscript.Result{Success: tc.Failure == nil, Output: tc.Output}
	for run := 1; run <= 2; run++ {
		checkFile := seedOperation(t, tc, fmt.Sprintf("run %d", run), true)
		before := output.String()
		result, err := engine.Run(program)
		checkFile()
		if result == nil || *result != want || output.String() != before+tc.Output {
			t.Errorf("run %d: result %+v, buffer %q, want %+v and %q", run, result, output.String(), want, before+tc.Output)
		}
		checkOperationRunError(t, run, err, tc.Failure)
	}
}

func checkOperationRunError(t *testing.T, run int, err error, failure *equivalence.Diagnostic) {
	t.Helper()
	if failure == nil {
		if err != nil {
			t.Errorf("run %d: %v", run, err)
		}
		return
	}
	var runtimeErr *dwscript.RuntimeError
	want := "ERROR: " + operationMessage(*failure)
	if !errors.As(err, &runtimeErr) || runtimeErr.Message != want {
		t.Errorf("run %d: got %T %v, want RuntimeError %q", run, err, err, want)
	}
}

func checkOperationDiagnostic(t *testing.T, err error, want equivalence.Diagnostic) {
	t.Helper()
	var compileErr *dwscript.CompileError
	if !errors.As(err, &compileErr) || compileErr.Stage != want.Phase {
		t.Fatalf("got %T %v, want %s failure", err, err, want.Phase)
	}
	count := 0
	for _, d := range compileErr.Errors {
		if d.IsError() {
			count++
			if d.Message != want.Message || d.Line != want.Line || d.Column != want.Column {
				t.Errorf("got %v, want %+v", d, want)
			}
		}
	}
	if count != 1 {
		t.Errorf("want one error, got %v", err)
	}
}

func operationMessage(d equivalence.Diagnostic) string {
	return fmt.Sprintf("%s [line: %d, column: %d]", d.Message, d.Line, d.Column)
}

// Some semantic diagnostics already include the wire prefix in the API.
// The CLI always prints it once.
func plainOperationDiagnostic(d equivalence.Diagnostic) string {
	kind := "Syntax Error: "
	if d.Phase == equivalence.Runtime {
		kind = "Runtime Error: "
	} else if strings.HasPrefix(d.Message, "Error: ") {
		kind = "Error: "
	}
	return kind + strings.TrimPrefix(operationMessage(d), kind) + "\n"
}

func checkOperationCLI(t *testing.T, cli string, tc equivalence.Case) {
	// Both compiler phases can print "Syntax Error". For these main-source
	// cases the first failing command distinguishes the phase independently.
	parseFails := tc.Failure != nil && tc.Failure.Phase == equivalence.Parsing
	compileFails := tc.Failure != nil && tc.Failure.Phase != equivalence.Runtime
	for _, step := range []struct {
		name           string
		flags          []string
		execute, fails bool
	}{
		{"parse", []string{"--compile-only", "--type-check=false"}, false, parseFails},
		{"compile", []string{"--compile-only"}, false, compileFails},
		{"run 1", nil, true, tc.Failure != nil},
		{"run 2", nil, true, tc.Failure != nil},
	} {
		checkFile := seedOperation(t, tc, step.name, step.execute)
		args := []string{"run", "--diagnostics=plain", "--hints=off", "-I", "units"}
		args = append(args, step.flags...)
		cmd := exec.CommandContext(t.Context(), cli, append(args, "main.dws")...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		checkFile()
		if cmd.ProcessState == nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		var wantOut, wantErr string
		wantCode := 0
		if step.execute {
			wantOut = tc.Output
		}
		if step.fails {
			wantCode = 1
			wantErr = plainOperationDiagnostic(*tc.Failure)
		}
		if code := cmd.ProcessState.ExitCode(); code != wantCode || stdout.String() != wantOut || stderr.String() != wantErr {
			t.Errorf("%s: exit %d, stdout %q, stderr %q, want %d, %q, %q", step.name, code, stdout.String(), stderr.String(), wantCode, wantOut, wantErr)
		}
	}
}
