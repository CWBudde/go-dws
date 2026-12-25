// Package fixture measures compiled programs against DWScript execution suites.
// It never falls back to running source when lowering or compilation fails.
package fixture

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/encoding"
	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/lower"
)

// Report separates successful executions from matching compiler diagnostics.
// Both count towards the upstream score. File names include the source suffix.
type Report struct {
	Target, Category             string
	Passed, Diagnostics, Skipped []string
	Failed                       []Failure
}

// Failure records the stage and reason for a scored failure.
type Failure struct {
	Name, Stage, Detail string
}

// Scored returns the denominator for this category.
func (r Report) Scored() int {
	return len(r.Passed) + len(r.Diagnostics) + len(r.Failed)
}

// RunCategory evaluates one execution suite in filename order. A backend
// limitation is scored as a failure. Broken tools, timeouts, missing inputs
// and invalid graphs invalidate the measurement and return an error.
func RunCategory(ctx context.Context, root, category string, target backend.Target, timeout time.Duration) (Report, error) {
	var r Report
	if target.Name == "" || target.Compile == nil || timeout <= 0 {
		return r, errors.New("expected a backend and positive timeout")
	}
	if !filepath.IsLocal(category) || filepath.Base(category) != category || category == "." || fixtureconfig.CompileOnly(category) {
		return r, fmt.Errorf("expected an execution suite, got %q", category)
	}
	dir := filepath.Join(root, category)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return r, err
	}
	r.Target, r.Category = target.Name, category
	profile := executionProfileFor(target.Name, category)
	for _, entry := range entries {
		if entry.IsDir() || !r.isDriver(entry.Name()) {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if err := r.score(ctx, target, path, timeout, profile); err != nil {
			return Report{}, fmt.Errorf("%s: %w", path, err)
		}
	}
	if r.Scored()+len(r.Skipped) == 0 {
		return Report{}, fmt.Errorf("no fixture sources in %s", dir)
	}
	return r, nil
}

func (r Report) isDriver(name string) bool {
	// UJSCodeGenTests removes all three variants before counting cases.
	if fixtureconfig.IsJavaScriptTarget(r.Target) && strings.Contains(name, "array_element_var") {
		return false
	}
	return filepath.Ext(name) == fixtureconfig.SourceExtension(r.Category)
}

func (r *Report) score(ctx context.Context, target backend.Target, path string, timeout time.Duration, profile executionProfile) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	name := filepath.Base(path)
	want, scored, err := fixtureconfig.BackendExpected(target.Name, r.Category, path)
	if err != nil {
		return err
	}
	if !scored {
		r.Skipped = append(r.Skipped, name)
		return nil
	}
	source, err := encoding.DecodeFile(path)
	if err != nil {
		return err
	}
	result := profile.analyze(path, source)
	if result.HasFatalDiagnostics() || !result.SemanticSuccessful {
		actual := profile.rejection(strings.Join(result.DiagnosticStrings(), "\n"))
		if len(result.Diagnostics) > 0 && profile.equal(want, actual) {
			r.Diagnostics = append(r.Diagnostics, name)
		} else {
			r.Failed = append(r.Failed, Failure{name, "frontend", actual})
		}
		return nil
	}
	m, err := lower.Lower(result)
	if err != nil {
		var gap *lower.UnsupportedError
		if !errors.As(err, &gap) {
			return err
		}
		r.Failed = append(r.Failed, Failure{name, "lower", err.Error()})
		return nil
	}
	ran, err := execute(ctx, target, m, timeout)
	if errors.Is(err, backend.ErrUnsupported) {
		r.Failed = append(r.Failed, Failure{name, "backend", err.Error()})
		return nil
	}
	if err != nil {
		return err
	}
	actual := profile.render(result.HintStrings(), ran)
	if profile.equal(want, actual) {
		r.Passed = append(r.Passed, name)
	} else {
		r.Failed = append(r.Failed, Failure{name, "output", fmt.Sprintf("expected %q, got %q", want, actual)})
	}
	return nil
}

func sameOutput(want, got string) bool {
	return fixtureconfig.NormalizeOutput(want) == fixtureconfig.NormalizeOutput(got)
}

// Each target receives a private directory even if its compilation fails.
// A context-oblivious target cannot claim success after the deadline.
func execute(parent context.Context, target backend.Target, m *ir.Module, timeout time.Duration) (result backend.Result, err error) {
	dir, err := os.MkdirTemp("", "dws-backend-*")
	if err != nil {
		return result, err
	}
	defer func() {
		if cleanup := os.RemoveAll(dir); cleanup != nil {
			err = fmt.Errorf("clean backend work directory: %w", cleanup)
		}
	}()
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	artifact, err := target.Compile(ctx, m, dir)
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if err != nil {
		return result, err
	}
	if artifact == nil {
		return result, errors.New("backend produced no program")
	}
	result, err = artifact.Run(ctx, dir)
	if ctx.Err() != nil {
		return backend.Result{}, ctx.Err()
	}
	return result, err
}

func output(messages []string, r backend.Result) string {
	if f := r.Failure; f != nil {
		msg := "Runtime Error: " + f.Message
		if f.Line > 0 {
			msg += fmt.Sprintf(" [line: %d, column: %d]", f.Line, f.Column)
		}
		messages = append(messages, msg)
	}
	if len(messages) == 0 {
		return r.Output
	}
	return "Errors >>>>\n" + strings.Join(messages, "\n") + "\nResult >>>>\n" + r.Output
}
