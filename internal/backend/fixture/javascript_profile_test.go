package fixture

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/internal/testutil/jsexec"
)

func TestJavaScriptCompilationOnly(t *testing.T) {
	root := fixtures(t, "Algorithms", map[string]string{
		"a.pas": "{$ifdef INLINE_MAGICS}Bad;{$endif} PrintLn(1);", "a.txt": "never compared",
		"b.pas": "PrintLn(bad);", "b.jstxt": "wrong",
		"b.optimized.jstxt": "Errors >>>>\r\nSyntax Error: Unknown name \"bad\" [line: 1, column: 9]\r\n",
		"c.pas":             "PrintLn(oops);", "c.txt": "mismatch",
		"d.pas": "async procedure Later; begin PrintLn('late'); end; Later;",
		"f.pas": "var ext: Integer external;",
		"e.pas": "while True do begin end;",
	})
	t.Setenv("PATH", t.TempDir())
	for _, profile := range []string{"CompilationNormal", "CompilationWithMapAndSymbols"} {
		r, err := RunJavaScriptCategory(t.Context(), root, "Algorithms", profile, 5*time.Second)
		if err != nil || r.Profile != profile || len(r.Passed) != 0 || !slices.Equal(r.Emitted, []string{"a.pas", "e.pas", "f.pas"}) ||
			!slices.Equal(r.Diagnostics, []string{"b.pas"}) || r.Scored() != 6 || len(r.Skipped) != 0 ||
			len(r.Failed) != 2 || r.Failed[0].Stage != "frontend" || r.Failed[1].Stage != "lower" {
			t.Fatalf("%s: report=%+v err=%v", profile, r, err)
		}
	}
}

func TestJavaScriptExecutionProfile(t *testing.T) {
	root := fixtures(t, "FunctionsMath", map[string]string{
		"a.pas": "{$ifndef INLINE_MAGICS}Bad;{$endif} PrintLn(1);", "a.jstxt": "wrong", "a.optimized.jstxt": "1\n",
		"b.pas": "PrintLn(bad);", "b.txt": "Errors >>>>\nSyntax Error: Unknown name \"bad\" [line: 1, column: 9]",
		"c.pas": "PrintLn('space ');", "c.txt": "space\n",
		"d.pas": "{$HINT 'before'} PrintLn('partial'); PrintLn(1 div 0);",
		"d.txt": "Errors >>>>\nHint: before [line: 1, column: 3]\nResult >>>>\nErrors >>>>\nRuntime Error: Division by zero\nResult >>>>\npartial\n",
		"e.pas": "",
	})
	const name = "ExecutionOptimizedWithInlineMagics"
	run := func() (Report, error) {
		return RunJavaScriptCategory(t.Context(), root, "FunctionsMath", name, 5*time.Second)
	}
	r, err := run()
	if err != nil || r.Profile != name || len(r.Emitted) != 0 || !slices.Equal(r.Passed, []string{"a.pas", "d.pas", "e.pas"}) ||
		!slices.Equal(r.Diagnostics, []string{"b.pas"}) || r.Scored() != 5 || len(r.Skipped) != 0 ||
		len(r.Failed) != 1 || r.Failed[0].Stage != "output" || r.Failed[0].Name != "c.pas" {
		t.Fatalf("report=%+v err=%v", r, err)
	}
	if _, err := RunJavaScriptCategory(t.Context(), root, "FunctionsMath", "invalid", time.Second); err == nil {
		t.Fatal("unknown profile selected the default")
	}
	t.Setenv("PATH", t.TempDir())
	if r, err = run(); err == nil || !strings.Contains(err.Error(), "Node.js") || r.Scored() != 0 {
		t.Fatalf("missing Node returned a report: %+v, %v", r, err)
	}
}

func TestJavaScriptIncompleteReport(t *testing.T) {
	for _, tc := range []struct {
		name, source, problem string
		timeout               time.Duration
	}{
		{"deadline", "while True do begin end;", "deadline exceeded", 300 * time.Millisecond},
		// One finite write lets Node drain its pipe even under load. A tight
		// loop of small writes can starve the event loop until the deadline.
		{"output limit", `asm Print("x".repeat(1048577)); end;`, "output limit", 10 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fixtures(t, "ArrayPass", map[string]string{"a.pas": "PrintLn(42);", "a.txt": "42", "b.pas": tc.source})
			got, err := RunJavaScriptCategory(t.Context(), root, "ArrayPass", "ExecutionNonOptimized", tc.timeout)
			if err == nil || !strings.Contains(err.Error(), tc.problem) || got.Scored() != 0 {
				t.Fatalf("accepted partial report: %+v, %v", got, err)
			}
		})
	}
	root := fixtures(t, "BuildScripts", map[string]string{"a.dws": "Bad;"})
	if err := os.Mkdir(filepath.Join(root, "BuildScripts", "a.optimized.jstxt"), 0700); err != nil {
		t.Fatal(err)
	}
	r, err := RunJavaScriptCategory(t.Context(), root, "BuildScripts", "CompilationNormal", time.Second)
	if err == nil || !strings.Contains(err.Error(), "a.optimized.jstxt") || r.Scored() != 0 {
		t.Fatalf("ignored unreadable expectation on frontend error: %+v, %v", r, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r, err = RunJavaScriptCategory(ctx, root, "BuildScripts", "CompilationNormal", time.Second); !errors.Is(err, context.Canceled) || r.Scored() != 0 {
		t.Fatalf("canceled report: %+v, %v", r, err)
	}
}

func TestJavaScriptExecutionRequiresRuntime(t *testing.T) {
	root := fixtures(t, "Algorithms", map[string]string{
		"bad.pas": "PrintLn(bad);", "bad.txt": "Errors >>>>\nSyntax Error: Unknown name \"bad\" [line: 1, column: 9]",
	})
	t.Setenv("PATH", t.TempDir())
	r, err := RunJavaScriptCategory(t.Context(), root, "Algorithms", "ExecutionNonOptimized", time.Second)
	if err == nil || !strings.Contains(err.Error(), "Node.js") || r.Scored() != 0 {
		t.Fatalf("diagnostic-only report ignored missing runtime: %+v, %v", r, err)
	}
}

func TestJavaScriptProductionRequiresRuntime(t *testing.T) {
	root := fixtures(t, "BuildScripts", map[string]string{
		"bad.dws": "PrintLn(bad);", "bad.txt": "Errors >>>>\nSyntax Error: Unknown name \"bad\" [line: 1, column: 9]\n",
	})
	p, ok := fixtureconfig.JavaScriptProfileByName("ExecutionOptimizedObfuscatedSmartLinked")
	if !ok {
		t.Fatal("missing optimized profile")
	}
	for _, tc := range []struct {
		name   string
		target backend.Target
	}{
		{"ordinary", jsexec.DWScriptTarget()},
		{"transformed", jsexec.DWScriptTargetFor(p)},
		{"codegen", jsexec.Target()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := func() (Report, error) {
				return RunCategory(t.Context(), root, "BuildScripts", tc.target, 5*time.Second)
			}
			if r, err := run(); err != nil || !slices.Equal(r.Diagnostics, []string{"bad.dws"}) {
				t.Fatalf("diagnostic control: %+v, %v", r, err)
			}
			t.Setenv("PATH", t.TempDir())
			if r, err := run(); err == nil || !strings.Contains(err.Error(), "Node.js") || r.Scored() != 0 {
				t.Fatalf("missing runtime returned a score: %+v, %v", r, err)
			}
		})
	}
}

func TestJavaScriptTransformRejection(t *testing.T) {
	root := fixtures(t, "SimpleScripts", map[string]string{
		"a.pas": "asm const = 1; end;",
		"b.pas": "PrintLn(42);", "b.txt": "42\n",
	})
	for _, name := range []string{"CompilationNormal", "ExecutionNonOptimized", "ExecutionOptimizedAndObfuscated"} {
		t.Run(name, func(t *testing.T) {
			r, err := RunJavaScriptCategory(t.Context(), root, "SimpleScripts", name, 10*time.Second)
			if err != nil || r.Matched() != 1 || len(r.Failed) != 1 || r.Failed[0].Name != "a.pas" || r.Failed[0].Stage != "backend" || !strings.Contains(r.Failed[0].Detail, "JavaScript") {
				t.Fatalf("transform rejection should identify the driver and preserve the control: %+v, %v", r, err)
			}
		})
	}
}
