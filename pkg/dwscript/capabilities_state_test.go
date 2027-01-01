package dwscript

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/pkg/platform"
)

type stateHost struct {
	platform.Platform
	store *builtins.GlobalVarStore
	calls int
}

func (h *stateHost) GlobalVars() *builtins.GlobalVarStore {
	h.calls++
	return h.store
}

func TestCapabilityQueueLifetime(t *testing.T) {
	const key = "cap-state-local"
	builtins.DefaultGlobalVars.QueuePush(key, builtins.GlobalVarValue{Kind: builtins.GlobalVarInteger, Int: 99})
	t.Cleanup(func() { builtins.DefaultGlobalVars.CleanupQueues(key) })
	for _, shared := range []bool{false, true} {
		var h platform.Platform = testClock()
		if shared {
			h = ShareGlobalVars(h)
		}
		const src = "GlobalQueuePush('" + key + "',1); Print(GlobalQueueLength('" + key + "'));"
		for i, checked := range []bool{false, true} {
			e := newHostEngine(t, WithTypeCheck(checked), WithOutput(nil), WithPlatform(h), WithCapabilities(Capabilities{SharedState: true}))
			p, err := e.Compile(src)
			if err != nil {
				t.Fatal(err)
			}
			for j := range 2 {
				want := "1"
				if shared {
					want = fmt.Sprint(i*2 + j + 1)
				}
				checkHostRun(t, e, p, want)
			}
		}
	}
	if n := builtins.DefaultGlobalVars.QueueLength(key); n != 1 {
		t.Errorf("process queue size %d, want 1", n)
	}
}

func TestCapabilityGlobals(t *testing.T) {
	type operation struct{ call, want string }
	hostModes(t, func(t *testing.T, mode Option) {
		cases := []operation{
			{"WriteGlobalVar('g',9)", ""},
			{"Print(ReadGlobalVarDef('g',3))", "3"},
			{"Print(ReadGlobalVar('g'))", ""},
			{"Print(IncrementGlobalVar('g'))", "1"},
			{"Print(DeleteGlobalVar('g'))", "False"},
			{"Print(GlobalVarsNamesCommaText())", ""},
			{"CleanupGlobalVars()", ""},
			{"CompareExchangeGlobalVar('g',9,0)", ""},
		}
		ast := newHostEngine(t, mode).options.CompileMode != CompileModeBytecode
		if ast {
			for _, op := range []string{
				"SaveGlobalVarsToString()", "LoadGlobalVarsFromString('')", "GlobalVarsNames('*')",
				"GlobalQueuePush('q',3)", "GlobalQueueInsert('q',3)", "CleanupGlobalQueues()",
				"GlobalQueueSnapshot('q')", "GlobalQueueSnapshotIntegers('q')",
				"GlobalQueueSnapshotFloats('q')", "GlobalQueueSnapshotStrings('q')",
				"TryReadGlobalVar('g',v)", "GlobalQueuePeek('q',v)", "GlobalQueueFirst('q',v)",
				"GlobalQueuePull('q',v)", "GlobalQueuePop('q',v)",
			} {
				cases = append(cases, operation{op, ""})
			}
			cases = append(cases, operation{"Print(GlobalQueueLength('q'))", "0"})
		}
		for _, tc := range cases {
			t.Run(tc.call, func(t *testing.T) {
				h := &stateHost{Platform: testClock(), store: builtins.NewGlobalVarStore()}
				source := "var v: Variant; Print('before');\n  " + tc.call + ";"
				column := 3
				if strings.HasPrefix(tc.call, "Print(") {
					column += len("Print(")
				}
				for _, grant := range []bool{false, true} {
					h.calls = 0
					e := newHostEngine(t, mode, WithPlatform(h), WithOutput(nil), WithCapabilities(Capabilities{SharedState: grant}))
					checkHostOperation(t, e, source, grant, "before"+tc.want, "shared state", column)
					if (!grant && h.calls != 0) || (grant && h.calls != 1) {
						t.Errorf("SharedState %v: host lookups %d", grant, h.calls)
					}
				}
			})
		}
	})
}

func TestCapabilityStoreLifetime(t *testing.T) {
	const key = "cap-state-local"
	const src = "Print(IncrementGlobalVar('" + key + "')); Print(ReadGlobalVar('" + key + "'));"
	builtins.DefaultGlobalVars.Write(key, builtins.GlobalVarValue{Kind: builtins.GlobalVarInteger, Int: 99}, 0)
	t.Cleanup(func() { builtins.DefaultGlobalVars.Delete(key) })
	hostModes(t, func(t *testing.T, mode Option) {
		create := func(h platform.Platform) *Engine {
			return newHostEngine(t, mode, WithPlatform(h), WithOutput(nil), WithCapabilities(Capabilities{SharedState: true}))
		}
		for _, shared := range []bool{false, true} {
			var h platform.Platform = testClock()
			if shared {
				h = ShareGlobalVars(h)
			}
			first, second := create(h), create(h)
			p, err := first.Compile(src)
			if err != nil {
				t.Fatal(err)
			}
			for i, e := range []*Engine{first, first, second, second} {
				want := "11"
				if shared {
					want = fmt.Sprintf("%d%d", i+1, i+1)
				}
				checkHostRun(t, e, p, want)
			}
		}
	})
	if v, ok := builtins.DefaultGlobalVars.Read(key); !ok || v.Int != 99 {
		t.Errorf("process state changed: %+v", v)
	}
}

func TestCapabilityExpiration(t *testing.T) {
	hostModes(t, func(t *testing.T, mode Option) {
		clock := testClock()
		shared := ShareGlobalVars(clock)
		create := func(grant bool) *Engine {
			return newHostEngine(t, mode, WithPlatform(shared), WithOutput(nil), WithCapabilities(Capabilities{SharedState: true, Clock: grant}))
		}
		timed, plain := create(true), create(false)
		const start = "Print('before');\n  "
		checkHostOperation(t, timed, start+"WriteGlobalVar('ttl',42,1);", true, "before", "expiry", 0)
		if clock.reads != 1 {
			t.Errorf("expiry write: %d reads", clock.reads)
		}
		clock.reads = 0
		denied := []string{"WriteGlobalVar('new',4,1)", "IncrementGlobalVar('new',1,1)", "ReadGlobalVar('ttl')", "ReadGlobalVarDef('ttl',0)", "DeleteGlobalVar('ttl')",
			"WriteGlobalVar('ttl',2)", "IncrementGlobalVar('ttl')", "CompareExchangeGlobalVar('ttl',2,42)", "GlobalVarsNamesCommaText()"}
		if plain.options.CompileMode == CompileModeAST {
			denied = append(denied, "TryReadGlobalVar('ttl',v)", "GlobalVarsNames('*')", "SaveGlobalVarsToString()",
				`LoadGlobalVarsFromString('DWSGV1'#10'[{"n":"new","k":2,"ttl":1}]')`)
		}
		for _, op := range denied {
			t.Run(op, func(t *testing.T) {
				checkHostOperation(t, plain, "var v: Variant; "+start+op+";", false, "", "clock", 3)
			})
		}
		checkHostOperation(t, plain, start+"WriteGlobalVar('other',9,0); Print(ReadGlobalVar('other'));", true, "before9", "untimed", 0)
		if clock.reads != 0 {
			t.Errorf("clockless operations read time %d times", clock.reads)
		}
		clock.reads = 0
		const read = start + "Print(ReadGlobalVarDef('ttl',0));"
		checkHostOperation(t, timed, read, true, "before42", "expiry", 0)
		clock.instant = clock.instant.Add(time.Second)
		checkHostOperation(t, timed, read, true, "before0", "expiry", 0)
		if clock.reads != 2 {
			t.Errorf("expiry reads: %d clock calls", clock.reads)
		}
		if plain.options.CompileMode == CompileModeAST {
			clock.reads = 0
			checkHostOperation(t, plain, start+"var s:=SaveGlobalVarsToString(); CleanupGlobalVars(); LoadGlobalVarsFromString(s); Print(ReadGlobalVar('other'));", true, "before9", "snapshot", 0)
			if clock.reads != 0 {
				t.Errorf("untimed snapshot read time %d times", clock.reads)
			}
		}
	})
}

func TestCapabilitySnapshotExpiry(t *testing.T) {
	// Writing sets a one-second lifetime. Save at 999 ms, restore at
	// 1,000 ms and read at 2,000 ms. Sampling twice while saving would
	// encode the remaining millisecond as zero, which means permanent.
	const source = `
		WriteGlobalVar('key',42,1);
		var saved := SaveGlobalVarsToString();
		CleanupGlobalVars();
		LoadGlobalVarsFromString(saved);
		Print(ReadGlobalVarDef('key',0));`
	for _, policy := range []bool{false, true} {
		t.Run(fmt.Sprintf("explicit=%t", policy), func(t *testing.T) {
			steps := []int64{0, 999, 1000, 2000}
			reads := 0
			store := builtins.NewGlobalVarStore()
			store.SetClock(func() time.Time {
				at := steps[min(reads, len(steps)-1)]
				reads++
				return time.UnixMilli(at)
			})
			h := &stateHost{Platform: testClock(), store: store}
			options := []Option{WithPlatform(h), WithOutput(nil)}
			if policy {
				options = append(options, WithCapabilities(Capabilities{SharedState: true, Clock: true}))
			}
			result, err := newHostEngine(t, options...).Eval(source)
			if err != nil || result == nil || result.Output != "0" || reads != len(steps) {
				t.Fatalf("snapshot: %+v, %v, reads=%d", result, err, reads)
			}
		})
	}
}

func TestCapabilityConcurrentStores(t *testing.T) {
	for _, shared := range []bool{false, true} {
		t.Run(fmt.Sprintf("shared=%t", shared), func(t *testing.T) {
			var h platform.Platform = testClock()
			if shared {
				h = ShareGlobalVars(h)
			}
			const src = "for var i := 1 to 25 do IncrementGlobalVar('cap-concurrent');"
			var wg sync.WaitGroup
			var last *Engine
			for _, mode := range []Option{WithTypeCheck(false), WithTypeCheck(true), WithCompileMode(CompileModeBytecode)} {
				e := newHostEngine(t, mode, WithPlatform(h), WithOutput(nil), WithCapabilities(Capabilities{SharedState: true}))
				last = e
				p, err := e.Compile(src)
				if err != nil {
					t.Fatal(err)
				}
				wg.Add(1)
				go func() {
					defer wg.Done()
					for range 2 {
						if _, err := e.Run(p); err != nil {
							t.Error(err)
						}
					}
				}()
			}
			wg.Wait()
			want := "0"
			if shared {
				want = "150"
			}
			checkHostOperation(t, last, "Print(ReadGlobalVarDef('cap-concurrent',0));", true, want, "shared state", 0)
		})
	}
}
