//go:build !js

package lexer

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/sourcefs"
)

func TestSourceIncludeResolver(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "lib")
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"lib/sub/a.inc": "{$I '../inner.inc'}",
		"lib/inner.inc": "\xff\xfe7\x00",
		"other.inc":     "9",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	roots, err := sourcefs.New([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	const nested = "{$I 'sub/a.inc'} {$include_once 'inner.inc'}"
	for _, tc := range []struct {
		resolver                    IncludeResolver
		name, source, want, failure string
	}{
		{NewFileIncludeResolver(root), "ordinary", nested, "7", ""},
		{NewFileIncludeResolver(root), "ordinary missing", "{$I 'none'}", "", "none"},
		{SourceIncludeResolver(root, roots), "nested", nested, "7", ""},
		{SourceIncludeResolver(root, roots), "absolute", "{$I '" + filepath.Join(root, "inner.inc") + "'}", "7", ""},
		{SourceIncludeResolver(root, roots), "outside", "{$I '../other.inc'}", "", "denied"},
		{SourceIncludeResolver("", roots), "unnamed", "{$I 'inner.inc'}", "", "denied"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := New(tc.source, WithIncludeResolver(tc.resolver))
			got := collectLiterals(l)
			if tc.failure == "" {
				if !slices.Equal(got, []string{tc.want}) || len(l.IncludeErrors()) != 0 {
					t.Fatalf("tokens %q errors %v", got, l.IncludeErrors())
				}
				return
			}
			diags := l.IncludeErrors()
			if len(got) != 0 || len(diags) != 1 || diags[0].Pos.Line != 1 || !strings.Contains(diags[0].Message, tc.failure) {
				t.Fatalf("tokens %q errors %v", got, diags)
			}
		})
	}
}
