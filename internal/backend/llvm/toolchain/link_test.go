//go:build llvm

package toolchain_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/backend/llvm/toolchain"
	"github.com/llir/llvm/ir"
	"github.com/llir/llvm/ir/constant"
	"github.com/llir/llvm/ir/enum"
	"github.com/llir/llvm/ir/types"
)

// A pure-Go compiler process builds a separate cgo archive. A value beyond
// binary64's exact range crosses the C boundary in both directions.
func probe() *ir.Module {
	m := ir.NewModule()
	echo := m.NewFunc("DWSProbe", types.I64, ir.NewParam("n", types.I64))
	main := m.NewFunc("main", types.I32)
	entry := main.NewBlock("entry")
	n := constant.NewInt(types.I64, 9007199254740993)
	value := entry.NewCall(echo, n)
	wrong := entry.NewICmp(enum.IPredNE, value, constant.NewInt(types.I64, -9007199254740993))
	entry.NewRet(entry.NewZExt(wrong, types.I32))
	return m
}

func TestNativeLink(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	dir := filepath.Join(t.TempDir(), "build files")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	a, err := toolchain.BuildRuntime(ctx, dir, "testdata/bridge")
	if err != nil {
		t.Fatal(err)
	}
	var previous string
	for range 2 {
		path, err := a.Link(ctx, dir, probe())
		if err != nil {
			t.Fatal(err)
		}
		if previous == path || !filepath.IsAbs(path) {
			t.Fatalf("expected a fresh absolute path, got %q", path)
		}
		previous = path
		cmd := exec.CommandContext(ctx, path)
		cmd.Dir = t.TempDir()
		if out, err := cmd.CombinedOutput(); err != nil || string(out) != "9007199254740993\n" {
			t.Fatalf("running native binary: %v, output %q", err, out)
		}
	}
	checkRejectedModules(ctx, t, dir, a)
	cancel()
	if path, err := a.Link(ctx, dir, probe()); path != "" || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled link: %s %v", path, err)
	}
}

func checkRejectedModules(ctx context.Context, t *testing.T, dir string, a *toolchain.Archive) {
	t.Helper()
	if path, err := a.Link(ctx, dir, ir.NewModule()); path != "" || err == nil || !strings.Contains(err.Error(), "main") {
		t.Fatalf("missing entry diagnostic: %s %v", path, err)
	}
	if path, err := a.Link(ctx, dir, nil); path != "" || err == nil {
		t.Fatal("nil IR accepted")
	}
	incomplete := ir.NewModule()
	incomplete.NewFunc("main", types.I32).NewBlock("entry")
	if path, err := a.Link(ctx, dir, incomplete); path != "" || err == nil || !strings.Contains(err.Error(), "terminator") {
		t.Fatalf("missing terminator diagnostic: %s %v", path, err)
	}
}
