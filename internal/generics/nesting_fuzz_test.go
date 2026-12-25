package generics

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil"
)

func FuzzGenericNesting(f *testing.F) {
	for _, seed := range [][3]byte{
		{0, 0, 0}, {0, 7, 7}, {0, 7, 6}, {1, 7, 6}, {1, 7, 7},
		{2, 0, 0}, {2, 7, 7}, {3, 1, 1}, {3, 7, 7}, {4, 1, 14},
	} {
		f.Add(seed[0], seed[1], seed[2])
	}
	f.Fuzz(func(t *testing.T, shape, length, budget byte) {
		data := []byte{shape % 5, length%8 + 1, budget}
		if data[0] < 2 {
			// Acyclic chains always end at a leaf within eight declarations.
			checkGenericNesting(t, data)
			return
		}
		testutil.RunBoundedProbe(t, "TestGenericNestingProbe", data)
	})
}

func TestGenericNestingProbe(t *testing.T) {
	testutil.ReplayBoundedProbe(t, []byte{0, 2, 1}, checkGenericNesting)
}

func checkGenericNesting(t *testing.T, data []byte) {
	if len(data) != 3 || data[0] > 4 || data[1] < 1 || data[1] > 8 {
		t.Fatalf("invalid generic probe %x", data)
	}
	src, limits, want := genericProbeCase(data[0], int(data[1]), int(data[2]))
	err := monomorphizeWithLimits(parseProgram(t, src), limits)
	if want == "" {
		if err != nil {
			t.Fatalf("probe %x: %v", data, err)
		}
		return
	}
	var limitErr *LimitError
	if !errors.As(err, &limitErr) || !limitErr.Pos.IsValid() || err.Error() != want {
		t.Fatalf("probe %x: got %v, want %s", data, err, want)
	}
}

func genericProbeCase(shape byte, length, budget int) (string, specializationLimits, string) {
	limit := 1 + budget%8
	const growing = "type TG<T> = class Next: TG<TG<T>>; end;\nvar x: TG<Integer>;"
	switch shape {
	case 3:
		return growing, specializationLimits{depth: limit, count: 10, nameBytes: 4096},
			fmt.Sprintf("Generic specialization depth exceeds %d at 1:26", limit)
	case 4:
		size := 11 + budget%64
		return growing, specializationLimits{depth: 8, count: 10, nameBytes: size},
			fmt.Sprintf("Generic specialization names exceed %d bytes at 1:26", size)
	}

	// Each TG0<Integer> through TG7<Integer> costs exactly 12 bytes.
	// Neither a cached self-reference nor a case variant should be charged.
	var chain strings.Builder
	for i := range length {
		fmt.Fprintf(&chain, "type TG%d<T> = class ", i)
		if i+1 < length || shape == 2 {
			fmt.Fprintf(&chain, "Next: TG%d<T>; ", min(i+1, length-1))
		}
		chain.WriteString("end;\n")
	}
	src := chain.String() + "var x: TG0<Integer>;\nvar y: tg0<integer>;"
	limits := specializationLimits{depth: length, count: length, nameBytes: 12 * length}
	var want string
	switch shape {
	case 0:
		limits.depth = limit
		if limit < length {
			want = fmt.Sprintf("Generic specialization depth exceeds %d at %d:27", limit, limit)
		}
	case 1:
		limits.count = limit
		if limit < length {
			want = fmt.Sprintf("Generic specialization count exceeds %d at %d:27", limit, limit)
		}
	}
	return src, limits, want
}
