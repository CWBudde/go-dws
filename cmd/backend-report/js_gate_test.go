package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend/fixture"
	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/internal/testutil/jsexec"
)

// Equal counts do not guarantee that the same programs ran, or that
// the pre-existing mismatches still produced the same error.
func TestJSProductionComparison(t *testing.T) {
	plain := fixture.Report{Target: fixtureconfig.JSDWScript, Category: "SimpleScripts",
		Passed: []string{"a.pas"}, Diagnostics: []string{"b.pas"},
		Failed: []fixture.Failure{{Name: "c.pas", Stage: "output", Detail: "existing mismatch"}}}
	if err := compareProduction(plain, plain); err != nil {
		t.Fatal(err)
	}
	swapped := plain
	swapped.Passed, swapped.Diagnostics = plain.Diagnostics, plain.Passed
	if err := compareProduction(plain, swapped); err == nil || !strings.Contains(err.Error(), "a.pas") {
		t.Errorf("changed execution: %v", err)
	}
	changed := plain
	changed.Failed = []fixture.Failure{{Name: "c.pas", Stage: "output", Detail: "new error"}}
	if err := compareProduction(plain, changed); err == nil || !strings.Contains(err.Error(), "c.pas") {
		t.Errorf("changed failure: %v", err)
	}
}

func TestJSProductionProfiles(t *testing.T) {
	jsReportInputs(t)
	plain, err := (reportOptions{timeout: fixtureTimeout}).category(t.Context(), jsexec.DWScriptTarget(), "SimpleScripts")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range fixtureconfig.JavaScriptProfiles() {
		if p.CompileOnly {
			continue
		}
		t.Run(p.Name, func(t *testing.T) {
			r, err := (reportOptions{timeout: fixtureTimeout}).category(t.Context(), jsexec.DWScriptTargetFor(p), "SimpleScripts")
			if err != nil {
				t.Fatal(err)
			}
			if err = compareProduction(plain, r); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func compareProduction(plain, other fixture.Report) error {
	if plain.Category != other.Category || plain.Expectations != other.Expectations {
		return fmt.Errorf("changed category or production expectations in %s", plain.Category)
	}
	before, now := outcomes(plain), outcomes(other)
	for _, name := range slices.Sorted(maps.Keys(before)) {
		if now[name] != before[name] {
			return fmt.Errorf("%s/%s: expected %s %s, got %s %s", plain.Category, name, before[name].Stage, before[name].Detail, now[name].Stage, now[name].Detail)
		}
	}
	if len(now) != len(before) {
		return fmt.Errorf("%s: extra production drivers", plain.Category)
	}
	return nil
}

// The floor has already ruled out skips, duplicate names and emissions.
// Include mismatch details so a new runtime error cannot hide behind an
// already failing output comparison.
func outcomes(r fixture.Report) map[string]fixture.Failure {
	m := make(map[string]fixture.Failure, r.Scored())
	for _, name := range r.Passed {
		m[name] = fixture.Failure{Stage: "execution"}
	}
	for _, name := range r.Diagnostics {
		m[name] = fixture.Failure{Stage: "diagnostic"}
	}
	for _, f := range r.Failed {
		m[f.Name] = f
	}
	return m
}
