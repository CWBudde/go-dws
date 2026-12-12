package fixtureconfig

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/interp"
)

func TestMemoryHostLifecycle(t *testing.T) {
	for _, tc := range []struct {
		name, script string
		live         int
	}{
		{"retained", "var v := TExposedClass.Create; v.KeepExternalRef;", 1},
		{"explicit release", "var v := TExposedClass.Create; v.KeepExternalRef; v.Free;", 0},
		{"cycle", `type TLink = class(TExposedClass) Next: TLink; end;
 var v := TLink.Create; v.Next := v; v.KeepExternalRef;`, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host, calls := runMemoryScript(t, tc.script)
			if host.kept == nil || len(host.live) != tc.live {
				t.Fatalf("kept=%v, live=%d", host.kept != nil, len(host.live))
			}
			kept := host.kept
			host.Close()
			if len(host.live) != 0 || host.kept != kept || kept.Class.GetName() == "" {
				t.Fatal("cleanup lost script reference or retained host objects")
			}
			if calls["MemoryCleanup"] != 1 || !kept.Destroyed {
				t.Fatalf("expected exactly one destructor, calls=%v", calls)
			}
			if err := host.cleanup(kept); err == nil {
				t.Fatal("duplicate cleanup accepted")
			}
		})
	}
}

func TestMemoryHostConstructorCalls(t *testing.T) {
	for _, tc := range []struct {
		name            string
		created, failed int
	}{
		{"external", 3, 0},
		{"external_selfref", 4, 0},
		{"external_cycle", 3, 0},
		{"external_bidicycle", 3, 0},
		{"external_constructor_exception", 3, 0},
		{"external_constructor_exception2", 0, 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", "Memory", tc.name+".pas"))
			if err != nil {
				t.Fatal(err)
			}
			host, calls := runMemoryScript(t, string(data))
			if calls["MemoryCreate"] != tc.created || calls["MemoryBoom"] != tc.failed {
				t.Fatalf("constructor calls: %v", calls)
			}
			if len(host.live)+calls["MemoryCleanup"] != tc.created {
				t.Fatalf("unaccounted host objects: %d live, calls %v", len(host.live), calls)
			}
			host.Close()
			if len(host.live) != 0 {
				t.Fatal("host objects remain after close")
			}
		})
	}
}

func runMemoryScript(t *testing.T, script string) (*MemoryHost, map[string]int) {
	t.Helper()
	opts := frontend.Options{HintsLevel: HintsLevel("Memory")}
	result := frontend.AnalyzeParsed(ParseMemory(script, opts), script, opts)
	if !result.SemanticSuccessful || result.HasFatalDiagnostics() {
		t.Fatal(result.DiagnosticStrings())
	}
	var buf bytes.Buffer
	engine := interp.New(&buf)
	engine.SetSemanticInfo(result.SemanticInfo)
	var host MemoryHost
	calls := make(map[string]int)
	err := host.Bind(func(name string, fn func(*interp.ObjectInstance) error) error {
		return engine.RegisterObjectProcedure(name, func(obj *interp.ObjectInstance) error {
			calls[name]++
			return fn(obj)
		})
	}, engine.RetainObject)
	if err != nil {
		t.Fatal(err)
	}
	if v := engine.Eval(result.Program); v != nil && v.Type() == "ERROR" {
		t.Fatal(v.String())
	}
	return &host, calls
}
