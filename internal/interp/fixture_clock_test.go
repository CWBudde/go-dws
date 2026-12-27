package interp

import (
	"bytes"
	"path/filepath"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/encoding"
	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/semantic"
)

// Delaying the first print reliably takes longer than inc_expire's 1ms TTL,
// reproducing a slow CI host without changing the upstream script.
type fixtureDelayedWriter struct {
	buf     bytes.Buffer
	delayed bool
}

func (w *fixtureDelayedWriter) Write(p []byte) (int, error) {
	if !w.delayed {
		time.Sleep(5 * time.Millisecond)
		w.delayed = true
	}
	return w.buf.Write(p)
}

func TestFixtureClock_ExpirationIgnoresHostDelay(t *testing.T) {
	path := filepath.Join(fixturesRoot, "FunctionsGlobalVars", "inc_expire.pas")
	source, err := encoding.DecodeFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want, err := encoding.DecodeFile(filepath.Join(fixturesRoot, "FunctionsGlobalVars", "inc_expire.txt"))
	if err != nil {
		t.Fatal(err)
	}
	compiled := frontend.Compile(source, path, semantic.HintsLevelNormal)
	if compiled.HasFatalDiagnostics() || !compiled.SemanticSuccessful {
		t.Fatalf("compile diagnostics: %v", compiled.DiagnosticStrings())
	}
	var output fixtureDelayedWriter
	interp := New(&output)
	interp.SetSemanticInfo(compiled.SemanticInfo)
	configureFixtureClock(interp, path)
	result := interp.Eval(compiled.Program)
	if result != nil && result.Type() == "ERROR" {
		t.Fatalf("runtime error: %s", result.String())
	}
	if !output.delayed {
		t.Fatal("first print did not trigger the host delay")
	}
	assertOutput(t, normalizeOutput(output.buf.String()), normalizeOutput(want))
}

func TestFixtureClock_Isolation(t *testing.T) {
	original := builtins.DefaultGlobalVars
	interp := New(&bytes.Buffer{})
	configureFixtureClock(interp, filepath.Join(fixturesRoot, "FunctionsGlobalVars", "inc_expire.pas"))
	if builtins.DefaultGlobalVars != original {
		t.Fatal("expiration fixture replaced the process-wide store")
	}
	if interp.externalFunctions().Has("Sleep") {
		t.Fatal("expiration fixture must use the built-in Sleep")
	}
	clock, ok := interp.engineState.Platform.(*fixtureconfig.ScriptClock)
	if !ok {
		t.Fatal("expiration fixture did not receive a script clock")
	}
	other := New(&bytes.Buffer{})
	platform := other.engineState.Platform
	configureFixtureClock(other, filepath.Join(fixturesRoot, "FunctionsGlobalVars", "basic.pas"))
	if other.engineState.Platform != platform || other.externalFunctions().Has("Sleep") {
		t.Fatal("unrelated fixture received clock overrides")
	}

	// Exercise both ordinary built-ins and calls that assign a var parameter.
	source := `
WriteGlobalVar('fixture-clock-isolation', 42);
var value : Variant;
if TryReadGlobalVar('fixture-clock-isolation', value) then
    GlobalQueuePush('fixture-clock-isolation', value);
`
	compiled := frontend.Compile(source, "isolation.pas", semantic.HintsLevelNormal)
	if compiled.HasFatalDiagnostics() || !compiled.SemanticSuccessful {
		t.Fatalf("compile diagnostics: %v", compiled.DiagnosticStrings())
	}
	interp.SetSemanticInfo(compiled.SemanticInfo)
	if result := interp.Eval(compiled.Program); result != nil && result.Type() == "ERROR" {
		t.Fatalf("runtime error: %s", result.String())
	}
	const name = "fixture-clock-isolation"
	if value, ok := clock.GlobalVars().QueuePull(name); !ok || value.Int != 42 {
		t.Errorf("isolated queue returned %+v, %t, want 42, true", value, ok)
	}
	if _, ok := original.Read(name); ok || original.QueueLength(name) != 0 {
		t.Fatal("fixture leaked globals or queues into the process-wide store")
	}
}

func TestFixtureClock_ExpirationFixture(t *testing.T) {
	path := filepath.Join(fixturesRoot, "FunctionsGlobalVars", "inc_expire.pas")
	if result, detail := runFixtureTest(path, false, semantic.HintsLevelNormal); result != testResultPassed {
		t.Fatalf("inc_expire fixture failed: %s", detail)
	}
}

func TestFixtureClock_SleepAdvancesOnlyScriptTime(t *testing.T) {
	source := `
WriteGlobalVar('clock-test', 42, 0.010);
Sleep(5);
Sleep(0);
Sleep(-1);
PrintLn(ReadGlobalVarDef('clock-test', 0));
Sleep(5);
PrintLn(ReadGlobalVarDef('clock-test', 0));
`
	compiled := frontend.Compile(source, "clock-test.pas", semantic.HintsLevelNormal)
	if compiled.HasFatalDiagnostics() || !compiled.SemanticSuccessful {
		t.Fatalf("compile diagnostics: %v", compiled.DiagnosticStrings())
	}
	output, result := evalFixture(compiled, filepath.Join(fixturesRoot, "FunctionsGlobalVars", "inc_expire.pas"))
	if result != nil && result.Type() == "ERROR" {
		t.Fatalf("runtime error: %s", result.String())
	}
	assertOutput(t, output.String(), "42\n0\n")
}
