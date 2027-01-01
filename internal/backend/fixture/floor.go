package fixture

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
)

// A successful execution must stay an execution. A matching compiler error
// cannot compensate for a backend that stopped compiling the source.
type floor struct {
	Target      string   `json:"target"`
	Category    string   `json:"category"`
	Passed      []string `json:"passed"`
	Diagnostics []string `json:"diagnostics"`
	Unmatched   []string `json:"unmatched,omitempty"`
	Unscored    []string `json:"unscored,omitempty"`
	Scored      int      `json:"scored"`
}

// FloorTarget selects the baseline directory. Named JavaScript rows have
// their own shared inventory. Both bytecode paths use one baseline.
func (r Report) FloorTarget() string {
	if r.Profile != "" {
		return "js-profiles"
	}
	if r.Target == "bytecode-reload" {
		return "bytecode"
	}
	return r.Target
}

// WriteFloor writes a candidate baseline for review. It does not update files.
func (r Report) WriteFloor(w io.Writer) error {
	if r.Profile != "" {
		return WriteJavaScriptFloors(w, r)
	}
	if r.Scored() == 0 {
		return errors.New("cannot record a floor without scored fixtures")
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	f := floor{Target: r.FloorTarget(), Category: r.Category, Scored: r.Scored(), Passed: append([]string{}, r.Passed...), Diagnostics: append([]string{}, r.Diagnostics...)}
	if f.Target == "bytecode" {
		f.Unscored = r.Skipped
		for _, failure := range r.Failed {
			f.Unmatched = append(f.Unmatched, failure.Name)
		}
	}
	return enc.Encode(f)
}

func decodeFloor(reader io.Reader, dst any) error {
	dec := json.NewDecoder(reader)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return errors.New("trailing data after backend floor")
	}
	return nil
}

// CheckFloor enforces the scored population and each previously passing
// fixture by name. A new success cannot offset a regression in the suite.
// The DWScript profiles for bytecode, JavaScript, Wasm and LLVM require at least
// 90% in every category. The raw JS report caps its number of mismatches.
func (r Report) CheckFloor(reader io.Reader) error {
	if r.Profile != "" {
		return r.CheckJavaScriptFloor(reader)
	}
	var f floor
	if err := decodeFloor(reader, &f); err != nil {
		return err
	}
	if f.Target != r.FloorTarget() {
		return fmt.Errorf("wrong target %q for %s", f.Target, r.Target)
	}
	if f.Category != r.Category {
		return fmt.Errorf("wrong category %q for %s", f.Category, r.Category)
	}
	if f.Scored <= 0 || f.Scored < len(f.Passed)+len(f.Diagnostics) || f.Passed == nil || f.Diagnostics == nil {
		return errors.New("invalid or incomplete backend floor")
	}
	if r.Scored() < f.Scored {
		return fmt.Errorf("%d scored fixtures, expected at least %d", r.Scored(), f.Scored)
	}
	return errors.Join(r.checkPopulation(f), r.checkRate(f), checkNames("execution", f.Passed, r.Passed), checkNames("diagnostic", f.Diagnostics, r.Diagnostics))
}

func (r Report) checkPopulation(f floor) error {
	if f.Target != "bytecode" {
		if f.Unmatched != nil || f.Unscored != nil {
			return errors.New("unexpected bytecode population fields")
		}
		return nil
	}
	if f.Scored != len(f.Passed)+len(f.Diagnostics)+len(f.Unmatched) {
		return errors.New("incomplete bytecode population")
	}
	// A previously failing script may improve. It must still be scored
	// under the same name. An unscored driver may acquire an expectation.
	before := slices.Concat(f.Passed, f.Diagnostics, f.Unmatched)
	now := slices.Concat(r.Passed, r.Diagnostics)
	for _, failure := range r.Failed {
		now = append(now, failure.Name)
	}
	slices.Sort(before)
	slices.Sort(now)
	if err := checkNames("scored", before, now); err != nil {
		return err
	}
	before = append(before, f.Unscored...)
	now = append(now, r.Skipped...)
	slices.Sort(before)
	slices.Sort(now)
	return checkNames("driver", before, now)
}

func (r Report) checkRate(f floor) error {
	switch r.FloorTarget() {
	case fixtureconfig.JSCodegen:
		if limit := f.Scored - len(f.Passed) - len(f.Diagnostics); len(r.Failed) > limit {
			return fmt.Errorf("%d failures, expected at most %d", len(r.Failed), limit)
		}
	case fixtureconfig.JSDWScript, "wasm", "llvm", "bytecode":
		if matches := len(r.Passed) + len(r.Diagnostics); 10*matches < 9*r.Scored() {
			return fmt.Errorf("%d/%d matches, expected at least 90%%", matches, r.Scored())
		}
	}
	return nil
}

func sortedNames(kind string, names []string) error {
	for i, name := range names {
		if name == "" || i > 0 && name <= names[i-1] {
			return fmt.Errorf("invalid %s floor at %q: require sorted unique names", kind, name)
		}
	}
	return nil
}

func checkNames(kind string, before, now []string) error {
	if err := sortedNames(kind, before); err != nil {
		return err
	}
	var missing []string
	for _, name := range before {
		if _, ok := slices.BinarySearch(now, name); !ok {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("lost %s passes %q", kind, missing)
	}
	return nil
}
