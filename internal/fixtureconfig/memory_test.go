package fixtureconfig

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
	host, calls, _ := runMemoryScriptWithEngine(t, script)
	return host, calls
}

func runMemoryScriptWithEngine(t *testing.T, script string) (*MemoryHost, map[string]int, *interp.Interpreter) {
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
	return &host, calls, engine
}

func TestMemoryHostLateCleanup(t *testing.T) {
	for _, tc := range []struct{ name, declarations, destroy string }{
		{"global", "var slot:TExposedClass;", "slot:=new TExposedClass;"},
		{"static", "type Store=class class var slot:TExposedClass; end;", "Store.slot:=new TExposedClass;"},
		{"cycle", "type TChild=class(TExposedClass) Next:TChild; end;", "var child:=new TChild; child.Next:=child;"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host, calls := runMemoryScript(t, tc.declarations+`
 type THost=class(TExposedClass)
   Next:THost;
   destructor Destroy;override;begin `+tc.destroy+` inherited Destroy end;
 end;
 var h:=new THost; h.Next:=h; h.KeepExternalRef;`)
			if calls["MemoryCreate"] != 1 || calls["MemoryCleanup"] != 0 {
				t.Fatalf("premature cleanup: %v", calls)
			}
			host.Close()
			if calls["MemoryCreate"] != 2 || calls["MemoryCleanup"] != 2 {
				t.Fatalf("late reference left behind: %v", calls)
			}
		})
	}
}

func TestMemoryHostDetachedAlias(t *testing.T) {
	host, calls := runMemoryScript(t, `
 var n:=0;
 type TChild=class(TExposedClass)
   destructor Destroy;override;begin Inc(n); inherited Destroy end;
 end;
 var slot:TChild;
 type THost=class(TExposedClass)
   kid:TChild;
   destructor Destroy;override;
   begin
     slot:=nil;
     if n>0 then TExposedClass.Create;
     inherited Destroy
   end;
 end;
 var h:=new THost; slot:=new TChild; h.kid:=slot; h.KeepExternalRef;`)
	// Closing one of two host references must leave the globals detached
	// until the other reference releases the parent.
	first := host.release
	host.release = host.retain(host.kept)
	first()
	if calls["MemoryCleanup"] != 0 {
		t.Fatalf("premature cleanup: %v", calls)
	}
	host.Close()
	// Clearing the old global must not consume the reference held by kid.
	if calls["MemoryCreate"] != 2 || calls["MemoryCleanup"] != 2 {
		t.Fatalf("child destroyed while its parent still owns it: %v", calls)
	}
}

func TestMemoryHostLateCleanupLimit(t *testing.T) {
	// Bound the script itself so a missing runtime limit fails without hanging.
	host, _, engine := runMemoryScriptWithEngine(t, fmt.Sprintf(`
 var n:=0;
 var slot:IInterface;
 type TRefill=class(IInterface)
   destructor Destroy;override;begin Inc(n); if n<%d then slot:=new TRefill end;
 end;
 type THost=class(TExposedClass)
   destructor Destroy;override;begin slot:=new TRefill; inherited Destroy end;
 end;
 var h:=new THost; h.KeepExternalRef;`, interp.DefaultMaxRecursionDepth+2))
	host.Close()
	if exc := engine.GetException(); exc == nil || !strings.Contains(exc.Message, "program finalization") {
		t.Fatalf("expected finalization recursion limit, got %v", exc)
	}
}

func TestMemoryHostRetainsCycle(t *testing.T) {
	for _, field := range []struct{ decl, link string }{
		{"Next:TLink;", "a.Next:=b; b.Next:=a;"},
		{"List:array of TLink;", "a.List.Add(b); b.List.Add(a);"},
		{"Keys:array[String] of TLink;", "a.Keys['next']:=b; b.Keys['next']:=a;"},
	} {
		t.Run(field.decl, func(t *testing.T) {
			host, calls := runMemoryScript(t, "type TLink=class(TExposedClass) "+field.decl+" end; var a:=new TLink; var b:=new TLink;"+field.link+" a.KeepExternalRef;")
			if len(host.live) != 2 || calls["MemoryCleanup"] != 0 || host.kept.Destroyed {
				t.Fatalf("host lost a live object: %v", calls)
			}
			host.Close()
			if !host.kept.Destroyed || calls["MemoryCleanup"] != 2 {
				t.Fatalf("missing destructor after final release: %v", calls)
			}
			host.Close()
			if calls["MemoryCleanup"] != 2 {
				t.Fatalf("duplicate destruction: %v", calls)
			}
		})
	}
}
