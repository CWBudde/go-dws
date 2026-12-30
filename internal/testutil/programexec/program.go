// Package programexec runs generated DWScript programs as child processes
// and checks the common output and runtime error protocol.
package programexec

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/fixtureconfig"
)

// Command creates a reusable program. Each Run uses a fresh process in
// the supplied working directory and preserves output before a script error.
func Command(label, path string, args ...string) backend.Program {
	return program{label: label, path: path, args: args}
}

type program struct {
	label, path string
	args        []string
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
	cmd := exec.CommandContext(child, p.path, p.args...)
	cmd.Dir = dir
	// DWScript's date fixtures use Central European winter and summer
	// offsets. Scope that choice to the test process running the script.
	cmd.Env = append(cmd.Environ(), "TZ="+fixtureconfig.TimeZone)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err := cmd.Run()
	if cause := context.Cause(child); cause != nil {
		return backend.Result{}, cause
	}
	result := backend.Result{Output: stdout.text.String()}
	diagnostic := stderr.text.String()
	if err == nil {
		if diagnostic != "" {
			return result, fmt.Errorf("unexpected %s stderr: %s", p.label, diagnostic)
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
	return result, fmt.Errorf("running %s: %w\n%s", p.label, err, diagnostic)
}

// The runtime writes one JSON line. A host stack trace or a broken protocol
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
