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
		"FunctionsRTTI":        6,
		"FunctionsMathComplex": 6, "FunctionsMath3D": 2, "BigInteger": 16,
		"LinqJSON": 6, "TimeSeriesLib": 5, "TabularLib": 1,
	}
	for _, suite := range slices.Sorted(maps.Keys(want)) {
		if suite != "TabularLib" {
			t.Logf("%s matched %d/%d", suite, passed[suite], want[suite])
		}
	}
	files := slices.IndexFunc(manifest, func(s suite) bool { return s.folder == "FunctionsFile" })
	if files < 0 || !slices.Equal(manifest[files].drivers, []string{"changefileext", "extract"}) || len(manifest[files].excluded) != 13 {
		t.Fatal("FunctionsFile requires both path drivers and 13 separate file-service drivers")
	}
	excluded := manifest[files].excluded
	t.Logf("FunctionsFile excluded %d file-service drivers: %s", len(excluded), strings.Join(excluded, ", "))
	tables := slices.IndexFunc(manifest, func(s suite) bool { return s.folder == "TabularLib" })
	if tables < 0 || !slices.Equal(manifest[tables].drivers, []string{"newcolumns_compute"}) || len(manifest[tables].excluded) != 15 {
		t.Fatal("TabularLib requires newcolumns_compute and 15 separate SQLite drivers")
	}
	excluded = manifest[tables].excluded
	t.Logf("TabularLib matched %d/%d (newcolumns_compute)", passed["TabularLib"], want["TabularLib"]+len(excluded))
	t.Logf("TabularLib excluded %d SQLite drivers: %s", len(excluded), strings.Join(excluded, ", "))
	if !maps.Equal(passed, want) || future != 0 || len(rows) != 73 || len(installed) != len(want) {
		t.Fatalf("unexpected host coverage %v, %d planned", passed, future)
	}
	t.Logf("%d/%d distinct drivers matched, 0 skipped", len(rows), len(ds))
	t.Run("gate controls", func(t *testing.T) {
		checkGateControls(t, ds, rows)
	})
}

func checkGateControls(t *testing.T, ds []driver, rows []result) {
	t.Helper()
	// Remove one result at a time, keeping all other outcomes intact.
	for i, row := range rows {
		missing := slices.Delete(slices.Clone(rows), i, i+1)
		if err := checkReport(ds, missing, activeThrough); err == nil || !strings.Contains(err.Error(), row.name) {
			t.Errorf("omitted %s: %v", row.name, err)
		}
	}
	// Re-run the affected comparison with each installation missing.
	// Reuse every other validated outcome, including expensive drivers.
	for suite := range installed {
		i := slices.IndexFunc(ds, func(d driver) bool { return strings.HasPrefix(d.name, suite+"/") })
		if i < 0 {
			t.Fatalf("no driver for %s", suite)
		}
		without := maps.Clone(installed)
		delete(without, suite)
		changed := slices.Clone(rows)
		changed[i] = compare(ds[i:i+1], without)[0]
		if err := checkReport(ds, changed, activeThrough); err == nil || !strings.Contains(err.Error(), ds[i].name) || !strings.Contains(err.Error(), string(unavailable)) {
			t.Errorf("disabled %s: %v", suite, err)
		}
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
