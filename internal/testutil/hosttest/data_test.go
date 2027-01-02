package hosttest

import (
	"database/sql"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/dwscript/tabular"
	"github.com/cwbudde/go-dws/pkg/dwscript/timeseries"
	"github.com/cwbudde/go-dws/pkg/platform"
)

const (
	seriesUnit = "System.Data.TimeSeries"
	tableUnit  = "System.Data.Tabular"
)

// Only the test harness reads the fixtures. Count even an attempt by
// the compiler or runner to obtain a filesystem.
type dataPlatform struct {
	*fixtureconfig.ScriptClock
	lookups atomic.Int32
}

func (p *dataPlatform) FS() platform.FileSystem {
	p.lookups.Add(1)
	return nil
}

func (p *dataPlatform) engine(grants dwscript.Capabilities, libraries ...func(*dwscript.Engine) error) (*dwscript.Engine, error) {
	e, err := dwscript.New(dwscript.WithDWScriptCompatibility(true), dwscript.WithOutput(nil),
		dwscript.WithCapabilities(grants), dwscript.WithPlatform(p))
	if err != nil {
		return nil, err
	}
	for _, register := range libraries {
		if err := register(e); err != nil {
			return nil, err
		}
	}
	return e, nil
}

func runData(d driver, unit string, register func(*dwscript.Engine) error) result {
	host := &dataPlatform{ScriptClock: fixtureconfig.NewScriptClock()}
	compiler, err := host.engine(dwscript.Capabilities{}, register)
	if err != nil {
		return result{d.name, unavailable, err.Error()}
	}
	runner, err := host.engine(dwscript.Capabilities{HostUnits: []string{unit}}, register)
	if err != nil {
		return result{d.name, unavailable, err.Error()}
	}
	row := executeOn(d, compiler, runner)
	if drivers, lookups := sql.Drivers(), host.lookups.Load(); len(drivers) != 0 || lookups != 0 {
		return result{d.name, runFailed, fmt.Sprintf("SQL drivers %q, filesystem lookups %d", drivers, lookups)}
	}
	return row
}

func TestHostDataOffline(t *testing.T) {
	host := &dataPlatform{ScriptClock: fixtureconfig.NewScriptClock()}
	e, err := host.engine(dwscript.Capabilities{HostUnits: []string{seriesUnit, tableUnit}}, timeseries.Register, tabular.Register)
	if err != nil {
		t.Fatal(err)
	}
	for op, source := range map[string]string{
		"file read":  "Print(LoadTextFromFile('data.txt'));",
		"file write": "SaveTextToFile('data.txt','x');",
	} {
		if _, err := e.Eval("uses System.Data.TimeSeries; " + source); err == nil || !strings.Contains(err.Error(), op+" access denied") {
			t.Errorf("%s: %v", op, err)
		}
	}
	// The sibling programs require a database service, even with both
	// in-memory units registered and granted.
	n := 0
	for _, s := range manifest {
		if s.folder != "TabularLib" {
			continue
		}
		for _, name := range s.excluded {
			source, err := read(os.DirFS(root), s.folder+"/"+name+".pas")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = e.Compile(source); err == nil || !strings.Contains(err.Error(), `Unknown name "DataBase"`) {
				t.Errorf("%s: expected unknown DataBase, got %v", name, err)
			}
			n++
		}
	}
	if n != 15 || host.lookups.Load() != 0 || len(sql.Drivers()) != 0 {
		t.Fatalf("%d SQLite scripts, %d filesystem lookups, SQL drivers %q", n, host.lookups.Load(), sql.Drivers())
	}
}

// Compile once with both libraries. Changing just one permission or
// installation on the executing engine must fail before the first Print.
func TestHostDataGrants(t *testing.T) {
	host := &dataPlatform{ScriptClock: fixtureconfig.NewScriptClock()}
	grants := []string{seriesUnit, tableUnit}
	both := []func(*dwscript.Engine) error{timeseries.Register, tabular.Register}
	compiler, err := host.engine(dwscript.Capabilities{HostUnits: grants}, both...)
	if err != nil {
		t.Fatal(err)
	}
	program, err := compiler.Compile(`uses System.Data.TimeSeries;
        Print('start');
        var ts:=new TimeSeries;
        var tab:=new TabularData;
        Print(ts.SequenceCount);
        Print(tab.DropColumn('v'));`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, problem string
		grants        []string
		install       []func(*dwscript.Engine) error
	}{
		{"missing time series", "not registered", grants, []func(*dwscript.Engine) error{tabular.Register}},
		{"missing table", "not registered", grants, []func(*dwscript.Engine) error{timeseries.Register}},
		{"deny time series", "denied", []string{tableUnit}, both},
		{"deny table", "denied", []string{seriesUnit}, both},
		{"allow both", "", grants, both},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner, err := host.engine(dwscript.Capabilities{HostUnits: tc.grants}, tc.install...)
			if err != nil {
				t.Fatal(err)
			}
			out, err := runner.Run(program)
			if tc.problem != "" {
				if err == nil || !strings.Contains(err.Error(), tc.problem) || out != nil {
					t.Fatalf("got %+v, %v, want %s before execution", out, err, tc.problem)
				}
			} else if err != nil || out == nil || !out.Success || out.Output != "start0False" {
				t.Fatalf("got %+v, %v", out, err)
			}
		})
	}
}

type dataTrace struct {
	seen []dwscript.Object
}

func (tr *dataTrace) engine(t *testing.T) *dwscript.Engine {
	t.Helper()
	host := &dataPlatform{ScriptClock: fixtureconfig.NewScriptClock()}
	grants := dwscript.Capabilities{HostUnits: []string{seriesUnit, tableUnit}, HostCalls: []string{"Observe"}}
	e, err := host.engine(grants, timeseries.Register, tabular.Register)
	if err != nil {
		t.Fatal(err)
	}
	err = e.RegisterFunction("Observe", func(obj dwscript.Object) (string, error) {
		if state, err := obj.State(); err != nil || state == nil {
			t.Errorf("missing live state: %v", err)
		}
		if slices.Contains(tr.seen, obj) {
			t.Error("reused a handle")
		}
		tr.seen = append(tr.seen, obj)
		return obj.ClassName()
	})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestHostDataReleaseAfterFailure(t *testing.T) {
	var compiler, runner dataTrace
	p, err := compiler.engine(t).Compile(`uses System.Data.TimeSeries;
        var ts:=new TimeSeries;
        ts.AddSequence('v',0);
        ts.StoreSample('v',0,3);
        ts.Optimize;
        var tab:=new TabularData;
        tab.AddColumn('v',[ts.GetSample('v',0)]);
        PrintLn(Observe(ts));
        PrintLn(Observe(tab));
        tab.EvaluateNewColumn('result',['"v"','"missing"','-']);
        Print('unreachable');`)
	if err != nil {
		t.Fatal(err)
	}
	e := runner.engine(t)
	for i := 1; i <= 2; i++ {
		out, err := e.Run(p)
		if err == nil || !strings.Contains(err.Error(), `Unknown column "missing"`) || out == nil || out.Success || out.Output != "TimeSeries\nTabularData\n" {
			t.Fatalf("failed calculation on run %d: %+v, %v", i, out, err)
		}
		if len(compiler.seen) != 0 || len(runner.seen) != 2*i {
			t.Fatalf("run %d: compiler saw %d handles, runner saw %d", i, len(compiler.seen), len(runner.seen))
		}
		for _, obj := range runner.seen {
			if _, err := obj.State(); obj.IsNil() || err == nil || !strings.Contains(err.Error(), "released") {
				t.Errorf("run %d: expected released handle, got %v", i, err)
			}
		}
	}
}

func TestHostDataIndependentRuns(t *testing.T) {
	host := &dataPlatform{ScriptClock: fixtureconfig.NewScriptClock()}
	e, err := host.engine(dwscript.Capabilities{HostUnits: []string{seriesUnit, tableUnit}}, timeseries.Register, tabular.Register)
	if err != nil {
		t.Fatal(err)
	}
	p, err := e.Compile(`uses System.Data.TimeSeries;
        var a:=new TimeSeries;
        var b:=new TimeSeries;
        a.AddSequence('v',0);
        b.AddSequence('v',1);
        a.StoreSample('v',1,2.5);
        b.StoreSample('v',1,3.5);
        a.Optimize;
        var x:=new TabularData;
        var y:=new TabularData;
        x.AddColumn('v',[a.GetSample('v',1)]);
        y.AddColumn('v',[b.GetSample('v',1),1.0]);
        try x.EvaluateNewColumn('r',['"v"','-']);
        except on E:EHost do PrintLn(E.Message); end;
        x.EvaluateNewColumn('r',['"v"','sqr']);
        x.DropColumn('v');
        PrintLn(x.EvaluateAggregate('sum',['"r"']));
        x.Free; a.Free;
        PrintLn(y.EvaluateAggregate('sum',['"v"']));
        PrintLn(b.GetSample('v',1));`)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 4 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			for range 2 {
				out, err := e.Run(p)
				if err != nil || out == nil || !out.Success || out.Output != "Unbalanced opcodes\n4\n4.5\n3.5\n" {
					t.Fatalf("got %+v, %v", out, err)
				}
			}
		})
	}
}
