//go:build jsprofiles

package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend/fixture"
	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/internal/testutil/jsexec"
)

// Run with just js-profile-check. Each subtest owns its compiler inputs
// and reports. The parent compares production with the ordinary control
// only after all children finish, in upstream order.
func TestJavaScriptProfileCorpus(t *testing.T) {
	if strings.Join(codegenCorpus, " ") != folders {
		t.Fatal("upstream folder set changed")
	}
	var rows, production []*jsMeasurement
	var ordinary *jsMeasurement
	for _, p := range fixtureconfig.JavaScriptProfiles() {
		rows = append(rows, &jsMeasurement{profile: p})
		if !p.CompileOnly {
			row := &jsMeasurement{profile: p, production: true}
			production = append(production, row)
			if p.Name == fixtureconfig.DefaultJSProfile {
				ordinary = row
			}
		}
	}
	if len(rows) != 9 || len(production) != 7 || ordinary == nil {
		t.Fatal("expected two compile-only and seven execution profiles including the ordinary control")
	}
	t.Run("measure", func(t *testing.T) {
		for _, row := range append(rows, production...) {
			t.Run(row.label(), func(t *testing.T) {
				t.Parallel()
				row.run(t)
			})
		}
	})
	if t.Failed() {
		return
	}
	for _, row := range rows {
		row.summary(t)
	}
	for _, row := range production {
		row.summary(t)
		for i, plain := range ordinary.reports {
			if err := compareProduction(plain, row.reports[i]); err != nil {
				t.Errorf("%s: %v", row.label(), err)
			}
		}
	}
}

type jsMeasurement struct {
	reports    []fixture.Report
	profile    fixtureconfig.JavaScriptProfile
	production bool
}

func (m jsMeasurement) label() string {
	if m.production {
		return fixtureconfig.JSDWScript + "/" + m.profile.Name
	}
	return fixtureconfig.JSCodegen + "/" + m.profile.Name
}

func (m *jsMeasurement) run(t *testing.T) {
	t.Helper()
	root := filepath.Join("..", "..", "testdata")
	inputs := filepath.Join(root, "fixtures")
	for _, category := range codegenCorpus {
		var report fixture.Report
		var err error
		if m.production {
			target := jsexec.DWScriptTarget()
			if m.profile.Name != fixtureconfig.DefaultJSProfile {
				target = jsexec.DWScriptTargetFor(m.profile)
			}
			report, err = fixture.RunCategory(t.Context(), inputs, category, target, fixtureTimeout)
		} else {
			report, err = fixture.RunJavaScriptCategory(t.Context(), inputs, category, m.profile.Name, fixtureTimeout)
		}
		if err != nil {
			t.Fatalf("%s: %v", category, err)
		}
		if err = checkJSFloors(root, report, m.profile.CompileOnly); err != nil {
			t.Errorf("%s: %v", category, err)
		}
		m.reports = append(m.reports, report)
	}
}

// The legacy execution floors still apply, including the per-category
// production threshold. A named profile has an additional, independent
// floor and must account for the complete inventory.
func checkJSFloors(root string, r fixture.Report, compileOnly bool) error {
	read := func(folder string) ([]byte, error) {
		return os.ReadFile(filepath.Join(root, "backend", folder, r.Category+".json"))
	}
	data, err := read("js-profiles")
	if err != nil {
		return err
	}
	if err = r.CheckJavaScriptFloor(bytes.NewReader(data)); err != nil || compileOnly {
		return err
	}
	r.Profile = ""
	data, err = read(r.FloorTarget())
	if err != nil {
		return err
	}
	if err = r.CheckFloor(bytes.NewReader(data)); err != nil {
		return fmt.Errorf("legacy floor: %w", err)
	}
	return nil
}

func (m jsMeasurement) summary(t *testing.T) {
	t.Helper()
	var emitted, passed, diagnostics, failed, skipped int
	for _, r := range m.reports {
		emitted += len(r.Emitted)
		passed += len(r.Passed)
		diagnostics += len(r.Diagnostics)
		failed += len(r.Failed)
		skipped += len(r.Skipped)
	}
	total := emitted + passed + diagnostics + failed
	t.Logf("%s  total=%d emitted=%d executed_matches=%d matching_diagnostics=%d failed=%d skipped=%d",
		m.label(), total, emitted, passed, diagnostics, failed, skipped)
	if total != 975 || skipped != 0 {
		t.Errorf("%s: require all 975 scored drivers", m.label())
	}
}
