// Package toolchain builds native executables from llir modules and a
// reusable Go runtime archive. The compiler itself needs neither cgo nor
// LLVM libraries. Only native compilation invokes external build tools.
package toolchain

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/llir/llvm/ir"
)

// Archive is a compiled Go runtime. The caller owns the build directory
// and keeps it alive until all links finish. Links may run concurrently.
type Archive struct{ path string }

// BuildRuntime builds the package main at pkgDir with the standard Go
// toolchain and Clang. Each build has a private directory under dir for
// its archive and the C header generated alongside it.
func BuildRuntime(ctx context.Context, dir, pkgDir string) (*Archive, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if pkgDir == "" {
		return nil, errors.New("LLVM runtime package directory is required")
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return nil, fmt.Errorf("unsupported native target %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	build, err := workspace(dir)
	if err != nil {
		return nil, err
	}
	archive := filepath.Join(build, "runtime.a")
	cmd := exec.CommandContext(ctx, "go", "build", "-mod=readonly", "-buildmode=c-archive", "-trimpath", "-o", archive, ".")
	cmd.Dir = pkgDir
	cmd.Env = append(cmd.Environ(), "CGO_ENABLED=1", "CC=clang", "GOWORK=off", "GO111MODULE=on", "GOOS="+runtime.GOOS, "GOARCH="+runtime.GOARCH)
	// A killed build cannot remove its scratch files. Keep them in the
	// caller's directory. GOTMPDIR takes precedence over TMPDIR.
	cmd.Env = append(cmd.Env, "TMPDIR="+build, "GOTMPDIR="+build)
	if err := run(ctx, cmd, "building Go runtime archive"); err != nil {
		return nil, err
	}
	return &Archive{path: archive}, nil
}

// Link emits a complete llir module as LLVM IR and links it with this archive. It
// returns an absolute executable path only on success. The caller owns
// dir, including the IR retained for inspection on link failure.
func (a *Archive) Link(ctx context.Context, dir string, m *ir.Module) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if a == nil || a.path == "" || m == nil {
		return "", errors.New("LLVM module and runtime archive are required")
	}
	build, err := workspace(dir)
	if err != nil {
		return "", err
	}
	src := filepath.Join(build, "program.ll")
	if err := writeModule(src, m); err != nil {
		return "", fmt.Errorf("writing LLVM IR: %w", err)
	}
	obj, err := compileObject(ctx, build, src, m)
	if err != nil {
		return "", err
	}
	exe := filepath.Join(build, "program")
	cmd := exec.CommandContext(ctx, "clang", obj, a.path, "-pthread", "-ldl", "-lm", "-o", exe)
	// Clang leaves its intermediate object behind when it is killed.
	cmd.Env = append(cmd.Environ(), "TMPDIR="+build)
	if err := run(ctx, cmd, "linking LLVM module"); err != nil {
		return "", err
	}
	return exe, nil
}

func writeModule(path string, m *ir.Module) (err error) {
	// llir panics if asked to serialize a block without a terminator.
	for _, fn := range m.Funcs {
		for i, block := range fn.Blocks {
			if block == nil || block.Term == nil {
				return fmt.Errorf("function %q block %d has no terminator", fn.Name(), i)
			}
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	_, err = m.WriteTo(f)
	return err
}

func workspace(dir string) (string, error) {
	if dir == "" {
		return "", errors.New("LLVM build directory is required")
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	return os.MkdirTemp(root, "llvm-*")
}

func run(ctx context.Context, cmd *exec.Cmd, stage string) error {
	// A compiler driver may leave a child holding the diagnostic pipe
	// briefly after cancellation. Bound the wait for inherited descriptors.
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.CombinedOutput()
	if cause := ctx.Err(); cause != nil {
		return cause
	}
	if err != nil {
		return fmt.Errorf("%s: %w\n%s", stage, err, out)
	}
	return nil
}
