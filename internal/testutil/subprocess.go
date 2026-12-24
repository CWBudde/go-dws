package testutil

import (
	"context"
	"os"
	"os/exec"
	"regexp"
	"testing"
	"time"
)

// RunBounded runs a top-level test body in a subprocess so that a compiler
// termination regression cannot hang or crash the rest of the test suite.
func RunBounded(t *testing.T, body func(*testing.T)) {
	t.Helper()
	const child = "DWS_BOUNDED_TEST"
	if os.Getenv(child) == t.Name() {
		body(t)
		return
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+regexp.QuoteMeta(t.Name())+"$")
	cmd.Env = append(os.Environ(), child+"="+t.Name(), "GOMEMLIMIT=64MiB")
	if out, err := cmd.CombinedOutput(); err != nil {
		if ctx.Err() != nil {
			t.Fatalf("test subprocess timed out: %v\n%s", ctx.Err(), out)
		}
		t.Fatalf("test subprocess failed: %v\n%s", err, out)
	}
}
