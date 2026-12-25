package runtime

import (
	"cmp"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/cwbudde/go-dws/internal/jsonvalue"
)

// comparisonOperand keeps an uninitialized Variant distinct from explicit
// Null. Only uninitialized and JSON Undefined also equal falsey scalars.
func comparisonOperand(v Value) (Value, bool) {
	empty := false
	if wrapper, ok := v.(VariantWrapper); ok {
		empty = wrapper.IsUninitialized()
		v = wrapper.UnwrapVariant()
	}
	return VariantOrdinal(comparisonReference(JSONComparisonScalar(v))), empty || isUndefinedJSON(v)
}

// VariantOrdinal returns the integer that DWScript stores in a Variant for an
// enum or integer subrange. The declared type is not part of the payload, so
// enums of different declarations compare by ordinal once boxed.
func VariantOrdinal(v Value) Value {
	switch ordinal := v.(type) {
	case *EnumValue:
		return &IntegerValue{Value: int64(ordinal.OrdinalValue)}
	case *SubrangeValue:
		return &IntegerValue{Value: int64(ordinal.Value)}
	}
	return v
}

func variantEqual(left, right Value) (bool, error) {
	l, emptyLeft := comparisonOperand(left)
	r, emptyRight := comparisonOperand(right)
	if emptyLeft {
		return emptyRight || IsFalsey(r), nil
	}
	if emptyRight {
		return IsFalsey(l), nil
	}
	// Only scalars may be converted. References keep their identity even if
	// their display text looks like the scalar on the other side.
	leftScalar, rightScalar := variantScalar(l), variantScalar(r)
	if leftScalar != rightScalar {
		return false, nil
	}
	if !leftScalar {
		return equalUnwrapped(l, r)
	}
	if order, ordered, handled := CompareVariantScalars(l, r); handled {
		return ordered && order == 0, nil
	}
	if IsFloat(l) || IsFloat(r) {
		other := l
		if IsFloat(l) {
			other = r
		}
		return false, fmt.Errorf("type error in float operation: expected FLOAT or INTEGER, got %s", other.Type())
	}
	return l.String() == r.String(), nil
}

func variantScalar(v Value) bool {
	switch KindOf(v) {
	case KindBoolean, KindInteger, KindFloat, KindString:
		return true
	}
	return false
}

func isUndefinedJSON(value Value) bool {
	j, ok := value.(*JSONValue)
	return ok && j.Value.Kind() == jsonvalue.KindUndefined
}

// JSONComparisonScalar mirrors the connector's ToVariant conversion. It is
// deliberately comparison-only: arithmetic and JSON ownership keep their values.
func JSONComparisonScalar(value Value) Value {
	j, ok := value.(*JSONValue)
	if !ok {
		return value
	}
	switch j.Value.Kind() {
	case jsonvalue.KindInt64:
		return &IntegerValue{Value: j.Value.Int64Value()}
	case jsonvalue.KindNumber:
		return &FloatValue{Value: j.Value.NumberValue()}
	case jsonvalue.KindBoolean:
		return &BooleanValue{Value: j.Value.BoolValue()}
	case jsonvalue.KindNull:
		return &NullValue{}
	case jsonvalue.KindUndefined:
		return &UnassignedValue{}
	default:
		return &StringValue{Value: j.String()}
	}
}

// CompareVariantScalars returns an unordered result for a number compared with
// a nonnumeric string, as VarCompareSafe does. Two strings remain lexical.
func CompareVariantScalars(left, right Value) (order int, ordered, handled bool) {
	_, leftString := left.(*StringValue)
	_, rightString := right.(*StringValue)
	if leftString && rightString {
		return strings.Compare(left.String(), right.String()), true, true
	}
	leftNumeric := IsNumeric(left)
	rightNumeric := IsNumeric(right)
	numericPair := (leftNumeric && (rightNumeric || rightString)) || (rightNumeric && leftString)
	if !numericPair {
		return 0, false, false
	}
	l, lok := parseVariantComparisonNumber(left)
	r, rok := parseVariantComparisonNumber(right)
	if !lok || !rok {
		return 0, false, true
	}
	li, lint := l.(*IntegerValue)
	ri, rint := r.(*IntegerValue)
	if lint && rint {
		return cmp.Compare(li.Value, ri.Value), true, true
	}
	lf, rf := variantComparisonFloat(l), variantComparisonFloat(r)
	if math.IsNaN(lf) || math.IsNaN(rf) {
		return 0, false, true
	}
	return cmp.Compare(lf, rf), true, true
}

func parseVariantComparisonNumber(v Value) (Value, bool) {
	s, ok := v.(*StringValue)
	if !ok {
		return v, true
	}
	text := strings.TrimSpace(s.Value)
	if i, err := strconv.ParseInt(text, 10, 64); err == nil {
		return &IntegerValue{Value: i}, true
	}
	f, err := strconv.ParseFloat(text, 64)
	return &FloatValue{Value: f}, err == nil
}

func variantComparisonFloat(value Value) float64 {
	switch v := value.(type) {
	case *IntegerValue:
		return float64(v.Value)
	case *FloatValue:
		return v.Value
	default:
		return math.NaN()
	}
}
