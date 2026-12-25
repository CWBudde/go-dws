package toolchain_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/backend/llvm/toolchain"
	"github.com/llir/llvm/ir"
)

// A stand-in for go and clang creates scratch files like the real tools,
// then runs until it is killed.
const hangingTool = `#!/bin/sh
mkdir "${GOTMPDIR:-$TMPDIR}/scratch" || exit 1
: > "$TOOL_STARTED"
exec sleep 30
`

// Killed tools cannot remove their scratch files, so these must land in the
// directory owned by the caller and not in the system temporary directory.
func TestToolchain_CancelRunningTool(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native builds support only linux/amd64")
	}
	// Create every directory first: t.TempDir follows TMPDIR.
	bin, systemTemp, builds := t.TempDir(), t.TempDir(), t.TempDir()
	started := filepath.Join(bin, "started")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TMPDIR", systemTemp)
	t.Setenv("GOTMPDIR", systemTemp)
	t.Setenv("TOOL_STARTED", started)

	// An archive is needed to reach the link step. This go succeeds at once.
	writeTool(t, bin, "go", "#!/bin/sh\n")
	archive, err := toolchain.BuildRuntime(t.Context(), builds, "testdata/bridge")
	if err != nil {
		t.Fatal(err)
	}
	writeTool(t, bin, "go", hangingTool)
	// Clang ignores GOTMPDIR.
	writeTool(t, bin, "clang", strings.Replace(hangingTool, "${GOTMPDIR:-$TMPDIR}", "$TMPDIR", 1))

	for name, build := range map[string]func(context.Context, string) error{
		"BuildRuntime": func(ctx context.Context, dir string) error {
			_, err := toolchain.BuildRuntime(ctx, dir, "testdata/bridge")
			return err
		},
		"Link": func(ctx context.Context, dir string) error {
			_, err := archive.Link(ctx, dir, ir.NewModule())
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.RemoveAll(started); err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(builds, name)
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- build(ctx, dir) }()
			for running := false; !running; {
				select {
				case err := <-done:
					t.Fatalf("tool ended before cancellation: %v", err)
				case <-time.After(5 * time.Millisecond):
					_, err := os.Stat(started)
					running = err == nil
				}
			}
			cancel()
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Fatalf("got %v, want context.Canceled", err)
			}
			if entries, err := os.ReadDir(systemTemp); err != nil || len(entries) != 0 {
				t.Errorf("system temporary directory has %v, %v", entries, err)
			}
			if scratch, err := filepath.Glob(filepath.Join(dir, "*", "scratch")); err != nil || len(scratch) != 1 {
				t.Errorf("scratch files in the build directory: %v, %v", scratch, err)
			}
		})
	}
}

func writeTool(t *testing.T, dir, name, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
}
