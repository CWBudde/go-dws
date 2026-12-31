// Package runtime provides runtime value types for the DWScript interpreter.
// This file contains SubrangeValue, the runtime representation of subrange types.
package runtime

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/types"
)

// SubrangeValue wraps an integer value with subrange bounds checking.
// Subrange types are integer types constrained to a specific range.
//
// Example DWScript:
//
//	type TDigit = 0..9;
//	var d: TDigit;
//	d := 5;  // OK
//	d := 10; // Runtime error: value out of range
type SubrangeValue struct {
	SubrangeType *types.SubrangeType
	Value        int
}

// Type returns the subrange type name.
func (sv *SubrangeValue) Type() string {
	return sv.SubrangeType.Name
}

// String returns the integer value as a string.
func (sv *SubrangeValue) String() string {
	return fmt.Sprintf("%d", sv.Value)
}

// NewSubrangeValue creates a new SubrangeValue with the given type and initial value.
// Returns an error if the initial value is out of range.
func NewSubrangeValue(subrangeType *types.SubrangeType, initialValue int64) (*SubrangeValue, error) {
	if err := types.ValidateRange(initialValue, subrangeType); err != nil {
		return nil, err
	}
	return &SubrangeValue{
		SubrangeType: subrangeType,
		Value:        int(initialValue), // validated against native bounds above
	}, nil
}

// NewSubrangeValueZero creates a new SubrangeValue initialized to the low bound.
// This is the default initialization for subrange variables.
func NewSubrangeValueZero(subrangeType *types.SubrangeType) *SubrangeValue {
	return &SubrangeValue{
		SubrangeType: subrangeType,
		Value:        subrangeType.LowBound,
	}
}
