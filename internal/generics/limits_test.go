package generics

import (
	"errors"
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil"
)

func TestMonomorphize_Budgets(t *testing.T) {
	testutil.RunBounded(t, checkSpecializationBudgets)
}

func checkSpecializationBudgets(t *testing.T) {
	// TG<Integer> takes 11 bytes. The cached reference in its own body
	// and a second use must consume no additional budget.
	const self = "type TG<T> = class Next: TG<T>; end;\nvar x: TG<Integer>;\nvar y: tg<integer>;"
	const pair = "type TG<T> = class end;\nvar x: TG<Integer>;\nvar y: TG<String>;"
	const growing = "type TG<T> = class Next: TG<TG<T>>; end;\nvar x: TG<Integer>;"
	const chain = "type Leaf<T> = class end;\ntype TG<T> = class Next: Leaf<T>; end;\nvar x: TG<Integer>;"
	for _, tc := range []struct {
		name, src, want string
		limits          specializationLimits
	}{
		{"cache at limit", self, "", specializationLimits{1, 1, 11}},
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
