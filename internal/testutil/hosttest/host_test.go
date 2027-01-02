// Package hosttest runs the optional, offline libraries independently of
// the language fixtures. Installation uses the same public API as embedders.
package hosttest

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

const root = "../../../testdata/fixtures"

func fixture(t *testing.T, name string) driver {
	t.Helper()
	for _, d := range allDrivers(t) {
		if d.name == name {
			return d
		}
	}
	t.Fatalf("driver %q not found", name)
	return driver{}
}

func TestHostInventory(t *testing.T) {
	drivers := allDrivers(t)
	counts := map[int]int{}
	factories := 0
	for _, d := range drivers {
		counts[d.phase]++
		t.Logf("phase %d %s, %s, %s, %s", d.phase, d.name, d.setup, d.units, d.services)
		checkDriver(t, d)
		if d.support != "" {
			factories++
			if !strings.HasPrefix(d.support, "unit Factory;") || !strings.Contains(d.source, "Factory;") {
				t.Fatal(d.name)
			}
		}
	}
	if factories != 4 || len(drivers) != 73 {
		t.Fatalf("%d drivers, %d with Factory", len(drivers), factories)
	}
	for i, want := range []int{15, 16, 6, 24, 6, 6} {
		phase := 21 + i
		if phase > activeThrough {
			t.Logf("Planned for phase %d, %d drivers", phase, counts[phase])
		}
		if counts[phase] != want {
			t.Errorf("%d: got %d want %d", phase, counts[phase], want)
		}
	}
}

func TestInventoryRejectsIncompleteSuites(t *testing.T) {
	for _, tc := range []struct{ name, files, problem string }{
		{"control", "a.pas a.txt", ""},
		{"source", "a.txt", "a.pas"},
		{"expectation", "a.pas", "a.txt"},
		{"unreported driver", "a.pas a.txt b.pas", "b.pas"},
		{"renamed silent expectation", "a.pas A.TXT", "A.TXT"},
		{"case collision", "a.pas a.txt A.PAS", "duplicate"},
		{"duplicate entry", "a.pas a.txt", "duplicate"},
		{"missing setup", "a.pas a.txt", "Setup.pas"},
		{"missing support", "a.pas a.txt", "factory.pas"},
		{"unexpected silence override", "a.pas a.txt", "a.txt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fstest.MapFS{"Setup.pas": {Data: []byte("unit Setup;")}}
			for _, file := range strings.Fields(tc.files) {
				dir["Suite/"+file] = &fstest.MapFile{Data: []byte("test")}
			}
			s := suite{folder: "Suite", phase: 21, setup: "Setup.pas", units: "Suite", services: "none", drivers: []string{"a"}}
			switch tc.name {
			case "missing setup":
				delete(dir, "Setup.pas")
			case "duplicate entry":
				s.drivers = append(s.drivers, "A")
			case "missing support":
				s.factory = []string{"a"}
			case "unexpected silence override", "renamed silent expectation":
				s.silent = "a"
			}
			_, err := inventory(dir, []suite{s})
			if (tc.problem == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), tc.problem) {
				t.Fatalf("got %v, want %q", err, tc.problem)
			}
		})
	}
}

func TestHostOutcomes(t *testing.T) {
	e, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithCapabilities(dwscript.Capabilities{}))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		source, want string
		engine       *dwscript.Engine
		state        status
	}{
		{"var a:=1;", "", e, matched},
		{"PrintLn('');", "", e, mismatch},
		{"PrintLn(' X ');", " X \n", e, matched},
		{"PrintLn(' X ');", " X\n", e, mismatch},
		{"Missing();", "", e, compileFailed},
		{"raise Exception.Create('failure');", "", e, runFailed},
		{"PrintLn(42);", "42\n", nil, unavailable},
	} {
		d := driver{name: "Sample/test", source: tc.source, want: tc.want}
		if got := execute(d, tc.engine); got.state != tc.state {
			t.Errorf("%q: %+v, want %s", tc.source, got, tc.state)
		}
	}
}

func TestHostReportRequiresEveryDriver(t *testing.T) {
	drivers := []driver{{name: "One/a", phase: 21}, {name: "Two/b", phase: 22}}
	a, b := result{name: "One/a", state: matched}, result{name: "Two/b", state: planned}
	if err := checkReport([]driver{drivers[0], drivers[0]}, []result{a}, 21); err == nil || !strings.Contains(err.Error(), a.name) {
		t.Errorf("duplicate driver masked a missing result: %v", err)
	}
	for _, tc := range []struct {
		name string
		rows []result
		ok   bool
	}{
		{"all", []result{a, b}, true},
		{"missing active", []result{b}, false},
		{"missing planned", []result{a}, false},
		{"duplicate", []result{a, b, b}, false},
		{"omission masked by duplicate", []result{a, a}, false},
		{"wrong suite", []result{a, {name: "Other/b", state: planned}}, false},
		{"active marked planned", []result{{name: a.name, state: planned}, b}, false},
		{"missing service", []result{{name: a.name, state: unavailable}, b}, false},
		{"planned claimed as pass", []result{a, {name: b.name, state: matched}}, false},
	} {
		if err := checkReport(drivers, tc.rows, 21); (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}

func checkDriver(t *testing.T, d driver) {
	t.Helper()
	switch d.name {
	case "DelegateLib/factory":
		t.Fatal("support unit counted")
	case "External/simple":
		if d.want != "" || d.expected != "" {
			t.Fatal("must require silence")
		}
	case "WebLib/webrequest":
		if d.want != "GET\nWorld\n" {
			t.Errorf("want %q", d.want)
		}
	}
}
