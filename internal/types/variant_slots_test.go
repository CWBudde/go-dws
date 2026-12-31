package types

import (
	"math"
	"testing"
)

func TestVariantSlots(t *testing.T) {
	// Large layouts are described structurally and never allocated.
	var wide Type = INTEGER
	for range 3 {
		wide = NewStaticArrayType(wide, 1, 1<<20)
	}
	four := NewStaticArrayType(wide, 0, 3)
	recursive := &RecordType{}
	recursive.Fields = map[string]Type{"self": recursive}
	alias := &TypeAlias{}
	alias.AliasedType = alias
	var low int
	for _, tt := range []struct {
		name string
		typ  Type
		want int64
		ok   bool
	}{
		{"two elements", NewStaticArrayType(INTEGER, -4, -3), 2, true},
		{"large on 386", four, 1 << 62, true},
		{"product overflow", NewStaticArrayType(four, 1, 2), 0, false},
		{"sum overflow", &RecordType{Fields: map[string]Type{"a": four, "b": four}}, 0, false},
		{"missing field type", &RecordType{Fields: map[string]Type{"a": nil}}, 0, false},
		{"zero slots", NewStaticArrayType(&RecordType{}, -1, 7), 0, true},
		{"missing bound", &ArrayType{LowBound: &low, ElementType: INTEGER}, 0, false},
		{"reversed", NewStaticArrayType(INTEGER, 8, 2), 0, false},
		{"full width", NewStaticArrayType(four, math.MinInt, math.MaxInt), 0, false},
		{"unknown", nil, 0, false},
		{"recursive value", recursive, 0, false},
		{"cycle through reference", NewDynamicArrayType(recursive), 1, true},
		{"cyclic alias", alias, 0, false},
		{"void", VOID, 0, false},
		{"unbounded set", NewSetType(INTEGER), 0, false},
		{"reference", NewDynamicArrayType(four), 1, true},
		{"subrange", NewSetType(&SubrangeType{LowBound: 1, HighBound: 63}), 1, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got, ok := VariantSlots(tt.typ); got != tt.want || ok != tt.ok {
				t.Fatalf("slots = (%d, %t), want (%d, %t)", got, ok, tt.want, tt.ok)
			}
		})
	}
}
