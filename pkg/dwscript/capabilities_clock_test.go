package dwscript

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func testClock() *clockPlatform {
	return &clockPlatform{memPlatform: &memPlatform{fs: newMemFS()}, instant: time.Unix(42, 0)}
}

func TestCapabilityTime(t *testing.T) {
	hostModes(t, func(t *testing.T, mode Option) {
		for _, grant := range []Capabilities{{}, {Clock: true}, {Sleep: true}, {Clock: true, Sleep: true}} {
			t.Run(fmt.Sprintf("clock=%t/sleep=%t", grant.Clock, grant.Sleep), func(t *testing.T) {
				h := testClock()
				e := newHostEngine(t, mode, WithPlatform(h), WithOutput(nil), WithCapabilities(grant))
				const start = "Print('before');\n  "
				checkHostOperation(t, e, start+"Print(UnixTime());", grant.Clock, "before42", "clock", 9)
				checkHostOperation(t, e, start+"Sleep(3);", grant.Sleep, "before", "sleep", 3)
				checkHostOperation(t, e, start+"Sleep(-1); Sleep(0); Print(YearOf(EncodeDate(2000,1,1)));", true, "before2000", "pure", 0)
				reads := 0
				if grant.Clock {
					reads++
				}
				var delays []time.Duration
				if grant.Sleep {
					delays = []time.Duration{3 * time.Millisecond}
				}
				if h.reads != reads || !slices.Equal(h.delays, delays) {
					t.Errorf("reads/delays = %d/%v, want %d/%v", h.reads, h.delays, reads, delays)
				}
			})
		}
	})
}

func TestImplicitClockReads(t *testing.T) {
	hostModes(t, func(t *testing.T, mode Option) {
		h := testClock()
		denied := newHostEngine(t, mode, WithPlatform(h), WithOutput(nil), WithCapabilities(Capabilities{}))
		allowed := newHostEngine(t, mode, WithPlatform(h), WithOutput(nil), WithCapabilities(Capabilities{Clock: true}))
		for _, tc := range []struct {
			name, setup, call string
			column            int
		}{
			{"local", "", "Print(Now());", 9},
			{"date", "", "Print(Date());", 9},
			{"time", "", "Print(Time());", 9},
			{"UTC", "", "Print(UTCDateTime());", 9},
			{"milliseconds", "", "Print(UnixTimeMSec());", 9},
			{"zero date", "", "Print(YearOf(0));", 9},
			{"seed", "", "Randomize();", 3},
			{"year window", "", "Print(ParseDateTime('yy-mm-dd','12-01-02'));", 9},
			{"default year window", "FormatSettings.ShortDateFormat := 'yy-mm-dd';", "Print(StrToDateDef('12-01-02', 1));", 9},
			{"time zone", "", "Print(StrToTime('12:34', DateTimeZone.UTC));", 9},
		} {
			t.Run(tc.name, func(t *testing.T) {
				source := tc.setup + "Print('before');\n  " + tc.call
				h.reads = 0
				checkHostOperation(t, denied, source, false, "", "clock", tc.column)
				if h.reads != 0 {
					t.Errorf("used clock %d times on denial", h.reads)
				}
				h.reads = 0
				if got, err := allowed.Eval(source); err != nil || got == nil || !got.Success || h.reads != 1 {
					t.Errorf("granted: %+v, %v, reads %d, want one", got, err, h.reads)
				}
			})
		}
	})
}

func TestCapabilityTimeMacros(t *testing.T) {
	const src = "Print({$I %TIMESTAMP%}); Print({$I %DATE%}); Print({$I %TIME%});"
	hostModes(t, func(t *testing.T, mode Option) {
		h := testClock()
		denied := newHostEngine(t, mode, WithPlatform(h), WithOutput(nil), WithCapabilities(Capabilities{}))
		allowed := newHostEngine(t, mode, WithPlatform(h), WithOutput(nil), WithCapabilities(Capabilities{Clock: true}))
		for _, macro := range []string{"DATE", "time", "TIMESTAMP"} {
			s := "Print(1);\nPrint({$I %" + macro + "%});"
			_, err := denied.Parse(s)
			requireClockDiagnostic(t, err)
			p, err := denied.Compile(s)
			requireClockDiagnostic(t, err)
			if p != nil {
				t.Error("unexpected program for denied " + macro)
			}
		}
		if result, err := denied.Eval("{$IFDEF NEVER_DEFINED}" + src + "{$ENDIF} Print('ok');"); err != nil || result == nil || result.Output != "ok" || h.reads != 0 {
			t.Errorf("inactive or denied macro used clock: %+v, %v, reads %d", result, err, h.reads)
		}
		if _, err := allowed.Parse(src); err != nil || h.reads != 3 {
			t.Errorf("Parse: %v, reads %d", err, h.reads)
		}
		h.reads = 0
		p, err := allowed.Compile(src)
		if err != nil || h.reads != 3 {
			t.Fatalf("Compile: %v, reads %d", err, h.reads)
		}
		checkHostRun(t, denied, p, "42"+h.instant.Local().Format("2006-01-0215:04:05"))
		if h.reads != 3 {
			t.Errorf("Run re-evaluated macros: %d reads", h.reads)
		}
	})
}

func requireClockDiagnostic(t *testing.T, err error) {
	t.Helper()
	var ce *CompileError
	if !errors.As(err, &ce) || len(ce.Errors) == 0 || ce.Errors[0].Line != 2 || ce.Errors[0].Column <= 0 || !strings.Contains(err.Error(), "clock access denied") {
		t.Errorf("want clock denial at line 2, got %v", err)
	}
}
