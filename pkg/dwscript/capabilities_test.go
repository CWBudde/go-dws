package dwscript

import (
	"bytes"
	"path/filepath"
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
	first, second := t.TempDir(), t.TempDir()
	c := Capabilities{SourceRoots: []string{first}, HostCalls: []string{"First"}}
	opt := WithCapabilities(c)
	a, err := New(opt)
	if err != nil {
		t.Fatal(err)
	}
	c.SourceRoots[0], c.HostCalls[0] = second, "Second"
	b, err := New(opt)
	if err != nil {
		t.Fatal(err)
	}
	c.SourceRoots[0], c.HostCalls[0] = "", ""
	for _, tc := range []struct {
		e          *Engine
		root, call string
	}{{a, first, "First"}, {b, second, "Second"}} {
		got := tc.e.options.Capabilities
		if got == nil || !slices.Equal(got.SourceRoots, []string{tc.root}) || !slices.Equal(got.HostCalls, []string{tc.call}) {
			t.Fatalf("policy changed after New: %+v", got)
		}
	}
}

func TestCapabilityConfiguration(t *testing.T) {
	dir := t.TempDir()
	file := hostSource(t, dir, "source.pas", "")
	root := WithCapabilities(Capabilities{SourceRoots: []string{dir}})
	outside := WithUnitSearchPaths(t.TempDir())
	for _, tc := range []struct {
		name string
		opts []Option
	}{
		{"duplicate policy", []Option{root, WithCapabilities(Capabilities{})}},
		{"empty path", []Option{WithCapabilities(Capabilities{SourceRoots: []string{""}})}},
		{"missing path", []Option{WithCapabilities(Capabilities{SourceRoots: []string{filepath.Join(dir, "absent")}})}},
		{"regular file", []Option{WithCapabilities(Capabilities{SourceRoots: []string{file}})}},
		{"duplicate root", []Option{WithCapabilities(Capabilities{SourceRoots: []string{dir, dir + "/."}})}},
		{"outside first", []Option{outside, root}},
		{"outside last", []Option{root, outside}},
		{"empty unit path", []Option{root, WithUnitSearchPaths("")}},
		{"no grant", []Option{WithUnitSearchPaths(dir), WithCapabilities(Capabilities{})}},
		{"empty call", []Option{WithCapabilities(Capabilities{HostCalls: []string{""}})}},
		{"wildcard", []Option{WithCapabilities(Capabilities{HostCalls: []string{"*"}})}},
		{"malformed name", []Option{WithCapabilities(Capabilities{HostCalls: []string{"1st"}})}},
		{"compound name", []Option{WithCapabilities(Capabilities{HostCalls: []string{"Host.Call"}})}},
		{"duplicate call", []Option{WithCapabilities(Capabilities{HostCalls: []string{"host", "HoSt"}})}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if e, err := New(tc.opts...); e != nil || err == nil {
				t.Fatalf("invalid policy accepted: %v, %v", e, err)
			}
		})
	}
	for _, opts := range [][]Option{{WithUnitSearchPaths(dir), root}, {root, WithUnitSearchPaths(dir)}, {WithCapabilities(Capabilities{HostCalls: []string{"_A2", "Δ"}})}} {
		if _, err := New(opts...); err != nil {
			t.Fatal(err)
		}
	}
}
