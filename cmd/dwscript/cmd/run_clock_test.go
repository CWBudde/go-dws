package cmd

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/encoding"
	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/internal/testutil"
)

// Delay the script's first PrintLn, before the envelope reaches os.Stdout.
// The one-millisecond lifetimes of beta and gamma have already started here.
type delayedScriptOutput struct {
	buf     bytes.Buffer
	delayed bool
}

func (w *delayedScriptOutput) Write(p []byte) (int, error) {
	if !w.delayed {
		time.Sleep(5 * time.Millisecond)
		w.delayed = true
	}
	return w.buf.Write(p)
}

func TestRun_ExpirationIgnoresHostDelay(t *testing.T) {
	// Keep the native control's writes to the process store out of other tests.
	testutil.RunBounded(t, func(t *testing.T) {
		dir := filepath.Join("..", "..", "..", "testdata", "fixtures", "FunctionsGlobalVars")
		path := filepath.Join(dir, "inc_expire.pas")
		source, err := encoding.DecodeFile(path)
		if err != nil {
			t.Fatal(err)
		}
		want, err := encoding.DecodeFile(filepath.Join(dir, "inc_expire.txt"))
		if err != nil {
			t.Fatal(err)
		}
		for _, clock := range []bool{false, true} {
			prog := frontend.Compile(source, path, semantic.HintsLevelStrict)
			if prog.HasFatalDiagnostics() || !prog.SemanticSuccessful {
				t.Fatal(prog.DiagnosticStrings())
			}
			var out delayedScriptOutput
			engine := newRunInterpreter(&out, clock)
			engine.SetSemanticInfo(prog.SemanticInfo)
			result := engine.Eval(prog.Program)
			if !out.delayed || (result != nil && result.Type() == "ERROR") {
				t.Fatalf("clock %t: delayed %t, result %v", clock, out.delayed, result)
			}
			got := strings.ReplaceAll(out.buf.String(), "\r\n", "\n")
			if clock {
				if got != strings.ReplaceAll(want, "\r\n", "\n") {
					t.Fatalf("script clock: got %q, want %q", got, want)
				}
			} else if got != "11\n1\n1\n41\n2\n1\n4\n41\n" {
				t.Fatalf("expected native expiry during host delay, got %q", got)
			}
		}
	})
}
