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

func run(ctx context.Context, args []string, out, diagnostics io.Writer) int {
	flags := flag.NewFlagSet("backend-report", flag.ContinueOnError)
	flags.SetOutput(diagnostics)
	name := flags.String("target", "ir", "backend profile (ir, bytecode, bytecode-reload, js for UJSCodeGen, js-dwscript for production JavaScript, wasm or llvm)")
	suite := flags.String("category", "SimpleScripts", "execution suite directory name")
	corpus := flags.Bool("corpus", false, "score all upstream code generation folders in order")
	check := flags.Bool("check", false, "protect named matches and population per folder, cap js mismatches and require at least 90% for bytecode (including reload), js-dwscript, wasm and llvm")
	snapshot := flags.Bool("print-floor", false, "print candidate floor JSON instead of the report")
	list := flags.Bool("list-fails", false, "include the stage and reason for each failure")
	timeout := flags.Duration("timeout", 20*time.Second, "per-fixture backend compilation and execution deadline")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	suites := selectedCategories(flags, *suite, *corpus)
	if flags.NArg() != 0 || len(suites) == 0 || *snapshot && (*check || *list || *corpus) {
		flags.Usage()
		return 2
	}
	score := func(target backend.Target) int {
		status := 0
		for _, category := range suites {
			var report fixture.Report
			var err error
			if target.Name == "js" {
				report, err = fixture.RunJavaScriptCategory(ctx, "testdata/fixtures", category, fixtureconfig.DefaultJSProfile, *timeout)
			} else {
				report, err = fixture.RunCategory(ctx, "testdata/fixtures", category, target, *timeout)
			}
			if err != nil {
				return fail(diagnostics, 2, err)
			}
			status = max(status, writeReport(out, diagnostics, report, *list, *snapshot, *check))
			if status == 2 {
				return status
			}
		}
		return status
	}
	status := withTarget(ctx, *name, diagnostics, score)
	if *check && *name == "bytecode" && status != 2 {
		status = max(status, score(bytecode.ReloadTarget()))
	}
	return status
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
	passed := len(r.Passed) + len(r.Diagnostics)
	fmt.Fprintf(w, "%s/%s   Total %d   Pass %d   Fail %d   Skip %d   %s\n", r.Target, r.Category, r.Scored()+len(r.Skipped), passed, len(r.Failed), len(r.Skipped), fixtureconfig.FormatPassRate(passed, r.Scored()))
	fmt.Fprintf(w, "Passing executions %d   Matching compiler diagnostics %d\n", len(r.Passed), len(r.Diagnostics))
	if list {
		for _, failure := range r.Failed {
			fmt.Fprintf(w, "%s/%s [%s] %s\n", r.Category, failure.Name, failure.Stage, failure.Detail)
		}
	}
	return w.String()
}
