// Package nodeexec runs standalone Node.js scripts for backend tests.
package nodeexec

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/testutil/programexec"
)

// Target wraps an emitter that produces a standalone Node.js script. Each
// compile writes a private file, and each run starts a fresh Node process.
// Generated DWScript has no host filesystem bindings.
func Target(name string, emit func(*ir.Module) ([]byte, error)) backend.Target {
	compile := func(ctx context.Context, m *ir.Module, dir string) (backend.Program, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		source, err := emit(m)
		if err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return writeProgram(dir, source)
	}
	return backend.Target{Name: name, Compile: compile}
}

func writeProgram(dir string, source []byte) (backend.Program, error) {
	if dir == "" {
		return nil, errors.New("JavaScript compilation requires a temporary directory")
	}
	// The caller may run the program from a different working directory.
	build, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(build, "program-*.js")
	if err != nil {
		return nil, err
	}
	_, writeErr := f.Write(source)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return nil, err
	}
	return programexec.Command("Node.js", "node", f.Name()), nil
}
