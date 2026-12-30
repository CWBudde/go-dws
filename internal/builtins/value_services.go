package builtins

import (
	"strconv"
	"strings"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
)

// ValueServices supplies stateless scalar operations to builtin contexts in
// both the tree evaluator and the register VM. All state belongs to the caller.
type ValueServices struct{}

// UnwrapVariant returns the underlying value if input is a Variant, otherwise returns input as-is.
// This allows built-in functions to work with both direct values and Variant-wrapped values.
//
// This implements the builtins.Context interface method UnwrapVariant().
func (e ValueServices) UnwrapVariant(value Value) Value {
	if value != nil {
		// Check if it's a VariantValue and unwrap it
		if variant, ok := value.(*runtime.VariantValue); ok {
			if variant.Value == nil {
				return &runtime.UnassignedValue{}
			}
			return variant.Value
		}
	}
	return value
}

// ToInt64 converts a Value to int64, handling SubrangeValue and EnumValue.
// Returns the integer value and true if successful, 0 and false otherwise.
//
// This implements the builtins.Context interface method ToInt64().
func (e ValueServices) ToInt64(value Value) (int64, bool) {
	// Unwrap a Variant (including a JSONVariant) so builtins that accept a
	// Variant argument read the underlying scalar.
	if wrapper, ok := value.(runtime.VariantWrapper); ok {
		value = wrapper.UnwrapVariant()
	}
	// Simple implementations for types available in runtime package
	switch v := value.(type) {
	case *runtime.IntegerValue:
		return v.Value, true
	case *runtime.EnumValue:
		return v.OrdinalValue, true
	case *runtime.BooleanValue:
		if v.Value {
			return 1, true
		}
		return 0, true
	case *runtime.FloatValue:
		return int64(v.Value), true
	case *runtime.JSONValue:
		return v.AsInteger()
	default:
		return 0, false
	}
}

// ToBool converts a Value to bool.
// Returns the boolean value and true if successful, false and false otherwise.
//
// This implements the builtins.Context interface method ToBool().
func (e ValueServices) ToBool(value Value) (bool, bool) {
	switch v := value.(type) {
	case *runtime.BooleanValue:
		return v.Value, true
	case *runtime.IntegerValue:
		return v.Value != 0, true
	case *runtime.EnumValue:
		return v.OrdinalValue != 0, true
	default:
		return false, false
	}
}

// ToFloat64 converts a Value to float64, handling integer types.
// Returns the float value and true if successful, 0.0 and false otherwise.
//
// This implements the builtins.Context interface method ToFloat64().
func (e ValueServices) ToFloat64(value Value) (float64, bool) {
	// Unwrap a Variant (including a JSONVariant) so builtins that accept a
	// Variant argument read the underlying scalar.
	if wrapper, ok := value.(runtime.VariantWrapper); ok {
		value = wrapper.UnwrapVariant()
	}
	switch v := value.(type) {
	case *runtime.FloatValue:
		return v.Value, true
	case *runtime.IntegerValue:
		return float64(v.Value), true
	case *runtime.EnumValue:
		return float64(v.OrdinalValue), true
	case *runtime.JSONValue:
		return v.AsFloat()
	default:
		return 0.0, false
	}
}

// ============================================================================
// String Parsing Methods
// ============================================================================

// ParseInt parses a string to an int64 with the specified base.
// Returns the parsed value and true if successful, 0 and false otherwise.
//
// This implements the builtins.Context interface method ParseInt().
func (e ValueServices) ParseInt(s string, base int) (int64, bool) {
	// Trim whitespace for lenient parsing
	s = strings.TrimSpace(s)

	// Use strconv.ParseInt for parsing
	intValue, err := strconv.ParseInt(s, base, 64)
	if err != nil {
		return 0, false
	}

	return intValue, true
}

// ParseFloat parses a string to a float64.
// Returns the parsed value and true if successful, 0.0 and false otherwise.
//
// This implements the builtins.Context interface method ParseFloat().
func (e ValueServices) ParseFloat(s string) (float64, bool) {
	// Trim whitespace for lenient parsing
	s = strings.TrimSpace(s)

	// Use strconv.ParseFloat for parsing
	floatValue, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0.0, false
	}

	return floatValue, true
}
