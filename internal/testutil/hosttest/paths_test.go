package hosttest

import (
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/dwscript/filepaths"
	"github.com/cwbudde/go-dws/pkg/platform"
)

func runPaths(d driver) result {
	e, err := offline([]string{"System.FilePaths"})
	if err != nil {
		return result{d.name, unavailable, err.Error()}
	}
	if err := filepaths.Register(e); err != nil {
		return result{d.name, unavailable, err.Error()}
	}
	return execute(d, e)
}

func TestPathDrivers(t *testing.T) {
	t.Run("control", func(t *testing.T) {
		if got := runPaths(driver{source: `Print('z:\foo\bar');`, want: `z:\foo\bar`}); got.state != matched {
			t.Fatalf("%s: %s", got.state, got.detail)
		}
	})
	for _, name := range []string{"changefileext", "extract"} {
		t.Run(name, func(t *testing.T) {
			if got := runPaths(fixture(t, "FunctionsFile/"+name)); got.state != matched {
				t.Fatalf("%s: %s", got.state, got.detail)
			}
		})
	}
}

// A call to FS is already a failure, even without a subsequent read.
// The positive control proves that the engine uses this particular host.
type pathHost struct {
	platform.Platform
	platform.FileSystem
	calls int
}

func (h *pathHost) FS() platform.FileSystem         { h.calls++; return h }
func (h *pathHost) ReadFile(string) ([]byte, error) { return []byte("read"), nil }

func TestPathNoFileAccess(t *testing.T) {
	for _, allow := range []bool{false, true} {
		h := new(pathHost)
		e, err := dwscript.New(dwscript.WithDWScriptCompatibility(true), dwscript.WithOutput(nil), dwscript.WithPlatform(h), dwscript.WithCapabilities(dwscript.Capabilities{
			HostUnits: []string{"System.FilePaths"}, ReadFiles: allow, WriteFiles: allow,
		}))
		if err != nil {
			t.Fatal(err)
		}
		if err := filepaths.Register(e); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"changefileext", "extract"} {
			if got := execute(fixture(t, "FunctionsFile/"+name), e); got.state != matched {
				t.Errorf("%s (files %t): %s %s", name, allow, got.state, got.detail)
			}
		}
		if h.calls != 0 {
			t.Errorf("path calls reached FS %d times with files %t", h.calls, allow)
		}
		r, err := e.Eval(`Print(LoadTextFromFile('control'));`)
		if allow {
			if err != nil || r.Output != "read" || h.calls != 1 {
				t.Errorf("read control: %+v, %v, %d calls", r, err, h.calls)
			}
		} else if err == nil || h.calls != 0 {
			t.Errorf("denied control: %+v, %v, %d calls", r, err, h.calls)
		}
	}
}
