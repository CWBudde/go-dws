package main

import (
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestCLI_FixtureClock(t *testing.T) {
	cli := testCLI(t)
	const now = "Print(UnixTimeMSec);"
	for _, flags := range [][]string{nil, {"--test-envelope"}} {
		args := append([]string{"run"}, flags...)
		before := time.Now().UnixMilli()
		out, err := exec.CommandContext(t.Context(), cli, append(args, "-e", now)...).CombinedOutput()
		after := time.Now().UnixMilli()
		if err != nil {
			t.Fatalf("%v: %v: %s", args, err, out)
		}
		if n, err := strconv.ParseInt(string(out), 10, 64); err != nil || n < before || n > after {
			t.Fatalf("%v: expected native time between %d and %d, got %q", args, before, after, out)
		}
	}

	const script = "var start := UnixTimeMSec; Sleep(7); Sleep(0); Sleep(-1); Print(UnixTimeMSec-start);"
	out, err := exec.CommandContext(t.Context(), cli, "run", "--test-envelope", "--test-clock", "-e", script).CombinedOutput()
	if err != nil || string(out) != "7" {
		t.Fatalf("script time: got %q, %v, want 7", out, err)
	}

	for _, flags := range [][]string{nil, {"--test-envelope", "--compile-only"}, {"--test-envelope", "--bytecode"}} {
		args := append([]string{"run", "--test-clock"}, flags...)
		out, err := exec.CommandContext(t.Context(), cli, append(args, "-e", now)...).CombinedOutput()
		if err == nil || !strings.Contains(string(out), "--test-clock requires --test-envelope and AST execution") {
			t.Fatalf("%v: expected clock usage error, got %q, %v", args, out, err)
		}
	}
}
