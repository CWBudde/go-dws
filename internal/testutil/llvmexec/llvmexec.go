// Package llvmexec compiles and runs native DWScript programs for backend tests.
package llvmexec

import (
	"context"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/llvm"
	"github.com/cwbudde/go-dws/internal/backend/llvm/toolchain"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/testutil/programexec"
)

// Target builds a reusable Go runtime archive. The caller owns dir and
// keeps it until the final link. Individual programs live in the separate
// directories supplied to Compile so the fixture runner can remove each
// executable and its LLVM IR immediately after execution.
func Target(ctx context.Context, dir string) (backend.Target, error) {
	lib, err := llvm.BuildRuntime(ctx, dir)
	if err != nil {
		return backend.Target{}, err
	}
	return withArchive(lib), nil
}

func withArchive(lib *toolchain.Archive) backend.Target {
	compile := func(ctx context.Context, m *ir.Module, dir string) (backend.Program, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		module, err := llvm.Compile(m)
		if err != nil {
			return nil, err
		}
		path, err := lib.Link(ctx, dir, module)
		if err != nil {
			return nil, err
		}
		return programexec.Command("native program", path), nil
	}
	return backend.Target{Name: "llvm", Compile: compile}
}
