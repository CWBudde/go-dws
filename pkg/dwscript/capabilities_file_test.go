package dwscript

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/platform"
)

type countedFS struct {
	platform.FileSystem
	reads, writes int
}

func (fs *countedFS) ReadFile(name string) ([]byte, error) {
	fs.reads++
	return fs.FileSystem.ReadFile(name)
}

func (fs *countedFS) WriteFile(name string, data []byte) error {
	fs.writes++
	return fs.FileSystem.WriteFile(name, data)
}

type fileHost struct {
	platform.Platform
	fs      *countedFS
	lookups int
}

func (h *fileHost) FS() platform.FileSystem {
	h.lookups++
	return h.fs
}

func TestCapabilityFileAccess(t *testing.T) {
	hostModes(t, func(t *testing.T, mode Option) {
		for _, tc := range []struct {
			name        string
			read, write bool
		}{
			{"neither", false, false}, {"read", true, false}, {"write", false, true}, {"both", true, true},
		} {
			c := Capabilities{ReadFiles: tc.read, WriteFiles: tc.write}
			t.Run(tc.name+"/injected", func(t *testing.T) {
				testFileGrant(t, mode, c, &memPlatform{fs: newMemFS()}, "record.txt")
			})
			t.Run(tc.name+"/default", func(t *testing.T) {
				name := "record.txt"
				if runtime.GOOS != "js" {
					name = filepath.Join(t.TempDir(), name)
				}
				testFileGrant(t, mode, c, newHostEngine(t).Platform(), name)
			})
		}
	})
}

func testFileGrant(t *testing.T, mode Option, c Capabilities, host platform.Platform, name string) {
	t.Helper()
	raw := host.FS()
	if err := raw.WriteFile(name, []byte("original")); err != nil {
		t.Fatal(err)
	}
	h := &fileHost{Platform: host, fs: &countedFS{FileSystem: raw}}
	e := newHostEngine(t, mode, WithOutput(nil), WithCapabilities(c), WithPlatform(h))
	quoted := "'" + strings.ReplaceAll(name, "'", "''") + "'"
	const start = "Print('before');\n  "
	checkHostOperation(t, e, start+"Print(LoadTextFromFile("+quoted+"));", c.ReadFiles, "beforeoriginal", "file read", 9)
	checkHostOperation(t, e, start+"SaveTextToFile("+quoted+",'new');", c.WriteFiles, "before", "file write", 3)
	reads, writes, want := 0, 0, "original"
	if c.ReadFiles {
		reads++
	}
	if c.WriteFiles {
		writes++
		want = "new"
	}
	if h.lookups != reads+writes || h.fs.reads != reads || h.fs.writes != writes {
		t.Errorf("FS/read/write = %d/%d/%d, want %d/%d/%d", h.lookups, h.fs.reads, h.fs.writes, reads+writes, reads, writes)
	}
	if data, err := raw.ReadFile(name); err != nil || string(data) != want {
		t.Errorf("stored %q, %v, want %q", data, err, want)
	}
}

func checkHostOperation(t *testing.T, e *Engine, source string, allowed bool, output, service string, column int) {
	t.Helper()
	got, err := e.Eval(source)
	if allowed {
		if err != nil || got == nil || !got.Success || got.Output != output {
			t.Errorf("%s granted: %+v, %v, want %q", service, got, err, output)
		}
		return
	}
	var re *RuntimeError
	pos := fmt.Sprintf("[line: 2, column: %d]", column)
	if !errors.As(err, &re) || !strings.Contains(re.Message, service+" access denied") || !strings.Contains(re.Message, pos) {
		t.Errorf("want %s denial at %s, got %v", service, pos, err)
	}
	if got == nil || got.Success || got.Output != "before" {
		t.Errorf("denied %s: %+v, want partial output before", service, got)
	}
}
