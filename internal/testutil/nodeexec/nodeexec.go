// Package nodeexec runs standalone Node.js scripts for backend tests.
package nodeexec

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"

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
		return WriteProgram(dir, source)
	}
	return backend.Target{Name: name, Compile: compile, CheckRuntime: CheckRuntime}
}

// WriteProgram stores one standalone artifact without starting Node.js.
func WriteProgram(dir string, source []byte) (backend.Program, error) {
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
	// Require the original file in a fresh process. Only write the completion
	// marker after its synchronous top-level execution returns to the host.
	return command("require(process.argv[1]);", f.Name()), nil
}

func command(script string, args ...string) backend.Program {
	const marker = "DWS-complete\n"
	script += "process.stderr.write(" + strconv.Quote(marker) + ");"
	argv := append([]string{"--input-type=commonjs", "-e", script}, args...)
	return programexec.CommandWithCompletion("Node.js", "node", marker, argv...)
}

// CheckRuntime also validates the runtime for execution suites where all
// sources are rejected by the frontend. Never call it for compilation tests.
func CheckRuntime(ctx context.Context) error {
	result, err := command("").Run(ctx, "")
	if err != nil {
		return err
	}
	if result.Failure != nil || result.Output != "" {
		return errors.New("unexpected Node.js probe result")
	}
	return nil
}
