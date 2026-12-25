package generics

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil"
)

func TestMonomorphize_Budgets(t *testing.T) {
	testutil.RunBounded(t, checkSpecializationBudgets)
}

// A short program can request a name far beyond the budget. The limit must be
// reported without building that name first.
func TestMonomorphize_OversizedNameIsNotRendered(t *testing.T) {
	testutil.RunBounded(t, checkOversizedNames)
}

func checkOversizedNames(t *testing.T) {
	const uses = 2000
	repeat := func(part string) string { return strings.TrimRight(strings.Repeat(part, uses), ",;") }
	const use = "\nvar x: TG<Integer>;"
	var params strings.Builder
	for i := range uses {
		fmt.Fprintf(&params, "P%d,", i)
	}
	// Squaring the 2,000 uses takes about 100 MB for the name alone and more
	// than a gigabyte for copied type arguments.
	const maxMB = 32
	for _, tc := range []struct{ name, src string }{
		{"template argument", "type TP<" + strings.TrimSuffix(params.String(), ",") + "> = class end;\ntype TG<T> = class Next: TG<TP<" + repeat("T,") + ">>; end;" + use},
		{"unknown generic argument", "type TG<T> = class Next: TG<TU<" + repeat("T,") + ">>; end;" + use},
		{"routine type argument", "type TG<T> = class Next: TG<procedure(" + repeat("a: T;") + ")>; end;" + use},
		{"method body", "type TG<T> = class procedure Run; end;\nprocedure TG<T>.Run; begin var x: TG<TU<" + repeat("T,") + ">>; end;" + use},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog := parseProgram(t, tc.src)
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			err := monomorphizeWithLimits(prog, specializationLimits{depth: 32, count: 1024, nameBytes: 1 << 15})
			runtime.ReadMemStats(&after)
			var limit *LimitError
			if !errors.As(err, &limit) || limit.Message != "Generic specialization names exceed 32768 bytes" || !limit.Pos.IsValid() {
				t.Fatalf("unexpected error: %.200v", err)
			}
			if allocated := (after.TotalAlloc - before.TotalAlloc) >> 20; allocated > maxMB {
				t.Errorf("allocated %d MB, want at most %d MB", allocated, maxMB)
			}
		})
	}
}

func checkSpecializationBudgets(t *testing.T) {
	// TG<Integer> takes 11 bytes. The cached reference in its own body
	// and a second use must consume no additional budget.
	const self = "type TG<T> = class Next: TG<T>; end;\nvar x: TG<Integer>;\nvar y: tg<integer>;"
	const pair = "type TG<T> = class end;\nvar x: TG<Integer>;\nvar y: TG<String>;"
	const siblings = "begin type TG<T> = class end; var x: TG<Integer>; end;\nbegin type TG<T> = class end; var y: TG<Integer>; end;"
	const outer = "type TG<T> = class end; begin var x: TG<Integer>; end; var y: TG<Integer>;"
	const growing = "type TG<T> = class Next: TG<TG<T>>; end;\nvar x: TG<Integer>;"
	const chain = "type Leaf<T> = class end;\ntype TG<T> = class Next: Leaf<T>; end;\nvar x: TG<Integer>;"
	for _, tc := range []struct {
		name, src, want string
		limits          specializationLimits
	}{
		{"cache at limit", self, "", specializationLimits{1, 1, 11}},
		{"outer cache at limit", outer, "", specializationLimits{1, 1, 11}},
		{"sibling count", siblings, "Generic specialization count exceeds 1 at 2:38", specializationLimits{1, 1, 100}},
		{"sibling name bytes", siblings, "Generic specialization names exceed 21 bytes at 2:38", specializationLimits{1, 2, 21}},
		{"nested at limit", chain, "", specializationLimits{2, 2, 24}},
		{"growing dependency", growing, "Generic specialization depth exceeds 2 at 1:26", specializationLimits{2, 3, 100}},
		{"growing name", growing, "Generic specialization names exceed 25 bytes at 1:26", specializationLimits{2, 3, 25}},
		{"depth", chain, "Generic specialization depth exceeds 1 at 2:26", specializationLimits{1, 2, 24}},
		{"count", pair, "Generic specialization count exceeds 1 at 3:8", specializationLimits{1, 1, 21}},
		{"name bytes", pair, "Generic specialization names exceed 20 bytes at 3:8", specializationLimits{1, 2, 20}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := monomorphizeWithLimits(parseProgram(t, tc.src), tc.limits)
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var limit *LimitError
			if !errors.As(err, &limit) || err.Error() != tc.want {
				t.Fatalf("got %v, want %s", err, tc.want)
			}
		})
	}
}
