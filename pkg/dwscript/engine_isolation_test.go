package dwscript

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/cwbudde/go-dws/pkg/token"
)

func TestEngineEval_OutputIsolation(t *testing.T) {
	for _, tc := range []struct {
		output  io.Writer
		name    string
		workers int
	}{
		{nil, "serial", 1},
		{io.Discard, "concurrent_discard", 4},
		{nil, "concurrent_capture", 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine, err := New(WithOutput(tc.output))
			if err != nil {
				t.Fatal(err)
			}

			start := make(chan struct{})
			var wg sync.WaitGroup
			wg.Add(tc.workers)
			for worker := range tc.workers {
				go func() {
					defer wg.Done()
					<-start
					for run := range 10 {
						marker := fmt.Sprintf("worker-%d-run-%d", worker, run)
						want := Result{Success: true}
						if tc.output == nil {
							want.Output = marker + "\n"
						}
						got, err := engine.Eval("PrintLn('" + marker + "');")
						if err != nil {
							t.Errorf("%s: Eval failed: %v", marker, err)
						} else if got == nil || *got != want {
							t.Errorf("%s: Eval = %+v, want %+v", marker, got, want)
						}
					}
				}()
			}
			close(start)
			wg.Wait()
		})
	}
}

func TestEngine_ConcurrentDistinctPrograms(t *testing.T) {
	platform := &memPlatform{fs: newMemFS()}
	engine, err := New(WithOutput(nil), WithPlatform(platform))
	if err != nil {
		t.Fatal(err)
	}

	// A lookup at the same position in any other program must return a different type.
	for _, tc := range []struct {
		typ, literal, output string
	}{
		{"Integer", "42", "42\n"},
		{"Float", "1.5", "1.5\n"},
		{"String", "'text'", "text\n"},
		{"Boolean", "True", "True\n"},
	} {
		name := "marker" + tc.typ
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if engine.Platform() != platform || engine.FS() != platform.fs {
				t.Fatal("configured platform or filesystem changed")
			}
			source := fmt.Sprintf("var %s: %s := %s;\nPrintLn(%s);", name, tc.typ, tc.literal, name)
			tree, err := engine.Parse(source)
			if err != nil || tree == nil || len(tree.Statements) != 2 {
				t.Fatalf("Parse = %v, %v", tree, err)
			}
			program, err := engine.Compile(source)
			if err != nil {
				t.Fatal(err)
			}
			if program.AST() == tree || program.AST() != program.ast {
				t.Fatal("AST must expose the compiled tree, independent of Parse")
			}
			checkMarkerMetadata(t, program, name, tc.typ)
			result, err := engine.Run(program)
			want := Result{Success: true, Output: tc.output}
			if err != nil || result == nil || *result != want {
				t.Fatalf("Run = %+v, %v, want %+v", result, err, want)
			}
			checkMarkerMetadata(t, program, name, tc.typ)
		})
	}
}

func checkMarkerMetadata(t *testing.T, program *Program, name, wantType string) {
	t.Helper()
	if !slices.Contains(getSymbolNames(program.Symbols()), name) {
		t.Fatalf("missing symbol %s", name)
	}
	if typ, ok := program.TypeAt(token.Position{Line: 2, Column: 9}); !ok || typ != wantType {
		t.Fatalf("TypeAt(%s) = %q, %t, want %q", name, typ, ok, wantType)
	}
}

type synchronizedWriter struct {
	buf bytes.Buffer
	mu  sync.Mutex
}

func (w *synchronizedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(p)
}

func TestEngine_SharedMethodAndWriter(t *testing.T) {
	engine, err := New(WithTypeCheck(false), WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int64
	if err := engine.RegisterMethod("HostAdd", &calls, "Add"); err != nil {
		t.Fatal(err)
	}
	const source = "Print(HostAdd(1));"
	var out synchronizedWriter
	engine.SetOutput(&out)
	t.Run("concurrent", func(t *testing.T) {
		for worker := range 4 {
			t.Run(fmt.Sprint(worker), func(t *testing.T) {
				t.Parallel()
				result, err := engine.Eval(source)
				if err != nil || result == nil || !result.Success {
					t.Fatalf("Eval = %+v, %v", result, err)
				}
			})
		}
	})

	// The host counter gives each worker a single digit in arbitrary order.
	slices.Sort(out.buf.Bytes())
	if got := out.buf.String(); got != "1234" {
		t.Errorf("shared writer received %q, want digits 1 through 4", got)
	}
}

func TestEngine_SetOutputBetweenRuns(t *testing.T) {
	engine, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	program, err := engine.Compile("Print('run');")
	if err != nil {
		t.Fatal(err)
	}
	buf := bytes.NewBufferString("prefix-")
	engine.SetOutput(buf)
	result, err := engine.Run(program)
	if err != nil || result == nil || !result.Success || buf.String() != "prefix-run" {
		t.Fatalf("Run with existing buffer = %+v, %v, buffer = %q", result, err, buf)
	}
	engine.SetOutput(nil)
	result, err = engine.Run(program)
	if err != nil || result == nil || !result.Success || result.Output != "run" || buf.String() != "prefix-run" {
		t.Fatalf("Run after SetOutput(nil) = %+v, %v, previous buffer = %q", result, err, buf)
	}
}
