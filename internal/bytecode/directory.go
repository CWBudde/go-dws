package bytecode

import (
	"errors"
	"io"
	"os"

	"github.com/cwbudde/go-dws/internal/interp/contracts"
	"github.com/cwbudde/go-dws/pkg/platform"
)

// The harness runs in-process, so changing the working directory would race
// with other programs. A rooted filesystem also confines links and "..".
type directoryHost struct {
	platform.Platform
	root *os.Root
}

func newDirectoryHost(dir string) (*directoryHost, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	return &directoryHost{Platform: contracts.DefaultPlatform(), root: root}, nil
}

func (h *directoryHost) FS() platform.FileSystem { return h }
func (h *directoryHost) ReadFile(name string) ([]byte, error) {
	f, err := h.root.Open(name)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(f)
	return data, errors.Join(err, f.Close())
}
func (h *directoryHost) WriteFile(name string, data []byte) error {
	f, err := h.root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}
func (h *directoryHost) ListDir(name string) ([]platform.FileInfo, error) {
	dir, err := h.root.Open(name)
	if err != nil {
		return nil, err
	}
	files, err := dir.Readdir(-1)
	err = errors.Join(err, dir.Close())
	if err != nil {
		return nil, err
	}
	entries := make([]platform.FileInfo, len(files))
	for i, f := range files {
		entries[i] = platform.FileInfo{Name: f.Name(), Size: f.Size(), IsDir: f.IsDir(), ModTime: f.ModTime()}
	}
	return entries, nil
}
func (h *directoryHost) Delete(name string) error { return h.root.Remove(name) }
func (h *directoryHost) Exists(name string) bool  { _, err := h.root.Stat(name); return err == nil }
