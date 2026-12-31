package types

import "math"

// VariantSlots returns the static storage size used by DWScript's SizeOf.
// The unit is a Variant slot, independent of the host word size. An unknown
// layout or a count that cannot fit a script Integer has no result.
func VariantSlots(typ Type) (int64, bool) {
	return slotCounts{}.count(typ)
}

// Keep the cache local to one query. A type may still be under construction
// at another point in the program. A negative entry marks a by-value cycle.
type slotCounts map[Type]int64

func (sizes slotCounts) count(typ Type) (int64, bool) {
	if size, seen := sizes[typ]; seen {
		if size < 0 {
			return 0, false
		}
		return size, true
	}
	sizes[typ] = -1
	size, ok := sizes.layout(typ)
	if ok {
		sizes[typ] = size
	}
	return size, ok
}

func (sizes slotCounts) layout(typ Type) (int64, bool) {
	switch t := typ.(type) {
	case *TypeAlias:
		return sizes.count(t.AliasedType)
	case *IntegerType, *StringType, *BooleanType, *FloatType, *DateTimeType, *EnumType, *SubrangeType,
		*VariantType, *JSONVariantType, *ByteBufferType, *NilType, *ClassType, *ClassOfType, *InterfaceType,
		*RecordMetaType, *FunctionPointerType, *MethodPointerType, *FunctionType, *AssociativeArrayType:
		return 1, true
	case *RecordType:
		if t.MapElement != nil {
			// A host map has no statically declared instance fields.
			return 0, false
		}
		var total int64
		for _, field := range t.Fields {
			width, ok := sizes.count(field)
			if !ok || width > math.MaxInt64-total {
				return 0, false
			}
			total += width
		}
		return total, true
	case *SetType:
		low, high, ok := OrdinalBounds(t.ElementType)
		if !ok || high < low {
			return 0, false
		}
		// ReadSetOfType uses zero through the highest enum ordinal,
		// including gaps and any unused ordinals before the first value.
		if _, enum := GetUnderlyingType(t.ElementType).(*EnumType); enum && low > 0 {
			low = 0
		}
		// TSetOfSymbol reserves an extra slot even at exact multiples of 64.
		count := uint64(high) - uint64(low) + 1
		if count == 0 {
			return 0, false
		}
		return 1 + int64(count/64), true
	case *ArrayType:
		if t.IsDynamic() {
			return 1, true
		}
		if t.LowBound == nil || t.HighBound == nil || *t.HighBound < *t.LowBound {
			return 0, false
		}
		// Subtract unsigned before adding one, including for negative bounds.
		distance := uint64(*t.HighBound) - uint64(*t.LowBound)
		if distance >= math.MaxInt64 {
			return 0, false
		}
		count := int64(distance) + 1
		width, ok := sizes.count(t.ElementType)
		if !ok || width > math.MaxInt64/count {
			return 0, false
		}
		return count * width, true
	default:
		return 0, false
	}
}
