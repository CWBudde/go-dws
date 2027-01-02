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

// Raising the phase requires every driver through that phase to have a
// working installation. Future suites stay visible and earn no passes.
const activeThrough = 26

var installed = map[string]func(driver) result{
	"External":             runExternal,
	"DelegateLib":          runDelegate,
	"WebLib":               runWebRequest,
	"ClassesLib":           runClasses,
	"IniFileLib":           runIniFile,
	"FunctionsFile":        runPaths,
	"FunctionsRTTI":        runRTTI,
	"FunctionsMathComplex": runNumeric,
	"FunctionsMath3D":      runNumeric,
	"BigInteger":           runNumeric,
	"LinqJSON":             runJSONQuery,
	"TimeSeriesLib":        runTimeSeries,
	"TabularLib":           runTabular,
}

func compare(drivers []driver, libraries map[string]func(driver) result) []result {
	rows := make([]result, 0, len(drivers))
	for _, d := range drivers {
		suite, _, _ := strings.Cut(d.name, "/")
		run := libraries[suite]
		switch {
		case d.phase > activeThrough:
			rows = append(rows, result{d.name, planned, d.services})
		case run == nil:
			rows = append(rows, result{d.name, unavailable, d.services})
		default:
			rows = append(rows, run(d))
		}
	}
	return rows
}

func execute(d driver, e *dwscript.Engine) result {
	return executeOn(d, e, e)
}

func executeOn(d driver, compiler, runner *dwscript.Engine) result {
	if compiler == nil || runner == nil {
		return result{d.name, unavailable, d.services}
	}
	var messages []string
	p, err := compiler.CompileWithDiagnostics("", d.source, func(message dwscript.Diagnostic) {
		messages = append(messages, message.Rendered)
	})
	if err != nil {
		return result{d.name, compileFailed, err.Error()}
	}
	var prefix string
	suite, _, _ := strings.Cut(d.name, "/")
	if _, numeric := numericLibraries[suite]; numeric && d.setup == "UdwsFunctionsTests.pas" {
		prefix, err = fixtureDiagnostics(d.name, strings.Join(messages, "\n"))
		if err != nil {
			return result{d.name, mismatch, err.Error()}
		}
	} else if d.setup == "ULinqJsonTests.pas" || d.setup == "UdwsTimeSeriesTests.pas" || d.setup == "UdwsTabularTests.pas" {
		// These harnesses require a clean compilation, apart from the
		// embedding API's additional capitalization hints.
		if got, want := strings.Join(messages, "\n"), embeddingHints[d.name]; got != want {
			return result{d.name, mismatch, fmt.Sprintf("compiler messages: got %q, want %q", got, want)}
		}
	} else if d.setup == "UBigIntegerTests.pas" && len(messages) != 0 {
		// UBigIntegerTests prepends prog.Msgs.AsInfo to each execution.
		prefix = strings.Join(messages, "\n") + "\n"
	}
	for i := 1; i <= 2; i++ {
		out, err := runner.Run(p)
		if err != nil {
			return result{d.name, runFailed, fmt.Sprintf("run %d: %v", i, err)}
		}
		if out == nil || !out.Success {
			return result{d.name, runFailed, fmt.Sprintf("run %d: no successful result", i)}
		}
		if got := strings.ReplaceAll(prefix+out.Output, "\r\n", "\n"); got != d.want {
			return result{d.name, mismatch, fmt.Sprintf("run %d: got %q, want %q", i, got, d.want)}
		}
	}
	return result{d.name, matched, ""}
}

// A planned phase cannot pad the pass count or hide a missing installation.
func checkReport(drivers []driver, rows []result, through int) error {
	pending := make(map[string]status, len(drivers))
	for _, d := range drivers {
		if _, ok := pending[d.name]; ok {
			return fmt.Errorf("duplicate driver %s", d.name)
		}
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
