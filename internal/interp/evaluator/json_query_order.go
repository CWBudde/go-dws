package evaluator

import (
	"cmp"
	"math"

	"github.com/cwbudde/go-dws/internal/jsonvalue"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// The JSON connector puts non-objects and missing or complex keys first in
// either direction. A tie advances to the next key, then retains input order.
func compareJSONRows(a, b *jsonvalue.Value, keys []*ast.JSONOrderNode) int {
	if a.Kind() != jsonvalue.KindObject || b.Kind() != jsonvalue.KindObject {
		return compareBool(a.Kind() == jsonvalue.KindObject, b.Kind() == jsonvalue.KindObject)
	}
	for _, key := range keys {
		x, y := a.ObjectGet(key.Field.Value), b.ObjectGet(key.Field.Value)
		left, right := jsonSortRank(x), jsonSortRank(y)
		if left == noJSONKey || right == noJSONKey {
			if left != right {
				return cmp.Compare(left, right)
			}
			continue
		}
		order := cmp.Compare(left, right)
		if order == 0 {
			order = compareJSONScalars(x, y)
		}
		if order != 0 {
			if ident.Equal(key.Direction.Literal, "desc") {
				return -order
			}
			return order
		}
	}
	return 0
}

const (
	noJSONKey = iota
	jsonNullKey
	jsonBoolKey
	jsonNumberKey
	jsonStringKey
)

// Numeric coercion between a string and a number would make sorting
// non-transitive when two strings compare lexically. Order by kind first.
func jsonSortRank(v *jsonvalue.Value) int {
	switch v.Kind() {
	case jsonvalue.KindNull:
		return jsonNullKey
	case jsonvalue.KindBoolean:
		return jsonBoolKey
	case jsonvalue.KindInt64, jsonvalue.KindNumber:
		return jsonNumberKey
	case jsonvalue.KindString:
		return jsonStringKey
	default:
		return noJSONKey
	}
}

func compareJSONScalars(x, y *jsonvalue.Value) int {
	switch x.Kind() {
	case jsonvalue.KindBoolean:
		return compareBool(x.BoolValue(), y.BoolValue())
	case jsonvalue.KindString:
		return cmp.Compare(x.StringValue(), y.StringValue())
	case jsonvalue.KindInt64:
		if y.Kind() == jsonvalue.KindNumber {
			return compareJSONIntFloat(x.Int64Value(), y.NumberValue())
		}
		return cmp.Compare(x.Int64Value(), y.Int64Value())
	case jsonvalue.KindNumber:
		if y.Kind() == jsonvalue.KindInt64 {
			return -compareJSONIntFloat(y.Int64Value(), x.NumberValue())
		}
		return cmp.Compare(x.NumberValue(), y.NumberValue())
	}
	return 0
}

func compareBool(a, b bool) int {
	if a == b {
		return 0
	}
	if a {
		return 1
	}
	return -1
}

// Truncate the float first so distinct integers beyond 2^53 never tie
// with the same float. Match cmp.Compare for NaN and infinities.
func compareJSONIntFloat(i int64, f float64) int {
	switch {
	case math.IsNaN(f) || f < math.MinInt64:
		return 1
	case f >= 1<<63:
		return -1
	}
	if c := cmp.Compare(i, int64(f)); c != 0 {
		return c
	}
	return cmp.Compare(float64(i), f)
}
