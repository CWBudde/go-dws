//go:build !js

package units

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/sourcefs"
)

func TestSealDropsCompilerServices(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Extra.pas")
	if err := os.WriteFile(path, []byte("unit Extra; interface implementation end."), 0600); err != nil {
		t.Fatal(err)
	}
	roots, err := sourcefs.New([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	r := NewSourceRegistry([]string{dir}, roots)
	r.SetSourceLookup(nil, lexer.SourceIncludeResolver(dir, roots))
	r.SetSourceReader(os.ReadFile)
	r.SetMacroClock(func() (time.Time, error) { return time.Now(), nil })
	r.GetCache().Put("extra", NewUnit("Extra", path), path)
	r.Seal()
	var empty *UnitRegistry
	for _, reg := range []*UnitRegistry{r, r.CloneForExecution(), empty.CloneForExecution()} {
		if reg.sources != nil || reg.includeResolver != nil || reg.readSource != nil ||
			reg.macroClock != nil || reg.searchPaths != nil || reg.GetCache().Size() != 0 {
			t.Error("executable graph retained a compiler service or cache")
		}
		if u, err := reg.LoadUnit("Extra", []string{dir}); err == nil || u != nil {
			t.Error("loaded an uncompiled unit")
		}
	}
}

func TestRestrictedUnitReload(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	path := filepath.Join(root, "Fresh.pas")
	target := filepath.Join(outside, "Fresh.pas")
	for _, f := range []string{path, target} {
		if err := os.WriteFile(f, []byte("unit Fresh; interface implementation end."), 0600); err != nil {
			t.Fatal(err)
		}
	}
	roots, err := sourcefs.New([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	r := NewSourceRegistry([]string{root}, roots)
	if _, err := r.LoadUnit("Fresh", nil); err != nil {
		t.Fatal(err)
	}
	if n := r.GetCache().Size(); n != 0 {
		t.Fatalf("unscoped cache has %d units", n)
	}
	r.Clear()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(target, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Skip(err)
	}
	for _, paths := range [][]string{nil, {outside}} {
		if unit, err := r.LoadUnit("fresh", paths); unit != nil || err == nil || !strings.Contains(err.Error(), "denied") {
			t.Errorf("reused a unit outside the roots with paths %v: unit=%v, err=%v", paths, unit != nil, err)
		}
	}
}
