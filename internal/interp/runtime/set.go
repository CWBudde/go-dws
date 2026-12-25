package runtime

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/cwbudde/go-dws/internal/types"
)

// IntRange represents an integer range for lazy set storage.
// Used by SetValue to efficiently represent large contiguous ranges
// without allocating individual elements.
type IntRange struct {
	Start int64
	End   int64
}

func (r IntRange) bounds() (int64, int64) {
	return min(r.Start, r.End), max(r.Start, r.End)
}

// AddTo expands an inclusive range in either direction into an ordinal map.
func (r IntRange) AddTo(ordinals map[int64]bool) {
	lo, hi := r.bounds()
	for v := lo; ; v++ {
		ordinals[v] = true
		if v == hi {
			return // Stop before incrementing High(Integer).
		}
	}
}

// SetValue represents a set value in DWScript.
// Sets are collections of enumerated values or integers with set operations.
//
// Storage Strategy:
//   - Small sets (< 64 elements): Bitmask in Elements field
//   - Large sets: Map storage in MapStore field
//   - Contiguous ranges: Lazy storage in Ranges field
type SetValue struct {
	SetType  *types.SetType // The set type metadata
	MapStore map[int64]bool // Map storage for large sets
	Ranges   []IntRange     // Lazy storage for contiguous ranges
	Elements uint64         // Bitmask storage for small sets (up to 64 elements)
}

// Type returns "SET".
func (s *SetValue) Type() string {
	return "SET"
}

// String lists members in ordinal order, using compact range notation when
// the set is too large to expand for output.
func (s *SetValue) String() string {
	if s.SetType == nil || s.SetType.ElementType == nil {
		return "[]"
	}

	spans := s.NormalizedRanges()
	ordinals, err := s.expandOrdinals(spans)
	if err != nil {
		elements := make([]string, len(spans))
		for i, r := range spans {
			elements[i] = strconv.FormatInt(r.Start, 10)
			if r.Start != r.End {
				elements[i] += ".." + strconv.FormatInt(r.End, 10)
			}
		}
		return "[" + strings.Join(elements, ", ") + "]"
	}

	enumType, isEnum := types.GetUnderlyingType(s.SetType.ElementType).(*types.EnumType)
	elements := make([]string, len(ordinals))
	for i, ordinal := range ordinals {
		if isEnum && enumType != nil {
			elements[i] = enumType.GetEnumName(int(ordinal))
		}
		if elements[i] == "" {
			elements[i] = strconv.FormatInt(ordinal, 10)
		}
	}
	return "[" + strings.Join(elements, ", ") + "]"
}

// Ordinals returns members in ascending order for output. Sets containing
// lazy ranges are limited to 65536 distinct members during expansion.
func (s *SetValue) Ordinals() ([]int64, error) {
	return s.expandOrdinals(s.NormalizedRanges())
}

func (s *SetValue) expandOrdinals(spans SetRanges) ([]int64, error) {
	const limit = 1 << 16
	count := 0
	for _, r := range spans {
		// Unsigned subtraction gives the distance even across zero. Check it
		// before adding one, as the full Integer domain has 2^64 members.
		distance := uint64(r.End) - uint64(r.Start)
		if len(s.Ranges) != 0 && distance >= uint64(limit-count) {
			return nil, fmt.Errorf("set expansion exceeds %d members", limit)
		}
		count += int(distance) + 1
	}

	ordinals := make([]int64, 0, count)
	for _, r := range spans {
		for v := r.Start; ; v++ {
			ordinals = append(ordinals, v)
			if v == r.End {
				break // Do not increment High(Integer).
			}
		}
	}
	return ordinals, nil
}

// Only Integer sets accept the full signed DWScript Integer domain.
func (s *SetValue) isIntegerSet() bool {
	_, ok := types.GetUnderlyingType(s.SetType.ElementType).(*types.IntegerType)
	return ok && s.SetType.StorageKind == types.SetStorageMap
}

// HasElement checks if an element with the given ordinal value is in the set.
// Checks both lazy ranges and configured storage backend (bitmask or map).
func (s *SetValue) HasElement(ordinal int64) bool {
	if ordinal < 0 && !s.isIntegerSet() {
		return false
	}

	// First check lazy ranges (most common for large sets)
	for _, r := range s.Ranges {
		lo, hi := r.bounds()
		if lo <= ordinal && ordinal <= hi {
			return true
		}
	}

	// Choose storage backend based on set type
	switch s.SetType.StorageKind {
	case types.SetStorageBitmask:
		if ordinal >= 64 {
			return false // Out of range for bitset
		}
		mask := uint64(1) << uint(ordinal)
		return (s.Elements & mask) != 0

	case types.SetStorageMap:
		return s.MapStore[ordinal]

	default:
		return false
	}
}

// AddElement adds an element with the given ordinal value to the set.
// This mutates the set in place.
func (s *SetValue) AddElement(ordinal int64) {
	if ordinal < 0 && !s.isIntegerSet() {
		return
	}

	// Choose storage backend based on set type
	switch s.SetType.StorageKind {
	case types.SetStorageBitmask:
		if ordinal >= 64 {
			return // Out of range for bitset
		}
		mask := uint64(1) << uint(ordinal)
		s.Elements |= mask

	case types.SetStorageMap:
		s.MapStore[ordinal] = true
	}
}

// RemoveElement removes an element with the given ordinal value from the set.
// This mutates the set in place.
func (s *SetValue) RemoveElement(ordinal int64) {
	if ordinal < 0 && !s.isIntegerSet() {
		return
	}

	// Choose storage backend based on set type
	switch s.SetType.StorageKind {
	case types.SetStorageBitmask:
		if ordinal < 64 {
			s.Elements &^= uint64(1) << uint(ordinal)
		}
	case types.SetStorageMap:
		delete(s.MapStore, ordinal)
	}
	if len(s.Ranges) > 0 {
		s.removeFromRanges(ordinal)
	}
}

// A value can occur in multiple overlapping ranges. Split each containing
// range without stepping past either limit of the Integer domain.
func (s *SetValue) removeFromRanges(ordinal int64) {
	remaining := make([]IntRange, 0, len(s.Ranges))
	for _, r := range s.Ranges {
		lo, hi := r.bounds()
		if ordinal < lo || ordinal > hi {
			remaining = append(remaining, r)
			continue
		}
		if lo < ordinal {
			remaining = append(remaining, IntRange{Start: lo, End: ordinal - 1})
		}
		if ordinal < hi {
			remaining = append(remaining, IntRange{Start: ordinal + 1, End: hi})
		}
	}
	s.Ranges = remaining
}

// NewSetValue creates a new empty SetValue with the given set type.
func NewSetValue(setType *types.SetType) *SetValue {
	sv := &SetValue{
		SetType:  setType,
		Elements: 0,
	}

	// Initialize map storage if needed for large enums
	if setType.StorageKind == types.SetStorageMap {
		sv.MapStore = make(map[int64]bool)
	}

	return sv
}

// GetSetElementTypeName returns the element type name for error messages.
func (s *SetValue) GetSetElementTypeName() string {
	if s.SetType == nil || s.SetType.ElementType == nil {
		return "Unknown"
	}
	return s.SetType.ElementType.String()
}

// Copy returns a deep copy of the set. Sets are value types in DWScript:
// assignment and parameter passing copy the set contents.
func (s *SetValue) Copy() Value {
	if s == nil {
		return nil
	}
	copied := &SetValue{
		SetType:  s.SetType,
		Elements: s.Elements,
	}
	if s.MapStore != nil {
		copied.MapStore = make(map[int64]bool, len(s.MapStore))
		for k, v := range s.MapStore {
			copied.MapStore[k] = v
		}
	}
	if s.Ranges != nil {
		copied.Ranges = append([]IntRange(nil), s.Ranges...)
	}
	return copied
}

// Compile-time interface satisfaction check.
var _ CopyableValue = (*SetValue)(nil)
