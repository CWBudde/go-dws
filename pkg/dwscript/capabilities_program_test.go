package dwscript

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/bytecode"
)

type programService struct {
	name, call, output string
	grant              Capabilities
}

var programServices = []programService{
	{"file read", "Print(LoadTextFromFile('data'));", "live", Capabilities{ReadFiles: true}},
	{"file write", "SaveTextToFile('data','updated');", "", Capabilities{WriteFiles: true}},
	{"clock", "Print(UnixTime());", "42", Capabilities{Clock: true}},
	{"sleep", "Sleep(2);", "", Capabilities{Sleep: true}},
	{"shared state", "Print(IncrementGlobalVar('key'));", "1", Capabilities{SharedState: true}},
}

func (s programService) source() string { return "Print('before');\n" + s.call }

func (s programService) engine(t *testing.T, mode Option, allowed bool) (*Engine, *stateHost) {
	t.Helper()
	h := testClock()
	h.fs.files["data"] = []byte("live")
	host := &stateHost{Platform: h, store: builtins.NewGlobalVarStore()}
	var grants Capabilities
	if allowed {
		grants = s.grant
	}
	return newHostEngine(t, mode, WithPlatform(host), WithCapabilities(grants), WithOutput(nil)), host
}

// Check the live host separately from the result. A denial must leave every
// service untouched, including a different compiler's granted services.
func (s programService) checkCalls(t *testing.T, host *stateHost, allowed bool) {
	t.Helper()
	h := host.Platform.(*clockPlatform)
	count := host.calls + h.reads + len(h.delays) + len(h.fs.reads) + len(h.fs.wrote)
	want, data := 0, "live"
	if allowed {
		want = 1
		if s.grant.WriteFiles {
			data = "updated"
		}
	}
	if count != want || string(h.fs.files["data"]) != data {
		t.Errorf("host calls=%d, file=%q, want %d/%q", count, h.fs.files["data"], want, data)
	}
}

// Compile on the opposite policy from the first execution. Change policy
// twice on the same program, including the first (lazy) bytecode lowering.
func TestCapabilityProgramServices(t *testing.T) {
	hostModes(t, func(t *testing.T, mode Option) {
		checking := WithTypeCheck(newHostEngine(t, mode).options.TypeCheck)
		for _, service := range programServices {
			for _, grant := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/compile=%t", service.name, grant), func(t *testing.T) {
					compiler, host := service.engine(t, checking, grant)
					p, err := compiler.Compile(service.source())
					if err != nil {
						t.Fatal(err)
					}
					for _, allow := range []bool{!grant, grant, !grant} {
						runner, live := service.engine(t, mode, allow)
						if allow {
							checkHostRun(t, runner, p, "before"+service.output)
						} else {
							r, err := runner.Run(p)
							if err == nil || !strings.Contains(err.Error(), service.name+" access denied") ||
								r == nil || r.Success || r.Output != "before" {
								t.Fatalf("denied Run: %+v, %v", r, err)
							}
						}
						service.checkCalls(t, live, allow)
						service.checkCalls(t, host, false)
					}
				})
			}
		}
	})
}

func (s programService) artifact(t *testing.T, allow bool) []byte {
	t.Helper()
	compiler, host := s.engine(t, WithCompileMode(CompileModeBytecode), allow)
	p, err := compiler.Compile(s.source())
	if err != nil {
		t.Fatal(err)
	}
	code, err := p.checkedBytecode()
	if err != nil {
		t.Fatal(err)
	}
	data, err := code.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	s.checkCalls(t, host, false)
	return data
}

func TestCapabilityDWCServices(t *testing.T) {
	for _, service := range programServices {
		t.Run(service.name, func(t *testing.T) {
			data := service.artifact(t, true)
			if !bytes.Equal(data, service.artifact(t, false)) {
				t.Fatal("DWC depends on the compiler's runtime grants")
			}
			code, err := bytecode.Load(data)
			if err != nil {
				t.Fatal(err)
			}
			for _, allow := range []bool{false, true, false} {
				e, h := service.engine(t, WithCompileMode(CompileModeBytecode), allow)
				var out strings.Builder
				failure, err := code.Execute(t.Context(), bytecode.Options{Platform: h, Access: e.access, Output: &out})
				if err != nil {
					t.Fatal(err)
				}
				if allow {
					if failure != nil || out.String() != "before"+service.output {
						t.Errorf("granted DWC: %v, %q", failure, out.String())
					}
				} else if failure == nil || !strings.Contains(failure.Diagnostic(), service.name+" access denied") ||
					!strings.Contains(failure.Diagnostic(), "line: 2,") || out.String() != "before" {
					t.Errorf("denied DWC: %v, %q", failure, out.String())
				}
				service.checkCalls(t, h, allow)
			}
		})
	}
}

func TestCapabilityProgramHost(t *testing.T) {
	calls := 0
	host := map[string]any{"GoValue": func() int64 { calls++; return 42 }}
	compiler := typedHostEngine(t, host, hostCalls())
	const src = "Print(GoValue());"
	p, err := compiler.Compile(src)
	if err != nil {
		t.Fatal(err)
	}
	page, err := compiler.CompileTemplate("<?pas= GoValue() ?>", TemplateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	vm := typedHostEngine(t, host, hostCalls("GoValue"), WithCompileMode(CompileModeBytecode))
	for _, run := range []func() (*Result, error){
		func() (*Result, error) { return vm.Run(p) },
		func() (*Result, error) { return vm.Eval(src) },
	} {
		got, err := run()
		checkHostRejection(t, err, 1, 7)
		if got != nil || calls != 0 {
			t.Errorf("unsupported binding returned %+v, calls=%d", got, calls)
		}
	}
	other := 0
	allowed := typedHostEngine(t, map[string]any{"GoValue": func() int64 { other++; return 7 }}, hostCalls("GoValue"))
	for _, prog := range []*Program{p, page} {
		checkHostRun(t, allowed, prog, "7")
		r, err := compiler.Run(prog)
		requireHostError(t, err, "GoValue", "access denied")
		if r != nil {
			t.Errorf("denied preflight returned %+v", r)
		}
	}
	if calls != 0 || other != 2 {
		t.Errorf("compiler calls=%d, runner calls=%d", calls, other)
	}
}
