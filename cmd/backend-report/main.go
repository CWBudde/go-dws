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
	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/internal/testutil/irexec"
	"github.com/cwbudde/go-dws/internal/testutil/jsexec"
	"github.com/cwbudde/go-dws/internal/testutil/wasmexec"
)

// Registration also enables the shared operation controls in main_test.go.
func targets() []backend.Target {
	return []backend.Target{irexec.Target(), jsexec.Target(), wasmexec.Target()}
}

// Same order and folder set as UJSCodeGenTests.SetUp. Other backends
// can measure the same folders against their own output expectations.
var codegenCorpus = []string{
	"Algorithms", "SimpleScripts", "ArrayPass", "AssociativePass", "BuildScripts",
	"InterfacesPass", "InnerClassesPass", "OverloadsPass", "HelpersPass", "LambdaPass",
	"PropertyExpressionsPass", "SetOfPass", "FunctionsMath", "FunctionsString",
	"FunctionsTime", "FunctionsVariant",
}

func main() { os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr)) }

func run(ctx context.Context, args []string, out, diagnostics io.Writer) int {
	flags := flag.NewFlagSet("backend-report", flag.ContinueOnError)
	flags.SetOutput(diagnostics)
	name := flags.String("target", "ir", "backend to execute (ir, js or wasm)")
	suite := flags.String("category", "SimpleScripts", "execution suite directory name")
	corpus := flags.Bool("corpus", false, "score all upstream code generation folders in order (ir or js)")
	check := flags.Bool("check", false, "require the recorded per-target passes and scored population (ir or js)")
	snapshot := flags.Bool("print-floor", false, "print candidate floor JSON instead of the report")
	list := flags.Bool("list-fails", false, "include the stage and reason for each failure")
	timeout := flags.Duration("timeout", 20*time.Second, "per-fixture backend compilation and execution deadline")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	suites := selectedCategories(flags, *name, *suite, *corpus, *check)
	if flags.NArg() != 0 || len(suites) == 0 || *snapshot && (*check || *list || *corpus) {
		flags.Usage()
		return 2
	}
	for _, target := range targets() {
		if target.Name != *name {
			continue
		}
		status := 0
		for _, category := range suites {
			report, err := fixture.RunCategory(ctx, "testdata/fixtures", category, target, *timeout)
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
	return fail(diagnostics, 2, fmt.Errorf("unknown backend %q", *name))
}

func selectedCategories(flags *flag.FlagSet, target, suite string, corpus, check bool) []string {
	if target == "wasm" && (corpus || check) {
		return nil
	}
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
	path := filepath.Join("testdata", "backend", r.Target, r.Category+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		return fail(diagnostics, 2, err)
	}
	if err := r.CheckFloor(bytes.NewReader(data)); err != nil {
		return fail(diagnostics, 1, fmt.Errorf("%s: %w", path, err))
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
