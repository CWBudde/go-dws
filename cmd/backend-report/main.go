// Command backend-report scores a compiler backend on an execution suite.
// Run from the repository root. See docs/decisions/compiler-backends.md.
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/fixture"
	"github.com/cwbudde/go-dws/internal/bytecode"
	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/internal/testutil/irexec"
	"github.com/cwbudde/go-dws/internal/testutil/jsexec"
	"github.com/cwbudde/go-dws/internal/testutil/llvmexec"
	"github.com/cwbudde/go-dws/internal/testutil/wasmexec"
)

// Targets that need no per-invocation preparation also run the shared
// operation controls without the llvm integration tag.
func targets() []backend.Target {
	return []backend.Target{irexec.Target(), bytecode.Target(), bytecode.ReloadTarget(), jsexec.Target(), jsexec.DWScriptTarget(), wasmexec.Target()}
}

// Same order and folder set as UJSCodeGenTests.SetUp. Other backends
// can measure the same folders against their own output expectations.
var codegenCorpus = []string{
	"Algorithms", "SimpleScripts", "ArrayPass", "AssociativePass", "BuildScripts",
	"InterfacesPass", "InnerClassesPass", "OverloadsPass", "HelpersPass", "LambdaPass",
	"PropertyExpressionsPass", "SetOfPass", "FunctionsMath", "FunctionsString",
	"FunctionsTime", "FunctionsVariant",
}

func main() {
	// Generated programs get TZ in their child process. The VM runs in
	// this process, where time.Local may already have cached the host's
	// zone. Configure the report executable once, before scoring starts.
	zone, err := time.LoadLocation(fixtureconfig.TimeZone)
	if err != nil {
		os.Exit(fail(os.Stderr, 2, fmt.Errorf("fixture time zone %q: %w", fixtureconfig.TimeZone, err)))
	}
	time.Local = zone
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

type reportOptions struct {
	profile               string
	timeout               time.Duration
	list, snapshot, check bool
}

func (o *reportOptions) selectProfile(name string) error {
	if _, ok := fixtureconfig.JavaScriptProfileByName(name); !ok {
		return fmt.Errorf("unknown JavaScript profile %q", name)
	}
	o.profile = name
	return nil
}

func profileHelp() string {
	var names []string
	for _, p := range fixtureconfig.JavaScriptProfiles() {
		names = append(names, p.Name)
	}
	return "upstream test name for --target js (" + strings.Join(names, ", ") + ")"
}

func run(ctx context.Context, args []string, out, diagnostics io.Writer) int {
	flags := flag.NewFlagSet("backend-report", flag.ContinueOnError)
	flags.SetOutput(diagnostics)
	name := flags.String("target", "ir", "backend profile (ir, bytecode, bytecode-reload, js for UJSCodeGen, js-dwscript for production JavaScript, wasm or llvm)")
	suite := flags.String("category", "SimpleScripts", "execution suite directory name")
	corpus := flags.Bool("corpus", false, "score all upstream code generation folders in order")
	var opts reportOptions
	flags.Func("js-profile", profileHelp(), opts.selectProfile)
	flags.BoolVar(&opts.check, "check", false, "protect named matches and population per folder, cap js mismatches and require at least 90% for bytecode (including reload), js-dwscript, wasm and llvm")
	flags.BoolVar(&opts.snapshot, "print-floor", false, "print candidate floor JSON instead of the report")
	flags.BoolVar(&opts.list, "list-fails", false, "include the stage and reason for each failure")
	flags.DurationVar(&opts.timeout, "timeout", 20*time.Second, "per-fixture backend compilation and execution deadline")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	suites := selectedCategories(flags, *suite, *corpus)
	if flags.NArg() != 0 || len(suites) == 0 || opts.snapshot && (opts.check || opts.list || *corpus) {
		flags.Usage()
		return 2
	}
	if err := opts.validateProfile(*name); err != nil {
		return fail(diagnostics, 2, err)
	}
	score := func(target backend.Target) int {
		return opts.score(ctx, target, suites, out, diagnostics)
	}
	status := withTarget(ctx, *name, diagnostics, score)
	if opts.check && *name == "bytecode" && status != 2 {
		status = max(status, score(bytecode.ReloadTarget()))
	}
	return status
}

func (o reportOptions) validateProfile(name string) error {
	if o.profile != "" && name != fixtureconfig.JSCodegen {
		return fmt.Errorf("--js-profile requires --target js")
	}
	if o.profile != "" && (o.check || o.snapshot) {
		return fmt.Errorf("cannot use a generic floor for --js-profile")
	}
	return nil
}

func (o reportOptions) score(ctx context.Context, target backend.Target, suites []string, out, diagnostics io.Writer) int {
	status := 0
	for _, category := range suites {
		report, err := o.category(ctx, target, category)
		if err != nil {
			return fail(diagnostics, 2, err)
		}
		status = max(status, writeReport(out, diagnostics, report, o.list, o.snapshot, o.check))
		if status == 2 {
			break
		}
	}
	return status
}

func (o reportOptions) category(ctx context.Context, target backend.Target, category string) (fixture.Report, error) {
	const root = "testdata/fixtures"
	if target.Name != fixtureconfig.JSCodegen {
		return fixture.RunCategory(ctx, root, category, target, o.timeout)
	}
	profile := o.profile
	if profile == "" {
		profile = fixtureconfig.DefaultJSProfile
	}
	report, err := fixture.RunJavaScriptCategory(ctx, root, category, profile, o.timeout)
	// Preserve the historical label and floor when no row was requested.
	report.Profile = o.profile
	return report, err
}

// Share the runtime archive across all categories in one invocation.
// Build it outside the per-fixture timeout and clean up even a partially
// built archive on tool failure.
func withTarget(ctx context.Context, name string, diagnostics io.Writer, score func(backend.Target) int) (status int) {
	for _, target := range targets() {
		if target.Name == name {
			return score(target)
		}
	}
	if name != "llvm" {
		return fail(diagnostics, 2, fmt.Errorf("unknown backend %q", name))
	}
	dir, err := os.MkdirTemp("", "dws-llvm-runtime-*")
	if err != nil {
		return fail(diagnostics, 2, err)
	}
	defer func() {
		if cleanup := os.RemoveAll(dir); cleanup != nil {
			status = fail(diagnostics, 2, fmt.Errorf("clean runtime archive directory: %w", cleanup))
		}
	}()
	target, err := llvmexec.Target(ctx, dir)
	if err != nil {
		return fail(diagnostics, 2, err)
	}
	return score(target)
}

func selectedCategories(flags *flag.FlagSet, suite string, corpus bool) []string {
	if !corpus {
		return []string{suite}
	}
	// Reject even an explicitly supplied default category with --corpus.
	selected := codegenCorpus
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "category" {
			selected = nil
		}
	})
	return selected
}

func fail(w io.Writer, code int, err error) int {
	if _, writeErr := fmt.Fprintln(w, err); writeErr != nil {
		return 2
	}
	return code
}

func writeReport(out, diagnostics io.Writer, r fixture.Report, list, snapshot, check bool) int {
	if snapshot {
		if err := r.WriteFloor(out); err != nil {
			return fail(diagnostics, 2, err)
		}
		return 0
	}
	if _, err := io.WriteString(out, formatReport(r, list)); err != nil {
		return fail(diagnostics, 2, err)
	}
	if !check {
		return 0
	}
	path := filepath.Join("testdata", "backend", r.FloorTarget(), r.Category+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		return fail(diagnostics, 2, err)
	}
	if err := r.CheckFloor(bytes.NewReader(data)); err != nil {
		return fail(diagnostics, 1, fmt.Errorf("%s (%s): %w", path, r.Target, err))
	}
	return 0
}

func formatReport(r fixture.Report, list bool) string {
	w := new(strings.Builder)
	passed := r.Matched()
	if r.Profile != "" {
		fmt.Fprintf(w, "JavaScript profile %s\n", r.Profile)
	}
	fmt.Fprintf(w, "%s/%s   Total %d   Pass %d   Fail %d   Skip %d   %s\n", r.Target, r.Category, r.Scored()+len(r.Skipped), passed, len(r.Failed), len(r.Skipped), fixtureconfig.FormatPassRate(passed, r.Scored()))
	if p, ok := fixtureconfig.JavaScriptProfileByName(r.Profile); ok && p.CompileOnly {
		fmt.Fprintf(w, "Verified emissions %d   Matching compiler diagnostics %d\n", len(r.Emitted), len(r.Diagnostics))
	} else {
		fmt.Fprintf(w, "Passing executions %d   Matching compiler diagnostics %d\n", len(r.Passed), len(r.Diagnostics))
	}
	if list {
		for _, failure := range r.Failed {
			fmt.Fprintf(w, "%s/%s [%s] %s\n", r.Category, failure.Name, failure.Stage, failure.Detail)
		}
	}
	return w.String()
}
