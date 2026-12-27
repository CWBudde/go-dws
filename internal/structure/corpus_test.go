package structure_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/encoding"
	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/lower"
	"github.com/cwbudde/go-dws/internal/structure"
)

// TestLoweredCorpus follows the lowering baseline as it grows. All loops
// currently produced by the DWScript frontend have a single entry.
func TestLoweredCorpus(t *testing.T) {
	data, err := os.ReadFile("../lower/testdata/lowered.txt")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(data)) {
		name := strings.TrimSpace(line)
		t.Run(name, func(t *testing.T) {
			m := lowerFixture(t, name)
			before := ir.Dump(m)
			first := buildFixture(t, m)
			if structure.Dump(first) != structure.Dump(buildFixture(t, m)) {
				t.Fatal("structuring changed on repeated build")
			}
			if ir.Dump(m) != before {
				t.Fatal("structuring changed the source graph")
			}
		})
	}
}

func lowerFixture(t *testing.T, name string) *ir.Module {
	t.Helper()
	path := filepath.Join("../../testdata/fixtures", name)
	source, err := encoding.DecodeFile(path)
	if err != nil {
		t.Fatal(err)
	}
	suite, _, _ := strings.Cut(name, "/")
	result := fixtureconfig.AnalyzeSource(path, source, false, fixtureconfig.HintsLevel(suite))
	m, err := lower.Lower(result)
	if err != nil {
		t.Fatalf("%v, diagnostics: %v", err, result.Diagnostics)
	}
	return m
}

func buildFixture(t *testing.T, m *ir.Module) *structure.Module {
	t.Helper()
	got, err := structure.Build(m)
	if err != nil {
		t.Fatal(err)
	}
	if got.Source != m || len(got.Functions) != len(m.Functions) {
		t.Fatal("source module or function count changed")
	}
	for i, f := range got.Functions {
		if f.Source != m.Functions[i] {
			t.Fatalf("function %d does not match the source declaration", i)
		}
		checkFixtureLocals(t, f)
		if f.Source.Abstract || f.Source.Builtin {
			if len(f.Body) != 0 {
				t.Fatalf("unexpected implementation of declaration %q", f.Source.Name)
			}
			continue
		}
		if len(f.Body) == 0 {
			t.Fatalf("empty body for %q", f.Source.Name)
		}
		if _, ok := f.Body[0].(*structure.Dispatch); ok {
			t.Errorf("unexpected dispatcher for %q", f.Source.Name)
		}
	}
	return got
}

// The same value should have the same ID in the SSA and structured dumps.
// Scratch variables for parallel copies may follow the original definitions.
func checkFixtureLocals(t *testing.T, f *structure.Function) {
	t.Helper()
	var want []*ir.Value
	for _, b := range f.Source.Blocks {
		for _, phi := range b.Phis {
			want = append(want, phi.Result)
		}
		for _, in := range b.Instrs {
			if in.Result != nil {
				want = append(want, in.Result)
			}
		}
	}
	if len(f.Locals) < len(want) || !slices.Equal(f.Locals[:len(want)], want) {
		t.Errorf("locals for %q do not follow source definition order", f.Source.Name)
	}
}

func TestDump_LoweredGolden(t *testing.T) {
	for _, name := range []string{"for_step_flow", "break_continue", "coalesce_bool"} {
		t.Run(name, func(t *testing.T) {
			m := lowerFixture(t, "SimpleScripts/"+name+".pas")
			got := structure.Dump(buildFixture(t, m))
			want, err := os.ReadFile("testdata/" + name + ".golden")
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Fatalf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}
