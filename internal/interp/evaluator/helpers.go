package evaluator

import (
	"unicode/utf8"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// This file contains shared helper functions for the evaluator.

// IsTruthy determines if a value is considered "true" for conditional logic.
// Support Variant→Boolean implicit conversion.
// DWScript semantics for Variant→Boolean: empty/nil/zero → false, otherwise → true
func IsTruthy(val Value) bool {
	switch v := val.(type) {
	case *runtime.BooleanValue:
		return v.Value
	default:
		// Check if this is a Variant type by type name
		// (VariantValue is in internal/interp, not runtime, so we check by type string)
		if runtime.KindOf(val) == runtime.KindVariant {
			// For variants, we need to unwrap and check the underlying value
			// This requires accessing the Value field, but VariantValue is not imported here
			// Use VariantToBool helper
			return VariantToBool(val)
		}
		// In DWScript, only booleans and variants can be used in conditions
		// Non-boolean values in conditionals would be a type error
		// But we return false as a safe default
		return false
	}
}

// VariantToBool converts a variant value to boolean using DWScript semantics.
// Support Variant→Boolean coercion rules:
// - nil/null → false
// - Integer 0 → false, non-zero → true
// - Float 0.0 → false, non-zero → true
// - String "" → false, non-empty → true
// - Objects/arrays → true (non-nil)
func VariantToBool(val Value) bool {
	if val == nil {
		return false
	}

	// First, check if this is a VariantWrapper and unwrap it
	// This handles *VariantValue without needing to import it (avoids circular dependency)
	if wrapper, ok := val.(runtime.VariantWrapper); ok {
		unwrapped := wrapper.UnwrapVariant()
		// Recursively evaluate the unwrapped value
		return VariantToBool(unwrapped)
	}

	switch v := val.(type) {
	case *runtime.BooleanValue:
		return v.Value
	case *runtime.IntegerValue:
		return v.Value != 0
	case *runtime.FloatValue:
		return v.Value != 0.0
	case *runtime.StringValue:
		return v.Value != ""
	case *runtime.NilValue:
		return false
	case *runtime.JSONValue:
		return !v.Value.IsFalsey()
	default:
		// Check by type name for types not in runtime package
		switch runtime.KindOf(val) {
		case runtime.KindNil, runtime.KindUnassigned, runtime.KindNull:
			return false
		default:
			// For objects, arrays, records, etc: non-nil → true
			return true
		}
	}
}

// ValuesEqual is now defined in array_helpers.go
// with full Variant unwrapping and RecordValue support.

// IsInRange checks if value is within the range [start, end] inclusive.
// Supports Integer, Float, String (character), and Enum values.
func IsInRange(value, start, end Value) bool {
	// Unwrap variants so 'case v of 1..2' matches when the selector or the
	// range bounds are Variant-wrapped (see fixture case_variant).
	value = unwrapVariant(value)
	start = unwrapVariant(start)
	end = unwrapVariant(end)

	// Handle nil values (uninitialized variants)
	if value == nil || start == nil || end == nil {
		return false // Cannot perform range check with uninitialized variants
	}

	// Handle different value types
	switch v := value.(type) {
	case *runtime.IntegerValue:
		startInt, startOk := start.(*runtime.IntegerValue)
		endInt, endOk := end.(*runtime.IntegerValue)
		if startOk && endOk {
			return v.Value >= startInt.Value && v.Value <= endInt.Value
		}
		// Mixed Integer selector with enum bounds: DWScript promotes enums to
		// Integer implicitly, so compare declared ordinals.
		startOrd, startOrdOk := integerOrEnumOrdinal(start)
		endOrd, endOrdOk := integerOrEnumOrdinal(end)
		if startOrdOk && endOrdOk {
			return int(v.Value) >= startOrd && int(v.Value) <= endOrd
		}

	case *runtime.FloatValue:
		startFloat, startOk := start.(*runtime.FloatValue)
		endFloat, endOk := end.(*runtime.FloatValue)
		if startOk && endOk {
			return v.Value >= startFloat.Value && v.Value <= endFloat.Value
		}

	case *runtime.StringValue:
		// For strings, compare character by character
		startStr, startOk := start.(*runtime.StringValue)
		endStr, endOk := end.(*runtime.StringValue)
		// Use rune-based comparison to handle UTF-8 correctly
		if startOk && endOk && RuneLength(v.Value) == 1 && RuneLength(startStr.Value) == 1 && RuneLength(endStr.Value) == 1 {
			// Single character comparison (for 'A'..'Z' style ranges)
			charVal, _ := RuneAt(v.Value, 1)
			charStart, _ := RuneAt(startStr.Value, 1)
			charEnd, _ := RuneAt(endStr.Value, 1)
			return charVal >= charStart && charVal <= charEnd
		}
		// Fall back to string comparison for multi-char strings
		if startOk && endOk {
			return v.Value >= startStr.Value && v.Value <= endStr.Value
		}

	case *runtime.EnumValue:
		return enumInRange(v, start, end)

	default:
		// Non-ordinal selectors (records, objects, arrays) have no range.
		return false
	}

	// Mixed numeric bounds follow the same promotion as scalar labels.
	if isNumericKind(runtime.KindOf(start)) && isNumericKind(runtime.KindOf(end)) {
		low, lowOK, _ := compareVariantScalars(value, start)
		high, highOK, _ := compareVariantScalars(value, end)
		return lowOK && highOK && low >= 0 && high <= 0
	}
	return false
}

// enumInRange implements DWScript range checks for an enum selector.
//
// The comparison uses declared ordinal values, exactly like the enum
// comparison operators in evalEnumBinaryOp. "case e of A..C" therefore always
// agrees with "(e >= A) and (e <= C)", including for enumerations declared
// with explicit, non-monotonic or duplicated ordinals such as
// (A = 1, B = 10, C = 2) or (A = 1, B = 1, C = 2).
//
// Enum bounds must still belong to the selector's enumeration; values of a
// different enumeration never match. Mixed Integer/Enum bounds also compare
// declared ordinals, matching DWScript's implicit enum-to-Integer promotion.
// Reversed bounds never match, mirroring the Integer, Float and String arms
// of IsInRange.
func enumInRange(value *runtime.EnumValue, start, end Value) bool {
	return enumInOrdinalRange(value, start, end)
}

// enumInOrdinalRange compares an enum selector against its bounds using
// declared ordinals. Any enum bound must still belong to the selector's
// enumeration.
func enumInOrdinalRange(value *runtime.EnumValue, start, end Value) bool {
	startOrd, startOk := enumComparableOrdinal(value, start)
	if !startOk {
		return false
	}

	endOrd, endOk := enumComparableOrdinal(value, end)
	if !endOk {
		return false
	}

	return value.OrdinalValue >= startOrd && value.OrdinalValue <= endOrd
}

// enumComparableOrdinal returns the ordinal of a bound that may be compared
// against the given enum selector.
func enumComparableOrdinal(value *runtime.EnumValue, bound Value) (int, bool) {
	if boundEnum, ok := bound.(*runtime.EnumValue); ok && !sameEnumeration(value, boundEnum) {
		return 0, false
	}

	return integerOrEnumOrdinal(bound)
}

// sameEnumeration reports whether two enum values belong to the same
// enumeration. Resolved declaration identity wins; the case-insensitive type
// name is only consulted when either side lacks metadata.
func sameEnumeration(a, b *runtime.EnumValue) bool {
	if a.EnumType != nil && b.EnumType != nil {
		return a.EnumType == b.EnumType
	}
	return ident.Equal(a.TypeName, b.TypeName)
}

// integerOrEnumOrdinal returns the declared ordinal of an Integer or Enum bound.
func integerOrEnumOrdinal(val Value) (int, bool) {
	switch v := val.(type) {
	case *runtime.IntegerValue:
		return int(v.Value), true
	case *runtime.EnumValue:
		return v.OrdinalValue, true
	default:
		return 0, false
	}
}

// RuneLength returns the number of Unicode characters (runes) in a string.
func RuneLength(s string) int {
	return utf8.RuneCountInString(s)
}

// RuneAt returns the rune at the given 1-based index in the string.
// Returns the rune and true if the index is valid, or 0 and false otherwise.
func RuneAt(s string, index int) (rune, bool) {
	if index < 1 {
		return 0, false
	}

	runes := []rune(s)
	if index > len(runes) {
		return 0, false
	}

	return runes[index-1], true
}

// RuneReplace replaces the rune at the given 1-based index with the given rune.
// Returns the new string and true if successful, or empty string and false otherwise.
func RuneReplace(s string, index int, replacement rune) (string, bool) {
	if index < 1 {
		return "", false
	}

	runes := []rune(s)
	if index > len(runes) {
		return "", false
	}

	runes[index-1] = replacement
	return string(runes), true
}

// IsFalsey determines if a value is "falsey" (default/zero value for its type).
// Exported for use by test utilities across packages.
func IsFalsey(val Value) bool {
	// Handle nil (from unassigned variants)
	if val == nil {
		return true
	}

	switch v := val.(type) {
	case *runtime.IntegerValue:
		return v.Value == 0
	case *runtime.FloatValue:
		return v.Value == 0.0
	case *runtime.StringValue:
		return v.Value == ""
	case *runtime.BooleanValue:
		return !v.Value
	case *runtime.NilValue:
		return true
	case *runtime.ArrayValue:
		// Empty arrays are falsey
		return len(v.Elements) == 0
	case *runtime.JSONValue:
		return v.Value.IsFalsey()
	default:
		// Check by type name for types not in runtime package
		switch runtime.KindOf(val) {
		case runtime.KindNil, runtime.KindUnassigned, runtime.KindNull:
			return true
		case runtime.KindVariant:
			// Variant values need to be unwrapped
			if wrapper, ok := val.(runtime.VariantWrapper); ok {
				return IsFalsey(wrapper.UnwrapVariant())
			}
			return false
		default:
			// Other types (objects, classes, etc.) are truthy if non-nil
			return false
		}
	}
}

// isVariantOperand also recognizes the bare Unassigned and Null literals,
// which have no wrapper until stored in a Variant.
func isVariantOperand(value Value) bool {
	_, boxed := value.(runtime.VariantWrapper)
	return boxed || runtime.IsUnassigned(value) || runtime.IsNull(value)
}

// unwrapVariant unwraps a Variant value to its underlying value.
func unwrapVariant(value Value) Value {
	// Check if this is a VariantWrapper (runtime.VariantWrapper interface)
	if wrapper, ok := value.(runtime.VariantWrapper); ok {
		unwrapped := wrapper.UnwrapVariant()
		if unwrapped == nil {
			// Uninitialized variant becomes nil value
			return &runtime.NilValue{}
		}
		return unwrapped
	}
	return value
}
