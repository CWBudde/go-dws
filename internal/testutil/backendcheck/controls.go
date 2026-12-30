// Package backendcheck checks compiler targets against the shared operation controls.
package backendcheck

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/lower"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
)

// CheckOperations checks the same fixed outcomes as the public API and CLI.
// expectedGaps maps operation names to the first known compile limitation,
// either "lower: <construct>" or "backend: <reason>". New, changed and stale
// entries fail the test. Host access is reported separately from compile gaps.
func CheckOperations(t *testing.T, target backend.Target, expectedGaps map[string]string) {
	t.Helper()
	checkCases(t, target, equivalence.Cases(), expectedGaps)
}

// CheckCases compiles every named case and checks both executions, with no gaps.
func CheckCases(t *testing.T, target backend.Target, cases []equivalence.Case) {
	t.Helper()
	checkCases(t, target, cases, nil)
}

func checkCases(t *testing.T, target backend.Target, cases []equivalence.Case, expectedGaps map[string]string) {
	t.Helper()
	remaining := maps.Clone(expectedGaps)
	for _, tc := range cases {
		want, listed := remaining[tc.Name]
		delete(remaining, tc.Name)
		t.Run(tc.Name, func(t *testing.T) {
			if listed && want == "" {
				t.Fatal("empty expected gap")
			}
			checkOperation(t, target, tc, want)
		})
	}
	for name := range remaining {
		t.Errorf("expected gap for unknown operation %q", name)
	}
}

func checkOperation(t *testing.T, target backend.Target, tc equivalence.Case, wantGap string) {
	t.Helper()
	if tc.Write != nil && !target.HostFiles {
		if wantGap != "" {
			t.Fatalf("unexpected gap %q for unavailable host facility", wantGap)
		}
		t.Skipf("%s: writable host filesystem unavailable", target.Name)
	}
	dir := t.TempDir()
	for name, source := range tc.Units {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	checkFile := seedWrite(t, dir, tc.Write, "compile", false)
	program, err := compileOperation(t, target, tc, dir)
	checkFile()
	if mismatch := checkGap(err, wantGap); mismatch != nil {
		t.Fatal(mismatch)
	}
	if err != nil {
		t.Skipf("%s: %s (%v)", target.Name, wantGap, err)
	}
	if program == nil { // Expected frontend rejection.
		return
	}
	for run := 1; run <= 2; run++ {
		checkFile := seedWrite(t, dir, tc.Write, fmt.Sprintf("run %d", run), true)
		got, err := program.Run(t.Context(), dir)
		checkFile()
		if err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		if got.Output != tc.Output {
			t.Errorf("run %d: output %q, want %q", run, got.Output, tc.Output)
		}
		checkFailure(t, run, got.Failure, tc.Failure)
	}
}

func compileOperation(t *testing.T, target backend.Target, tc equivalence.Case, dir string) (backend.Program, error) {
	t.Helper()
	result := frontend.CompileWithOptions(tc.Source, frontend.Options{
		Filename:        "main.dws",
		UnitSearchPaths: []string{dir},
		HintsLevel:      semantic.HintsLevelDisabled,
	})
	if want := tc.Failure; want != nil && want.Phase != equivalence.Runtime {
		var got []equivalence.Diagnostic
		for _, d := range result.Diagnostics {
			if d.Severity != frontend.SeverityError {
				continue
			}
			phase := string(d.Phase)
			if d.Phase == frontend.PhaseSemantic {
				phase = equivalence.TypeChecking
			}
			got = append(got, equivalence.Diagnostic{Phase: phase, Message: d.Message, Line: d.Line, Column: d.Column})
		}
		if !result.HasFatalDiagnostics() || len(got) != 1 || got[0] != *want {
			t.Fatalf("compile errors %+v, want one fatal error %+v", got, *want)
		}
		return nil, nil
	}
	if result.HasFatalDiagnostics() {
		t.Fatalf("unexpected frontend rejection: %v", result.Diagnostics)
	}
	module, err := lower.Lower(result)
	if err != nil {
		return nil, err
	}
	program, err := target.Compile(t.Context(), module, dir)
	if (program == nil) == (err == nil) {
		t.Fatalf("expected exactly one program or compile error, got %v, %v", program, err)
	}
	return program, err
}

func checkGap(err error, want string) error {
	var got string
	var gap *lower.UnsupportedError
	switch {
	case err == nil:
	case errors.As(err, &gap) && gap.Construct != "":
		got = "lower: " + gap.Construct
	case errors.Is(err, backend.ErrUnsupported):
		reason, ok := strings.CutPrefix(err.Error(), backend.ErrUnsupported.Error()+": ")
		if !ok || strings.TrimSpace(reason) == "" {
			return fmt.Errorf("missing backend gap reason: %w", err)
		}
		got = "backend: " + reason
	default:
		return fmt.Errorf("unexpected compile failure: %w", err)
	}
	if got != want {
		return fmt.Errorf("compile gap %q, want %q (error: %v)", got, want, err)
	}
	return nil
}

func checkFailure(t *testing.T, run int, got *backend.Failure, want *equivalence.Diagnostic) {
	t.Helper()
	if want == nil {
		if got != nil {
			t.Errorf("run %d: unexpected failure %+v", run, got)
		}
		return
	}
	if got == nil || got.Message != want.Message || got.Line != want.Line || got.Column != want.Column {
		t.Errorf("run %d: failure %+v, want %+v", run, got, *want)
	}
}

// Reseed before each step so a missed second write cannot pass on stale data.
func seedWrite(t *testing.T, dir string, write *equivalence.FileWrite, seed string, execute bool) func() {
	t.Helper()
	if write == nil {
		return func() {}
	}
	path := filepath.Join(dir, write.Name)
	if err := os.WriteFile(path, []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		want := seed
		if execute {
			want = write.Contents
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Errorf("%s: read %q, %v, want %q", seed, got, err, want)
		}
	}
}
