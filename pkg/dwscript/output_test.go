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

func TestWithTrace_PreservesOutput(t *testing.T) {
	// Keep this test serial. Catch any trace sent directly to either stream.
	streams, err := os.CreateTemp(t.TempDir(), "streams")
	if err != nil {
		t.Fatal(err)
	}
	defer streams.Close()
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = streams, streams
	defer func() { os.Stdout, os.Stderr = stdout, stderr }()

	for _, mode := range []CompileMode{CompileModeAST, CompileModeBytecode} {
		for _, method := range []string{"Run", "Eval"} {
			for _, tc := range []struct {
				name    string
				enabled bool
			}{{"disabled", false}, {"enabled", true}} {
				t.Run(mode.String()+"/"+method+"/"+tc.name, func(t *testing.T) {
					var buf bytes.Buffer
					checkTrace := func(opts *Options) error {
						if opts.Trace != tc.enabled {
							t.Errorf("Trace = %t, want %t", opts.Trace, tc.enabled)
						}
						return nil
					}
					// Set the opposite value first so disabling must clear it.
					checkOutputRuns(t, method, true, WithCompileMode(mode), WithOutput(&buf),
						WithTrace(!tc.enabled), WithTrace(tc.enabled), checkTrace)
					if got := buf.String(); got != "1\n2\n3" {
						t.Errorf("buffer = %q", got)
					}
				})
			}
		}
	}
	if got, err := os.ReadFile(streams.Name()); err != nil || len(got) != 0 {
		t.Errorf("unexpected stdout or stderr = %q, %v", got, err)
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

type outputWriteFunc func(string) (int, error)

func (f outputWriteFunc) Write(p []byte) (int, error) { return f(string(p)) }

type outputStringWriter struct{ outputWriteFunc }

func (w outputStringWriter) WriteString(s string) (int, error) { return w.outputWriteFunc(s) }

func failingOutputWriter(t *testing.T, accepted *strings.Builder, limit int, cause error) outputWriteFunc {
	t.Helper()
	failed := false
	return func(s string) (int, error) {
		if failed {
			t.Errorf("retried failed writer with %q", s)
			return 0, io.ErrUnexpectedEOF
		}
		n := min(len(s), limit-accepted.Len())
		accepted.WriteString(s[:n])
		if n < len(s) {
			failed = true
			return n, cause
		}
		return n, nil
	}
}

func checkOutputFailure(t *testing.T, result *Result, err, cause error) {
	t.Helper()
	if cause == nil {
		cause = io.ErrShortWrite
	}
	var runtimeErr *RuntimeError
	if !errors.Is(err, cause) || !errors.As(err, &runtimeErr) || result == nil || *result != (Result{}) {
		t.Errorf("got %+v, %v, want failed streaming result with runtime error wrapping %v", result, err, cause)
	}
}

func TestEngine_OutputWriteFailure(t *testing.T) {
	for _, tc := range []struct {
		cause                          error
		name, source, accepted, events string
	}{
		{io.ErrClosedPipe, "closed", "Print('stop', 'more'); Mark('after');", "", ""},
		{nil, "short newline", "PrintLn('line'); Mark('after');", "line", ""},
		{io.ErrClosedPipe, "partial", "PrintLn('ok'); Print('end'); Mark('after');", "ok\ne", ""},
		{io.ErrClosedPipe, "finally", "try Print('stop'); Mark('after'); finally PrintLn('retry'); Mark('cleanup'); end;", "", "cleanup"},
		{io.ErrClosedPipe, "caught", "procedure WriteIt; begin PrintLn('stop'); end; try WriteIt(); Mark('after'); except Mark('caught'); end;", "", "caught"},
	} {
		for _, method := range []string{"Run", "Eval"} {
			t.Run(tc.name+"/"+method, func(t *testing.T) {
				var accepted, events strings.Builder
				writer := failingOutputWriter(t, &accepted, len(tc.accepted), tc.cause)
				var out io.Writer = writer
				if method == "Eval" {
					out = outputStringWriter{writer}
				}
				engine, err := New(WithOutput(out))
				if err != nil {
					t.Fatal(err)
				}
				if err := engine.RegisterFunction("Mark", func(s string) { events.WriteString(s) }); err != nil {
					t.Fatal(err)
				}
				var result *Result
				if method == "Eval" {
					result, err = engine.Eval(tc.source)
				} else {
					program, compileErr := engine.Compile(tc.source)
					if compileErr != nil {
						t.Fatal(compileErr)
					}
					result, err = engine.Run(program)
				}
				checkOutputFailure(t, result, err, tc.cause)
				if accepted.String() != tc.accepted || events.String() != tc.events {
					t.Errorf("writer accepted %q, events %q, want %q and %q", accepted.String(), events.String(), tc.accepted, tc.events)
				}
				engine.SetOutput(nil)
				if next, err := engine.Eval("Print('next');"); err != nil || next == nil || *next != (Result{Success: true, Output: "next"}) {
					t.Errorf("next Eval = %+v, %v", next, err)
				}
			})
		}
	}
}

func TestEngine_OutputWriteFailureFinalizesUnit(t *testing.T) {
	dir := t.TempDir()
	const unit = "unit Cleanup; interface implementation initialization Print('init'); finalization SaveTextToFile('state', 'done'); end."
	if err := os.WriteFile(filepath.Join(dir, "Cleanup.pas"), []byte(unit), 0o600); err != nil {
		t.Fatal(err)
	}
	fs := newMemFS()
	writer := outputWriteFunc(func(s string) (int, error) {
		if s == "init" {
			return len(s), nil
		}
		return 0, io.ErrClosedPipe
	})
	engine, err := New(WithUnitSearchPaths(dir), WithPlatform(&memPlatform{fs: fs}), WithOutput(writer))
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.Eval("uses Cleanup; try Print('main'); finally PrintLn('retry'); end;")
	checkOutputFailure(t, result, err, io.ErrClosedPipe)
	if string(fs.files["state"]) != "done" {
		t.Errorf("Eval = %+v, %v, state = %q", result, err, fs.files["state"])
	}
}

func TestEngine_OutputFailureInterruptsExpression(t *testing.T) {
	const prefix = "function Check: Boolean; begin Print('stop'); Result := True; end; try "
	for _, tc := range []struct{ name, statement string }{
		{"if", "if Check() then begin end else Mark();"},
		{"case", "case Check() of True: begin end; else Mark(); end;"},
		{"arguments", "Print(Check(), Mark());"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writer := outputWriteFunc(func(string) (int, error) { return 0, io.ErrClosedPipe })
			engine, err := New(WithOutput(writer))
			if err != nil {
				t.Fatal(err)
			}
			called := false
			if err := engine.RegisterFunction("Mark", func() bool { called = true; return true }); err != nil {
				t.Fatal(err)
			}
			result, err := engine.Eval(prefix + tc.statement + " except end;")
			checkOutputFailure(t, result, err, io.ErrClosedPipe)
			if called {
				t.Error("evaluated Mark() after the failed write")
			}
		})
	}
}

func TestEngine_OutputFailureDuringUnitInitialization(t *testing.T) {
	dir := t.TempDir()
	for name, source := range map[string]string{
		"A": "unit A; interface implementation initialization Print('ready'); finalization SaveTextToFile('A', 'done'); end.",
		"B": "unit B; interface uses A; implementation initialization Print('stop'); finalization SaveTextToFile('B', 'done'); end.",
		"C": "unit C; interface uses B; implementation initialization SaveTextToFile('C', 'started'); finalization SaveTextToFile('C', 'done'); end.",
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".pas"), []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fs := newMemFS()
	var accepted strings.Builder
	writer := failingOutputWriter(t, &accepted, len("ready"), io.ErrClosedPipe)
	engine, err := New(WithUnitSearchPaths(dir), WithPlatform(&memPlatform{fs: fs}), WithOutput(writer))
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.Eval("uses C; SaveTextToFile('main', 'ran');")
	checkOutputFailure(t, result, err, io.ErrClosedPipe)
	if accepted.String() != "ready" || len(fs.files) != 1 || string(fs.files["A"]) != "done" {
		t.Errorf("accepted %q, markers %q, want ready and only A finalized", accepted.String(), fs.files)
	}
}

func TestEngine_OutputFailureDuringDestructor(t *testing.T) {
	for _, tc := range []struct{ name, script, want string }{
		{"failed in destructor", `type TThing = class
			destructor Destroy; override;
			begin PrintLn('stop'); end;
		end;
		var t := TThing.Create;
		try t := nil; Mark('after'); except Mark('caught'); end;`, "caught"},
		{"unwinding nested failure", `type TThing = class
			destructor Destroy; override;
			begin PrintLn('retry'); Mark('cleanup'); end;
		end;
		procedure Check; begin Print('stop'); end;
		try
			begin var t := TThing.Create; Check(); end;
		except Mark('caught'); end;`, "cleanup,caught"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var accepted strings.Builder
			writer := failingOutputWriter(t, &accepted, 0, io.ErrClosedPipe)
			engine, err := New(WithOutput(writer))
			if err != nil {
				t.Fatal(err)
			}
			var calls []string
			if err := engine.RegisterFunction("Mark", func(s string) { calls = append(calls, s) }); err != nil {
				t.Fatal(err)
			}
			result, err := engine.Eval(tc.script)
			checkOutputFailure(t, result, err, io.ErrClosedPipe)
			if got := strings.Join(calls, ","); got != tc.want {
				t.Errorf("calls = %q, want %q", got, tc.want)
			}
		})
	}
}
