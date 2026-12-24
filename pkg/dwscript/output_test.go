package dwscript

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEngine_OutputPerRun(t *testing.T) {
	for _, mode := range []CompileMode{CompileModeAST, CompileModeBytecode} {
		for _, method := range []string{"Run", "Eval"} {
			t.Run(mode.String()+"/"+method, func(t *testing.T) {
				var opts []Option
				if mode != CompileModeAST {
					opts = append(opts, WithCompileMode(mode))
				}
				t.Run("default", func(t *testing.T) {
					// Keep this test serial. New uses the current os.Stdout.
					file, err := os.CreateTemp(t.TempDir(), "stdout")
					if err != nil {
						t.Fatal(err)
					}
					defer file.Close()
					old := os.Stdout
					os.Stdout = file
					defer func() { os.Stdout = old }()
					checkOutputRuns(t, method, false, opts...)
					if got, err := os.ReadFile(file.Name()); err != nil || string(got) != "1\n2\n3" {
						t.Fatalf("stdout = %q, %v", got, err)
					}
				})
				t.Run("nil", func(t *testing.T) {
					checkOutputRuns(t, method, true, append(opts, WithOutput(nil))...)
				})
				t.Run("buffer", func(t *testing.T) {
					buf := bytes.NewBufferString("prefix-")
					checkOutputRuns(t, method, true, append(opts, WithOutput(buf))...)
					if got := buf.String(); got != "prefix-1\n2\n3" {
						t.Errorf("buffer = %q", got)
					}
				})
				t.Run("writer", func(t *testing.T) {
					var writer strings.Builder
					writer.WriteString("prefix-")
					checkOutputRuns(t, method, false, append(opts, WithOutput(&writer))...)
					if got := writer.String(); got != "prefix-1\n2\n3" {
						t.Errorf("writer = %q", got)
					}
				})
				t.Run("discard", func(t *testing.T) {
					checkOutputRuns(t, method, false, append(opts, WithOutput(io.Discard))...)
				})
			})
		}
	}
}

func checkOutputRuns(t *testing.T, method string, capture bool, opts ...Option) {
	t.Helper()
	engine, err := New(opts...)
	if err != nil {
		t.Fatal(err)
	}
	execute := engine.Eval
	if method == "Run" {
		execute = func(source string) (*Result, error) {
			program, err := engine.Compile(source)
			if err != nil {
				t.Fatal(err)
			}
			return engine.Run(program)
		}
	}
	for _, tc := range []struct {
		source, output string
		success        bool
	}{
		{"PrintLn(1);", "1\n", true},
		{"PrintLn(2);", "2\n", true},
		{"", "", true},
		{"Print(3); var zero := 0; Print(1 div zero);", "3", false},
	} {
		result, err := execute(tc.source)
		var runtimeErr *RuntimeError
		if tc.success && err != nil || !tc.success && !errors.As(err, &runtimeErr) {
			t.Fatalf("%q: unexpected error %v", tc.source, err)
		}
		want := Result{Success: tc.success}
		if capture {
			want.Output = tc.output
		}
		if result == nil || *result != want {
			t.Errorf("%q: got %+v, want %+v", tc.source, result, want)
		}
	}
}

func TestEngine_OutputExcludesHostWrites(t *testing.T) {
	var buf bytes.Buffer
	engine, err := New(WithOutput(&buf))
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.RegisterFunction("HostWrite", func() { buf.WriteString("host") }); err != nil {
		t.Fatal(err)
	}
	result, err := engine.Eval("Print(1); HostWrite(); Print(2);")
	if err != nil || result == nil || result.Output != "12" || buf.String() != "1host2" {
		t.Fatalf("Eval = %+v, %v, buffer = %q", result, err, buf.String())
	}
}

func TestEngine_OutputUnitFailure(t *testing.T) {
	for _, tc := range []struct{ phase, code, output string }{
		{"initialization", "initialization Print('init'); Print(1 div zero);", "init"},
		{"finalization", "initialization Print('init'); finalization Print('end'); Print(1 div zero);", "initmainend"},
	} {
		t.Run(tc.phase, func(t *testing.T) {
			dir := t.TempDir()
			unit := "unit Lifecycle; interface implementation var zero := 0; " + tc.code + " end."
			if err := os.WriteFile(filepath.Join(dir, "Lifecycle.pas"), []byte(unit), 0o600); err != nil {
				t.Fatal(err)
			}
			buf := bytes.NewBufferString("prefix-")
			engine, err := New(WithUnitSearchPaths(dir), WithOutput(buf))
			if err != nil {
				t.Fatal(err)
			}
			result, err := engine.Eval("uses Lifecycle; Print('main');")
			var runtimeErr *RuntimeError
			if !errors.As(err, &runtimeErr) || result == nil || *result != (Result{Output: tc.output}) {
				t.Errorf("Eval = %+v, %v, want failed result with %q", result, err, tc.output)
			}
			if got := buf.String(); got != "prefix-"+tc.output {
				t.Errorf("buffer = %q", got)
			}
		})
	}
}

func TestEngine_OutputBeforeExecution(t *testing.T) {
	buf := bytes.NewBufferString("prefix-")
	engine, err := New(WithOutput(buf))
	if err != nil {
		t.Fatal(err)
	}
	if result, err := engine.Eval("Print(1); var := ;"); err == nil || result != nil {
		t.Errorf("Eval = %+v, %v, want nil result and compile error", result, err)
	}
	if result, err := engine.Run(nil); err == nil || result != nil {
		t.Errorf("Run = %+v, %v, want nil result and error", result, err)
	}
	if got := buf.String(); got != "prefix-" {
		t.Errorf("buffer = %q", got)
	}
}
