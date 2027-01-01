package dwscript

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/pkg/platform"
)

// memFS is an in-memory FileSystem that records every path a script touches,
// so a test can assert that the file built-ins went through the installed
// platform rather than the real disk.
type memFS struct {
	files map[string][]byte
	reads []string
	wrote []string
}

func newMemFS() *memFS {
	return &memFS{files: map[string][]byte{}}
}

func (m *memFS) ReadFile(path string) ([]byte, error) {
	m.reads = append(m.reads, path)
	data, ok := m.files[path]
	if !ok {
		return nil, errors.New("no such file: " + path)
	}
	return data, nil
}

func (m *memFS) WriteFile(path string, data []byte) error {
	m.wrote = append(m.wrote, path)
	m.files[path] = append([]byte(nil), data...)
	return nil
}

func (m *memFS) ListDir(string) ([]platform.FileInfo, error) { return nil, nil }
func (m *memFS) Delete(path string) error                    { delete(m.files, path); return nil }
func (m *memFS) Exists(path string) bool                     { _, ok := m.files[path]; return ok }

// memPlatform pairs memFS with the remaining platform services, which these
// tests do not exercise.
type memPlatform struct{ fs *memFS }

func (p *memPlatform) FS() platform.FileSystem { return p.fs }
func (p *memPlatform) Console() platform.Console {
	return nil
}
func (p *memPlatform) Now() time.Time      { return time.Unix(0, 0) }
func (p *memPlatform) Sleep(time.Duration) {}

type clockPlatform struct {
	*memPlatform
	instant time.Time
	delays  []time.Duration
	reads   int
}

func (p *clockPlatform) Now() time.Time {
	p.reads++
	return p.instant
}

func (p *clockPlatform) Sleep(delay time.Duration) {
	p.delays = append(p.delays, delay)
}

func TestWithPlatform_ClockAndSleep(t *testing.T) {
	// Return a non-UTC location so accidentally using its civil fields is visible.
	utc := time.Date(1970, time.June, 30, 23, 47, 56, 123000000, time.UTC)
	local := utc.Local()
	clock := &clockPlatform{
		memPlatform: &memPlatform{fs: newMemFS()},
		instant:     utc.In(time.FixedZone("platform", 5*3600+45*60)),
	}
	engine, err := New(WithPlatform(clock), WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, source, want string
	}{
		{"local", `
			PrintLn(YearOf(Now));
			PrintLn(YearOf(0));
			PrintLn(FormatDateTime('yyyy-mm-dd hh:nn:ss.zzz', Now));
			PrintLn(DateToStr(Date));
			PrintLn(TimeToStr(Time));
		`, "1970\n1970\n" + local.Format("2006-01-02 15:04:05.000\n2006-01-02\n15:04:05\n")},
		{"UTC", `
			PrintLn(FormatDateTime('yyyy-mm-dd hh:nn:ss.zzz', UTCDateTime));
			PrintLn(DateTimeToStr(LocalDateTimeToUTCDateTime(Now)));
			PrintLn(DateTimeToStr(UTCDateTimeToLocalDateTime(UTCDateTime)));
			PrintLn(UnixTime);
			PrintLn(UnixTimeMSec);
		`, fmt.Sprintf("1970-06-30 23:47:56.123\n1970-06-30 23:47:56\n%s\n%d\n%d\n",
			local.Format(time.DateTime), utc.Unix(), utc.UnixMilli())},
		{"two digit year", `
			FormatSettings.ShortDateFormat := 'yy-mm-dd';
			PrintLn(YearOf(StrToDate('12-01-02')));
			PrintLn(YearOf(ParseDateTime('yy-mm-dd', '12-01-02')));
		`, "1912\n1912\n"},
		{"time only", `PrintLn(TimeToStr(StrToTime('12:34', DateTimeZone.UTC)));`,
			time.Date(local.Year(), local.Month(), local.Day(), 12, 34, 0, 0, time.Local).UTC().Format("15:04:05\n")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clock.reads = 0
			got, err := engine.Eval(tc.source)
			if err != nil {
				t.Fatal(err)
			}
			if !got.Success || got.Output != tc.want {
				t.Errorf("Eval = %+v, want %q", got, tc.want)
			}
			if clock.reads == 0 {
				t.Error("did not read the installed clock")
			}
		})
	}

	t.Run("Sleep", func(t *testing.T) {
		got, err := engine.Eval(`Sleep(7); Sleep(0); Sleep(-1); Sleep(3); PrintLn('done');`)
		if err != nil || got == nil || !got.Success || got.Output != "done\n" {
			t.Fatalf("Eval = %+v, %v", got, err)
		}
		want := []time.Duration{7 * time.Millisecond, 3 * time.Millisecond}
		if !slices.Equal(clock.delays, want) {
			t.Errorf("delays = %v, want %v", clock.delays, want)
		}
	})
}

func TestWithPlatform_SleepDurationLimit(t *testing.T) {
	const maxMillis = 9_223_372_036_854
	for _, tc := range []struct {
		want   Result
		delays []time.Duration
		millis int64
	}{
		{Result{Success: true, Output: "beforeafter"}, []time.Duration{maxMillis * time.Millisecond}, maxMillis},
		{Result{Output: "before"}, nil, maxMillis + 1},
		{Result{Output: "before"}, nil, math.MaxInt64},
	} {
		t.Run(strconv.FormatInt(tc.millis, 10), func(t *testing.T) {
			clock := &clockPlatform{memPlatform: &memPlatform{fs: newMemFS()}}
			engine, err := New(WithPlatform(clock), WithOutput(nil))
			if err != nil {
				t.Fatal(err)
			}
			got, err := engine.Eval(fmt.Sprintf(`Print('before'); Sleep(%d); Print('after');`, tc.millis))
			var runtimeErr *RuntimeError
			if tc.want.Success {
				if err != nil {
					t.Errorf("unexpected error %v", err)
				}
			} else if !errors.As(err, &runtimeErr) || !strings.Contains(err.Error(), "Sleep") {
				t.Errorf("expected a Sleep runtime error, got %v", err)
			}
			if got == nil || *got != tc.want {
				t.Errorf("Eval = %+v, want %+v", got, tc.want)
			}
			if !slices.Equal(clock.delays, tc.delays) {
				t.Errorf("delays = %v, want %v", clock.delays, tc.delays)
			}
		})
	}
}

func TestEngine_DefaultPlatformClock(t *testing.T) {
	engine, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	before := time.Now().UnixMilli()
	got, err := engine.Eval(`Sleep(1); Print(UnixTimeMSec);`)
	after := time.Now().UnixMilli()
	if err != nil || got == nil || !got.Success {
		t.Fatalf("Eval = %+v, %v", got, err)
	}
	ms, err := strconv.ParseInt(got.Output, 10, 64)
	if err != nil || ms < before || ms > after {
		t.Errorf("UnixTimeMSec = %q, want between %d and %d", got.Output, before, after)
	}
}

func TestWithPlatform_FileBuiltinsUseTheInstalledFilesystem(t *testing.T) {
	fs := newMemFS()

	var out bytes.Buffer
	engine, err := New(WithPlatform(&memPlatform{fs: fs}), WithOutput(&out))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	const source = `
SaveTextToFile('greeting.txt', 'hello');
PrintLn(LoadTextFromFile('greeting.txt'));
`

	if _, err := engine.Eval(source); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if got := out.String(); got != "hello\n" {
		t.Errorf("output = %q, want %q", got, "hello\n")
	}
	// The write must have landed in the installed filesystem, not on disk.
	if got := string(fs.files["greeting.txt"]); got != "hello" {
		t.Errorf("in-memory file = %q, want %q", got, "hello")
	}
	if len(fs.wrote) != 1 || fs.wrote[0] != "greeting.txt" {
		t.Errorf("writes = %v, want exactly [greeting.txt]", fs.wrote)
	}
	if len(fs.reads) != 1 || fs.reads[0] != "greeting.txt" {
		t.Errorf("reads = %v, want exactly [greeting.txt]", fs.reads)
	}
}

// A missing file must surface as an error rather than an empty string, so a
// bad path cannot be mistaken for an empty file.
func TestWithPlatform_MissingFileIsAnError(t *testing.T) {
	engine, err := New(WithPlatform(&memPlatform{fs: newMemFS()}), WithOutput(&bytes.Buffer{}))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	_, err = engine.Eval(`PrintLn(LoadTextFromFile('absent.txt'));`)
	if err == nil {
		t.Fatal("expected an error for a missing file, got nil")
	}
	if !strings.Contains(err.Error(), "absent.txt") {
		t.Errorf("error %q does not name the missing path", err)
	}
}

// An engine created without WithPlatform still reports a usable platform, so
// callers never have to nil-check Engine.FS().
func TestEngine_DefaultPlatformIsNeverNil(t *testing.T) {
	engine, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if engine.Platform() == nil {
		t.Fatal("Platform() = nil, want the build default")
	}
	if engine.FS() == nil {
		t.Fatal("FS() = nil, want the default platform's filesystem")
	}
}

func TestWithPlatform_RejectsNil(t *testing.T) {
	if _, err := New(WithPlatform(nil)); err == nil {
		t.Fatal("expected WithPlatform(nil) to be rejected")
	}
}

// Each mode goes through the public compiler and execution entry points.
func hostModes(t *testing.T, test func(*testing.T, Option)) {
	t.Helper()
	t.Run("unchecked", func(t *testing.T) { test(t, WithTypeCheck(false)) })
	t.Run("checked", func(t *testing.T) { test(t, WithTypeCheck(true)) })
	t.Run("vm", func(t *testing.T) { test(t, WithCompileMode(CompileModeBytecode)) })
}

func hostSource(t *testing.T, dir, name, source string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func newHostEngine(t *testing.T, opts ...Option) *Engine {
	t.Helper()
	e, err := New(opts...)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func checkHostRun(t *testing.T, e *Engine, p *Program, want string) {
	t.Helper()
	got, err := e.Run(p)
	if err != nil || got == nil || !got.Success || got.Output != want {
		t.Fatalf("Run = %+v, %v, want %q", got, err, want)
	}
}

// TestHostAccessTimeline distinguishes source dependencies from script
// services. A run must see the compiled text and the live platform file.
func TestHostAccessTimeline(t *testing.T) {
	hostModes(t, func(t *testing.T, mode Option) {
		dir := t.TempDir()
		h := &clockPlatform{memPlatform: &memPlatform{fs: newMemFS()}, instant: time.Unix(42, 0)}
		var out bytes.Buffer
		e := newHostEngine(t, mode, WithPlatform(ShareGlobalVars(h)), WithOutput(&out))
		file := filepath.Join(dir, "main.dws")
		const src = "uses Stamp; {$I 'body.inc'}"
		if p, err := e.CompileNamed(file, src); p != nil || err == nil || !strings.Contains(err.Error(), "body.inc") {
			t.Fatalf("missing source: %v, %v", p, err)
		}
		body := hostSource(t, dir, "body.inc", `
			Print(UnixTime()); Sleep(3);
			SaveTextToFile('state', LoadTextFromFile('input'));
			Print(ReadGlobalVar('key'));`)
		unit := hostSource(t, dir, "Stamp.pas", `unit Stamp; interface implementation
			initialization Print('init'); WriteGlobalVar('key', 7);
			finalization Print(LoadTextFromFile('state')); end.`)
		p, err := e.CompileNamed(file, src)
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{body, unit} {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		}
		if len(h.fs.reads)+len(h.fs.wrote)+out.Len()+h.reads+len(h.delays) != 0 {
			t.Fatalf("compile touched runtime services: %+v %+v %q", h, h.fs, out.String())
		}
		h.fs.files["input"] = []byte("live")
		checkHostRun(t, e, p, "init427live")
		if out.String() != "init427live" {
			t.Fatalf("writer=%q", out.String())
		}
		if !slices.Equal(h.fs.reads, []string{"input", "state"}) || !slices.Equal(h.fs.wrote, []string{"state"}) ||
			h.reads != 1 || !slices.Equal(h.delays, []time.Duration{3 * time.Millisecond}) {
			t.Fatalf("runtime services: %+v %+v", h, h.fs)
		}
	})
}

func TestHostAccessBindings(t *testing.T) {
	hostModes(t, func(t *testing.T, mode Option) {
		var out bytes.Buffer
		e := newHostEngine(t, mode, WithOutput(&out))
		dir := t.TempDir()
		var calls int
		if err := e.RegisterFunction("HostLabel", func() string {
			calls++
			return "go"
		}); err != nil {
			t.Fatal(err)
		}
		partial := hostSource(t, dir, "part.html", `part<?pas=HostLabel()?>`)
		page, pageErr := e.CompileTemplate(`<?pas {$F 'part.html'} ?>`, TemplateOptions{IncludeDir: dir})
		callback, callErr := e.Compile("Print(HostLabel());")
		vm := e.options.CompileMode == CompileModeBytecode
		if vm {
			if page != nil || !errors.Is(pageErr, errTemplateBytecode) || callback != nil {
				t.Fatalf("VM template or binding accepted: %v, %v", pageErr, callErr)
			}
			checkHostRejection(t, callErr, 1, 7)
		} else if pageErr != nil || callErr != nil {
			t.Fatalf("template: %v, callback: %v", pageErr, callErr)
		}
		if err := os.Remove(partial); err != nil {
			t.Fatal(err)
		}
		if calls != 0 || out.Len() != 0 {
			t.Fatalf("compile called host %d times, writer=%q", calls, out.String())
		}
		if !vm {
			checkHostRun(t, e, callback, "go")
			checkHostRun(t, e, page, "partgo")
			if calls != 2 || out.String() != "gopartgo" {
				t.Fatalf("%d calls, writer=%q", calls, out.String())
			}
		}
	})
}

// Without a policy the compiler reads the host clock even when the script
// clock is injected. Only the runtime UnixTime call sees the test instant.
func TestHostAccessClockMacro(t *testing.T) {
	hostModes(t, func(t *testing.T, mode Option) {
		h := &clockPlatform{memPlatform: &memPlatform{fs: newMemFS()}, instant: time.Unix(42, 0)}
		e := newHostEngine(t, mode, WithPlatform(h), WithOutput(nil))
		start := time.Now().Unix()
		p, err := e.Compile("Print({$I %TIMESTAMP%}); Print(':'); Print(UnixTime());")
		end := time.Now().Unix()
		if err != nil || h.reads != 0 {
			t.Fatalf("compile: %v, platform reads %d", err, h.reads)
		}
		r, err := e.Run(p)
		if err != nil || r == nil || h.reads != 1 {
			t.Fatalf("run: %+v, %v, reads %d", r, err, h.reads)
		}
		stamp, now, ok := strings.Cut(r.Output, ":")
		sec, err := strconv.ParseInt(stamp, 10, 64)
		if !ok || now != "42" || err != nil || sec < start || sec > end {
			t.Fatalf("compile time and runtime = %q, want %d..%d and 42", r.Output, start, end)
		}
	})
}
