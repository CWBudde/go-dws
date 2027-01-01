package codedom

import (
	"fmt"
	"strings"
	"testing"

	dom "github.com/cwbudde/go-dws/internal/codedom"
)

func names(examples []example) []string {
	out := make([]string, len(examples))
	for i, d := range examples {
		out[i] = d.name
	}
	return out
}

func runExamples(t *testing.T, mode string, examples []example) []string {
	t.Helper()
	var passed []string
	t.Run(mode, func(t *testing.T) {
		for _, d := range examples {
			t.Run(d.name, func(t *testing.T) {
				tree := dom.Parse(d.source)
				var got string
				if mode == "Verbose" {
					got = verboseText(tree.Verbose())
				} else {
					got = tree.Compact()
				}
				if got != d.want {
					t.Fatal(difference(mode, d.want, got))
				}
				passed = append(passed, d.name)
				t.Log("\n" + got)
			})
		}
	})
	return passed
}

func difference(mode, want, got string) string {
	unit := "line"
	split := func(s string) []string { return strings.Split(s, "\n") }
	if mode == "Compact" {
		unit = "node"
		split = nodes
	}
	a, b := split(want), split(got)
	i := 0
	for i < min(len(a), len(b)) && a[i] == b[i] {
		i++
	}
	at := func(items []string) string {
		if i >= len(items) {
			return "<end>"
		}
		return items[i]
	}
	return fmt.Sprintf("%s %s %d: want %q, got %q", mode, unit, i+1, at(a), at(b))
}

// Commas can be literal tokens or part of a comment. A new node has a
// depth prefix. Check the original strings for equality before splitting.
func nodes(s string) []string {
	var out []string
	start := 0
	for i := 0; i+1 < len(s); i++ {
		if s[i:i+2] == "<<" && !strings.HasSuffix(s[start:i], "Token ") {
			if end := strings.Index(s[i+2:], ">>"); end >= 0 {
				i += end + 3
				continue
			}
		}
		if s[i] == ',' && s[i+1] >= '0' && s[i+1] <= '9' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

func TestFirstDifference(t *testing.T) {
	for _, tc := range []struct{ mode, want, got, reason string }{
		{"Verbose", "Main\n   Call\n      Reference", "Main\n  Call\n      Other", "line 2"},
		{"Verbose", "Main", "Main\n   Assignment", "line 2"},
		{"Compact", "Main,1Call,2Token ,,2Reference", "Main,1Call,2Token ,,3Reference", "node 4"},
		{"Compact", "Main,1Comment,2Token comment <<a,b>>,1Call", "Main,1Comment,2Token comment <<a,b>>,1Index", "node 4"},
		{"Compact", "Main,1Call,2Token UnicodeString Literal <<'x,123'>>,2Index", "Main,1Call,2Token UnicodeString Literal <<'x,123'>>,2Field", "node 4"},
		{"Compact", "Main,1Outer,12Call", "Main,1Outer", "node 3"},
	} {
		got := difference(tc.mode, tc.want, tc.got)
		if !strings.Contains(got, tc.reason) || !strings.Contains(got, "want") || !strings.Contains(got, "got") {
			t.Errorf("%s: wrong first difference: %s", tc.mode, got)
		}
	}
}
