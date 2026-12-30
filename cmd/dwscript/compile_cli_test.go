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

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestCompileFatalDiagnostics(t *testing.T) {
	for _, tt := range []struct {
		name, source, kind, message string
		line, column                int
	}{
		{"fatal after valid prefix", "PrintLn(1); {$FATAL 'stop'} PrintLn(2);", "Compile Error", "stop", 1, 15},
		{"string indentation", "var s := '''\n   qsd\n     ''';", "Syntax Error", "Incorrect triple apostrophe string indentation", 1, 10},
		{"invalid character", "var s := 'a'#99999999'b';", "Syntax Error", `Invalid char constant "99999999"`, 1, 22},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			plain := checkRejectedSource(t, dir, tt.source, tt.message, tt.line, tt.column)
			want := fmt.Sprintf("%s: %s [line: %d, column: %d]\n", tt.kind, tt.message, tt.line, tt.column)
			if plain != want {
				t.Errorf("compile-only stderr = %q, want %q", plain, want)
			}
			diag := goCompileFailure(t, tt.source)
			if diag.Message != tt.message || diag.Line != tt.line || diag.Column != tt.column {
				t.Errorf("Go Compile diagnostic = %v, want %q at %d:%d", diag, tt.message, tt.line, tt.column)
			}
		})
	}

	t.Run("missing include", func(t *testing.T) {
		const message = "cannot open include file 'missing.inc'"
		dir := t.TempDir()
		plain := checkRejectedSource(t, dir, "PrintLn(1); {$INCLUDE missing.inc} PrintLn(2);", message, 1, 13)
		// The filesystem supplies the error detail between the message and position.
		if !strings.HasPrefix(plain, "Syntax Error: "+message+": ") || !strings.HasSuffix(plain, " [line: 1, column: 13]\n") {
			t.Errorf("compile-only stderr = %q", plain)
		}

		// Engine.Compile has no top-level include directory. A file-backed unit does.
		writeCompileFile(t, dir, "U.dws", "unit U; interface {$INCLUDE missing.inc} implementation end.")
		diag := goCompileFailure(t, "uses U;", dwscript.WithUnitSearchPaths(dir))
		if !strings.Contains(diag.Message, message) {
			t.Errorf("Go Compile diagnostic = %v, want %q", diag, message)
		}
	})

	t.Run("valid relative include", func(t *testing.T) {
		dir := t.TempDir()
		path := writeCompileFile(t, dir, "main.dws", "\uFEFF{$INCLUDE body.inc}")
		writeCompileFile(t, dir, "body.inc", "PrintLn(42);")
		output := filepath.Join(dir, "main.dwc")
		if stderr := checkCompileCLI(t, 0, "Compiled "+path+" -> "+output+"\n", "compile", path); stderr != "" {
			t.Errorf("compile stderr = %q", stderr)
		}
		if stderr := checkCompileCLI(t, 0, "42\n", "run", output); stderr != "" {
			t.Errorf("run stderr = %q", stderr)
		}
	})
}

func writeCompileFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func checkCompileCLI(t *testing.T, wantCode int, wantStdout string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), testCLI(t), args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if cmd.ProcessState == nil {
		t.Fatal(err)
	}
	if code := cmd.ProcessState.ExitCode(); code != wantCode || stdout.String() != wantStdout {
		t.Errorf("%v exited %d, stdout %q, stderr %q; want exit %d, stdout %q", args, code, stdout.String(), stderr.String(), wantCode, wantStdout)
	}
	return stderr.String()
}

func checkRejectedSource(t *testing.T, dir, source, message string, line, column int) string {
	t.Helper()
	path := writeCompileFile(t, dir, "main.dws", source)
	pretty := checkCompileCLI(t, 1, "", "run", path)
	if !strings.Contains(pretty, fmt.Sprintf("%s:%d:%d\n", path, line, column)) || !strings.Contains(pretty, "\n"+message) {
		t.Errorf("run stderr = %q, want %q at %d:%d", pretty, message, line, column)
	}
	if got := checkCompileCLI(t, 1, "", "compile", path); got != pretty {
		t.Errorf("compile stderr = %q, run stderr = %q", got, pretty)
	}
	checkDirEntries(t, dir, "main.dws")

	const sentinel = "previous bytecode\x00"
	output := writeCompileFile(t, dir, "existing.dwc", sentinel)
	if got := checkCompileCLI(t, 1, "", "compile", "--skip-type-check", "-o", output, path); got != pretty {
		t.Errorf("unchecked compile stderr = %q, run stderr = %q", got, pretty)
	}
	if data, err := os.ReadFile(output); err != nil || string(data) != sentinel {
		t.Errorf("existing bytecode changed: %q, %v", data, err)
	}
	checkDirEntries(t, dir, "existing.dwc", "main.dws")
	return checkCompileCLI(t, 1, "", "run", "--compile-only", path)
}

func goCompileFailure(t *testing.T, source string, opts ...dwscript.Option) *dwscript.Error {
	t.Helper()
	engine, err := dwscript.New(opts...)
	if err != nil {
		t.Fatal(err)
	}
	program, err := engine.Compile(source)
	var failure *dwscript.CompileError
	if program != nil || !errors.As(err, &failure) || len(failure.Errors) != 1 || !failure.Errors[0].IsError() {
		t.Fatalf("Go Compile returned program %v, error %v; want nil program and one compile error", program, err)
	}
	return failure.Errors[0]
}

func TestCompileUnitDiagnostics(t *testing.T) {
	dir, lib := t.TempDir(), t.TempDir()
	path := writeCompileFile(t, dir, "main.dws", "uses Probe; var n := 1; P(n);")
	const header = "unit Probe;\ninterface\nprocedure P(x: Integer);\nimplementation\n"
	probe := writeCompileFile(t, lib, "Probe.pas", header+"procedure P(var x: Integer); begin PrintLn(x); end;\nend.")
	want := checkCompileCLI(t, 1, "", "run", "--bytecode", "-I", lib, path)
	if !strings.Contains(want, probe+":5:11\n") || !strings.Contains(want, "parameter 1 mode mismatch: interface has 'value', implementation has 'var'") {
		t.Fatalf("unexpected signature error: %q", want)
	}
	if got := checkCompileCLI(t, 1, "", "compile", "-I", lib, path); got != want {
		t.Errorf("compile stderr = %q, run --bytecode stderr = %q", got, want)
	}
	checkDirEntries(t, dir, "main.dws")

	const sentinel = "previous bytecode\x00"
	output := writeCompileFile(t, dir, "existing.dwc", sentinel)
	if got := checkCompileCLI(t, 1, "", "compile", "-I", lib, "-o", output, path); got != want {
		t.Errorf("compile -o stderr = %q, want %q", got, want)
	}
	if data, err := os.ReadFile(output); err != nil || string(data) != sentinel {
		t.Errorf("existing bytecode changed: %q, %v", data, err)
	}

	// Skipping semantic checks cannot make a by-reference implementation
	// safe on a VM whose calls only pass copies.
	if got := checkCompileCLI(t, 1, "", "compile", "--skip-type-check", "-I", lib, "-o", output, path); !strings.Contains(got, "var parameter") {
		t.Errorf("unchecked compile stderr = %q", got)
	}
	if data, err := os.ReadFile(output); err != nil || string(data) != sentinel {
		t.Errorf("unchecked compile changed existing bytecode: %q, %v", data, err)
	}

	// A mismatched signature with a value implementation still exercises
	// the unchecked path without depending on write-back.
	writeCompileFile(t, lib, "Probe.pas", strings.Replace(header, "P(x:", "P(var x:", 1)+"procedure P(x: Integer); begin PrintLn(x); end;\nend.")
	if stderr := checkCompileCLI(t, 0, "Compiled "+path+" -> "+output+"\n", "compile", "--skip-type-check", "-I", lib, "-o", output, path); stderr != "" {
		t.Errorf("unchecked compile stderr = %q", stderr)
	}
	if stderr := checkCompileCLI(t, 0, "1\n", "run", output); stderr != "" {
		t.Errorf("run stderr = %q", stderr)
	}
}

func TestUncheckedBytecodeRejectsMalformedUnitLiteral(t *testing.T) {
	dir := t.TempDir()
	path := writeCompileFile(t, dir, "main.dws", "uses Probe;")
	probe := writeCompileFile(t, dir, "Probe.pas", "unit Probe; interface implementation initialization\nPrintLn('a'#99999999'b'); end.")
	for _, args := range [][]string{
		{"compile", "--skip-type-check", path},
		{"run", "--bytecode", "--type-check=false", path},
	} {
		stderr := checkCompileCLI(t, 1, "", args...)
		if !strings.Contains(stderr, probe+`:2:21: Invalid char constant "99999999"`) {
			t.Errorf("%v stderr = %q", args, stderr)
		}
	}
	checkDirEntries(t, dir, "Probe.pas", "main.dws")
}

func TestBytecodeUnitOrder(t *testing.T) {
	dir := t.TempDir()
	path := writeCompileFile(t, dir, "main.dws", "uses Probe; P(42);")
	writeCompileFile(t, dir, "Base.pas", "unit Base; interface implementation initialization PrintLn('init Base'); finalization PrintLn('final Base'); end.")
	writeCompileFile(t, dir, "Probe.pas", `unit Probe;
interface
uses Base;
procedure P(x: Integer);
implementation
procedure P(x: Integer); begin PrintLn(x); end;
initialization PrintLn('init Probe');
finalization PrintLn('final Probe');
end.`)
	output := filepath.Join(dir, "main.dwc")
	if stderr := checkCompileCLI(t, 0, "Compiled "+path+" -> "+output+"\n", "compile", path); stderr != "" {
		t.Errorf("compile stderr = %q", stderr)
	}
	const want = "init Base\ninit Probe\n42\nfinal Probe\nfinal Base\n"
	for _, args := range [][]string{{"run", output}, {"run", "--bytecode", path}} {
		if stderr := checkCompileCLI(t, 0, want, args...); stderr != "" {
			t.Errorf("%v stderr = %q", args, stderr)
		}
	}
}

func TestBytecodeUnsafeRoutineCalls(t *testing.T) {
	const (
		q        = "procedure Q; begin PrintLn(42); end;\n"
		p        = "procedure P; begin\n  Q();\nend;\n"
		recur    = "var n := 1; procedure P; begin PrintLn(n); if n = 1 then begin n := 42;\n  "
		endRecur = "; end; end; P();"
		record   = "type TRec = record class procedure Q; static; end;\nclass procedure TRec.Q; begin PrintLn(42); end;\n"
		header   = "unit U; interface procedure Q; implementation\n"
		both     = "unit U; interface procedure P; procedure Q; implementation\n"
		prefix   = "PrintLn(1);\n"
		implicit = `implicit call to "Q" is not supported in bytecode mode at 3:1`
		direct   = `direct call to "Q" inside a routine is not supported in bytecode mode at `
	)
	for _, tc := range []struct {
		name, unit, source, wantErr string
	}{
		{"bare local", "", q + prefix + "Q;", implicit},
		{"bare imported", header + q + "end.", "uses U;\n" + prefix + "Q;", implicit},
		{"bare builtin", "", prefix + "PrintLn;", `implicit call to "PrintLn" is not supported in bytecode mode at 2:1`},
		{"nested local", "", q + p + prefix + "P();", direct + "3:3"},
		{"nested imported", both + q + p + "end.", "uses U;\n" + prefix + "P();", direct + "4:3"},
		{"bare recursion", "", recur + "P" + endRecur, `implicit call to "P" is not supported in bytecode mode at 2:3`},
		{"nested record call", "", record + "procedure P; begin\n  TRec.Q(); end;\n" + prefix + "P();", direct + "4:8"},
		{"top-level record call", "", record + prefix + "TRec.Q();", ""},
		{"explicit recursion", "", recur + "P()" + endRecur, ""},
		{"shadowed procedure name", "", "procedure P; begin var p := 42; P; PrintLn(p); end;\n" + prefix + "P();", ""},
		{"explicit imported", header + q + "end.", "uses U;\n" + prefix + "Q();", ""},
		{"shadowed local", "", q + "procedure P(q: Integer); begin Q; PrintLn(Q); end;\n" + prefix + "P(42);", ""},
	} {
		for _, mode := range []struct {
			name, compileFlag, runFlag string
		}{
			{"checked", "--skip-type-check=false", "--type-check=true"},
			{"unchecked", "--skip-type-check", "--type-check=false"},
		} {
			t.Run(tc.name+"/"+mode.name, func(t *testing.T) {
				dir := t.TempDir()
				path := writeCompileFile(t, dir, "main.dws", tc.source)
				files := []string{"main.dws"}
				if tc.unit != "" {
					writeCompileFile(t, dir, "U.pas", tc.unit)
					files = []string{"U.pas", "main.dws"}
				}
				if tc.wantErr == "" {
					output := filepath.Join(dir, "main.dwc")
					if got := checkCompileCLI(t, 0, "Compiled "+path+" -> "+output+"\n", "compile", mode.compileFlag, path); got != "" {
						t.Errorf("compile stderr = %q", got)
					}
					for _, args := range [][]string{{"run", output}, {"run", "--bytecode", mode.runFlag, path}} {
						if got := checkCompileCLI(t, 0, "1\n42\n", args...); got != "" {
							t.Errorf("%v stderr = %q", args, got)
						}
					}
					return
				}

				want := "Error: bytecode compilation failed: bytecode compile error: " + tc.wantErr + "\n"
				for _, args := range [][]string{{"compile", mode.compileFlag, path}, {"run", "--bytecode", mode.runFlag, path}} {
					if got := checkCompileCLI(t, 1, "", args...); got != want {
						t.Errorf("%v stderr = %q, want %q", args, got, want)
					}
				}
				checkDirEntries(t, dir, files...)

				const sentinel = "previous bytecode\x00"
				output := writeCompileFile(t, dir, "existing.dwc", sentinel)
				if got := checkCompileCLI(t, 1, "", "compile", mode.compileFlag, "-o", output, path); got != want {
					t.Errorf("compile -o stderr = %q, want %q", got, want)
				}
				if data, err := os.ReadFile(output); err != nil || string(data) != sentinel {
					t.Errorf("existing bytecode changed, read error = %v", err)
				}
			})
		}
	}
}
