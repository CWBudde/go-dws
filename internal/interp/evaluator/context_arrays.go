package evaluator

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
)

// ============================================================================
// Array Construction Methods
// ============================================================================
//
// This file implements the array construction and operation methods of the
// builtins.Context interface for the Evaluator:
//
// Construction:
// - CreateStringArray(): Create array of strings from []string
// - CreateVariantArray(): Create array of Variants from []Value
//
// Operations:
// - GetBuiltinArrayLength(): Get array length
// - SetArrayLength(): Resize dynamic arrays
// - ArrayCopy(): Deep copy array
// - ArrayReverse(): Reverse array in place
// - ArraySort(): Sort array in place
//
// These methods are used by JSON and other built-in functions to construct
// and manipulate arrays dynamically.
// ============================================================================

// SetArrayLength resizes a dynamic array to the specified length.
// This implements the builtins.Context interface.
func (e *Evaluator) SetArrayLength(array Value, newLength int) error {
	// Handle arrays
	arrayVal, ok := array.(*runtime.ArrayValue)
	if !ok {
		return fmt.Errorf("SetArrayLength() expects array, got %s", array.Type())
	}

	// Check that it's a dynamic array
	if arrayVal.ArrayType == nil {
		return fmt.Errorf("array has no type information")
	}

	if arrayVal.ArrayType.IsStatic() {
		return fmt.Errorf("SetArrayLength() can only be used with dynamic arrays, not static arrays")
	}

	e.resizeArray(arrayVal, newLength, nil, false)
	return nil
}

// Nested arrays need real storage even when SetLength leaves scalar slots
// lazy. Otherwise a mutation such as rows[0].Add(x) updates a transient zero.
func (e *Evaluator) resizeArray(a *runtime.ArrayValue, length int, ctx *ExecutionContext, eager bool) {
	var element types.Type
	if a.ArrayType != nil {
		element = a.ArrayType.ElementType
	}
	var initialize func() Value
	if nested, ok := types.GetUnderlyingType(element).(*types.ArrayType); ok {
		initialize = func() Value { return e.createArrayZeroValue(nested, ctx) }
	} else if eager {
		initialize = func() Value { return e.GetDefaultValue(element, ctx) }
	}
	a.Resize(length, initialize)
}

// ArrayCopy creates a deep copy of an array value.
// This implements the builtins.Context interface.
func (e *Evaluator) ArrayCopy(array Value) Value {
	arrayVal, ok := array.(*runtime.ArrayValue)
	if !ok {
		return e.newError(nil, "ArrayCopy() expects array, got %s", array.Type())
	}

	return ArrayHelperCopy(arrayVal)
}

// ArrayReverse reverses the elements of an array in place.
// This implements the builtins.Context interface.
func (e *Evaluator) ArrayReverse(array Value) Value {
	arrayVal, ok := array.(*runtime.ArrayValue)
	if !ok {
		return e.newError(nil, "ArrayReverse() expects array, got %s", array.Type())
	}

	return ArrayHelperReverse(arrayVal)
}

// ArraySort sorts the elements of an array in place using default comparison.
// This implements the builtins.Context interface.
func (e *Evaluator) ArraySort(array Value) Value {
	arrayVal, ok := array.(*runtime.ArrayValue)
	if !ok {
		return e.newError(nil, "ArraySort() expects array, got %s", array.Type())
	}

	return ArrayHelperSort(arrayVal)
}
