package hosttest

import (
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
)

func allDrivers(t *testing.T) []driver {
	t.Helper()
	ds, err := inventory(os.DirFS(root), manifest)
	if err != nil {
		t.Fatal(err)
	}
	return ds
}

func TestHostSuites(t *testing.T) {
	ds := allDrivers(t)
	rows := compare(ds, installed)
	if err := checkReport(ds, rows, activeThrough); err != nil {
		for _, row := range rows {
			if row.state != matched && row.state != planned {
				t.Logf("%s %s %s", row.name, row.state, row.detail)
			}
		}
		t.Fatal(err)
	}
	passed := map[string]int{}
	future := 0
	for _, row := range rows {
		if row.state == planned {
			future++
			continue
		}
		suite, _, _ := strings.Cut(row.name, "/")
		passed[suite]++
	}
	want := map[string]int{
		"External": 1, "DelegateLib": 13, "WebLib": 1,
		"ClassesLib": 12, "IniFileLib": 2, "FunctionsFile": 2,
		"FunctionsRTTI": 6,
	}
	for _, suite := range slices.Sorted(maps.Keys(want)) {
		t.Logf("%s matched %d/%d", suite, passed[suite], want[suite])
	}
	files := slices.IndexFunc(manifest, func(s suite) bool { return s.folder == "FunctionsFile" })
	if files < 0 || !slices.Equal(manifest[files].drivers, []string{"changefileext", "extract"}) || len(manifest[files].excluded) != 13 {
		t.Fatal("FunctionsFile requires both path drivers and 13 separate file-service drivers")
	}
	excluded := manifest[files].excluded
	t.Logf("FunctionsFile excluded %d file-service drivers: %s", len(excluded), strings.Join(excluded, ", "))
	t.Logf("%d installed drivers and %d planned drivers", len(rows)-future, future)
	if !maps.Equal(passed, want) || future != 36 || len(installed) != len(want) {
		t.Fatalf("unexpected host coverage %v, %d planned", passed, future)
	}
}

func TestHostGateControls(t *testing.T) {
	ds := allDrivers(t)
	rows := compare(ds, installed)
	if err := checkReport(ds, rows, activeThrough); err != nil {
		t.Fatal(err)
	}
	// Remove one result at a time, keeping all other outcomes intact.
	for i, row := range rows {
		missing := slices.Delete(slices.Clone(rows), i, i+1)
		if err := checkReport(ds, missing, activeThrough); err == nil || !strings.Contains(err.Error(), row.name) {
			t.Errorf("omitted %s: %v", row.name, err)
		}
	}
	without := maps.Clone(installed)
	delete(without, "WebLib")
	if err := checkReport(ds, compare(ds, without), activeThrough); err == nil || !strings.Contains(err.Error(), "service unavailable") {
		t.Fatalf("disabled WebLib: %v", err)
	}
}

// Even with a grant, a fresh engine has no implicit host library.
func TestHostLibraryAbsent(t *testing.T) {
	for _, d := range allDrivers(t) {
		if d.phase > activeThrough {
			continue
		}
		e, err := offline(strings.Split(d.units, ", "))
		if err != nil {
			t.Fatal(err)
		}
		if row := execute(d, e); row.state != compileFailed {
			t.Errorf("%s without registration: %+v", d.name, row)
		}
	}
}
