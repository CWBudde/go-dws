package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/cwbudde/go-dws/internal/backend/llvm"
	"github.com/cwbudde/go-dws/internal/ir"
)

func linkNative(ctx context.Context, module *ir.Module, dst string) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	mod, err := llvm.Compile(module)
	if err != nil {
		return 0, err
	}
	dir, err := os.MkdirTemp("", "dwscript-llvm-*")
	if err != nil {
		return 0, err
	}
	defer func() {
		// Once installed, the executable is complete. A cleanup warning
		// must not turn a successful replacement into a reported failure.
		if err := os.RemoveAll(dir); err != nil {
			fmt.Fprintf(os.Stderr, "Could not clean LLVM build directory %s: %v\n", dir, err)
		}
	}()
	lib, err := llvm.BuildRuntime(ctx, dir)
	if err != nil {
		return 0, err
	}
	built, err := lib.Link(ctx, dir, mod)
	if err != nil {
		return 0, err
	}
	size, err := installNative(ctx, built, dst)
	if err != nil {
		return 0, fmt.Errorf("failed to write output file %s: %w", dst, err)
	}
	return size, nil
}

// The linker works in the system temporary directory, which can be on a
// different filesystem. Only the completed executable is staged alongside
// its destination. A single rename publishes the executable and its mode.
func installNative(ctx context.Context, built, dst string) (size int64, err error) {
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".dwscript-native-*.tmp")
	if err != nil {
		return 0, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(tmp.Name()))
		}
	}()
	size, err = stageNative(built, tmp)
	if err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return 0, err
	}
	if err = ctx.Err(); err != nil {
		return 0, err
	}
	if err = os.Rename(tmp.Name(), dst); err != nil {
		return 0, err
	}
	return size, nil
}

func stageNative(built string, tmp *os.File) (size int64, err error) {
	file, err := os.Open(built)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	info, err := file.Stat()
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() {
		return 0, fmt.Errorf("%s is not a regular file", built)
	}
	size, err = io.Copy(tmp, file)
	if err != nil {
		return 0, err
	}
	if size != info.Size() {
		return 0, io.ErrUnexpectedEOF
	}
	// Keep the linker's umask-filtered permissions and ensure owner execution.
	return size, tmp.Chmod(info.Mode().Perm() | 0100)
}
