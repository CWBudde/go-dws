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
		typ  Type
		name string
		want int64
		ok   bool
	}{
		{NewStaticArrayType(INTEGER, -4, -3), "two elements", 2, true},
		{four, "large on 386", 1 << 62, true},
		{NewStaticArrayType(four, 1, 2), "product overflow", 0, false},
		{&RecordType{Fields: map[string]Type{"a": four, "b": four}}, "sum overflow", 0, false},
		{&RecordType{Fields: map[string]Type{"a": nil}}, "missing field type", 0, false},
		{NewStaticArrayType(&RecordType{}, -1, 7), "zero slots", 0, true},
		{&ArrayType{LowBound: &low, ElementType: INTEGER}, "missing bound", 0, false},
		{NewStaticArrayType(INTEGER, 8, 2), "reversed", 0, false},
		{NewStaticArrayType(four, math.MinInt, math.MaxInt), "full width", 0, false},
		{nil, "unknown", 0, false},
		{recursive, "recursive value", 0, false},
		{NewDynamicArrayType(recursive), "cycle through reference", 1, true},
		{alias, "cyclic alias", 0, false},
		{VOID, "void", 0, false},
		{NewSetType(INTEGER), "unbounded set", 0, false},
		{NewDynamicArrayType(four), "reference", 1, true},
		{NewSetType(&SubrangeType{LowBound: 1, HighBound: 63}), "subrange", 1, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got, ok := VariantSlots(tt.typ); got != tt.want || ok != tt.ok {
				t.Fatalf("slots = (%d, %t), want (%d, %t)", got, ok, tt.want, tt.ok)
			}
		})
	}
}
