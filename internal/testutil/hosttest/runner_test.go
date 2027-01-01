package hosttest

import (
	"fmt"
	"strings"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

type status string

const (
	planned       status = "planned"
	unavailable   status = "service unavailable"
	compileFailed status = "compilation failed"
	runFailed     status = "execution failed"
	mismatch      status = "output mismatch"
	matched       status = "matched"
)

type result struct {
	name   string
	state  status
	detail string
}

func execute(d driver, e *dwscript.Engine) result {
	if e == nil {
		return result{d.name, unavailable, d.services}
	}
	p, err := e.Compile(d.source)
	if err != nil {
		return result{d.name, compileFailed, err.Error()}
	}
	for i := 1; i <= 2; i++ {
		out, err := e.Run(p)
		if err != nil {
			return result{d.name, runFailed, fmt.Sprintf("run %d: %v", i, err)}
		}
		if got := strings.ReplaceAll(out.Output, "\r\n", "\n"); got != d.want {
			return result{d.name, mismatch, fmt.Sprintf("run %d: got %q, want %q", i, got, d.want)}
		}
	}
	return result{d.name, matched, ""}
}

// A planned phase cannot pad the pass count or hide a missing installation.
func checkReport(drivers []driver, rows []result, through int) error {
	pending := make(map[string]status, len(drivers))
	for _, d := range drivers {
		want := matched
		if d.phase > through {
			want = planned
		}
		pending[d.name] = want
	}
	for _, row := range rows {
		want, ok := pending[row.name]
		if !ok {
			return fmt.Errorf("unexpected or duplicate result for %s", row.name)
		}
		if row.state != want {
			return fmt.Errorf("%s: got %s, want %s: %s", row.name, row.state, want, row.detail)
		}
		delete(pending, row.name)
	}
	for _, d := range drivers {
		if _, missing := pending[d.name]; missing {
			return fmt.Errorf("missing result for %s", d.name)
		}
	}
	return nil
}

// Scripts get only the listed in-memory units and calls. The runner,
// outside the engine, loads the driver and its expected output.
func offline(units []string, calls ...string) (*dwscript.Engine, error) {
	return dwscript.New(dwscript.WithDWScriptCompatibility(true), dwscript.WithOutput(nil),
		dwscript.WithCapabilities(dwscript.Capabilities{HostUnits: units, HostCalls: calls}))
}
