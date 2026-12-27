package testutil

import (
	"bytes"
	"context"
	"io"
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
	runBoundedTest(t, t.Name(), child, nil)
}

const (
	probeEnv      = "DWS_PROBE_TEST"
	maxProbeBytes = 1024
	probeComplete = "bounded probe completed"
)

// RunBoundedProbe passes one fuzz input to a named top-level test. Selecting
// the fuzz subtest by name would rerun a seed, not the current mutation.
func RunBoundedProbe(t *testing.T, name string, data []byte) {
	t.Helper()
	if len(data) > maxProbeBytes || os.Getenv(probeEnv) != "" {
		t.Fatal("invalid or nested bounded probe")
	}
	out := runBoundedTest(t, name, probeEnv, bytes.NewReader(data))
	if !bytes.Contains(out, []byte(probeComplete)) || !bytes.Contains(out, []byte("--- PASS: "+name+" ")) {
		t.Fatalf("probe %s did not complete: %s", name, out)
	}
}

// ReplayBoundedProbe exercises an ordinary seed during go test and reads
// the exact bytes from RunBoundedProbe when launched as a child.
func ReplayBoundedProbe(t *testing.T, seed []byte, check func(*testing.T, []byte)) {
	t.Helper()
	if os.Getenv(probeEnv) != t.Name() {
		check(t, seed)
		return
	}
	data, err := io.ReadAll(io.LimitReader(os.Stdin, maxProbeBytes+1))
	if err != nil || len(data) > maxProbeBytes {
		t.Fatalf("reading probe input (%d bytes): %v", len(data), err)
	}
	check(t, data)
	t.Log(probeComplete)
}

func runBoundedTest(t *testing.T, name, marker string, input io.Reader) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+regexp.QuoteMeta(name)+"$", "-test.v")
	cmd.Stdin = input
	cmd.Env = append(os.Environ(), marker+"="+name, "GOMEMLIMIT=64MiB")
	if input != nil {
		// Avoid sleeping for a second after each seed under go test -race.
		cmd.Env = append(cmd.Env, "GORACE=atexit_sleep_ms=0 "+os.Getenv("GORACE"))
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			t.Fatalf("test subprocess timed out: %v\n%s", ctx.Err(), out)
		}
		t.Fatalf("test subprocess failed: %v\n%s", err, out)
	}
	return out
}
