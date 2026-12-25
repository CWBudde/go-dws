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
	checkNativeOutputs(t, equivalence.NativeJSON(), jsexec.Target(), jsexec.DWScriptTarget(), wasmexec.Target())
}

func TestNativeVariantOperations(t *testing.T) {
	checkNativeOutputs(t, equivalence.NativeVariants(), jsexec.DWScriptTarget(), wasmexec.Target())
	tc := equivalence.StoredVariant()
	t.Run(tc.Name, func(t *testing.T) {
		for _, target := range []backend.Target{jsexec.DWScriptTarget(), wasmexec.Target()} {
			t.Run(target.Name, func(t *testing.T) {
				checkBackendOutput(t, target, tc.Source, tc.Output)
			})
		}
	})
}

func TestUpstreamVariantOperations(t *testing.T) {
	// UJSCodeGen uses JavaScript numeric equality, undefined and logical
	// negation even where DWScript preserves an integer operation result.
	const source = `var a: Variant := 7; var b: Variant := 2;
var f: Variant := 7.0; var empty: Variant;
PrintLn(a === f); PrintLn(empty = 0); PrintLn(empty = ''); PrintLn(empty = Null);
PrintLn(not a); PrintLn(not (a or b)); PrintLn(not (a xor b));`
	checkBackendOutput(t, jsexec.Target(), source, "True\nFalse\nFalse\nTrue\nFalse\nFalse\nFalse\n")
}

func checkNativeOutputs(t *testing.T, cases []equivalence.Case, targets ...backend.Target) {
	t.Helper()
	for _, tc := range cases {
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
			for _, target := range targets {
				t.Run(target.Name, func(t *testing.T) {
					checkBackendOutput(t, target, tc.Source, tc.Output)
				})
			}
		})
	}
}

func checkBackendOutput(t *testing.T, target backend.Target, source, want string) {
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
