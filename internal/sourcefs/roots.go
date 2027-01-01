// Package sourcefs confines compiler dependency lookups to host directories.
// It is independent of the platform used for runtime file operations.
package sourcefs

import (
	"fmt"
	"os"
	"path/filepath"
)

// Roots records the directories selected by the host at engine construction.
// A non-nil empty set grants no dependencies.
type Roots struct {
	dirs []directory
}

type directory struct {
	info os.FileInfo
	path string
}

// New resolves the host's paths once, so a later chdir cannot change the grant.
func New(paths []string) (*Roots, error) {
	r := &Roots{}
	for _, path := range paths {
		if path == "" {
			return nil, fmt.Errorf("empty source root")
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(abs)
		if err != nil {
			return nil, fmt.Errorf("source root: %w", err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("source root %q is not a directory", path)
		}
		for _, prev := range r.dirs {
			if os.SameFile(prev.info, info) {
				return nil, fmt.Errorf("duplicate source root %q", path)
			}
		}
		r.dirs = append(r.dirs, directory{info: info, path: abs})
	}
	return r, nil
}

// Paths returns a copy in search order.
func (r *Roots) Paths() []string {
	paths := make([]string, len(r.dirs))
	for i, d := range r.dirs {
		paths[i] = d.path
	}
	return paths
}

// locate selects a root lexically. Every subsequent filesystem operation
// must use the root handle, since a local path can contain symlinks.
func (r *Roots) locate(path string) (directory, string, error) {
	for _, d := range r.dirs {
		rel, err := filepath.Rel(d.path, path)
		if err == nil && filepath.IsLocal(rel) {
			return d, rel, nil
		}
	}
	return directory{}, "", fmt.Errorf("source access denied for %q", path)
}

// UnitPaths checks explicit search paths after all options have been applied.
func (r *Roots) UnitPaths(paths []string) ([]string, error) {
	result := make([]string, len(paths))
	for i, path := range paths {
		if path == "" {
			return nil, fmt.Errorf("empty unit search path")
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		if _, _, err := r.locate(abs); err != nil {
			return nil, fmt.Errorf("unit search path: %w", err)
		}
		result[i] = abs
	}
	return result, nil
}
