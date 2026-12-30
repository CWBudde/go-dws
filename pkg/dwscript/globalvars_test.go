package dwscript_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/platform"
)

type globalClock struct {
	platform.Platform
	clock time.Time
}

func (h *globalClock) Now() time.Time { return h.clock }

// Use only public APIs. A host should be able to opt in to sharing without
// importing internal/builtins or knowing how compiled values are represented.
func TestBytecodeSharedGlobals(t *testing.T) {
	clock := &globalClock{clock: time.Unix(42, 0)}
	shared := dwscript.ShareGlobalVars(clock)
	engine := func(p platform.Platform, mode dwscript.CompileMode) *dwscript.Engine {
		t.Helper()
		e, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithPlatform(p), dwscript.WithCompileMode(mode))
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	check := func(e *dwscript.Engine, src, want string) {
		t.Helper()
		got, err := e.Eval(src)
		if err != nil || !got.Success || got.Output != want {
			t.Fatalf("got %+v, %v, want %q", got, err, want)
		}
	}
	first := engine(shared, dwscript.CompileModeBytecode)
	second := engine(shared, dwscript.CompileModeBytecode)
	ast := engine(shared, dwscript.CompileModeAST)
	for i, e := range []*dwscript.Engine{first, first, ast, second} {
		check(e, "PrintLn(IncrementGlobalVar('n'));", fmt.Sprintf("%d\n", i+1))
	}
	check(engine(dwscript.ShareGlobalVars(clock), dwscript.CompileModeBytecode), "PrintLn(IncrementGlobalVar('n'));", "1\n")
	check(first, "WriteGlobalVar('expiring',42,1);", "")
	check(ast, "PrintLn(ReadGlobalVarDef('expiring',0));", "42\n")
	clock.clock = clock.clock.Add(2 * time.Second)
	check(second, "PrintLn(ReadGlobalVarDef('expiring',0));", "0\n")
	check(first, "PrintLn(ReadGlobalVar('n'));", "4\n")
}
