package bytecode

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/interp/contracts"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/platform"
)

func compileSource(t testing.TB, src string) *Program {
	t.Helper()
	p, err := Compile(checkedModule(t, src))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func checkOutput(t testing.TB, p *Program, want string) {
	t.Helper()
	got, err := p.Run(t.Context(), t.TempDir())
	if err != nil || got.Output != want || got.Failure != nil {
		t.Fatalf("got %q, %+v, %v, want %q", got.Output, got.Failure, err, want)
	}
}

func TestRegistrySignatures(t *testing.T) {
	checkOutput(t, compileSource(t, `
 PrintLn(Trim(' 42 ')); PrintLn(Trim('a42b',1,1));
 PrintLn(Abs(42)); PrintLn(Abs(1.5));
 PrintLn(IntToStr(42)); PrintLn(StrToInt('42')); PrintLn(FloatToStr(1.5, 2));
 PrintLn(Copy('é😌abc',2,2)); PrintLn('é😌abc'.Copy(0,2));`), "42\n42\n42\n1.5\n42\n42\n1.50\n😌a\né😌\n")
	for _, fn := range []*ir.Function{
		{Builtin: true, Name: "trim", Return: ir.String, Params: []*ir.Value{{Type: ir.String}, {Type: ir.Int}}},
		{Builtin: true, Name: "abs", Return: ir.String, Params: []*ir.Value{{Type: ir.Int}}},
		{Builtin: true, Name: "savetexttofile", Return: ir.Void, Params: []*ir.Value{{Type: ir.Int}, {Type: ir.String}}},
	} {
		m := checkedModule(t, "PrintLn(42);")
		m.Functions = append(m.Functions, fn)
		if _, err := Compile(m); !errors.Is(err, backend.ErrUnsupported) {
			t.Errorf("signature %+v: %v", fn, err)
		}
	}
}

type partialWriter struct{ err error }

func (w partialWriter) Write(b []byte) (int, error) { return len(b) - 1, w.err }
func TestBytecodeWriterFailure(t *testing.T) {
	p := compileSource(t, "PrintLn(42); PrintLn(99);")
	for _, err := range []error{nil, errors.New("no space")} {
		failure, got := p.Execute(t.Context(), Options{Output: partialWriter{err}})
		if err == nil {
			err = io.ErrShortWrite
		}
		if !errors.Is(got, err) || failure == nil || failure.Message != "output write failed: "+err.Error() || failure.Line != 1 || failure.Column != 1 {
			t.Errorf("failure %+v, %v", failure, got)
		}
	}
	checkOutput(t, p, "42\n99\n")
}

type isolatedHost struct {
	platform.Platform
	store *builtins.GlobalVarStore
	fs    memoryFS
	slept time.Duration
}

func (h *isolatedHost) FS() platform.FileSystem              { return h.fs }
func (h *isolatedHost) GlobalVars() *builtins.GlobalVarStore { return h.store }
func (h *isolatedHost) Now() time.Time {
	return time.Date(2001, 6, 2, 12, 0, 0, 0, time.UTC).Add(h.slept)
}
func (h *isolatedHost) Sleep(d time.Duration) { h.slept += d }

type memoryFS map[string][]byte

func (fs memoryFS) ReadFile(p string) ([]byte, error) {
	if !fs.Exists(p) {
		return nil, os.ErrNotExist
	}
	return fs[p], nil
}
func (fs memoryFS) WriteFile(p string, data []byte) error       { fs[p] = data; return nil }
func (fs memoryFS) Exists(p string) bool                        { _, ok := fs[p]; return ok }
func (fs memoryFS) Delete(p string) error                       { delete(fs, p); return nil }
func (fs memoryFS) ListDir(string) ([]platform.FileInfo, error) { return nil, nil }

func TestBytecodeHostServices(t *testing.T) {
	p := compileSource(t, `
 SaveTextToFile('a', 'é'); PrintLn(LoadTextFromFile('a'));
 PrintLn(YearOf(Now)); Sleep(2);
 PrintLn(IncrementGlobalVar('n'));
 WriteGlobalVar('v',42); PrintLn(ReadGlobalVar('v'));`)
	host := &isolatedHost{Platform: contracts.DefaultPlatform(), store: builtins.NewGlobalVarStore(), fs: memoryFS{}}
	for i := 1; i <= 2; i++ {
		var out strings.Builder
		failure, err := p.Execute(t.Context(), Options{Platform: host, Output: &out})
		if failure != nil || err != nil || out.String() != fmt.Sprintf("é\n2001\n%d\n42\n", i) || host.slept != time.Duration(i)*2*time.Millisecond || string(host.fs["a"]) != "é" {
			t.Fatalf("run %d: %q, %+v, %v, %+v", i, out.String(), failure, err, host)
		}
	}
	dir := t.TempDir()
	p = compileSource(t, "SaveTextToFile('note','ran');")
	if r, err := p.Run(t.Context(), dir); r.Failure != nil || err != nil {
		t.Fatal(r.Failure, err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "note")); err != nil || string(got) != "ran" {
		t.Fatal(string(got), err)
	}
}

func TestBytecodeIsolatedServices(t *testing.T) {
	p := compileSource(t, "PrintLn(IncrementGlobalVar('n')); PrintLn(RandomInt(100)); SetRandSeed(0); PrintLn(RandomInt(100));")
	ctx := context.Background()
	var wg sync.WaitGroup
	for range 24 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := p.Run(ctx, "")
			if err != nil || r.Failure != nil || r.Output != "1\n4\n4\n" {
				t.Errorf("run %q, %+v, %v", r.Output, r.Failure, err)
			}
		}()
	}
	wg.Wait()
}

func TestBytecodeRandomizeUsesHostClock(t *testing.T) {
	p := compileSource(t, "Randomize; PrintLn(RandSeed); Randomize; PrintLn(RandSeed);")
	host := &isolatedHost{Platform: contracts.DefaultPlatform()}
	first := uint64(host.Now().UnixMilli())
	first ^= first << 40
	second := uint64(host.Now().UnixMilli()) ^ first
	second ^= second << 40
	want := fmt.Sprintf("%d\n%d\n", int64(first^runtime.DefaultRandSeed), int64(second^runtime.DefaultRandSeed))
	for range 2 {
		var out strings.Builder
		failure, err := p.Execute(t.Context(), Options{Platform: host, Output: &out})
		if failure != nil || err != nil || out.String() != want {
			t.Fatalf("got %q, %+v, %v, want %q", out.String(), failure, err, want)
		}
	}
}
