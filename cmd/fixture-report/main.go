// Command fixture-report prints an honest DWScript fixture compatibility report.
//
// It runs each runner-selected source through the built dwscript CLI and compares the
// normalized output to the sibling .txt, or silence when the shared category policy
// permits a missing expectation. It prints a per-category pass/fail table and a
// total. This is the *ground-truth* compatibility metric for the port: unlike the in-repo
// Go test harness (internal/interp.TestDWScriptFixtures), it exercises the real CLI
// end to end. Both runners discover the same categories and share the scoring policy.
//
// Usage:
//
//	go run ./cmd/fixture-report [--category NAME] [--list-fails] [--classify] [--in-scope]
//	                            [--shape-top N] [--shape-fixtures]
//	                            [--timeout SECS] [--cli PATH] [--build=false] [--allow-stale]
//
// --classify diffs every failing fixture against its expectation and reports how far
// each one is from passing, what kind of line differs, and which message shapes recur
// across the suite — the measurement baselines.json cannot make, because it holds
// pass-count floors and so cannot see a fixture swap one wrong line for another.
// --in-scope drops the host-library categories excluded from the compatibility target
// (docs/decisions/v1-compatibility-target.md).
// --shape-top caps each shape table (0 prints every shape) and --shape-fixtures names
// the fixtures each shape blocks: together they print the whole message-shape worklist
// rather than the ranked head of it.
//
// The CLI is run in harness mode with the same per-category hint level as
// TestDWScriptFixtures: `run --dwscript-compatibility --diagnostics=plain --test-envelope --hints LEVEL` for
// execution suites (runtime errors and hints inside the "Errors >>>>" envelope) and
// `run --diagnostics=plain --compile-only --hints LEVEL` for the *Fail error-detection
// suites (the compiler's message list, nothing executed), so both runners score on the
// same terms as DWScript's own test runner.
//
// By default the CLI binary is rebuilt before the run. With --build=false the binary must
// be newer than every tracked Go source file, or the report refuses to run (a stale binary
// silently produces wrong numbers); --allow-stale overrides that check.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/pkg/ident"
)

const fixturesBase = "testdata/fixtures"

// timeoutSentinel stands in for the output of a fixture that never terminated.
const timeoutSentinel = "__TIMEOUT__"

// fixtureTimeZone is the IANA zone every fixture is scored under. Several
// FunctionsTime fixtures are inherited verbatim from DWScript's own suite and
// were written on a Central European machine: they hard-code the CET/CEST
// offsets (incmonth, local_utc_unix) or refuse to run at all when the local
// zone is UTC (encode, utc, which print "cannot perform test for GMT+0").
// Leaving them on the host's zone would make the pass count depend on where
// the suite runs, so the harness fixes the zone instead. Keep in sync with the
// constant of the same name in internal/interp/fixture_test.go.
const fixtureTimeZone = "Europe/Berlin"

// outOfScopeCategories are the host-library suites excluded from the compatibility
// target (docs/decisions/v1-compatibility-target.md), per docs/decisions/out-of-scope.md: they bind Windows COM, a database, a
// filesystem, a GUI or Delphi RTTI, none of which a portable scripting engine
// provides. They are counted in the headline pass rate — the honest denominator
// includes everything upstream ships — but they are noise in any measurement meant
// to direct work, which is what --in-scope is for. Keep in sync with
// docs/decisions/out-of-scope.md.
var outOfScopeCategories = map[string]bool{
	"BigInteger": true, "COMConnector": true, "COMConnectorFailure": true,
	"ClassesLib": true, "CryptoLib": true, "DOMParser": true, "DataBaseLib": true,
	"DelegateLib": true, "FunctionsFile": true, "FunctionsMath3D": true,
	"FunctionsMathComplex": true, "FunctionsRTTI": true, "GraphicsLib": true,
	"IniFileLib": true, "Linq": true, "LinqJSON": true, "SystemInfoLib": true,
	"TabularLib": true, "TimeSeriesLib": true, "WebLib": true,
}

// isErrorCategory mirrors internal/interp/fixture_test.go: error-detection suites are
// compiled only and compared against the compiler's message list, like DWScript's
// CompilationFailure runner.
func isErrorCategory(category string) bool {
	return category == "FailureScripts" || category == "COMConnectorFailure" ||
		ident.HasSuffix(category, "Fail")
}

// hintsLevelFor returns the --hints level the CLI must run a category at.
func hintsLevelFor(category string) string {
	switch fixtureconfig.HintsLevel(category) {
	case semantic.HintsLevelDisabled:
		return "off"
	case semantic.HintsLevelNormal:
		return "normal"
	case semantic.HintsLevelStrict:
		return "strict"
	default:
		return "pedantic"
	}
}

// buildCLI rebuilds the dwscript binary at path from the current sources.
func buildCLI(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	cmd := exec.Command("go", "build", "-o", path, "./cmd/dwscript")
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	return cmd.Run()
}

// trackedGoSources lists the Go sources the dwscript binary depends on: git-tracked
// non-test *.go outside this tool's own directory, plus go.mod and go.sum. Without git it
// falls back to walking cmd/, internal/ and pkg/.
func trackedGoSources() []string {
	var files []string
	keep := func(f string) bool {
		return strings.HasSuffix(f, ".go") && !strings.HasSuffix(f, "_test.go") &&
			!strings.HasPrefix(filepath.ToSlash(f), "cmd/fixture-report/")
	}
	out, err := exec.Command("git", "ls-files", "-z", "--", "*.go").Output()
	if err == nil {
		for _, f := range strings.Split(strings.TrimRight(string(out), "\x00"), "\x00") {
			if keep(f) {
				files = append(files, f)
			}
		}
		return append(files, "go.mod", "go.sum")
	}
	for _, root := range []string{"cmd", "internal", "pkg"} {
		walkErr := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && keep(path) {
				files = append(files, path)
			}
			return nil
		})
		if walkErr != nil {
			fmt.Fprintf(os.Stderr, "warning: cannot walk %s: %v\n", root, walkErr)
		}
	}
	return append(files, "go.mod", "go.sum")
}

// binaryIsStale reports whether the binary at bin may not reflect sources, returning the
// path that proves it. A source is newer than the binary, or a listed source no longer
// exists (git still lists a file deleted from the working tree), or the directory holding
// a source is newer than the binary, which is how a file removed with `git rm` (and thus
// absent from the list) is detected: deleting an entry updates its directory's mtime.
func binaryIsStale(bin string, sources []string) (stale bool, newest string, err error) {
	info, err := os.Stat(bin)
	if err != nil {
		return false, "", err
	}
	binTime := info.ModTime()
	var newestTime time.Time
	consider := func(path string, modTime time.Time) {
		if modTime.After(binTime) && modTime.After(newestTime) {
			newestTime = modTime
			newest = path
		}
	}
	dirs := map[string]bool{}
	for _, src := range sources {
		// The repository root only contributes go.mod/go.sum; its mtime changes with
		// every scratch file created there, so it is not watched for deletions.
		if dir := filepath.Dir(src); dir != "." {
			dirs[dir] = true
		}
		si, err := os.Stat(src)
		if err != nil {
			return true, src + " (deleted)", nil
		}
		consider(src, si.ModTime())
	}
	for dir := range dirs {
		if di, err := os.Stat(dir); err == nil {
			consider(dir+string(filepath.Separator), di.ModTime())
		}
	}
	return newest != "", newest, nil
}

// normalize mirrors scripts' normalization: CRLF→LF, right-trim each line, strip the whole.
func normalize(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	for i, ln := range lines {
		lines[i] = strings.TrimRight(ln, " \t")
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// runOne executes the CLI on a single fixture in harness mode, returning combined
// stdout+stderr (or a sentinel on timeout).
func runOne(cli, category, pasFile string, timeout time.Duration) string {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	args := fixtureArgs(category, pasFile)
	cmd := exec.CommandContext(ctx, cli, args...)
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "TZ="+fixtureTimeZone)
	out, err := cmd.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		return timeoutSentinel
	}
	// A non-zero exit (script emitted errors) is expected and its output is what we compare.
	// Only a failure to launch the CLI (missing binary, etc.) is surfaced distinctly.
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		return "__CLI_ERROR__: " + err.Error()
	}
	if exitErr != nil {
		return fixtureconfig.CompileFailureOutput(category, string(out))
	}
	return string(out)
}

func fixtureArgs(category, pasFile string) []string {
	mode := "--test-envelope"
	if isErrorCategory(category) {
		mode = "--compile-only"
	}
	args := []string{"run", "--dwscript-compatibility", "--diagnostics=plain", mode, "--hints", hintsLevelFor(category),
		"--include-dir", fixtureconfig.IncludeDir(category, pasFile),
		fmt.Sprintf("--symbol-dictionary-diagnostics=%t", fixtureconfig.SymbolDictionaryDiagnostics(category))}
	for _, name := range fixtureconfig.InitialDefines(category) {
		args = append(args, "--define", name)
	}
	if category == "Memory" {
		args = append(args, "--memory-test-host")
	}
	if fixtureconfig.UsesScriptClock(category, pasFile) {
		args = append(args, "--test-clock")
	}
	return append(args, pasFile)
}

// categoryStat accumulates per-category counts.
type categoryStat struct {
	total int
	pass  int
	fail  int
	noExp int
}

// workItem is one fixture to evaluate.
type workItem struct {
	category string
	pasFile  string
	txtFile  string
}

// result is the verdict for one work item. class is populated only for failures,
// and only when classification was asked for.
type result struct {
	category string
	name     string
	pass     bool
	fail     bool
	noExp    bool
	class    *classification
}

func main() {
	os.Exit(run())
}

func run() int {
	category := flag.String("category", "", "only run this category")
	listFails := flag.Bool("list-fails", false, "print failing fixture names")
	classifyFails := flag.Bool("classify", false, "classify each failure by distance, kind and message shape")
	inScope := flag.Bool("in-scope", false, "skip the host-library categories excluded from the compatibility target")
	shapeTop := flag.Int("shape-top", shapeTopNDefault, "with --classify, how many message shapes to rank (0 = all of them)")
	shapeFixtures := flag.Bool("shape-fixtures", false, "with --classify, name the fixtures each message shape blocks")
	timeoutSecs := flag.Int("timeout", 20, "per-fixture timeout in seconds")
	cli := flag.String("cli", "./bin/dwscript", "path to the dwscript CLI binary")
	build := flag.Bool("build", true, "rebuild the CLI binary from the current sources before running")
	allowStale := flag.Bool("allow-stale", false, "with --build=false, run even if the binary is older than the Go sources")
	flag.Parse()

	if *build {
		if err := buildCLI(*cli); err != nil {
			fmt.Fprintf(os.Stderr, "error: building %s failed: %v\n", *cli, err)
			return 2
		}
		fmt.Fprintf(os.Stderr, "built %s\n", *cli)
	} else {
		stale, newest, err := binaryIsStale(*cli, trackedGoSources())
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %s not found. Build it: just build (or drop --build=false)\n", *cli)
			return 2
		}
		if stale && !*allowStale {
			fmt.Fprintf(os.Stderr, "error: %s is stale (newer: %s); rebuild it (just build) or pass --allow-stale\n", *cli, newest)
			return 2
		}
	}

	items, err := collectItems(*category, *inScope)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 2
	}

	results := evaluate(*cli, items, time.Duration(*timeoutSecs)*time.Second, *classifyFails)

	// Aggregate per category, preserving a stable (sorted) category order.
	stats := map[string]*categoryStat{}
	var order []string
	var fails []string
	var failed []result
	for _, r := range results {
		st := stats[r.category]
		if st == nil {
			st = &categoryStat{}
			stats[r.category] = st
			order = append(order, r.category)
		}
		st.total++
		switch {
		case r.noExp:
			st.noExp++
		case r.pass:
			st.pass++
		default:
			st.fail++
			fails = append(fails, r.category+"/"+r.name)
			failed = append(failed, r)
		}
	}
	sort.Strings(order)
	sort.Strings(fails)

	printReport(order, stats)

	if *listFails {
		fmt.Println("\nFailing fixtures:")
		for _, name := range fails {
			fmt.Printf("  %s\n", name)
		}
	}

	if *classifyFails {
		printClassification(failed, *listFails, *shapeTop, *shapeFixtures)
	}
	return 0
}

// collectItems builds the work list; the shared scoring policy decides which
// missing expectations are scored as silence and which remain unscored.
func collectItems(only string, inScope bool) ([]workItem, error) {
	entries, err := os.ReadDir(fixturesBase)
	if err != nil {
		return nil, err
	}

	var items []workItem
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		cat := entry.Name()
		if only != "" && cat != only {
			continue
		}
		// An explicitly named category is always run, even an out-of-scope one:
		// --category says what to measure, --in-scope only filters a whole-tree run.
		if inScope && only == "" && outOfScopeCategories[cat] {
			continue
		}
		pasFiles, err := filepath.Glob(filepath.Join(fixturesBase, cat, "*"+fixtureconfig.SourceExtension(cat)))
		if err != nil {
			return nil, err
		}
		sort.Strings(pasFiles)
		for _, pf := range pasFiles {
			items = append(items, workItem{
				category: cat,
				pasFile:  pf,
				txtFile:  strings.TrimSuffix(pf, filepath.Ext(pf)) + ".txt",
			})
		}
	}
	return items, nil
}

// evaluate runs the work list through a bounded worker pool and returns one result each,
// in input order (results[i] corresponds to items[i]).
func evaluate(cli string, items []workItem, timeout time.Duration, classifyFails bool) []result {
	workers := runtime.NumCPU()
	if workers > 8 {
		workers = 8
	}
	if workers < 1 {
		workers = 1
	}
	if workers > len(items) {
		workers = len(items)
	}

	type job struct {
		item workItem
		idx  int
	}
	jobs := make(chan job)
	results := make([]result, len(items))
	var wg sync.WaitGroup

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				results[j.idx] = evaluateOne(cli, j.item, timeout, classifyFails)
			}
		}()
	}
	for i, it := range items {
		jobs <- job{idx: i, item: it}
	}
	close(jobs)
	wg.Wait()
	return results
}

// evaluateOne scores a single fixture.
func evaluateOne(cli string, it workItem, timeout time.Duration, classifyFails bool) result {
	name := strings.TrimSuffix(filepath.Base(it.pasFile), filepath.Ext(it.pasFile))
	expContent, scored, err := fixtureconfig.ReadExpected(it.category, it.txtFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: %s: cannot decode expected output: %v\n", it.txtFile, err)
		return result{category: it.category, name: name, fail: true}
	}
	if !scored {
		return result{category: it.category, name: name, noExp: true}
	}
	expected := normalize(expContent)
	got := normalize(runOne(cli, it.category, it.pasFile, timeout))
	if got == expected {
		return result{category: it.category, name: name, pass: true}
	}
	res := result{category: it.category, name: name, fail: true}
	if classifyFails {
		// The normalized output, the same text the pass/fail verdict was made on:
		// anything else would diff a trailing newline the comparison never saw. The
		// timeout sentinel and a panic's stack both survive normalization, so
		// classify can still recognise them.
		c := classify(expected, got)
		c.fixture = it.category + "/" + name
		res.class = &c
	}
	return res
}

// printReport writes the per-category table and the total row.
func printReport(order []string, stats map[string]*categoryStat) {
	fmt.Printf("%-26s%5s%6s%6s%6s%7s\n", "Category", "Tot", "Pass", "Fail", "Skip", "Pass%")
	var tPass, tFail, tNoExp, tTot int
	for _, cat := range order {
		st := stats[cat]
		pct := fixtureconfig.FormatPassRate(st.pass, st.pass+st.fail)
		fmt.Printf("%-26s%5d%6d%6d%6d%7s\n", cat, st.total, st.pass, st.fail, st.noExp, pct)
		tPass += st.pass
		tFail += st.fail
		tNoExp += st.noExp
		tTot += st.total
	}
	total := fixtureconfig.FormatPassRate(tPass, tPass+tFail)
	fmt.Println(strings.Repeat("-", 56))
	fmt.Printf("%-26s%5d%6d%6d%6d%7s\n", "TOTAL", tTot, tPass, tFail, tNoExp, total)
}
