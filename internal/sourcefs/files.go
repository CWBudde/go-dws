package sourcefs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// withRoot opens a short-lived handle for the granted directory. Check its
// identity on that handle, then resolve the entire relative path through it.
// Never stat or open a candidate via its original absolute name.
func withRoot[T any](r *Roots, path string, use func(*os.Root, string) (T, error)) (result T, err error) {
	var zero T
	d, rel, err := r.locate(path)
	if err != nil {
		return zero, err
	}
	root, err := os.OpenRoot(d.path)
	if err != nil {
		return zero, fmt.Errorf("source access denied: %w", err)
	}
	defer func() {
		if closeErr := root.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()
	info, err := root.Stat(".")
	if err != nil || !os.SameFile(info, d.info) {
		return zero, fmt.Errorf("source access denied: root %q changed", d.path)
	}
	result, err = use(root, rel)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return zero, fmt.Errorf("source access denied for %q: %w", path, err)
	}
	return result, err
}

// Stat checks unit candidates within the same boundary used to read them.
func (r *Roots) Stat(path string) (os.FileInfo, error) {
	if r == nil {
		return os.Stat(path)
	}
	return withRoot(r, path, (*os.Root).Stat)
}

// ReadDir lists candidates for case-insensitive unit lookup in sorted order.
func (r *Roots) ReadDir(path string) ([]os.DirEntry, error) {
	if r == nil {
		return os.ReadDir(path)
	}
	return withRoot(r, path, func(root *os.Root, rel string) ([]os.DirEntry, error) {
		return fs.ReadDir(root.FS(), filepath.ToSlash(rel))
	})
}

// ReadFile loads a source or include. Nil preserves ordinary host lookup.
func (r *Roots) ReadFile(path string) ([]byte, error) {
	if r == nil {
		return os.ReadFile(path)
	}
	return withRoot(r, path, readFile)
}

func readFile(root *os.Root, rel string) ([]byte, error) {
	return fs.ReadFile(root.FS(), filepath.ToSlash(rel))
}

// ReadWithin keeps the template's narrower directory boundary even when
// the enclosing source grant covers more. A subdirectory may itself be a link.
func (r *Roots) ReadWithin(dir, name string) ([]byte, error) {
	if dir == "" {
		return nil, errors.New("no include root configured")
	}
	if !filepath.IsLocal(name) {
		return nil, fmt.Errorf("path %q outside configured root", name)
	}
	name = filepath.Clean(name)
	if r == nil {
		root, err := os.OpenRoot(dir)
		if err != nil {
			return nil, err
		}
		data, err := readFile(root, name)
		return data, errors.Join(err, root.Close())
	}
	return withRoot(r, dir, func(root *os.Root, rel string) ([]byte, error) {
		if rel == "." {
			return readFile(root, name)
		}
		child, err := root.OpenRoot(rel)
		if err != nil {
			return nil, err
		}
		data, err := readFile(child, name)
		return data, errors.Join(err, child.Close())
	})
}
