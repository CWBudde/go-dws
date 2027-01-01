package dwscript

import (
	"bytes"
	"slices"
	"testing"
)

func TestCapabilityOutput(t *testing.T) {
	hostModes(t, func(t *testing.T, mode Option) {
		h := &clockPlatform{memPlatform: &memPlatform{fs: newMemFS()}}
		policy := WithCapabilities(Capabilities{})
		for _, opts := range [][]Option{
			{WithPlatform(h)}, {WithPlatform(h), policy}, {policy, WithPlatform(h)},
		} {
			var out bytes.Buffer
			e, err := New(append(opts, mode, WithOutput(&out))...)
			if err != nil {
				t.Fatal(err)
			}
			r, err := e.Eval("Print(7);")
			if err != nil || r == nil || !r.Success || r.Output != "7" || out.String() != "7" {
				t.Fatalf("Eval = %+v, %v, writer=%q", r, err, out.String())
			}
			if e.Platform() != h || e.FS() != h.fs || h.reads+len(h.delays)+len(h.fs.reads)+len(h.fs.wrote) != 0 {
				t.Fatal("configured platform changed or used for output")
			}
			if (e.options.Capabilities == nil) != (len(opts) == 1) {
				t.Fatalf("empty policy confused with omission: %+v", e.options.Capabilities)
			}
		}
	})
}

func TestCapabilitiesSnapshot(t *testing.T) {
	checkCapabilitySnapshot(t, nil, nil)
}

func checkCapabilitySnapshot(t *testing.T, first, second []string) {
	t.Helper()
	c := Capabilities{SourceRoots: slices.Clone(first), HostCalls: []string{"First"}}
	opt := WithCapabilities(c)
	a, err := New(opt)
	if err != nil {
		t.Fatal(err)
	}
	copy(c.SourceRoots, second)
	c.HostCalls[0] = "Second"
	b, err := New(opt)
	if err != nil {
		t.Fatal(err)
	}
	clear(c.SourceRoots)
	clear(c.HostCalls)
	for _, tc := range []struct {
		e     *Engine
		call  string
		roots []string
	}{{a, "First", first}, {b, "Second", second}} {
		got := tc.e.options.Capabilities
		if got == nil || !slices.Equal(got.SourceRoots, tc.roots) || !slices.Equal(got.HostCalls, []string{tc.call}) {
			t.Fatalf("policy changed after New: %+v", got)
		}
	}
}

func rejectPolicy(t *testing.T, name string, opts ...Option) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		if e, err := New(opts...); e != nil || err == nil {
			t.Fatalf("invalid policy accepted: %v, %v", e, err)
		}
	})
}

func TestCapabilityConfiguration(t *testing.T) {
	empty := WithCapabilities(Capabilities{})
	rejectPolicy(t, "duplicate policy", empty, empty)
	rejectPolicy(t, "no grant", WithUnitSearchPaths("."), empty)
	rejectPolicy(t, "empty call", hostCalls(""))
	rejectPolicy(t, "wildcard", hostCalls("*"))
	rejectPolicy(t, "malformed name", hostCalls("1st"))
	rejectPolicy(t, "compound name", hostCalls("Host.Call"))
	rejectPolicy(t, "duplicate call", hostCalls("host", "HoSt"))
	if _, err := New(hostCalls("_A2", "Δ")); err != nil {
		t.Fatal(err)
	}
}
