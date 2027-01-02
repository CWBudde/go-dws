package hosttest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/pkg/dwscript"
)

type controlGroup struct {
	name  string
	count int
}

type ordinaryControl struct {
	name, source, want string
	compileOnly        bool
}

// The embedding API uses pedantic hints and the symbol dictionary. Pin
// its additional diagnostics separately from the ordinary fixture outputs
// so even a change confined to a successful compile fails the comparison.
var embeddingHints = map[string]string{
	"FunctionsMath3D/death_star": vectorCaseHints(),
	"FunctionsMath/lcm":          `Hint: "lcm" does not match case of declaration ("Lcm") [line: 11, column: 9]`,
	"FunctionsMath/nans": `Hint: "IsNan" does not match case of declaration ("IsNaN") [line: 11, column: 9]
Hint: "IsNan" does not match case of declaration ("IsNaN") [line: 12, column: 9]`,
	"FunctionsMath/trigonometry":                 `Hint: "PI" does not match case of declaration ("Pi") [line: 2, column: 29]`,
	"OperatorOverloadPass/operator_overloading2": "Hint: Result is never used [line: 26, column: 1]",
	"JSONConnectorPass/as_const_param": `Hint: "testVal" does not match case of declaration ("TestVal") [line: 11, column: 7]
Hint: "println" does not match case of declaration ("PrintLn") [line: 13, column: 4]`,
	"LinqJSON/into": `Hint: "result" does not match case of declaration ("Result") [line: 6, column: 7]
Hint: "add" does not match case of declaration ("Add") [line: 6, column: 14]
Hint: "printLn" does not match case of declaration ("PrintLn") [line: 17, column: 4]`,
}

// Check the complete diagnostics for sources with extra embedding hints.
// Other messages participate in the upstream error and result envelope.
func fixtureDiagnostics(name, messages string) (string, error) {
	if pinned, ok := embeddingHints[name]; ok {
		if messages != pinned {
			return "", fmt.Errorf("compiler messages: got %q, want %q", messages, pinned)
		}
		return "", nil
	}
	if messages == "" {
		return "", nil
	}
	return "Errors >>>>\n" + messages + "\nResult >>>>\n", nil
}

// Use the ordinary source ledger independently of the optional inventory.
// In particular, a missing FunctionsMath .txt requires a silent result.
func ordinaryControls(t *testing.T, groups ...controlGroup) []ordinaryControl {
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
	var controls []ordinaryControl
	for _, group := range groups {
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
			controls = append(controls, ordinaryControl{name, source, fixtureconfig.NormalizeOutput(want), fixtureconfig.CompileOnly(group.name)})
		}
		if err := s.checkFiles(dir); err != nil {
			t.Fatal(err)
		}
	}
	return controls
}

func (c ordinaryControl) check(t *testing.T, e *dwscript.Engine) {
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
	prefix, err := fixtureDiagnostics(c.name, diagnostics)
	if err != nil {
		t.Fatal(err)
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
