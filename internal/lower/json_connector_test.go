package lower_test

import (
	"context"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
	"github.com/cwbudde/go-dws/internal/testutil/jsexec"
	"github.com/cwbudde/go-dws/internal/testutil/wasmexec"
	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestNativeJSONComparisonAndLength(t *testing.T) {
	for _, tc := range equivalence.NativeJSON() {
		t.Run(tc.Name, func(t *testing.T) {
			engine, err := dwscript.New(dwscript.WithOutput(nil))
			if err != nil {
				t.Fatal(err)
			}
			result, err := engine.Eval(tc.Source)
			if err != nil {
				t.Fatal(err)
			}
			if result.Output != tc.Output {
				t.Fatalf("evaluator output %q, want %q", result.Output, tc.Output)
			}
			for _, target := range []backend.Target{jsexec.Target(), wasmexec.Target()} {
				t.Run(target.Name, func(t *testing.T) {
					checkJSONOutput(t, target, tc.Source, tc.Output)
				})
			}
		})
	}
}

func checkJSONOutput(t *testing.T, target backend.Target, source, want string) {
	t.Helper()
	dir := t.TempDir()
	m := verified(t, checked(t, source))
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	p, err := target.Compile(ctx, m, dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.Run(ctx, dir)
	if err != nil || got.Failure != nil || got.Output != want {
		t.Fatalf("output %q, failure %+v, error %v, want %q", got.Output, got.Failure, err, want)
	}
}
