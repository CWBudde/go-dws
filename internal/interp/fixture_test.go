package interp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/encoding"
	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Paths (relative to this package directory) used by the fixture harness.
const (
	fixturesRoot        = "../../testdata/fixtures"
	fixtureBaselinePath = fixturesRoot + "/baselines.json"
	fixturePassesPath   = fixturesRoot + "/interpreter-passes.json"
	fixtureSourcesPath  = fixturesRoot + "/interpreter-sources.json"
	fixtureStatusPath   = fixturesRoot + "/TEST_STATUS.md"
	// Set FIXTURE_UPDATE_BASELINE=1 to refresh the interpreter baselines
	// and TEST_STATUS.md from the current run instead of gating against them.
	fixtureUpdateEnv = "FIXTURE_UPDATE_BASELINE"
	// fixtureWorkerEnv marks a re-executed test binary as a fixture worker (see
	// TestFixtureWorkerMain). It is an implementation detail of the sandboxing scheme.
	fixtureWorkerEnv = "DWS_FIXTURE_WORKER"
	// Set FIXTURE_LIST_FAILS=1 to log every failing fixture name per category, e.g. to
	// diff the harness against `just fixture-report --list-fails`.
	fixtureListFailsEnv = "FIXTURE_LIST_FAILS"
	// fixtureRespSentinel prefixes worker responses on stdout so they can be told apart
	// from Go's own test-framework chatter.
	fixtureRespSentinel = "@@DWSFIXTURE@@ "
	// Per-fixture execution timeout: enough for compute-heavy fixtures in slower
	// environments while still catching infinite loops. Normal builds scale this
	// to 60s; race-detector builds scale it to 75s (see fixtureTimeoutScale).
	fixtureTimeout = 15 * time.Second * fixtureTimeoutScale
	// How long the parent waits for a worker response before assuming the fixture hung
	// and killing (then restarting) the worker.
	fixtureWorkerTimeout = fixtureTimeout + 3*time.Second
	// fixtureTimeZone is the IANA zone every fixture is executed under. Several
	// FunctionsTime fixtures are inherited verbatim from DWScript's own suite and
	// were written on a Central European machine: they hard-code the CET/CEST
	// offsets (incmonth, local_utc_unix) or refuse to run at all when the local
	// zone is UTC (encode, utc, which print "cannot perform test for GMT+0").
	// Leaving them on the host's zone would make the baseline depend on where the
	// suite runs, so the harness fixes the zone for every worker instead. Keep in
	// sync with the constant of the same name in cmd/fixture-report/main.go.
	fixtureTimeZone = "Europe/Berlin"
)

// TestDWScriptFixtures runs the DWScript test suite. Check category and source coverage,
// then enforce each category's pass-count floor and previously passing filenames.
// A new pass cannot offset a lost one. Gains alone are logged for the next update.
//
// Each fixture is executed inside a re-executed worker subprocess (see TestFixtureWorkerMain)
// so that a runaway loop or a pathological allocation is killed and isolated instead of
// OOM-ing or hanging the whole test binary.
//
// To refresh the baselines and TEST_STATUS.md after intentionally changing behavior:
//
//	FIXTURE_UPDATE_BASELINE=1 go test ./internal/interp -run TestDWScriptFixtures
//	# or: just fixture-update
//
// Individual categories can still be run with:
//
//	go test -v ./internal/interp -run TestDWScriptFixtures/CategoryName
func TestDWScriptFixtures(t *testing.T) {
	updateMode := os.Getenv(fixtureUpdateEnv) == "1"

	// Fail loudly rather than silently scoring the timezone-sensitive fixtures
	// against UTC when the host has no zone database installed.
	if _, err := time.LoadLocation(fixtureTimeZone); err != nil {
		t.Fatalf("Fixture time zone %q is unavailable (install tzdata): %v", fixtureTimeZone, err)
	}

	categories, err := discoverFixtureCategories(fixturesRoot)
	if err != nil {
		t.Fatalf("Failed to discover fixture categories: %v", err)
	}

	baselines := fixtureBaselines{
		counts:  loadFixtureBaseline[int](t, fixtureBaselinePath, updateMode),
		passes:  loadFixtureBaseline[[]string](t, fixturePassesPath, updateMode),
		sources: loadFixtureBaseline[[]string](t, fixtureSourcesPath, updateMode),
	}
	if !updateMode {
		baselines.gateUndiscovered(t, categories)
	}

	// Run every fixture across all categories through the worker pool, then tally per category.
	results := runFixturesInWorkers(t, buildFixtureWorkList(categories))

	outcomes := make([]categoryOutcome, 0, len(categories))
	totalPassed, totalFailed, totalSkipped, totalTests := 0, 0, 0, 0

	for _, category := range categories {
		category := category
		outcome := tallyCategory(category, results)

		totalPassed += outcome.passed
		totalFailed += outcome.failed
		totalSkipped += outcome.skipped
		totalTests += outcome.total
		outcomes = append(outcomes, outcome)

		t.Run(category.name, func(t *testing.T) {
			gateCategory(t, outcome, baselines, updateMode)
		})
	}

	t.Logf("Overall: %d passed, %d failed, %d skipped (out of %d total)",
		totalPassed, totalFailed, totalSkipped, totalTests)

	if updateMode {
		if err := writeFixtureBaselines(outcomes); err != nil {
			t.Fatalf("Failed to write interpreter baselines: %v", err)
		}
		if err := writeFixtureStatus(outcomes, totalPassed, totalFailed, totalSkipped, totalTests); err != nil {
			t.Fatalf("Failed to write %s: %v", fixtureStatusPath, err)
		}
		t.Logf("Updated %s, %s, %s and %s.", fixtureBaselinePath, fixturePassesPath, fixtureSourcesPath, fixtureStatusPath)
	}
}

// buildFixtureWorkList flattens every category's source files into a single ordered work list.
func buildFixtureWorkList(categories []fixtureCategory) []fixtureRequest {
	var items []fixtureRequest
	for _, category := range categories {
		hintsLevel := category.hintsLevel
		for _, pf := range category.sourceFiles {
			items = append(items, fixtureRequest{
				Source:       pf,
				ExpectErrors: category.expectErrors,
				Hints:        int(hintsLevel),
			})
		}
	}
	return items
}

// tallyCategory aggregates worker results for one category into a categoryOutcome.
func tallyCategory(category fixtureCategory, results map[string]fixtureResponse) categoryOutcome {
	outcome := categoryOutcome{category: category, passNames: make([]string, 0, len(category.sourceFiles))}
	for _, pf := range category.sourceFiles {
		outcome.total++
		switch testResult(results[pf].Result) {
		case testResultPassed:
			outcome.passNames = append(outcome.passNames, filepath.Base(pf))
		case testResultSkipped:
			outcome.skipped++
		default:
			outcome.failed++
			outcome.failNames = append(outcome.failNames, strings.TrimSuffix(filepath.Base(pf), filepath.Ext(pf)))
		}
	}
	outcome.passed = len(outcome.passNames)
	sort.Strings(outcome.passNames)
	return outcome
}

// fixtureNameChanges compares the sorted basenames in one category.
func fixtureNameChanges(expected, actual []string) (lost, gained []string) {
	if slices.Equal(actual, expected) {
		return nil, nil
	}

	missing := make(map[string]bool, len(expected))
	for _, name := range expected {
		missing[name] = true
	}
	for _, name := range actual {
		if missing[name] {
			delete(missing, name)
		} else {
			gained = append(gained, name)
		}
	}
	return slices.Sorted(maps.Keys(missing)), gained
}

// checkPasses compares exact source basenames within a category. Failed, skipped
// and renamed sources all lose their previously recorded pass.
func (o categoryOutcome) checkPasses(expected []string) error {
	lost, gained := fixtureNameChanges(expected, o.passNames)
	if len(lost) == 0 {
		return nil
	}
	message := fmt.Sprintf("lost passes %v", lost)
	if len(gained) > 0 {
		message += fmt.Sprintf(", new passes %v", gained)
	}
	return fmt.Errorf("REGRESSION in %s: %s", o.category.name, message)
}

type fixtureBaselines struct {
	counts  map[string]int
	passes  map[string][]string
	sources map[string][]string
}

// gateUndiscovered gives missing categories their own subtests so -run filters
// select them just as they would select a category that is still on disk.
func (b fixtureBaselines) gateUndiscovered(t *testing.T, categories []fixtureCategory) {
	t.Helper()
	missing := make(map[string]bool)
	for name := range b.counts {
		missing[name] = true
	}
	for name := range b.passes {
		missing[name] = true
	}
	for name := range b.sources {
		missing[name] = true
	}
	for _, category := range categories {
		delete(missing, category.name)
	}
	for _, name := range slices.Sorted(maps.Keys(missing)) {
		t.Run(name, func(t *testing.T) {
			if info, err := os.Stat(filepath.Join(fixturesRoot, name)); err == nil && info.IsDir() {
				t.Errorf("%s: no eligible sources (*%s). Restore them or run `just fixture-update` for an intentional removal.",
					name, fixtureconfig.SourceExtension(name))
				return
			}
			t.Errorf("missing category %s. Restore it or run `just fixture-update` for an intentional removal.", name)
		})
	}
}

// checkCoverage distinguishes a new suite from an incomplete registration.
// Only registered suites have a pass-count floor and identities to enforce.
func (b fixtureBaselines) checkCoverage(t *testing.T, category fixtureCategory) bool {
	t.Helper()
	name := category.name
	_, hasCount := b.counts[name]
	_, hasPasses := b.passes[name]
	sources, hasSources := b.sources[name]
	if !hasCount && !hasPasses && !hasSources {
		t.Errorf("new category %s. Run `just fixture-update` to record it.", name)
		return false
	}
	if !hasCount {
		t.Errorf("%s: missing baseline key in %s", name, filepath.Base(fixtureBaselinePath))
	}
	if !hasPasses {
		t.Errorf("%s: missing baseline key in %s", name, filepath.Base(fixturePassesPath))
	}
	if !hasSources {
		t.Errorf("%s: missing baseline key in %s", name, filepath.Base(fixtureSourcesPath))
	}
	if lost, _ := fixtureNameChanges(sources, category.sourceNames()); len(lost) > 0 {
		t.Errorf("%s: missing sources %v. Restore them or run `just fixture-update` for an intentional removal.", name, lost)
	}
	return hasCount && hasPasses
}

// gateCategory logs the category result and enforces interpreter baselines outside update mode.
func gateCategory(t *testing.T, outcome categoryOutcome, baselines fixtureBaselines, updateMode bool) {
	t.Helper()
	if os.Getenv(fixtureListFailsEnv) == "1" && len(outcome.failNames) > 0 {
		t.Logf("Failing in %s: %s", outcome.category.name, strings.Join(outcome.failNames, " "))
	}
	t.Logf("Category %s: %d passed, %d failed, %d skipped (%s)",
		outcome.category.name, outcome.passed, outcome.failed, outcome.skipped, outcome.category.description)

	if updateMode || !baselines.checkCoverage(t, outcome.category) {
		return
	}

	baseline := baselines.counts[outcome.category.name]
	expected := baselines.passes[outcome.category.name]
	identityErr := outcome.checkPasses(expected)
	if identityErr != nil {
		t.Error(identityErr)
	}
	switch {
	case outcome.passed < baseline:
		t.Errorf("REGRESSION in %s: %d fixtures pass but baseline is %d (%d newly broken). "+
			"Sample failures: %s\nIf this drop is intentional run `just fixture-update` to reset the baseline.",
			outcome.category.name, outcome.passed, baseline, baseline-outcome.passed,
			sampleFailures(outcome.failNames))
	case outcome.passed > baseline && identityErr == nil:
		t.Logf("IMPROVEMENT in %s: %d fixtures pass (baseline %d). "+
			"Run `just fixture-update` to raise the baseline and lock in the gain.",
			outcome.category.name, outcome.passed, baseline)
	}
}

// fixtureCategory describes one directory of fixtures under testdata/fixtures.
type fixtureCategory struct {
	name         string
	path         string
	description  string
	sourceFiles  []string
	hintsLevel   semantic.HintsLevel
	expectErrors bool
}

// sourceNames includes failed and skipped fixtures as well as passes.
func (c fixtureCategory) sourceNames() []string {
	names := make([]string, len(c.sourceFiles))
	for i, path := range c.sourceFiles {
		names[i] = filepath.Base(path)
	}
	slices.Sort(names)
	return names
}

// categoryOutcome captures the measured result of running a category.
type categoryOutcome struct {
	passNames []string
	failNames []string
	category  fixtureCategory
	total     int
	passed    int
	failed    int
	skipped   int
}

// categoryDescriptions provides human-readable descriptions for TEST_STATUS.md. Categories
// without an entry fall back to a generic label; the harness never depends on this map for
// behavior.
var categoryDescriptions = map[string]string{
	"SimpleScripts":    "Basic language features and scripts",
	"Algorithms":       "Algorithm implementations",
	"ArrayPass":        "Array operations and features",
	"AssociativePass":  "Associative arrays/maps",
	"SetOfPass":        "Set operations",
	"OverloadsPass":    "Function/method overloading",
	"GenericsPass":     "Generic types and methods",
	"HelpersPass":      "Type helpers",
	"LambdaPass":       "Lambda expressions",
	"InterfacesPass":   "Interface declarations and usage",
	"InnerClassesPass": "Nested class declarations",
	"FailureScripts":   "Compilation and runtime error detection",
}

// discoverFixtureCategories enumerates directories containing their runner's source files.
// expectErrors is inferred from the category name so error-detection suites are handled
// correctly without a hand-maintained allow-list.
func discoverFixtureCategories(root string) ([]fixtureCategory, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}

	var categories []fixtureCategory
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		dir := filepath.Join(root, name)

		files, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		ext := fixtureconfig.SourceExtension(name)
		var sourceFiles []string
		for _, file := range files {
			if !file.IsDir() && strings.HasSuffix(file.Name(), ext) {
				sourceFiles = append(sourceFiles, filepath.Join(dir, file.Name()))
			}
		}
		if len(sourceFiles) == 0 {
			continue
		}

		description := categoryDescriptions[name]
		if description == "" {
			description = name + " fixtures"
		}

		categories = append(categories, fixtureCategory{
			name:         name,
			path:         dir,
			description:  description,
			sourceFiles:  sourceFiles,
			expectErrors: isErrorCategory(name),
			hintsLevel:   fixtureconfig.HintsLevel(name),
		})
	}

	sort.Slice(categories, func(i, j int) bool { return categories[i].name < categories[j].name })
	return categories, nil
}

// isErrorCategory reports whether a category holds error-detection ("*Fail") fixtures whose
// expected output is a compiler/runtime diagnostic rather than program output.
func isErrorCategory(name string) bool {
	switch name {
	case "FailureScripts", "COMConnectorFailure":
		return true
	}
	return ident.HasSuffix(name, "Fail")
}

type testResult int

const (
	testResultPassed testResult = iota
	testResultFailed
	testResultSkipped
)

// fixtureRequest is one unit of work sent from the parent to a worker subprocess.
type fixtureRequest struct {
	Source       string `json:"source"`
	Hints        int    `json:"hints"`
	ExpectErrors bool   `json:"expect_errors"`
}

// fixtureResponse is a worker's verdict for a single fixture.
type fixtureResponse struct {
	Detail string `json:"detail"`
	Result int    `json:"result"`
}

// TestFixtureWorkerMain is the entry point for a re-executed worker subprocess. It is a
// no-op unless DWS_FIXTURE_WORKER=1 (set only by runFixturesInWorkers). The worker reads
// fixtureRequest JSON lines from stdin and writes fixtureResponse JSON lines (sentinel-
// prefixed) to stdout, running each fixture in-process. Because it is a separate process,
// the parent can kill it if a fixture hangs or blows up memory.
func TestFixtureWorkerMain(t *testing.T) {
	if os.Getenv(fixtureWorkerEnv) != "1" {
		t.Skip("not a fixture worker process")
	}

	reader := bufio.NewReader(os.Stdin)
	writer := bufio.NewWriter(os.Stdout)
	for {
		line, err := reader.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			var req fixtureRequest
			var resp fixtureResponse
			if jsonErr := json.Unmarshal(line, &req); jsonErr == nil {
				result, detail := runFixtureTest(req.Source, req.ExpectErrors, semantic.HintsLevel(req.Hints))
				resp = fixtureResponse{Result: int(result), Detail: detail}
			} else {
				// Emit an explicit failure instead of staying silent, so the parent fails
				// fast with a useful reason rather than waiting for the hang timeout.
				resp = fixtureResponse{Result: int(testResultFailed), Detail: "worker: malformed request JSON: " + jsonErr.Error()}
			}
			payload, _ := json.Marshal(resp)
			_, _ = writer.WriteString(fixtureRespSentinel)
			_, _ = writer.Write(payload)
			_ = writer.WriteByte('\n')
			_ = writer.Flush()
		}
		if err != nil {
			break
		}
	}
}

// runFixturesInWorkers runs every request through a pool of persistent worker subprocesses,
// each isolating fixtures so hangs/OOMs cannot take down the test binary. Results are keyed
// by fixture .pas path.
func runFixturesInWorkers(t *testing.T, items []fixtureRequest) map[string]fixtureResponse {
	numWorkers := runtime.NumCPU()
	if numWorkers > 8 {
		numWorkers = 8
	}
	if numWorkers < 1 {
		numWorkers = 1
	}
	if len(items) < numWorkers {
		numWorkers = len(items)
	}

	work := make(chan fixtureRequest)
	results := make(map[string]fixtureResponse, len(items))
	var mu sync.Mutex
	var wg sync.WaitGroup

	for i := 0; i < numWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := &fixtureWorker{}
			defer w.stop()
			for req := range work {
				resp := w.run(req)
				mu.Lock()
				results[req.Source] = resp
				mu.Unlock()
			}
		}()
	}

	for _, it := range items {
		work <- it
	}
	close(work)
	wg.Wait()

	// Any request without a recorded result (should not happen) counts as failed.
	for _, it := range items {
		if _, ok := results[it.Source]; !ok {
			results[it.Source] = fixtureResponse{Result: int(testResultFailed), Detail: "no worker result"}
		}
	}
	return results
}

// fixtureWorker owns a single re-executed worker subprocess and restarts it whenever a
// fixture hangs (timeout) or the process dies.
type fixtureWorker struct {
	cmd    *exec.Cmd
	stdin  *bufio.Writer
	stdinC interface{ Close() error }
	respCh chan []byte
	deadCh chan struct{}
}

// fixtureVerdict is the (result, detail) pair produced when scoring one fixture.
type fixtureVerdict struct {
	detail string
	result testResult
}

// start (re-)launches the worker subprocess.
func (w *fixtureWorker) start() error {
	cmd := exec.Command(os.Args[0], "-test.run=^TestFixtureWorkerMain$", "-test.timeout=0")
	cmd.Env = append(os.Environ(), fixtureWorkerEnv+"=1", "TZ="+fixtureTimeZone)
	// Surface worker stderr (panics, runtime diagnostics) to the parent so fixture
	// regressions stay debuggable. Only stdout carries the sentinel-prefixed protocol.
	cmd.Stderr = os.Stderr

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}

	w.cmd = cmd
	w.stdin = bufio.NewWriter(stdin)
	w.stdinC = stdin
	w.respCh = make(chan []byte, 1)
	w.deadCh = make(chan struct{})

	respCh, deadCh := w.respCh, w.deadCh
	go func() {
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, fixtureRespSentinel) {
				payload := []byte(strings.TrimPrefix(line, fixtureRespSentinel))
				select {
				case respCh <- payload:
				default:
				}
			}
		}
		close(deadCh)
	}()
	return nil
}

// stop terminates the worker subprocess.
func (w *fixtureWorker) stop() {
	if w.cmd == nil {
		return
	}
	if w.stdinC != nil {
		_ = w.stdinC.Close()
	}
	if w.cmd.Process != nil {
		_ = w.cmd.Process.Kill()
	}
	_ = w.cmd.Wait()
	w.cmd = nil
}

// run executes one fixture on the worker, transparently starting/restarting the subprocess.
// A hung fixture is reported as a timeout failure and the worker is recycled.
func (w *fixtureWorker) run(req fixtureRequest) fixtureResponse {
	if w.cmd == nil {
		if err := w.start(); err != nil {
			return fixtureResponse{Result: int(testResultFailed), Detail: "worker start failed: " + err.Error()}
		}
	}

	payload, _ := json.Marshal(req)
	payload = append(payload, '\n')
	if _, err := w.stdin.Write(payload); err != nil {
		w.stop()
		return fixtureResponse{Result: int(testResultFailed), Detail: "worker write failed: " + err.Error()}
	}
	if err := w.stdin.Flush(); err != nil {
		w.stop()
		return fixtureResponse{Result: int(testResultFailed), Detail: "worker flush failed: " + err.Error()}
	}

	select {
	case line := <-w.respCh:
		var resp fixtureResponse
		if err := json.Unmarshal(line, &resp); err != nil {
			w.stop()
			return fixtureResponse{Result: int(testResultFailed), Detail: "bad worker response: " + err.Error()}
		}
		return resp
	case <-w.deadCh:
		w.stop()
		return fixtureResponse{Result: int(testResultFailed), Detail: "worker crashed (likely out of memory)"}
	case <-time.After(fixtureWorkerTimeout):
		w.stop() // recycle: the fixture hung the whole process
		return fixtureResponse{Result: int(testResultFailed), Detail: "timed out after 5s (likely infinite loop)"}
	}
}

// fixtureHintsAndWarnings returns the non-error diagnostics DWScript's harness prints
// inside the "Errors >>>>" envelope; the CLI's --test-envelope uses the same source.
func fixtureHintsAndWarnings(compileResult *frontend.Result) []string {
	return compileResult.HintStrings()
}

// runFixtureTest runs a single fixture in-process and returns its result plus, on failure, a
// short human-readable detail string. It always runs inside a worker subprocess (see
// TestFixtureWorkerMain), so a panic is recovered here but a hang/OOM is handled by the
// parent killing the worker.
func runFixtureTest(pasFile string, expectErrors bool, hintsLevel semantic.HintsLevel) (result testResult, detail string) {
	// Convert a panic in the evaluator into a recorded failure instead of aborting the run.
	defer func() {
		if r := recover(); r != nil {
			result = testResultFailed
			detail = fmt.Sprintf("PANIC: %v\n%s", r, string(debug.Stack()))
		}
	}()

	// Read the source file with encoding detection.
	source, err := encoding.DecodeFile(pasFile)
	if err != nil {
		return testResultFailed, fmt.Sprintf("failed to read source: %v", err)
	}

	// The shared policy also scores missing expectations as silence for output suites.
	txtFile := strings.TrimSuffix(pasFile, filepath.Ext(pasFile)) + ".txt"
	category := filepath.Base(filepath.Dir(pasFile))
	expectedContent, scored, err := fixtureconfig.ReadExpected(category, txtFile)
	if err != nil {
		return testResultFailed, fmt.Sprintf("failed to read expected output: %v", err)
	}
	if !scored {
		return testResultSkipped, ""
	}

	opts := frontend.Options{
		Filename:                           pasFile,
		DWScriptCompatibility:              true,
		MainFileName:                       fixtureconfig.MainFileName(pasFile),
		AnonymousMain:                      expectErrors,
		IncludeDir:                         fixtureconfig.IncludeDir(category, pasFile),
		Defines:                            fixtureconfig.InitialDefines(category),
		HintsLevel:                         hintsLevel,
		DisableSymbolDictionaryDiagnostics: !fixtureconfig.SymbolDictionaryDiagnostics(category),
	}
	parse := frontend.ParseWithOptions
	if category == "Memory" {
		parse = fixtureconfig.ParseMemory
	}
	compileResult := frontend.AnalyzeParsed(parse(source, opts), source, opts)

	var v fixtureVerdict
	if expectErrors {
		v = scoreErrorFixture(compileResult, expectedContent)
	} else {
		v = scoreSuccessFixture(compileResult, expectedContent, pasFile)
	}
	return v.result, v.detail
}

// scoreErrorFixture scores an error-detection ("*Fail") fixture against its expected
// diagnostic output. Like DWScript's CompilationFailure runner, it only compiles: the
// expected file is the compiler's message list (hints included, no envelope), which is
// empty when the program compiles cleanly. Nothing is executed.
func scoreErrorFixture(compileResult *frontend.Result, expectedContent string) fixtureVerdict {
	actualErrors := strings.Join(compileResult.DiagnosticStrings(), "\n")
	if normalizeOutput(actualErrors) == normalizeOutput(expectedContent) {
		return fixtureVerdict{result: testResultPassed}
	}
	return fixtureVerdict{result: testResultFailed, detail: diffDetail(expectedContent, actualErrors)}
}

// scoreSuccessFixture scores a success fixture against its expected program output.
func scoreSuccessFixture(compileResult *frontend.Result, expectedContent, pasFile string) fixtureVerdict {
	if compileResult.HasFatalDiagnostics() || (compileResult.Analyzer != nil && !compileResult.SemanticSuccessful) {
		category := filepath.Base(filepath.Dir(pasFile))
		actual := fixtureconfig.CompileFailureOutput(category, strings.Join(compileResult.DiagnosticStrings(), "\n"))
		if category == "BuildScripts" && normalizeOutput(actual) == normalizeOutput(expectedContent) {
			return fixtureVerdict{result: testResultPassed}
		}
		return fixtureVerdict{result: testResultFailed, detail: "unexpected compile diagnostics:\n" + actual}
	}

	buf, value := evalFixture(compileResult, pasFile)
	if value != nil && value.Type() == "ERROR" {
		actualOutput := runtimeErrorOutput(compileResult, value, buf, expectedContent)
		if normalizeOutput(actualOutput) == normalizeOutput(expectedContent) {
			return fixtureVerdict{result: testResultPassed}
		}
		return fixtureVerdict{result: testResultFailed, detail: diffDetail(expectedContent, actualOutput)}
	}

	actualOutput := wrapHintsEnvelope(compileResult, buf.String())
	if normalizeOutput(actualOutput) != normalizeOutput(expectedContent) {
		return fixtureVerdict{result: testResultFailed, detail: diffDetail(expectedContent, actualOutput)}
	}
	return fixtureVerdict{result: testResultPassed}
}

// evalFixture compiles-then-evaluates a program in-process, returning the captured output
// buffer and the resulting value. The worker-subprocess timeout guards against hangs.
func evalFixture(compileResult *frontend.Result, pasFile string) (*bytes.Buffer, Value) {
	var buf bytes.Buffer
	interp := New(&buf)
	if filepath.Base(filepath.Dir(pasFile)) == "Memory" {
		var host fixtureconfig.MemoryHost
		if err := host.Bind(interp.RegisterObjectProcedure, interp.RetainObject); err != nil {
			return &buf, &ErrorValue{Message: err.Error()}
		}
		defer host.Close()
	}
	restoreClock, err := configureFixtureClock(interp, pasFile)
	if err != nil {
		return &buf, &ErrorValue{Message: err.Error()}
	}
	defer restoreClock()
	if compileResult.SemanticInfo != nil {
		interp.SetSemanticInfo(compileResult.SemanticInfo)
	}
	if registry := compileResult.UnitRegistry; registry != nil {
		registry = registry.CloneForExecution()
		interp.SetUnitRegistry(registry)
		order, err := registry.ComputeInitializationOrder()
		if err != nil {
			return &buf, &ErrorValue{Message: err.Error()}
		}
		for _, name := range order {
			unit, _ := registry.GetUnit(name)
			if err := interp.ImportUnitSymbols(unit); err != nil {
				return &buf, &ErrorValue{Message: err.Error()}
			}
		}
		if err := interp.InitializeUnits(); err != nil {
			return &buf, &ErrorValue{Message: err.Error()}
		}
	}
	value := interp.Eval(compileResult.Program)
	if err := interp.FinalizeUnits(); err != nil {
		return &buf, &ErrorValue{Message: err.Error()}
	}
	return &buf, value
}

// runtimeErrorOutput formats a runtime error, wrapping it in DWScript's Errors/Result
// envelope when the expected output uses one.
func runtimeErrorOutput(compileResult *frontend.Result, result Value, buf *bytes.Buffer, expectedContent string) string {
	formattedError := FormatRuntimeErrorValue(result)
	if !strings.Contains(expectedContent, "Errors >>>>") {
		return formattedError
	}
	var b strings.Builder
	b.WriteString("Errors >>>>\n")
	for _, hint := range fixtureHintsAndWarnings(compileResult) {
		b.WriteString(hint)
		b.WriteString("\n")
	}
	b.WriteString(formattedError)
	b.WriteString("\nResult >>>>\n")
	b.WriteString(buf.String())
	return b.String()
}

// wrapHintsEnvelope wraps program output in DWScript's Errors/Result envelope when the
// compilation produced hints or warnings.
func wrapHintsEnvelope(compileResult *frontend.Result, output string) string {
	hintsAndWarnings := fixtureHintsAndWarnings(compileResult)
	if len(hintsAndWarnings) == 0 {
		return output
	}
	var b strings.Builder
	b.WriteString("Errors >>>>\n")
	for _, hint := range hintsAndWarnings {
		b.WriteString(hint)
		b.WriteString("\n")
	}
	b.WriteString("Result >>>>\n")
	b.WriteString(output)
	return b.String()
}

// diffDetail renders a compact expected/actual mismatch message for logging.
func diffDetail(expected, actual string) string {
	return fmt.Sprintf("output mismatch\n--- expected ---\n%s\n--- actual ---\n%s", expected, actual)
}

// sampleFailures returns up to 20 failing fixture names for a regression message.
func sampleFailures(names []string) string {
	const max = 20
	if len(names) <= max {
		return strings.Join(names, ", ")
	}
	return strings.Join(names[:max], ", ") + fmt.Sprintf(", … (+%d more)", len(names)-max)
}

// loadFixtureBaseline reads per-category counts or filenames. A missing file is only
// tolerated in update mode (the very first run that creates it).
func loadFixtureBaseline[T any](t *testing.T, path string, updateMode bool) map[string]T {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			// Outside update mode a missing baseline would gate every category against
			// zero, silently turning the P0 regression gate into a no-op. Fail closed so
			// a packaging/rename mistake can't disable the gate; only the initial
			// update-mode run is allowed to proceed without it.
			if !updateMode {
				t.Fatalf("baseline file %s not found; the regression gate cannot run. "+
					"Run `just fixture-update` (FIXTURE_UPDATE_BASELINE=1) to create it.", path)
			}
			return map[string]T{}
		}
		t.Fatalf("Failed to read %s: %v", path, err)
	}

	baselines := map[string]T{}
	if err := json.Unmarshal(data, &baselines); err != nil {
		t.Fatalf("Failed to parse %s: %v", path, err)
	}
	return baselines
}

// writeFixtureBaselines records the counts and sorted source names from the same run.
func writeFixtureBaselines(outcomes []categoryOutcome) error {
	counts := make(map[string]int, len(outcomes))
	passes := make(map[string][]string, len(outcomes))
	sources := make(map[string][]string, len(outcomes))
	for _, o := range outcomes {
		counts[o.category.name] = o.passed
		passes[o.category.name] = o.passNames
		sources[o.category.name] = o.category.sourceNames()
	}
	if err := writeFixtureBaseline(fixtureBaselinePath, counts); err != nil {
		return err
	}
	if err := writeFixtureBaseline(fixturePassesPath, passes); err != nil {
		return err
	}
	return writeFixtureBaseline(fixtureSourcesPath, sources)
}

func writeFixtureBaseline(path string, values any) error {
	data, err := json.MarshalIndent(values, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

// writeFixtureStatus regenerates testdata/fixtures/TEST_STATUS.md from the current run.
func writeFixtureStatus(outcomes []categoryOutcome, totalPassed, totalFailed, totalSkipped, totalTests int) error {
	var b strings.Builder
	b.WriteString("# Test Status Tracking\n\n")
	b.WriteString("> **Generated file — do not edit by hand.**\n")
	b.WriteString("> Regenerate with `just fixture-update` " +
		"(`FIXTURE_UPDATE_BASELINE=1 go test ./internal/interp -run TestDWScriptFixtures`).\n\n")
	fmt.Fprintf(&b, "**Generated**: %s\n\n", time.Now().UTC().Format("2006-01-02"))

	scored := totalPassed + totalFailed
	pct := 0.0
	if scored > 0 {
		pct = 100 * float64(totalPassed) / float64(scored)
	}
	b.WriteString("## Overall\n\n")
	b.WriteString("| Metric | Value |\n|---|---|\n")
	fmt.Fprintf(&b, "| Categories | %d |\n", len(outcomes))
	fmt.Fprintf(&b, "| Fixtures (total) | %d |\n", totalTests)
	fmt.Fprintf(&b, "| Passed | %d |\n", totalPassed)
	fmt.Fprintf(&b, "| Failed | %d |\n", totalFailed)
	fmt.Fprintf(&b, "| Skipped (no applicable expectation) | %d |\n", totalSkipped)
	fmt.Fprintf(&b, "| **Scored pass rate** | **%.0f%%** (%d/%d) |\n\n", pct, totalPassed, scored)

	b.WriteString("## Per-category\n\n")
	b.WriteString("Pass% is over *scored* fixtures: a sibling `.txt`, or an empty expectation for output suites.\nSee [README.md](README.md#a-missing-txt-means-must-print-nothing-upstream) for exclusions.\n\n")
	b.WriteString("| Category | Total | Pass | Fail | Skip | Pass% |\n")
	b.WriteString("|---|---:|---:|---:|---:|---:|\n")
	for _, o := range outcomes {
		catScored := o.passed + o.failed
		catPct := 0.0
		if catScored > 0 {
			catPct = 100 * float64(o.passed) / float64(catScored)
		}
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %d | %.0f%% |\n",
			o.category.name, o.total, o.passed, o.failed, o.skipped, catPct)
	}

	return os.WriteFile(fixtureStatusPath, []byte(b.String()), 0o644)
}
