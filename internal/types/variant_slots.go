package types

import "math"

// VariantSlots returns the static storage size used by DWScript's SizeOf.
// The unit is a Variant slot, independent of the host word size. An unknown
// layout or a count that cannot fit a script Integer has no result.
func VariantSlots(typ Type) (int64, bool) {
	switch t := GetUnderlyingType(typ).(type) {
	case *IntegerType, *StringType:
		return 1, true
	case *ArrayType:
		if t.LowBound == nil || t.HighBound == nil || *t.HighBound < *t.LowBound {
			return 0, false
		}
		// Subtract unsigned before adding one, including for negative bounds.
		distance := uint64(*t.HighBound) - uint64(*t.LowBound)
		if distance >= math.MaxInt64 {
			return 0, false
		}
		count := int64(distance) + 1
		width, ok := VariantSlots(t.ElementType)
		if !ok || width > math.MaxInt64/count {
			return 0, false
		}
		return count * width, true
	default:
		return 0, false
	}
}
