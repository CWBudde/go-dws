package interp

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/encoding"
	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/pkg/printer"
	"github.com/cwbudde/go-dws/pkg/token"
)

// UAutoFormatTests.SetUp collects *.pas from these folders. Reuse the
// reviewed source inventory, independent of interpreter passes and scores.
var autoFormatFolders = []string{
	"SimpleScripts", "ArrayPass", "LambdaPass", "InterfacesPass",
	"OperatorOverloadPass", "OverloadsPass", "HelpersPass", "PropertyExpressionsPass",
	"SetOfPass", "AssociativePass", "GenericsPass", "InnerClassesPass", "Algorithms",
}

func autoFormatWork(t *testing.T) []fixtureRequest {
	t.Helper()
	// Fail before executing anything if the upstream runner's selection
	// changes. The worker paths only come from the reviewed folders below.
	runner, err := os.ReadFile(filepath.Join(fixturesRoot, "UAutoFormatTests.pas"))
	if err != nil {
		t.Fatal(err)
	}
	collect := regexp.MustCompile(`(?i)CollectFiles\(\s*basePath\s*\+\s*'([^']+)'\s*\+\s*PathDelim\s*,\s*cFilter\s*,\s*FTests\s*\)`)
	var folders []string
	for _, call := range collect.FindAllSubmatch(runner, -1) {
		folders = append(folders, string(call[1]))
	}
	if !slices.Equal(folders, autoFormatFolders) {
		t.Fatalf("UAutoFormatTests.SetUp selects %v, expected %v", folders, autoFormatFolders)
	}
	names := loadFixtureBaseline[[]string](t, fixtureSourcesPath, false)
	var items []fixtureRequest
	for _, folder := range autoFormatFolders {
		dir := filepath.Join(fixturesRoot, folder)
		files, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		var actual []string
		for _, file := range files {
			if file.Type().IsRegular() && strings.HasSuffix(file.Name(), ".pas") {
				actual = append(actual, file.Name())
			}
		}
		if len(actual) == 0 || !slices.Equal(names[folder], actual) {
			lost, gained := fixtureNameChanges(names[folder], actual)
			t.Fatalf("%s: expected %d names, found %d, missing %v, unexpected %v", folder, len(names[folder]), len(actual), lost, gained)
		}
		for _, file := range actual {
			items = append(items, fixtureRequest{Source: filepath.Join(dir, file), AutoFormat: true})
		}
	}
	if len(items) != 820 {
		t.Fatalf("expected 820 reviewed formatter inputs, found %d", len(items))
	}
	return items
}

func TestAutoFormatCorpus(t *testing.T) {
	if _, err := time.LoadLocation(fixtureconfig.TimeZone); err != nil {
		t.Fatal(err)
	}
	items := autoFormatWork(t)
	results := runFixturesInWorkers(t, items)
	// Each permitted refusal names the precise input and the reason. Fail if
	// it starts passing so the exception can be removed and the gain locked in.
	refusals := map[string]string{
		"SimpleScripts/include_expr.pas": "refused: cannot preserve expression include directive at 1:9",
	}
	passed, runtimeErrors := 0, 0
	for _, req := range items {
		name := filepath.Base(filepath.Dir(req.Source)) + "/" + filepath.Base(req.Source)
		got := results[req.Source]
		if want, ok := refusals[name]; ok {
			delete(refusals, name)
			if got.Result != int(testResultSkipped) || got.Detail != want {
				t.Errorf("%s: expected %q, got status %d, %q", name, want, got.Result, got.Detail)
			} else {
				t.Logf("%s: %s", name, got.Detail)
			}
			continue
		}
		if got.Result != int(testResultPassed) {
			t.Errorf("%s: %s", name, got.Detail)
			continue
		}
		passed++
		if got.Detail != "" {
			runtimeErrors++
		}
	}
	for name := range refusals {
		t.Errorf("missing refusal fixture %s", name)
	}
	t.Logf("%d folders, %d/%d stable and equivalent including %d runtime errors", len(autoFormatFolders), passed, len(items), runtimeErrors)
}

// Use the same decoded source, include policy, unit bindings, clock and
// script name for both runs. Only inventory fixtures reach the evaluator.
func runAutoFormatFixture(path string) (testResult, string) {
	source, err := encoding.DecodeFile(path)
	if err != nil {
		return testResultFailed, err.Error()
	}
	before := fixtureconfig.AnalyzeSource(path, source, false, semantic.HintsLevelStrict)
	if err := autoFormatCompileError(before); err != nil {
		return testResultFailed, "original failed to compile: " + err.Error()
	}
	opts := printer.UpstreamOptions()
	formatted, err := printer.FormatSource(source, opts)
	if err != nil {
		return testResultSkipped, "refused: " + err.Error()
	}
	again, err := printer.FormatSource(formatted, opts)
	if err != nil {
		return testResultFailed, "second pass refused: " + err.Error()
	}
	if again != formatted {
		return testResultFailed, "unstable: " + autoFormatDifference(formatted, again)
	}
	after := fixtureconfig.AnalyzeSource(path, formatted, false, semantic.HintsLevelStrict)
	if err := autoFormatCompileError(after); err != nil {
		return testResultFailed, "formatted failed to compile: " + err.Error()
	}
	if !slices.EqualFunc(before.Diagnostics, after.Diagnostics, sameAutoFormatDiagnostic) {
		return testResultFailed, fmt.Sprintf("compile diagnostics changed from %q to %q", before.DiagnosticStrings(), after.DiagnosticStrings())
	}
	a, b := autoFormatRun(path, before), autoFormatRun(path, after)
	if !autoFormatEqual(a.output, b.output, source, formatted) {
		return testResultFailed, "output: " + autoFormatDifference(a.output, b.output)
	}
	if !autoFormatEqual(a.failure, b.failure, source, formatted) {
		return testResultFailed, "error: " + autoFormatDifference(a.failure, b.failure)
	}
	return testResultPassed, a.failure
}

// Compare the structured diagnostics before the renderer adds coordinates.
func sameAutoFormatDiagnostic(a, b frontend.Diagnostic) bool {
	return a.Phase == b.Phase && a.Severity == b.Severity && a.Code == b.Code &&
		a.Message == b.Message && a.SourceFile() == b.SourceFile()
}

func autoFormatCompileError(r *frontend.Result) error {
	if r.HasFatalDiagnostics() || !r.SemanticSuccessful {
		return fmt.Errorf("diagnostics: %s", strings.Join(r.DiagnosticStrings(), "\n"))
	}
	return nil
}

type autoFormatExecution struct {
	output, failure string
}

func autoFormatRun(path string, r *frontend.Result) autoFormatExecution {
	buf, value := evalFixture(r, path)
	execution := autoFormatExecution{output: buf.String()}
	if value != nil && value.Type() == "ERROR" {
		execution.failure = FormatRuntimeErrorValue(value)
	}
	return execution
}

func autoFormatDifference(before, after string) string {
	i := 0
	for i < min(len(before), len(after)) && before[i] == after[i] {
		i++
	}
	excerpt := func(s string) string { return s[max(0, i-60):min(len(s), i+75)] }
	return fmt.Sprintf("byte %d, before %q, after %q", i, excerpt(before), excerpt(after))
}

func TestAutoFormatLocations(t *testing.T) {
	const original = "begin A;B end;"
	const formatted = "begin\n\tA;\n\tB\nend;\n"
	const before = "Failure [line: 1, column: 7]\nP [line: 1, column: 9]"
	const moved = "Failure [line: 2, column: 2]\nP [line: 3, column: 2]"
	for _, tt := range []struct {
		name, after string
		match       bool
	}{
		{"unchanged", before, true},
		{"corresponding tokens", moved, true},
		{"wrong token", "Failure [line: 3, column: 2]\nP [line: 2, column: 2]", false},
		{"invented point", "Failure [line: 5, column: 55]\nP [line: 3, column: 2]", false},
		{"changed error", "Failure 2 [line: 2, column: 2]\nP [line: 3, column: 2]", false},
		{"lost frame", "Failure [line: 2, column: 2]", false},
		{"changed newline", moved + "\n", false},
		{"malformed marker", "Failure [line: 2, column: x]\nP [line: 3, column: 2]", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if autoFormatEqual(before, tt.after, original, formatted) != tt.match {
				t.Errorf("unexpected comparison for %q", tt.after)
			}
		})
	}
}

var autoFormatLocation = regexp.MustCompile(`\[line: [1-9][0-9]*, column: [1-9][0-9]*\]`)

// UAutoFormatTests filters [line ...] in printed exceptions and stack frames.
// Only allow changed coordinates of corresponding token boundaries. Compare
// all other bytes, including whitespace and the number and order of frames.
func autoFormatEqual(before, after, source, formatted string) bool {
	if before == after {
		return true
	}
	if !slices.Equal(autoFormatLocation.Split(before, -1), autoFormatLocation.Split(after, -1)) {
		return false
	}
	old := autoFormatLocation.FindAllString(before, -1)
	current := autoFormatLocation.FindAllString(after, -1)
	moves := autoFormatMoves(source, formatted)
	for i, from := range old {
		if from != current[i] && !moves[[2]string{from, current[i]}] {
			return false
		}
	}
	return true
}

func autoFormatMoves(source, formatted string) map[[2]string]bool {
	location := func(p token.Position) string {
		return fmt.Sprintf("[line: %d, column: %d]", p.Line, p.Column)
	}
	a := lexer.New(source, lexer.WithRawComments())
	b := lexer.New(formatted, lexer.WithRawComments())
	moves := make(map[[2]string]bool)
	for {
		x, y := a.NextToken(), b.NextToken()
		if x.Type != y.Type {
			return nil
		}
		moves[[2]string{location(x.Pos), location(y.Pos)}] = true
		if x.Type == token.EOF {
			return moves
		}
		moves[[2]string{location(x.End()), location(y.End())}] = true
	}
}
