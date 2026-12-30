package bytecode

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/lower"
	"github.com/cwbudde/go-dws/internal/semantic"
)

func checkedModule(t testing.TB, src string) *ir.Module {
	t.Helper()
	result := frontend.Compile(src, "test.dws", semantic.HintsLevelDisabled)
	if result.HasFatalDiagnostics() {
		t.Fatalf("frontend: %v", result.Diagnostics)
	}
	m, err := lower.Lower(result)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestVerifiedBytecodeTarget(t *testing.T) {
	target := Target()
	if target.Name != "bytecode" {
		t.Fatal(target.Name)
	}
	m := checkedModule(t, "PrintLn(42);")
	p, err := target.Compile(t.Context(), m, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// The emitted program must not consult the source graph again.
	m.Functions[0].Blocks[0].Instrs[0].Literal = int64(99)
	for range 2 {
		got, err := p.Run(t.Context(), t.TempDir())
		if err != nil || got.Output != "42\n" || got.Failure != nil {
			t.Fatalf("run: %+v, %v", got, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := p.Run(ctx, t.TempDir()); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	m.Functions[0].Blocks[0].Instrs[0].Literal = true
	if bad, err := target.Compile(t.Context(), m, t.TempDir()); bad != nil || err == nil || errors.Is(err, backend.ErrUnsupported) {
		t.Fatalf("invalid SSA: %v, %v", bad, err)
	}
}

func TestBytecodeUncalledOperation(t *testing.T) {
	m := checkedModule(t, "procedure Hidden; begin\n  Print(7);\nend; PrintLn(42);")
	for _, fn := range m.Functions {
		if fn.Builtin && fn.Name == "print" {
			fn.Name = "unavailable"
		}
	}
	p, err := Target().Compile(t.Context(), m, t.TempDir())
	if p != nil || !errors.Is(err, backend.ErrUnsupported) || !strings.Contains(err.Error(), "unavailable") || !strings.Contains(err.Error(), "Hidden") || !strings.Contains(err.Error(), "2:") {
		t.Fatalf("unreachable call: %v, %v", p, err)
	}
}
