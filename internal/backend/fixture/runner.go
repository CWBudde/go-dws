// Package fixture measures compiled programs against DWScript execution suites.
// It never falls back to running source when lowering or compilation fails.
package fixture

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/encoding"
	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/lower"
	"github.com/cwbudde/go-dws/internal/testutil/jsexec"
	"github.com/cwbudde/go-dws/internal/testutil/nodeexec"
)

// Report partitions drivers into verified compile-only emissions, matching
// executions, matching frontend rejections, failures and skipped inputs.
// File names include the source suffix. No driver appears in two groups.
type Report struct {
	Target, Category, Profile string
	// Expectations identifies the selected JavaScript oracles in driver order.
	Expectations                 string
	Emitted                      []string
	Passed, Diagnostics, Skipped []string
	Failed                       []Failure
}

// Failure records the stage and reason for a scored failure.
type Failure struct {
	Name, Stage, Detail string
}

// Scored returns the denominator for this category.
func (r Report) Scored() int {
	return r.Matched() + len(r.Failed)
}

// Matched counts successes for the selected mode.
func (r Report) Matched() int {
	return len(r.Emitted) + len(r.Passed) + len(r.Diagnostics)
}

// RunCategory evaluates one execution suite in filename order. A backend
// limitation is scored as a failure. Broken tools, timeouts, missing inputs
// and invalid graphs invalidate the measurement and return an error.
func RunCategory(ctx context.Context, root, category string, target backend.Target, timeout time.Duration) (Report, error) {
	if target.Compile == nil {
		return Report{}, errors.New("expected a backend compiler")
	}
	profile := executionProfileFor(target.Name, category)
	profile.runtime = target.CheckRuntime
	profile.compile = func(ctx context.Context, r *frontend.Result, dir string) (backend.Program, error) {
		m, err := lower.Lower(r)
		if err != nil {
			return nil, err
		}
		return target.Compile(ctx, m, dir)
	}
	return runCategory(ctx, root, category, target.Name, timeout, profile)
}

// RunJavaScriptCategory binds compiler settings, expectations and emission
// to the same named UJSCodeGenTests row for the entire category.
func RunJavaScriptCategory(ctx context.Context, root, category, name string, timeout time.Duration) (Report, error) {
	p, ok := fixtureconfig.JavaScriptProfileByName(name)
	if !ok {
		return Report{}, fmt.Errorf("unknown JavaScript profile %q", name)
	}
	profile := executionProfileFor(fixtureconfig.JSCodegen, category)
	profile.js = &p
	if !p.CompileOnly {
		profile.runtime = nodeexec.CheckRuntime
	}
	profile.analyze = p.Analyze
	profile.compile = func(ctx context.Context, r *frontend.Result, dir string) (backend.Program, error) {
		return jsexec.CompileFixture(ctx, r, dir, p)
	}
	return runCategory(ctx, root, category, fixtureconfig.JSCodegen, timeout, profile)
}

func runCategory(ctx context.Context, root, category, target string, timeout time.Duration, profile executionProfile) (Report, error) {
	var r Report
	if target == "" || timeout <= 0 {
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
	r.Target, r.Category = target, category
	if profile.js != nil {
		r.Profile = profile.js.Name
	}
	if err := profile.checkRuntime(ctx, timeout); err != nil {
		return Report{}, err
	}
	if profile.js != nil || target == fixtureconfig.JSDWScript {
		profile.oracles = sha256.New()
	}
	if err := r.runDrivers(ctx, dir, entries, timeout, profile); err != nil {
		return Report{}, err
	}
	if profile.oracles != nil {
		r.Expectations = fmt.Sprintf("%x", profile.oracles.Sum(nil))
	}
	return r, nil
}

func (p executionProfile) checkRuntime(ctx context.Context, timeout time.Duration) error {
	if p.runtime == nil {
		return nil
	}
	probe, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return p.runtime(probe)
}

func (r *Report) runDrivers(ctx context.Context, dir string, entries []os.DirEntry, timeout time.Duration, profile executionProfile) error {
	for _, entry := range entries {
		if entry.IsDir() || !r.isDriver(entry.Name()) {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if err := r.score(ctx, path, timeout, profile); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.Scored()+len(r.Skipped) == 0 {
		return fmt.Errorf("no fixture sources in %s", dir)
	}
	return nil
}

func (r Report) isDriver(name string) bool {
	if fixtureconfig.IsJavaScriptTarget(r.Target) {
		return fixtureconfig.JavaScriptDriver(r.Category, name)
	}
	return filepath.Ext(name) == fixtureconfig.SourceExtension(r.Category)
}

func (r *Report) score(ctx context.Context, path string, timeout time.Duration, profile executionProfile) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	name := filepath.Base(path)
	want, scored, err := profile.expected(r.Target, r.Category, path)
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
	ran, err := profile.execute(ctx, result, timeout)
	var gap *lower.UnsupportedError
	switch {
	case errors.As(err, &gap):
		r.Failed = append(r.Failed, Failure{name, "lower", err.Error()})
		return nil
	case errors.Is(err, backend.ErrUnsupported):
		r.Failed = append(r.Failed, Failure{name, "backend", err.Error()})
		return nil
	case err != nil:
		return err
	case profile.js != nil && profile.js.CompileOnly:
		r.Emitted = append(r.Emitted, name)
		return nil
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
func (p executionProfile) execute(parent context.Context, checked *frontend.Result, timeout time.Duration) (result backend.Result, err error) {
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
	artifact, err := p.compile(ctx, checked, dir)
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if err != nil {
		return result, err
	}
	if artifact == nil {
		return result, errors.New("backend produced no program")
	}
	if p.js != nil && p.js.CompileOnly {
		return result, nil
	}
	result, err = artifact.Run(ctx, dir)
	if ctx.Err() != nil {
		return backend.Result{}, ctx.Err()
	}
	return result, err
}

func output(messages []string, r backend.Result) string {
	if f := r.Failure; f != nil {
		messages = append(messages, "Runtime Error: "+f.Diagnostic())
	}
	if len(messages) == 0 {
		return r.Output
	}
	return "Errors >>>>\n" + strings.Join(messages, "\n") + "\nResult >>>>\n" + r.Output
}
