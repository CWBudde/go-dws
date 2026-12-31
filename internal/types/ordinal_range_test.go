package types

import (
	"math"
	"slices"
	"testing"
)

func TestMergeOrdinalRanges(t *testing.T) {
	const low, high = math.MinInt64, math.MaxInt64
	got := MergeOrdinalRanges([]OrdinalRange{
		{high, 4}, {high, high}, {low, -1}, {-2, low}, {3, 3}, {2, 0},
	})
	if !slices.Equal(got, []OrdinalRange{{low, high}}) {
		t.Fatalf("adjacent spans across the Integer domain: %v", got)
	}
	got = MergeOrdinalRanges([]OrdinalRange{{high, 2}, {0, low}})
	if !slices.Equal(got, []OrdinalRange{{low, 0}, {2, high}}) {
		t.Fatalf("missing 1: %v", got)
	}
}
