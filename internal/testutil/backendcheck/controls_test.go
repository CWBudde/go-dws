package backendcheck

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/lower"
	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
)

type testProgram func(context.Context, string) (backend.Result, error)

func (p testProgram) Run(ctx context.Context, dir string) (backend.Result, error) {
	return p(ctx, dir)
}

func TestOperation_CompileOnceAndReseedHostFile(t *testing.T) {
	// Simulate the write in the target so this exercises the host contract
	// independently of support for lowering SaveTextToFile.
	tc := equivalence.Case{
		Source:  "Print(3); var zero := 0; Print(1 div zero);",
		Output:  "3",
		Failure: &equivalence.Diagnostic{Phase: equivalence.Runtime, Message: "Division by zero", Line: 1, Column: 34},
		Write:   &equivalence.FileWrite{Name: "42", Contents: "ran"},
	}
	var compiles, runs int
	target := backend.Target{Name: "test", HostFiles: true}
	target.Compile = func(_ context.Context, module *ir.Module, dir string) (backend.Program, error) {
		compiles++
		if err := ir.Verify(module); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, tc.Write.Name)
		if data, err := os.ReadFile(path); err != nil || string(data) != "compile" {
			t.Fatalf("compile seed %q, %v", data, err)
		}
		return testProgram(func(_ context.Context, runDir string) (backend.Result, error) {
			runs++
			if runDir != dir {
				t.Fatalf("working directory changed from %q to %q", dir, runDir)
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != fmt.Sprintf("run %d", runs) {
				t.Fatalf("run %d seed %q, %v", runs, data, err)
			}
			return backend.Result{
				Output:  "3",
				Failure: &backend.Failure{Message: "Division by zero", Line: 1, Column: 34},
			}, os.WriteFile(path, []byte("ran"), 0o600)
		}), nil
	}
	checkOperation(t, target, tc, "")
	if compiles != 1 || runs != 2 {
		t.Fatalf("got %d compiles and %d runs, want 1 and 2", compiles, runs)
	}
}

func TestOperationGap(t *testing.T) {
	unsupported := fmt.Errorf("%w: Copy", backend.ErrUnsupported)
	construct := &lower.UnsupportedError{Construct: "method"}
	for _, tc := range []struct {
		err        error
		name, want string
		ok         bool
	}{
		{nil, "supported", "", true},
		{construct, "known lowering gap", "lower: method", true},
		{unsupported, "known backend gap", "backend: Copy", true},
		{nil, "stale", "backend: Copy", false},
		{construct, "new gap", "", false},
		{construct, "changed gap", "lower: call", false},
		{unsupported, "different stage", "lower: Copy", false},
		{backend.ErrUnsupported, "missing reason", "backend: ", false},
		{errors.New(unsupported.Error()), "infrastructure failure", "backend: Copy", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := checkGap(tc.err, tc.want); (err == nil) != tc.ok {
				t.Fatalf("checkGap(%v, %q) = %v, want success %t", tc.err, tc.want, err, tc.ok)
			}
		})
	}
}
