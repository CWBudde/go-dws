package builtins

import (
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
)

// CreateStringArray creates an array of strings from a slice of string values.
// Used by JSON functions to return string arrays (e.g., JSONKeys).
//
// This implements the builtins.Context interface method CreateStringArray().
func (e ValueServices) CreateStringArray(values []string) Value {
	// Convert strings to StringValue elements (as runtime.Value)
	elements := make([]runtime.Value, len(values))
	for idx, str := range values {
		elements[idx] = &runtime.StringValue{Value: str}
	}

	// Create array type: array of String
	arrayType := types.NewDynamicArrayType(types.STRING)

	return &runtime.ArrayValue{
		Elements:  elements,
		ArrayType: arrayType,
	}
}

// CreateVariantArray creates an array of Variants from a slice of values.
// Used by JSON functions to return variant arrays (e.g., JSONValues).
//
// This implements the builtins.Context interface method CreateVariantArray().
func (e ValueServices) CreateVariantArray(values []Value) Value {
	// Convert evaluator.Value slice to runtime.Value slice
	elements := make([]runtime.Value, len(values))
	copy(elements, values)

	// Create array type: array of Variant
	arrayType := types.NewDynamicArrayType(types.VARIANT)

	return &runtime.ArrayValue{
		Elements:  elements,
		ArrayType: arrayType,
	}
}

// ============================================================================
// Array Operation Methods
// ============================================================================

// GetBuiltinArrayLength returns the length of an array for builtin functions.
// This implements the builtins.Context interface.
func (e ValueServices) GetBuiltinArrayLength(value Value) (int64, bool) {
	arrayVal, ok := value.(*runtime.ArrayValue)
	if !ok {
		return 0, false
	}
	return int64(len(arrayVal.Elements)), true
}
