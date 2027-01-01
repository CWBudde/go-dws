package fixture

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
)

// Every row partitions the same named drivers. Store the inventory once,
// then record each row's diagnostics and failures by name. Its remaining
// drivers must individually remain executions (or verified emissions).
type jsFloors struct {
	Category string    `json:"category"`
	Drivers  []string  `json:"drivers"`
	Profiles []jsFloor `json:"profiles"`
}

type jsFloor struct {
	Name         string            `json:"name"`
	Expectations string            `json:"expectations"`
	Unmatched    map[string]string `json:"unmatched"` // driver to failure stage
	Diagnostics  []string          `json:"diagnostics"`
	Emitted      int               `json:"emitted"`
	Passed       int               `json:"passed"`
}

func (r Report) jsMode() (fixtureconfig.JavaScriptProfile, error) {
	if r.Target == fixtureconfig.JSDWScript && r.Profile == "" {
		return fixtureconfig.JavaScriptProfile{Name: r.Target}, nil
	}
	p, ok := fixtureconfig.JavaScriptProfileByName(r.Profile)
	if !ok || r.Target != fixtureconfig.JSCodegen {
		return p, fmt.Errorf("invalid JavaScript target %q or profile %q", r.Target, r.Profile)
	}
	return p, nil
}

func (r Report) jsDrivers(p fixtureconfig.JavaScriptProfile) ([]string, error) {
	switch {
	case len(r.Skipped) != 0:
		return nil, fmt.Errorf("skipped JavaScript drivers %q", r.Skipped)
	case r.Scored() == 0 || r.Expectations == "" || r.Category == "":
		return nil, errors.New("incomplete JavaScript report")
	case p.CompileOnly && len(r.Passed) != 0:
		return nil, errors.New("compile-only profile reported executions")
	case !p.CompileOnly && len(r.Emitted) != 0:
		return nil, errors.New("execution profile reported compile-only emissions")
	}
	names := slices.Concat(r.Passed, r.Emitted, r.Diagnostics)
	for _, f := range r.Failed {
		names = append(names, f.Name)
	}
	slices.Sort(names)
	if err := sortedNames("driver", names); err != nil {
		return nil, err
	}
	return names, nil
}

// WriteJavaScriptFloors writes candidate rows for a single category.
// Callers supply independently measured reports, never a shared pass list.
func WriteJavaScriptFloors(w io.Writer, reports ...Report) error {
	if len(reports) == 0 {
		return errors.New("no JavaScript reports")
	}
	f := jsFloors{Category: reports[0].Category}
	seen := make(map[string]bool)
	for _, r := range reports {
		p, err := r.jsMode()
		if err != nil {
			return err
		}
		if seen[p.Name] {
			return fmt.Errorf("duplicate JavaScript profile %q", p.Name)
		}
		seen[p.Name] = true
		names, err := r.jsDrivers(p)
		if err != nil {
			return err
		}
		if f.Drivers == nil {
			f.Drivers = names
		}
		if r.Category != f.Category || !slices.Equal(f.Drivers, names) {
			return fmt.Errorf("%s: different JavaScript category or driver set", p.Name)
		}
		row := jsFloor{
			Name: p.Name, Expectations: r.Expectations,
			Passed: len(r.Passed), Emitted: len(r.Emitted),
			Diagnostics: append([]string{}, r.Diagnostics...),
			Unmatched:   make(map[string]string),
		}
		for _, failure := range r.Failed {
			row.Unmatched[failure.Name] = failure.Stage
		}
		f.Profiles = append(f.Profiles, row)
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(f)
}

func (f jsFloors) profile(name string) (jsFloor, error) {
	var selected jsFloor
	for _, p := range f.Profiles {
		if p.Name != name {
			continue
		}
		if selected.Name != "" {
			return jsFloor{}, fmt.Errorf("duplicate JavaScript profile %q", name)
		}
		selected = p
	}
	if selected.Name == "" {
		return jsFloor{}, fmt.Errorf("missing JavaScript profile %q", name)
	}
	return selected, nil
}

func (f jsFloor) required(drivers []string, compileOnly bool) ([]string, error) {
	if f.Diagnostics == nil || f.Unmatched == nil || f.Expectations == "" {
		return nil, errors.New("incomplete JavaScript floor")
	}
	if err := checkNames("diagnostic", f.Diagnostics, drivers); err != nil {
		return nil, err
	}
	var names []string
	for _, driver := range drivers {
		if _, ok := slices.BinarySearch(f.Diagnostics, driver); !ok && f.Unmatched[driver] == "" {
			names = append(names, driver)
		}
	}
	if len(names)+len(f.Diagnostics)+len(f.Unmatched) != len(drivers) ||
		len(names) != f.Passed+f.Emitted || compileOnly && f.Passed != 0 || !compileOnly && f.Emitted != 0 {
		return nil, errors.New("inconsistent JavaScript floor counts")
	}
	return names, nil
}

// CheckJavaScriptFloor checks one upstream profile or the production control
// against the same category inventory. A missing failure is a gain only if
// the same driver still has a scored outcome.
func (r Report) CheckJavaScriptFloor(reader io.Reader) error {
	p, err := r.jsMode()
	if err != nil {
		return err
	}
	drivers, err := r.jsDrivers(p)
	if err != nil {
		return err
	}
	var f jsFloors
	if err := decodeFloor(reader, &f); err != nil {
		return err
	}
	if f.Category != r.Category {
		return fmt.Errorf("wrong category %q for %s", f.Category, r.Category)
	}
	if err := checkNames("driver", f.Drivers, drivers); err != nil {
		return err
	}
	if len(drivers) != len(f.Drivers) {
		return fmt.Errorf("%d drivers, expected %d", len(drivers), len(f.Drivers))
	}
	row, err := f.profile(p.Name)
	if err != nil {
		return err
	}
	required, err := row.required(drivers, p.CompileOnly)
	if err != nil {
		return err
	}
	kind, successes := "execution", r.Passed
	if p.CompileOnly {
		kind, successes = "emission", r.Emitted
	}
	return errors.Join(checkNames(kind, required, successes), checkNames("diagnostic", row.Diagnostics, r.Diagnostics), row.checkOutcomes(r))
}

func (f jsFloor) checkOutcomes(r Report) error {
	if f.Expectations != r.Expectations {
		return fmt.Errorf("%s: selected expectation files or contents changed", f.Name)
	}
	for _, failure := range r.Failed {
		if f.Unmatched[failure.Name] != failure.Stage {
			return fmt.Errorf("%s: unexpected %s failure: %s", failure.Name, failure.Stage, failure.Detail)
		}
	}
	for _, name := range r.Diagnostics {
		if f.Unmatched[name] == "output" {
			return fmt.Errorf("%s: lost execution, now a diagnostic", name)
		}
	}
	return nil
}
