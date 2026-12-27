package toolchain_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend/llvm/toolchain"
	"github.com/llir/llvm/ir"
)

func TestBuildRuntime_Cancellation(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if a, err := toolchain.BuildRuntime(ctx, dir, "testdata/bridge"); a != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, %v", a, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("canceled build left %v, %v", entries, err)
	}
}

func TestToolchain_MissingDirectories(t *testing.T) {
	for _, tc := range []struct{ dir, pkg string }{{"", "testdata/bridge"}, {t.TempDir(), ""}} {
		if a, err := toolchain.BuildRuntime(t.Context(), tc.dir, tc.pkg); a != nil || err == nil {
			t.Fatal("empty directory accepted")
		}
	}
	var archive toolchain.Archive
	if path, err := archive.Link(t.Context(), t.TempDir(), ir.NewModule()); path != "" || err == nil {
		t.Fatal("empty archive accepted")
	}
}
