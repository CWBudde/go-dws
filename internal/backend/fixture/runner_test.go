package fixture

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/ir"
)

type runFunc func(context.Context, string) (backend.Result, error)

func (f runFunc) Run(ctx context.Context, dir string) (backend.Result, error) {
	return f(ctx, dir)
}

func fixtures(t *testing.T, suite string, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, suite), 0700); err != nil {
		t.Fatal(err)
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(root, suite, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestRunCategory(t *testing.T) {
	root := fixtures(t, "SimpleScripts", map[string]string{
		"a.pas": "PrintLn(42);", "a.txt": "wrong", "a.jstxt": "42\r\n",
		"b.pas": "", "c.pas": "var ext: Integer external;", "d.pas": "PrintLn(404);",
		"e.pas": "foo(", "f.pas": "PrintLn(77);", "f.txt": "77", "irrelevant.dws": "1@",
	})
	var dirs []string
	var calls int
	target := backend.Target{Name: "js", Compile: func(_ context.Context, m *ir.Module, dir string) (backend.Program, error) {
		if err := ir.Verify(m); err != nil {
			t.Fatal(err)
		}
		dirs = append(dirs, dir)
		dump := ir.Dump(m)
		if strings.Contains(dump, "const 404") {
			return nil, fmt.Errorf("%w: 404", backend.ErrUnsupported)
		}
		return runFunc(func(_ context.Context, wd string) (backend.Result, error) {
			if wd != dir {
				t.Fatalf("working directory %q != %q", wd, dir)
			}
			calls++
			if strings.Contains(dump, "const 42") {
				return backend.Result{Output: "42\n"}, nil
			}
			return backend.Result{}, nil
		}), nil
	}}
	got, err := RunCategory(t.Context(), root, "SimpleScripts", target, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 3 || len(dirs) != 4 || !slices.Equal(got.Passed, []string{"a.pas", "b.pas"}) || len(got.Failed) != 4 || got.Scored() != 6 {
		t.Fatalf("calls=%d dirs=%v result=%+v", calls, dirs, got)
	}
	for i, stage := range []string{"lower", "backend", "frontend", "output"} {
		if got.Failed[i].Stage != stage || got.Failed[i].Detail == "" {
			t.Errorf("failure %d: %+v", i, got.Failed[i])
		}
	}
	checkWorkDirs(t, dirs)
}

func checkWorkDirs(t *testing.T, dirs []string) {
	t.Helper()
	for i, dir := range dirs {
		if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) || slices.Contains(dirs[:i], dir) {
			t.Fatalf("leaked or reused %q", dir)
		}
	}
}

func TestDiagnosticOutput(t *testing.T) {
	r := backend.Result{Output: "partial\x00", Failure: &backend.Failure{Message: "Division by zero", Line: 2, Column: 5}}
	if got := output([]string{"Hint: example"}, r); got != "Errors >>>>\nHint: example\nRuntime Error: Division by zero [line: 2, column: 5]\nResult >>>>\npartial\x00" {
		t.Errorf("wrong output %q", got)
	}
}

func TestNoBackendOnDiagnosticsOrSkip(t *testing.T) {
	root := fixtures(t, "BuildScripts", map[string]string{
		"bad.dws": "PrintLn(bad);", "bad.txt": "Errors >>>>\nSyntax Error: Unknown name \"bad\" [line: 1, column: 9]",
		"skip.dws": "PrintLn(42);", "unit.pas": "PrintLn(1);",
	})
	stub := backend.Target{Name: "ir", Compile: func(context.Context, *ir.Module, string) (backend.Program, error) {
		t.Fatal("unexpected compilation")
		return nil, nil
	}}
	got, err := RunCategory(t.Context(), root, "BuildScripts", stub, time.Second)
	if err != nil || !slices.Equal(got.Skipped, []string{"skip.dws"}) || !slices.Equal(got.Diagnostics, []string{"bad.dws"}) || len(got.Passed) != 0 || got.Scored() != 1 {
		t.Errorf("result=%+v err=%v", got, err)
	}
}

func TestBackendErrorsNeverPassAsSilence(t *testing.T) {
	root := fixtures(t, "SimpleScripts", map[string]string{"empty.pas": ""})
	for _, mode := range []string{"compile", "run", "cancel", "deadline", "nil"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			target := backend.Target{Name: "test", Compile: func(context.Context, *ir.Module, string) (backend.Program, error) {
				if mode == "compile" {
					return nil, errors.New("tool missing")
				}
				if mode == "nil" {
					return nil, nil
				}
				return runFunc(func(ctx context.Context, _ string) (backend.Result, error) {
					switch mode {
					case "deadline":
						<-ctx.Done()
					case "cancel":
						cancel()
					default:
						return backend.Result{}, errors.New("tool crashed")
					}
					return backend.Result{}, nil
				}), nil
			}}
			if _, err := RunCategory(ctx, root, "SimpleScripts", target, 100*time.Millisecond); err == nil {
				t.Error("expected infrastructure failure")
			}
		})
	}
}

func TestCategorySelection(t *testing.T) {
	root := fixtures(t, "Empty", nil)
	stub := backend.Target{Name: "ir", Compile: func(context.Context, *ir.Module, string) (backend.Program, error) { return nil, nil }}
	for _, name := range []string{"", "..", ".", "../SimpleScripts", "Empty", "Unknown", "FailureScripts"} {
		if _, err := RunCategory(t.Context(), root, name, stub, time.Second); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
}

func TestMatchingFrontendDiagnostic(t *testing.T) {
	root := fixtures(t, "SimpleScripts", map[string]string{
		"bad.pas": "PrintLn(bad);",
		"bad.txt": "Syntax Error: Unknown name \"bad\" [line: 1, column: 9]",
	})
	stub := backend.Target{Name: "ir", Compile: func(context.Context, *ir.Module, string) (backend.Program, error) {
		t.Fatal("executed invalid source")
		return nil, nil
	}}
	got, err := RunCategory(t.Context(), root, "SimpleScripts", stub, time.Second)
	if err != nil || len(got.Passed) != 0 || !slices.Equal(got.Diagnostics, []string{"bad.pas"}) {
		t.Fatalf("got %+v, %v", got, err)
	}
}
