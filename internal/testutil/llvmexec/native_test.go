//go:build llvm

package llvmexec

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/lower"
)

func TestTarget_NativePrograms(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	t.Setenv("TZ", "UTC")
	t.Chdir(t.TempDir())
	target, err := Target(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if target.Name != "llvm" || target.HostFiles {
		t.Fatalf("unexpected target %+v", target)
	}
	if err := os.Mkdir("build files", 0700); err != nil {
		t.Fatal(err)
	}

	// Reuse a single archive and a relative build directory across
	// different links. The executables still run in other directories.
	compile := func(source string) backend.Program {
		t.Helper()
		result := frontend.CompileWithOptions(source, frontend.Options{Filename: "main.dws"})
		if result.HasFatalDiagnostics() {
			t.Fatal(result.Diagnostics)
		}
		m, err := lower.Lower(result)
		if err != nil {
			t.Fatal(err)
		}
		program, err := target.Compile(ctx, m, "build files")
		if err != nil {
			t.Fatal(err)
		}
		return program
	}
	fault := compile(`PrintLn(FormatDateTime('uuu', EncodeDate(2019,1,1)));
PrintLn(FormatDateTime('uuu', EncodeDate(2019,7,1)));
Print(3); var zero := 0; Print(1 div zero);`)
	delayed := compile("Sleep(5000);")
	oversized := compile("Print(StringOfChar('x',1048577));")
	want := backend.Failure{Message: "Division by zero", Line: 3, Column: 34}
	for range 2 {
		got, err := fault.Run(ctx, t.TempDir())
		if err != nil || got.Output != "UTC+1\nUTC+2\n3" || got.Failure == nil || *got.Failure != want {
			t.Fatalf("output %q, failure %+v, error %v", got.Output, got.Failure, err)
		}
	}
	checkNativeLimits(ctx, t, delayed, oversized)
}

func checkNativeLimits(ctx context.Context, t *testing.T, delayed, oversized backend.Program) {
	t.Helper()
	timeout, stop := context.WithTimeout(ctx, 150*time.Millisecond)
	defer stop()
	if res, err := delayed.Run(timeout, t.TempDir()); !errors.Is(err, context.DeadlineExceeded) || res.Failure != nil {
		t.Fatalf("timeout: %+v, %v", res, err)
	}
	if res, err := oversized.Run(ctx, t.TempDir()); err == nil || !strings.Contains(err.Error(), "limit") || res.Failure != nil || len(res.Output) > 1<<20 {
		t.Fatalf("oversized output: %d bytes, %+v, %v", len(res.Output), res.Failure, err)
	}
}
