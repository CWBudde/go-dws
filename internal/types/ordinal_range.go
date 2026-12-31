package types

import (
	"cmp"
	"math"
	"slices"
)

// OrdinalRange represents an integer range for lazy set storage.
// Used by SetValue to efficiently represent large contiguous ranges
// without allocating individual elements.
type OrdinalRange struct {
	Start int64
	End   int64
}

// Bounds returns the inclusive endpoints in ascending order.
func (r OrdinalRange) Bounds() (int64, int64) {
	return min(r.Start, r.End), max(r.Start, r.End)
}

// AddTo expands an inclusive range in either direction into an ordinal map.
func (r OrdinalRange) AddTo(ordinals map[int64]bool) {
	lo, hi := r.Bounds()
	for v := lo; ; v++ {
		ordinals[v] = true
		if v == hi {
			return // Stop before incrementing High(Integer).
		}
	}
}

// MergeOrdinalRanges sorts and compacts a private slice of inclusive ranges
// in place. Its cost depends only on the number of spans, even across High(Integer).
func MergeOrdinalRanges(spans []OrdinalRange) []OrdinalRange {
	for i, span := range spans {
		spans[i].Start, spans[i].End = span.Bounds()
	}
	slices.SortFunc(spans, func(a, b OrdinalRange) int { return cmp.Compare(a.Start, b.Start) })
	merged := spans[:0]
	for _, r := range spans {
		if len(merged) > 0 {
			last := &merged[len(merged)-1]
			if last.End == math.MaxInt64 || r.Start <= last.End+1 {
				last.End = max(last.End, r.End)
				continue
			}
		}
		merged = append(merged, r)
	}
	return merged
}
