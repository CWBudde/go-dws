//go:build !js

package dwscript

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/builtins"
)

func TestCapabilityPrivateUnits(t *testing.T) {
	dir := t.TempDir()
	for i, unit := range []string{"CapLeft", "CapRight"} {
		src := fmt.Sprintf(`unit %s;
   interface procedure Show;
   implementation
   function %[1]sMissing: Integer;
   begin Print('default'); Result := 0 end;
   procedure Show;
   begin
    Print(ReadPrivateVar('p', %[1]sMissing()));
    Print(WritePrivateVar('p', %[2]d));
    Print(ReadPrivateVar('p', %[1]sMissing()));
    Print(PrivateVarsNames('*').Join(','));
   end;
   end.`, unit, i+1)
		hostSource(t, dir, unit+".pas", src)
		builtins.DefaultPrivateVars.Write(unit, "p", builtins.GlobalVarValue{Kind: builtins.GlobalVarInteger, Int: 99}, 0)
		t.Cleanup(func() { builtins.DefaultPrivateVars.Cleanup(unit, "*") })
	}
	const src = "uses CapLeft, CapRight; CapLeft.Show; CapRight.Show; CapLeft.Show;"
	const want = "default0True1pdefault0True2p1False1p"
	shared := ShareGlobalVars(testClock())
	for _, checked := range []bool{false, true} {
		t.Run(fmt.Sprintf("checked=%t", checked), func(t *testing.T) {
			create := func() *Engine {
				return newHostEngine(t, WithTypeCheck(checked), WithOutput(nil), WithPlatform(shared), WithCapabilities(Capabilities{SharedState: true, SourceRoots: []string{dir}}))
			}
			for i := range 2 {
				e := create()
				p, err := e.Compile(src)
				if err != nil {
					t.Fatal(err)
				}
				t.Run(fmt.Sprint(i), func(t *testing.T) {
					t.Parallel()
					for range 2 {
						checkHostRun(t, e, p, want)
					}
				})
			}
		})
	}
	for _, unit := range []string{"CapLeft", "CapRight"} {
		if v, ok := builtins.DefaultPrivateVars.Read(unit, "p"); !ok || v.Int != 99 {
			t.Errorf("%s process state changed: %+v", unit, v)
		}
	}
}

func TestCapabilityPrivateDenials(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct{ op, want string }{
		{"Print(ReadPrivateVar('p', Missing()))", "beforedefault0"},
		{"Print(WritePrivateVar('p',2))", "beforeTrue"},
		{"Print(PrivateVarsNames('*').Join(','))", "before"},
		{"CleanupPrivateVars()", "before"},
	} {
		t.Run(tc.op, func(t *testing.T) {
			hostSource(t, root, "CapUnit.pas", `unit CapUnit; interface implementation
    function Missing: Integer; begin Print('default'); Result:=0 end;
    initialization Print('before');
    `+tc.op+"; end.")
			for _, checked := range []bool{false, true} {
				create := func(grant bool) *Engine {
					return newHostEngine(t, WithOutput(nil), WithTypeCheck(checked), WithCapabilities(Capabilities{SourceRoots: []string{root}, SharedState: grant}))
				}
				const source = "uses CapUnit;"
				denied := create(false)
				result, err := denied.Eval(source)
				var re *RuntimeError
				if !errors.As(err, &re) || !strings.Contains(err.Error(), "shared state access denied") || !strings.Contains(err.Error(), "line: 4") || result == nil || result.Output != "before" {
					t.Errorf("checked=%t: denied private operation: %+v, %v", checked, result, err)
				}
				runSource(t, create(true), "", source, tc.want)
			}
		})
	}
}

type advancingClock struct{ *clockPlatform }

func (h *advancingClock) Sleep(d time.Duration) {
	h.clockPlatform.Sleep(d)
	h.instant = h.instant.Add(d)
}

func TestCapabilityLocalExpiry(t *testing.T) {
	hostModes(t, func(t *testing.T, mode Option) {
		h := &advancingClock{testClock()}
		e := newHostEngine(t, mode, WithPlatform(h), WithOutput(nil),
			WithCapabilities(Capabilities{SharedState: true, Clock: true, Sleep: true}))
		runSource(t, e, "", `
			Print(IncrementGlobalVar('value',2,1));
			Sleep(999); Print(ReadGlobalVarDef('value',0));
			Sleep(1); Print(ReadGlobalVarDef('value',0));`, "220")
		if h.reads != 3 || len(h.delays) != 2 {
			t.Errorf("reads=%d delays=%v", h.reads, h.delays)
		}
		if e.options.CompileMode == CompileModeAST {
			runSource(t, e, "", `
				WriteGlobalVar('value',4,1);
				var snapshot:=SaveGlobalVarsToString();
				CleanupGlobalVars();
				LoadGlobalVarsFromString(snapshot);
				Print(ReadGlobalVarDef('value',0));
				Sleep(1000); Print(ReadGlobalVarDef('value',0));`, "40")
		}
	})
}

func TestCapabilityPrivateExpiry(t *testing.T) {
	root := t.TempDir()
	hostSource(t, root, "CapExpiry.pas", `unit CapExpiry; interface implementation
 initialization Print('before');
 WritePrivateVar('p',4,1);
 Print(ReadPrivateVar('p',0));
 Sleep(1000);
 Print(ReadPrivateVar('p',0));
 end.`)
	for _, checked := range []bool{false, true} {
		for _, grant := range []bool{false, true} {
			h := &advancingClock{testClock()}
			e := newHostEngine(t, WithPlatform(h), WithOutput(nil), WithTypeCheck(checked), WithCapabilities(Capabilities{SharedState: true, Clock: grant, Sleep: true, SourceRoots: []string{root}}))
			r, err := e.Eval("uses CapExpiry;")
			if grant {
				if err != nil || r == nil || r.Output != "before40" || h.reads != 3 || len(h.delays) != 1 {
					t.Errorf("granted: %+v %v, reads=%d delays=%v", r, err, h.reads, h.delays)
				}
			} else if err == nil || !strings.Contains(err.Error(), "clock access denied") || r == nil || r.Output != "before" || h.reads != 0 || len(h.delays) != 0 {
				t.Errorf("denied: %+v %v, reads=%d delays=%v", r, err, h.reads, h.delays)
			}
		}
	}
}
