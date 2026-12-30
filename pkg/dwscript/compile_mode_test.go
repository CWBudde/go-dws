package dwscript

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEngineEvalBytecodeMode(t *testing.T) {
	script := `
var x: Integer := 40;
var y: Integer := 2;
x := x + y;
`

	engine, err := New(WithCompileMode(CompileModeBytecode))
	if err != nil {
		t.Fatalf("failed to create engine: %v", err)
	}

	result, err := engine.Eval(script)
	if err != nil {
		t.Fatalf("Eval failed: %v", err)
	}
	if !result.Success {
		t.Fatalf("bytecode eval reported failure")
	}
}

func TestBytecodeCheckedOnly(t *testing.T) {
	vm, unchecked := WithCompileMode(CompileModeBytecode), WithTypeCheck(false)
	for _, opts := range [][]Option{{vm, unchecked}, {unchecked, vm}} {
		if e, err := New(opts...); e != nil || err == nil || !strings.Contains(err.Error(), "WithTypeCheck(false)") {
			t.Errorf("New returned %v, %v", e, err)
		}
	}
	ast := typedHostEngine(t, nil, unchecked)
	program, err := ast.Compile("PrintLn(42);")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ast.Run(program); err != nil || got.Output != "42\n" {
		t.Fatal(got, err)
	}
	e := typedHostEngine(t, nil, vm)
	if got, err := e.Run(program); got != nil || err == nil || !strings.Contains(err.Error(), "type check") {
		t.Errorf("unchecked program returned %v, %v", got, err)
	}
}

func TestBytecodeHostBindings(t *testing.T) {
	mode := WithCompileMode(CompileModeBytecode)
	calls := 0
	host := map[string]any{"abs": func(n int64) int64 { calls++; return n }}
	ast := typedHostEngine(t, host)
	const source = "PrintLn('before');\nPrintLn(Abs(-42));"
	program, err := ast.Compile(source)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := ast.Run(program); err != nil || r.Output != "before\n-42\n" || calls != 1 {
		t.Fatal(r, err, calls)
	}
	vm := typedHostEngine(t, host, mode)
	if got, err := vm.Run(program); got != nil {
		t.Errorf("host run returned %v", got)
	} else {
		checkHostRejection(t, err, 2, 9)
	}
	if compiled, err := vm.Compile(source); compiled != nil {
		t.Errorf("host compile returned %v", compiled)
	} else {
		checkHostRejection(t, err, 2, 9)
	}
	if calls != 1 {
		t.Errorf("unexpected host calls %d", calls)
	}
	plain := typedHostEngine(t, nil, mode)
	if r, err := plain.Run(program); r != nil || err == nil || !strings.Contains(err.Error(), "not registered") {
		t.Fatalf("missing binding returned %v, %v", r, err)
	}
}

func checkHostRejection(t *testing.T, err error, line, column int) {
	t.Helper()
	var report *CompileError
	if !errors.As(err, &report) || report.Stage != "bytecode" || len(report.Errors) != 1 || !strings.Contains(report.Errors[0].Message, "host routine") ||
		report.Errors[0].Line != line || report.Errors[0].Column != column {
		t.Fatalf("got %v, want host call compilation error at %d:%d", report, line, column)
	}
}

func TestBytecodeUnitHostBindings(t *testing.T) {
	dir := t.TempDir()
	const unit = "unit U; interface procedure P; implementation\nprocedure P; begin HostFn(); end;\ninitialization PrintLn('init'); end."
	if err := os.WriteFile(filepath.Join(dir, "U.pas"), []byte(unit), 0600); err != nil {
		t.Fatal(err)
	}
	host := map[string]any{"HostFn": func() { t.Fatal("called host during compilation") }}
	vm := typedHostEngine(t, host, WithCompileMode(CompileModeBytecode), WithUnitSearchPaths(dir))
	got, err := vm.Eval("uses U; PrintLn('body');")
	if got != nil || err == nil || !strings.Contains(err.Error(), "U.pas") {
		t.Fatalf("uncalled unit host returned %v, %v", got, err)
	}
	checkHostRejection(t, err, 2, 20)
}

func TestBytecodeBuiltinBinding(t *testing.T) {
	mode := WithCompileMode(CompileModeBytecode)
	calls := 0
	host := map[string]any{"abs": func(n int64) int64 { calls++; return n }}
	vm := typedHostEngine(t, host, mode)
	const source = "PrintLn('before');\nPrintLn(Abs(-42));"
	// Unused registrations do not prohibit ordinary code. Binding checks
	// run again on every engine, even when the program is already cached.
	if r, err := vm.Eval("PrintLn(42);"); err != nil || r.Output != "42\n" {
		t.Fatal(r, err)
	}
	plain := typedHostEngine(t, nil, mode)
	builtin, err := plain.Compile(source)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := plain.Run(builtin); err != nil || r.Output != "before\n42\n" {
		t.Fatal(r, err)
	}
	if r, err := vm.Run(builtin); r != nil || err == nil || !strings.Contains(err.Error(), "shadows") || calls != 0 {
		t.Fatalf("late registration returned %v, %v, calls %d", r, err, calls)
	}
}

func TestBytecodeUsesRunOptions(t *testing.T) {
	source := "SaveTextToFile('a','é'); PrintLn(LoadTextFromFile('a')); PrintLn(IncrementGlobalVar('n'));"
	ast := typedHostEngine(t, nil, WithPlatform(&memPlatform{fs: newMemFS()}))
	program, err := ast.Compile(source)
	if err != nil {
		t.Fatal(err)
	}
	// Engines with independent platforms may lazily compile the same
	// checked program without sharing execution state.
	for range 8 {
		t.Run("run", func(t *testing.T) {
			t.Parallel()
			host := &memPlatform{fs: newMemFS()}
			vm := typedHostEngine(t, nil, WithCompileMode(CompileModeBytecode), WithPlatform(host))
			for range 2 {
				if r, err := vm.Run(program); err != nil || r.Output != "é\n1\n" || string(host.fs.files["a"]) != "é" {
					t.Fatalf("got %v, %v, files %v", r, err, host.fs.files)
				}
			}
		})
	}
}

func TestBytecodeRecursionLimit(t *testing.T) {
	vm := WithCompileMode(CompileModeBytecode)
	e := typedHostEngine(t, nil, vm, WithMaxRecursionDepth(3))
	p, err := e.Compile("procedure P(n:Integer); begin Print(n); if n<4 then P(n+1); end; P(1);")
	if err != nil {
		t.Fatal(err)
	}
	if r, err := e.Run(p); r == nil || r.Success || r.Output != "123" || err == nil || !strings.Contains(err.Error(), "Maximal recursion exceeded (3)") {
		t.Fatal(r, err)
	}
	if r, err := typedHostEngine(t, nil, vm, WithMaxRecursionDepth(4)).Run(p); err != nil || r.Output != "1234" {
		t.Fatal(r, err)
	}
}

func TestBytecodeWriterFailure(t *testing.T) {
	for _, source := range []string{"PrintLn('stop');", "try PrintLn('stop'); except PrintLn('caught'); end;", "try PrintLn('stop'); except PrintLn(1 div 0); end;"} {
		for _, cause := range []error{nil, io.ErrClosedPipe} {
			var accepted strings.Builder
			writer := failingOutputWriter(t, &accepted, 2, cause)
			engine, err := New(WithCompileMode(CompileModeBytecode), WithOutput(writer))
			if err != nil {
				t.Fatal(err)
			}
			got, err := engine.Eval(source)
			checkOutputFailure(t, got, err, cause)
			if err == nil || !strings.Contains(err.Error(), "output write failed") {
				t.Errorf("first write failure lost: %v", err)
			}
			if accepted.String() != "st" {
				t.Error(accepted.String())
			}
			engine.SetOutput(nil)
			if r, err := engine.Eval("Print('next');"); err != nil || r.Output != "next" {
				t.Fatal(r, err)
			}
		}
	}
}
