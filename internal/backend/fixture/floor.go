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
	Scored      int      `json:"scored"`
}

// WriteFloor writes a candidate baseline for review. It does not update files.
func (r Report) WriteFloor(w io.Writer) error {
	if r.Scored() == 0 {
		return errors.New("cannot record a floor without scored fixtures")
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(floor{Target: r.Target, Category: r.Category, Scored: r.Scored(), Passed: append([]string{}, r.Passed...), Diagnostics: append([]string{}, r.Diagnostics...)})
}

// CheckFloor enforces the scored population and each previously passing
// fixture by name. A new success cannot offset a regression in the suite.
// The DWScript profiles for JavaScript, Wasm and LLVM also require at least
// 90% in every category. The raw JS report caps its number of mismatches.
func (r Report) CheckFloor(reader io.Reader) error {
	var f floor
	dec := json.NewDecoder(reader)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return errors.New("trailing data after backend floor")
	}
	if f.Target != r.Target {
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
	return errors.Join(r.checkRate(f), checkNames("execution", f.Passed, r.Passed), checkNames("diagnostic", f.Diagnostics, r.Diagnostics))
}

func (r Report) checkRate(f floor) error {
	switch r.Target {
	case fixtureconfig.JSCodegen:
		if limit := f.Scored - len(f.Passed) - len(f.Diagnostics); len(r.Failed) > limit {
			return fmt.Errorf("%d failures, expected at most %d", len(r.Failed), limit)
		}
	case fixtureconfig.JSDWScript, "wasm", "llvm":
		if matches := len(r.Passed) + len(r.Diagnostics); 10*matches < 9*r.Scored() {
			return fmt.Errorf("%d/%d matches, expected at least 90%%", matches, r.Scored())
		}
	}
	return nil
}

func checkNames(kind string, before, now []string) error {
	var missing []string
	for i, name := range before {
		if name == "" || (i > 0 && name <= before[i-1]) {
			return fmt.Errorf("invalid %s floor at %q: require sorted unique names", kind, name)
		}
		if _, ok := slices.BinarySearch(now, name); !ok {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("lost %s passes %q", kind, missing)
	}
	return nil
}
