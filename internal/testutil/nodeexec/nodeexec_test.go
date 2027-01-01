package nodeexec

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/ir"
)

func TestCompile_RequiresDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	target := Target("test", func(*ir.Module) ([]byte, error) {
		return []byte("process.exitCode = 0;"), nil
	})
	if p, err := target.Compile(t.Context(), nil, ""); p != nil || err == nil {
		t.Fatalf("expected missing build directory error, got %v, %v", p, err)
	}
	if entries, err := os.ReadDir("."); err != nil || len(entries) != 0 {
		t.Fatalf("failed compile left %v, %v", entries, err)
	}
}

func TestCompile_CanceledDuringEmission(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	target := Target("test", func(*ir.Module) ([]byte, error) {
		cancel()
		return []byte("process.exitCode = 0;"), nil
	})
	dir := t.TempDir()
	if p, err := target.Compile(ctx, nil, dir); p != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("expected canceled compile, got %v, %v", p, err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("canceled compile left %v, %v", entries, err)
	}
}

// Exercise Node outcomes the emitter must never produce.
func script(t *testing.T, src string) backend.Program {
	t.Helper()
	p, err := WriteProgram(t.TempDir(), []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRun_Directory(t *testing.T) {
	dir := t.TempDir()
	want, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	p := script(t, "process.stdout.write(process.cwd());")
	res, err := p.Run(t.Context(), dir)
	if err != nil || res.Failure != nil || res.Output != want {
		t.Fatalf("got %+v, %v, want %q", res, err, want)
	}
}

func TestRun_ExitProtocol(t *testing.T) {
	const fault = `console.error(JSON.stringify({message: "before\nafter", line: 2, column: 7}));`
	p := script(t, `process.stdout.write("abc");`+fault+"process.exitCode = 1;")
	got, err := p.Run(t.Context(), t.TempDir())
	want := backend.Failure{Message: "before\nafter", Line: 2, Column: 7}
	if err != nil || got.Failure == nil || *got.Failure != want || got.Output != "abc" {
		t.Fatalf("got %+v, %v, want abc and %+v", got, err, want)
	}
	for _, tc := range []struct{ name, code string }{
		{"success with stderr", fault},
		{"tool exit", fault + "process.exitCode = 2;"},
		{"missing error", "process.exitCode = 1;"},
		{"uncaught exception", `throw new Error("bug");`},
		{"extra line", fault + fault + "process.exitCode = 1;"},
		{"missing fields", `console.error('{"message":"oops"}'); process.exitCode = 1;`},
		{"unknown fields", `console.error('{"message":"oops","line":1,"column":1,"stack":"bug"}'); process.exitCode = 1;`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := script(t, tc.code).Run(t.Context(), t.TempDir())
			if err == nil || res.Failure != nil || errors.Is(err, backend.ErrUnsupported) {
				t.Fatalf("expected infrastructure failure, got %+v, %v", res, err)
			}
		})
	}
}

func TestRun_Limits(t *testing.T) {
	for _, stream := range []string{"stdout", "stderr"} {
		t.Run(stream, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			p := script(t, `process.`+stream+`.write("x".repeat(1048577));`)
			got, err := p.Run(ctx, t.TempDir())
			if err == nil || !strings.Contains(err.Error(), "limit") || got.Failure != nil || len(got.Output) > 1<<20 {
				t.Fatalf("got %d bytes, failure %+v, error %v", len(got.Output), got.Failure, err)
			}
		})
	}
}

func TestRun_Timeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	p := script(t, "for (;;) {}")
	if _, err := p.Run(ctx, t.TempDir()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline, got %v", err)
	}
}

func TestRun_NoNode(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	p := script(t, "")
	if _, err := p.Run(t.Context(), t.TempDir()); !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("missing Node: %v", err)
	}
}

func TestRun_FixtureTimeZone(t *testing.T) {
	t.Setenv("TZ", "UTC")
	p := script(t, `
const offsets = [0, 6].map(month => new Date(Date.UTC(2019, month, 1)).getTimezoneOffset());
process.stdout.write(offsets.join(","));
`)
	res, err := p.Run(t.Context(), t.TempDir())
	if err != nil || res.Failure != nil || res.Output != "-60,-120" {
		t.Fatalf("fixture winter/summer offsets: got %+v, %v", res, err)
	}
	if os.Getenv("TZ") != "UTC" {
		t.Fatal("runner changed the parent environment")
	}
}

func TestRun_RequiresCompletion(t *testing.T) {
	// Neither a prematurely exiting program nor an executable that ignores
	// its input may look like a successfully executed silent fixture.
	for _, code := range []string{"process.exit(0)", "process.stdout.write('partial'); process.exit(0)"} {
		if got, err := script(t, code).Run(t.Context(), t.TempDir()); err == nil || got.Failure != nil {
			t.Fatalf("premature exit scored as success: %+v, %v", got, err)
		}
	}
	got, err := script(t, `process.stdout.write("x".repeat(1048576))`).Run(t.Context(), t.TempDir())
	if err != nil || len(got.Output) != 1048576 {
		t.Fatalf("full output budget: %d bytes, %v", len(got.Output), err)
	}
}

func TestRun_CompletionDoesNotConsumeDiagnosticBudget(t *testing.T) {
	const code = `
const fault = { message: "", line: 1, column: 2 };
fault.message = "x".repeat(1048576 - 1 - JSON.stringify(fault).length);
process.stderr.write(JSON.stringify(fault) + "\n");
process.exitCode = 1;`
	result, err := script(t, code).Run(t.Context(), t.TempDir())
	if err != nil || result.Failure == nil || result.Failure.Column != 2 || len(result.Failure.Message) != 1048576-len("{\"message\":\"\",\"line\":1,\"column\":2}\n") {
		t.Fatalf("full diagnostic budget: failure=%t, %v", result.Failure != nil, err)
	}
}
