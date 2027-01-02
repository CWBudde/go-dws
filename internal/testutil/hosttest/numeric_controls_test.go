package hosttest

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/pkg/dwscript"
)

type numericControl struct {
	name, source, want string
	compileOnly        bool
}

// The embedding API uses pedantic hints and the symbol dictionary. Pin
// its additional diagnostics separately from the ordinary fixture outputs
// so even a change confined to a successful compile fails the comparison.
var embeddingHints = map[string]string{
	"FunctionsMath/lcm": `Hint: "lcm" does not match case of declaration ("Lcm") [line: 11, column: 9]`,
	"FunctionsMath/nans": `Hint: "IsNan" does not match case of declaration ("IsNaN") [line: 11, column: 9]
Hint: "IsNan" does not match case of declaration ("IsNaN") [line: 12, column: 9]`,
	"FunctionsMath/trigonometry":                 `Hint: "PI" does not match case of declaration ("Pi") [line: 2, column: 29]`,
	"OperatorOverloadPass/operator_overloading2": "Hint: Result is never used [line: 26, column: 1]",
}

// Use the ordinary source ledger independently of the optional inventory.
// In particular, a missing FunctionsMath .txt requires a silent result.
func numericControls(t *testing.T) []numericControl {
	t.Helper()
	dir := os.DirFS(root)
	data, err := read(dir, "interpreter-sources.json")
	if err != nil {
		t.Fatal(err)
	}
	var sources map[string][]string
	if err := json.Unmarshal([]byte(data), &sources); err != nil {
		t.Fatal(err)
	}
	var controls []numericControl
	for _, group := range []struct {
		name  string
		count int
	}{
		{"FunctionsMath", 40}, {"OperatorOverloadPass", 8}, {"OperatorOverloadFail", 6},
	} {
		names := sources[group.name]
		if len(names) != group.count {
			t.Fatalf("%s: got %d scripts, want %d", group.name, len(names), group.count)
		}
		s := suite{folder: group.name}
		for _, file := range names {
			stem := strings.TrimSuffix(file, ".pas")
			s.drivers = append(s.drivers, stem)
			name := group.name + "/" + stem
			source, err := read(dir, name+".pas")
			if err != nil {
				t.Fatal(err)
			}
			want, scored, err := fixtureconfig.ReadExpected(group.name, filepath.Join(root, name+".txt"))
			if err != nil || !scored {
				t.Fatalf("%s: unscored or unreadable: %v", name, err)
			}
			if hints, ok := embeddingHints[name]; ok {
				want = "Errors >>>>\n" + hints + "\nResult >>>>\n" + want
			}
			controls = append(controls, numericControl{name, source, fixtureconfig.NormalizeOutput(want), fixtureconfig.CompileOnly(group.name)})
		}
		if err := s.checkFiles(dir); err != nil {
			t.Fatal(err)
		}
	}
	return controls
}

func (c numericControl) check(t *testing.T, e *dwscript.Engine) {
	t.Helper()
	var messages []string
	p, err := e.CompileWithDiagnostics("", c.source, func(d dwscript.Diagnostic) {
		messages = append(messages, d.Rendered)
	})
	diagnostics := strings.Join(messages, "\n")
	if c.compileOnly {
		if err == nil || p != nil || fixtureconfig.NormalizeOutput(diagnostics) != c.want {
			t.Fatalf("compilation: %v, got %q want %q", err, diagnostics, c.want)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	prefix := ""
	if len(messages) > 0 {
		prefix = "Errors >>>>\n" + diagnostics + "\nResult >>>>\n"
	}
	for i := 1; i <= 2; i++ {
		r, err := e.Run(p)
		if err != nil || !r.Success {
			t.Fatalf("run %d: %+v, %v", i, r, err)
		}
		if got := fixtureconfig.NormalizeOutput(prefix + r.Output); got != c.want {
			t.Fatalf("run %d: got %q, want %q", i, got, c.want)
		}
	}
}

func TestNumericCompatibility(t *testing.T) {
	checks := numericControls(t)
	names := slices.Sorted(maps.Keys(numericLibraries))
	if len(names) != 3 {
		t.Fatalf("expected three numeric libraries, got %v", names)
	}
	for mask := range 1 << len(names) {
		var enabled []string
		for i, suite := range names {
			if mask&(1<<i) != 0 {
				enabled = append(enabled, numericLibraries[suite].name)
			}
		}
		t.Run(fmt.Sprintf("%03b_%s", mask, strings.Join(enabled, "+")), func(t *testing.T) {
			// FunctionsMath/random calls Randomize. Grant just a fixed clock
			// alongside the selected units. No network or file access is needed.
			e, err := dwscript.New(dwscript.WithDWScriptCompatibility(true), dwscript.WithOutput(nil),
				dwscript.WithPlatform(fixtureconfig.NewScriptClock()),
				dwscript.WithCapabilities(dwscript.Capabilities{HostUnits: enabled, Clock: true}))
			if err != nil {
				t.Fatal(err)
			}
			for i, suite := range names {
				if mask&(1<<i) != 0 {
					if err := numericLibraries[suite].register(e); err != nil {
						t.Fatal(err)
					}
				}
			}
			for _, c := range checks {
				t.Run(c.name, func(t *testing.T) { c.check(t, e) })
			}
		})
	}
}

type controlledPlatform struct {
	*fixtureconfig.ScriptClock
	seed byte
}

func (p controlledPlatform) NewBigIntegerRandomSource() io.Reader {
	return rand.NewChaCha8([32]byte{p.seed})
}

func TestNumericRandomDrivers(t *testing.T) {
	lib := numericLibraries["BigInteger"]
	for _, name := range []string{"random", "rabin_miller"} {
		d := fixture(t, "BigInteger/"+name)
		for _, seed := range []byte{0, 1, 42, 255} {
			t.Run(fmt.Sprintf("%s/seed_%d", name, seed), func(t *testing.T) {
				e, err := lib.engine(seed, lib.name)
				if err != nil {
					t.Fatal(err)
				}
				if got := execute(d, e); got.state != matched {
					t.Fatalf("%s: %s", got.state, got.detail)
				}
			})
		}
	}
}
