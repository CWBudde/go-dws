package dwscript

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/bytecode"
)

type modeWorkload struct {
	name, source, output string
}

var modeWorkloads = []modeWorkload{
	{"loops", `
var total := 0;
for var i := 1 to 1000 do total += i;
PrintLn(total);`, "500500\n"},
	{"calls", `
function Add(a, b: Integer): Integer;
begin
  Result := a + b;
end;
var total := 0;
for var i := 1 to 200 do total := Add(total, i);
PrintLn(total);`, "20100\n"},
	{"strings", `
var total := 0;
for var i := 1 to 200 do begin
  var s := IntToStr(i) + 'é😌';
  total += Length(Copy(s, 2, 3));
end;
PrintLn(total);`, "591\n"},
	{"collections", `
var numbers: array of Integer;
for var i := 1 to 128 do numbers.Add(i);
var total := 0;
for var n in numbers do total += n;
PrintLn(total);`, "8256\n"},
	{"objects", `
type TCounter = class
  N: Integer;
  procedure Add(v: Integer); virtual; begin N += v; end;
end;
type TDouble = class(TCounter)
  procedure Add(v: Integer); override; begin N += v * 2; end;
end;
var counter: TCounter := new TDouble;
for var i := 1 to 100 do counter.Add(i);
PrintLn(counter.N);`, "10100\n"},
}

func (w modeWorkload) prepare(t testing.TB, mode CompileMode) (*Engine, *Program) {
	t.Helper()
	engine, err := New(WithOutput(nil), WithCompileMode(mode))
	if err != nil {
		t.Fatal(err)
	}
	program, err := engine.Compile(w.source)
	if err != nil {
		t.Fatalf("%s/%s: %v", w.name, mode, err)
	}
	return engine, program
}

func (w modeWorkload) run(t testing.TB, e *Engine, p *Program) {
	result, err := e.Run(p)
	if err != nil || result == nil || !result.Success || result.Output != w.output {
		t.Fatalf("%s/%s: got %+v, %v, want %q", w.name, e.options.CompileMode, result, err, w.output)
	}
}

func (w modeWorkload) artifact(t testing.TB) (*bytecode.Program, []byte) {
	t.Helper()
	_, program := w.prepare(t, CompileModeBytecode)
	code, err := program.checkedBytecode()
	if err != nil {
		t.Fatal(err)
	}
	data, err := code.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	return code, data
}

// Verify independent expected output and fresh execution state before timing.
// Artifact checks use the same bytes and loader as the load benchmark.
func (w modeWorkload) check(t testing.TB) {
	t.Helper()
	for _, mode := range []CompileMode{CompileModeAST, CompileModeBytecode} {
		e, p := w.prepare(t, mode)
		for range 2 {
			w.run(t, e, p)
		}
	}
	_, data := w.artifact(t)
	code, err := bytecode.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		var output strings.Builder
		failure, err := code.Execute(t.Context(), bytecode.Options{Output: &output})
		if failure != nil || err != nil || output.String() != w.output {
			t.Fatalf("%s/reload: got %q, %+v, %v, want %q", w.name, output.String(), failure, err, w.output)
		}
	}
}

func TestCompileModeWorkloads(t *testing.T) {
	for _, w := range modeWorkloads {
		t.Run(w.name, func(t *testing.T) { w.check(t) })
	}
}

func BenchmarkCompileModes(b *testing.B) {
	for _, w := range modeWorkloads {
		w.check(b)
	}
	for _, w := range modeWorkloads {
		b.Run(w.name, func(b *testing.B) {
			for _, mode := range []CompileMode{CompileModeAST, CompileModeBytecode} {
				b.Run(mode.String(), func(b *testing.B) {
					w.benchmarkEngine(b, mode)
					if mode == CompileModeBytecode {
						w.benchmarkArtifact(b)
					}
				})
			}
		})
	}
}

func (w modeWorkload) benchmarkEngine(b *testing.B, mode CompileMode) {
	b.Run("compile", func(b *testing.B) {
		e, _ := w.prepare(b, mode)
		b.ReportAllocs()
		for b.Loop() {
			if _, err := e.Compile(w.source); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("first", func(b *testing.B) {
		e, _ := w.prepare(b, mode)
		b.ReportAllocs()
		for b.Loop() {
			// Each timed Run receives a program which has never executed.
			b.StopTimer()
			p, err := e.Compile(w.source)
			if err != nil {
				b.Fatal(err)
			}
			b.StartTimer()
			w.run(b, e, p)
		}
	})
	b.Run("repeat", func(b *testing.B) {
		e, p := w.prepare(b, mode)
		w.run(b, e, p)
		b.ReportAllocs()
		for b.Loop() {
			w.run(b, e, p)
		}
	})
}

func (w modeWorkload) benchmarkArtifact(b *testing.B) {
	code, data := w.artifact(b)
	b.Run("encode", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := code.MarshalBinary(); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("load", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := bytecode.Load(data); err != nil {
				b.Fatal(err)
			}
		}
	})
}
