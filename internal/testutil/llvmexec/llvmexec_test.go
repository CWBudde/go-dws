package llvmexec

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/ir"
)

func TestTarget_Preconditions(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	dir := t.TempDir()
	if target, err := Target(ctx, dir); target.Compile != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled preparation: %v, %v", target, err)
	}
	if target, err := Target(t.Context(), ""); target.Compile != nil || err == nil {
		t.Fatalf("empty build directory: %v, %v", target, err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("preparation left %v, %v", entries, err)
	}
}

func TestCompile_RejectsBeforeLink(t *testing.T) {
	m := new(ir.Module)
	main := m.AddFunction("main", ir.Void)
	fn := m.AddFunction("unavailable", ir.Void)
	fn.Builtin = true
	b := ir.NewBuilder(main.AddBlock("entry"))
	b.Call(fn)
	b.Return(nil)
	dir := t.TempDir()
	target := withArchive(nil)
	if p, err := target.Compile(t.Context(), m, dir); p != nil || !errors.Is(err, backend.ErrUnsupported) {
		t.Fatalf("unsupported call: %v, %v", p, err)
	}
	if p, err := target.Compile(t.Context(), nil, dir); p != nil || err == nil || errors.Is(err, backend.ErrUnsupported) {
		t.Fatalf("invalid graph: %v, %v", p, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if p, err := target.Compile(ctx, m, dir); p != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled compilation: %v, %v", p, err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("failed compile left %v, %v", entries, err)
	}
}
