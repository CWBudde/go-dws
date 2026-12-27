// Package nodeexec runs standalone Node.js scripts for backend tests.
package nodeexec

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/ir"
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

type program struct {
	path string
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
	return program{path: f.Name()}, nil
}

// Stop the child as soon as either pipe exceeds its byte budget, even if it
// continues executing after the write.
type limitedOutput struct {
	cancel context.CancelCauseFunc
	text   strings.Builder
}

func (w *limitedOutput) Write(p []byte) (int, error) {
	const limit = 1 << 20
	if len(p) > limit-w.text.Len() {
		err := errors.New("generated program output limit exceeded")
		w.cancel(err)
		return 0, err
	}
	return w.text.Write(p)
}

func (p program) Run(ctx context.Context, dir string) (backend.Result, error) {
	child, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	stdout, stderr := &limitedOutput{cancel: cancel}, &limitedOutput{cancel: cancel}
	cmd := exec.CommandContext(child, "node", p.path)
	cmd.Dir = dir
	// DWScript's date fixtures use Central European winter and summer
	// offsets. Scope that choice to the test process running the script.
	cmd.Env = append(cmd.Environ(), "TZ=Europe/Berlin")
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err := cmd.Run()
	if cause := context.Cause(child); cause != nil {
		return backend.Result{}, cause
	}
	result := backend.Result{Output: stdout.text.String()}
	diagnostic := stderr.text.String()
	if err == nil {
		if diagnostic != "" {
			return result, fmt.Errorf("unexpected Node.js stderr: %s", diagnostic)
		}
		return result, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		if failure := scriptFailure(diagnostic); failure != nil {
			result.Failure = failure
			return result, nil
		}
	}
	return result, fmt.Errorf("running Node.js: %w\n%s", err, diagnostic)
}

// The runtime writes one JSON line. A Node stack trace or a broken protocol
// invalidates the run and must never score as a DWScript runtime error.
func scriptFailure(stderr string) *backend.Failure {
	line, ok := strings.CutSuffix(stderr, "\n")
	if !ok || strings.ContainsAny(line, "\r\n") {
		return nil
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal([]byte(line), &fields) != nil || len(fields) != 3 {
		return nil
	}
	f := &backend.Failure{Line: -1, Column: -1}
	var message *string
	if json.Unmarshal(fields["message"], &message) != nil || message == nil ||
		json.Unmarshal(fields["line"], &f.Line) != nil || f.Line < 0 ||
		json.Unmarshal(fields["column"], &f.Column) != nil || f.Column < 0 {
		return nil
	}
	f.Message = *message
	return f
}
