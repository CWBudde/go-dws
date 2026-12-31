package runtime

import (
	"slices"

	"github.com/cwbudde/go-dws/internal/types"
)

// SetRanges contains sorted, disjoint, non-adjacent inclusive ranges.
type SetRanges []IntRange

// NormalizedRanges returns a fresh representation of all members without
// expanding ranges. Its size depends on the stored entries, not their width.
func (s *SetValue) NormalizedRanges() SetRanges {
	spans := make(SetRanges, 0, len(s.Ranges)+len(s.MapStore))
	spans = append(spans, s.Ranges...)
	for v := range s.MapStore {
		spans = append(spans, IntRange{Start: v, End: v})
	}
	for bit := int64(0); bit < 64 && s.Elements>>bit != 0; bit++ {
		if s.Elements&(1<<bit) != 0 {
			spans = append(spans, IntRange{Start: bit, End: bit})
		}
	}
	return types.MergeOrdinalRanges(spans)
}

// Union returns the members of either set.
func (a SetRanges) Union(b SetRanges) SetRanges {
	return types.MergeOrdinalRanges(slices.Concat(a, b))
}

// Intersection returns the members common to both sets.
func (a SetRanges) Intersection(b SetRanges) SetRanges {
	var result SetRanges
	for len(a) > 0 && len(b) > 0 {
		x, y := a[0], b[0]
		lo, hi := max(x.Start, y.Start), min(x.End, y.End)
		if lo <= hi {
			result = append(result, IntRange{Start: lo, End: hi})
		}
		if x.End <= y.End {
			a = a[1:]
		}
		if y.End <= x.End {
			b = b[1:]
		}
	}
	return result
}

// Difference returns the members of a outside b. Only split strictly inside
// a range so neither endpoint adjustment can overflow.
func (a SetRanges) Difference(b SetRanges) SetRanges {
	var result SetRanges
nextRange:
	for _, x := range a {
		for len(b) > 0 && b[0].End < x.Start {
			b = b[1:]
		}
		for _, y := range b {
			if y.Start > x.End {
				break
			}
			if y.Start > x.Start {
				result = append(result, IntRange{Start: x.Start, End: y.Start - 1})
			}
			if y.End >= x.End {
				continue nextRange
			}
			x.Start = y.End + 1
		}
		result = append(result, x)
	}
	return result
}
