//go:build !js

package sourcefs

import (
	"os"
	"path/filepath"
	"testing"
)

// A denied directory must not reach the operation that reads file contents
// or metadata. Exercise the same absolute paths with and without a grant.
func TestRootOperations(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	for _, d := range []string{root, outside} {
		if err := os.WriteFile(filepath.Join(d, "code"), []byte("body"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	granted, err := New([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	empty, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		roots *Roots
		dir   string
		want  int
	}{
		{granted, root, 1}, {granted, outside, 0}, {empty, root, 0},
	} {
		calls := 0
		data, readErr := withRoot(tc.roots, filepath.Join(tc.dir, "code"), func(d *os.Root, rel string) ([]byte, error) {
			calls++
			return readFile(d, rel)
		})
		_, statErr := tc.roots.Stat(filepath.Join(tc.dir, "code"))
		_, listErr := tc.roots.ReadDir(tc.dir)
		if calls != tc.want || (readErr == nil) != (tc.want == 1) || (statErr == nil) != (tc.want == 1) || (listErr == nil) != (tc.want == 1) {
			t.Fatalf("want %d call, got %d: read=%v stat=%v list=%v", tc.want, calls, readErr, statErr, listErr)
		}
		if tc.want == 1 && string(data) != "body" {
			t.Fatalf("read %q", data)
		}
	}
}
