package runtime

import (
	"slices"
	"strings"

	"github.com/cwbudde/go-dws/internal/types"
)

// ArrayValue represents an array value in DWScript.
// DWScript supports both static arrays (with fixed bounds) and dynamic arrays (resizable).
// Enables evaluator package to work with array values directly.
//
// Examples:
//   - Static: array[1..10] of Integer
//   - Dynamic: array of String
//
// Static arrays are pre-allocated with the specified size.
// Dynamic arrays start empty and can grow/shrink at runtime.
type ArrayValue struct {
	ArrayType *types.ArrayType // The array type metadata
	Elements  []Value          // The runtime elements (slice)
	owners    aggregateOwners
}

// SetElement replaces the value at a validated physical index. Keep the new
// value alive through self-assignment and publish it before any destructor runs.
func (a *ArrayValue) SetElement(index int, value Value) {
	old := a.Elements[index]
	a.RetainElement(value)
	a.Elements[index] = value
	a.ReleaseElement(old)
}

// AppendElement takes ownership of a prepared value when the array is bound.
func (a *ArrayValue) AppendElement(value Value) {
	a.RetainElement(value)
	a.Elements = append(a.Elements, value)
}

// DeleteElements removes the validated physical range [start, end).
func (a *ArrayValue) DeleteElements(start, end int) {
	if end == start+1 {
		old := a.Elements[start]
		a.Elements = slices.Delete(a.Elements, start, end)
		a.ReleaseElement(old)
		return
	}

	// A destructor can append to, clear, or rebind the same array. Detach
	// all removed slots and save their owner before invoking the first one.
	owners := a.owners
	var removed []Value
	if a.OwnsElements() && slices.ContainsFunc(a.Elements[start:end], HasManagedStorage) {
		removed = slices.Clone(a.Elements[start:end])
	}
	a.Elements = slices.Delete(a.Elements, start, end)
	for i := len(removed) - 1; i >= 0; i-- {
		owners.releaseElement(removed[i])
	}
}

// Resize changes the length of a dynamic array. A nil initializer leaves
// new slots empty for lazy initialization by the evaluator.
func (a *ArrayValue) Resize(length int, initialize func() Value) {
	current := len(a.Elements)
	if length < current {
		a.DeleteElements(length, current)
		return
	}
	if initialize == nil {
		a.Elements = append(a.Elements, make([]Value, length-current)...)
		return
	}
	for i := current; i < length; i++ {
		a.AppendElement(initialize())
	}
}

// Compile-time interface satisfaction check.
var _ CopyableValue = (*ArrayValue)(nil)

// Type returns "ARRAY".
func (a *ArrayValue) Type() string {
	return "ARRAY"
}

// String returns the string representation of the array.
// Format: [element1, element2, ...] or [] for empty array
func (a *ArrayValue) String() string {
	if len(a.Elements) == 0 {
		return "[]"
	}

	// Build string representation of elements
	var elements []string
	for _, elem := range a.Elements {
		if elem != nil {
			elements = append(elements, elem.String())
		} else {
			elements = append(elements, "nil")
		}
	}

	return "[" + strings.Join(elements, ", ") + "]"
}

// Copy creates the assignment copy for an array value.
// Static arrays are value types and duplicate their elements. Dynamic arrays
// have reference semantics, so assignment shares the backing array value.
func (a *ArrayValue) Copy() Value {
	if a == nil {
		return nil
	}
	if a.ArrayType != nil && a.ArrayType.IsDynamic() {
		return a
	}

	copied := &ArrayValue{
		ArrayType: a.ArrayType,
		Elements:  make([]Value, len(a.Elements)),
	}
	for idx, elem := range a.Elements {
		copied.Elements[idx] = CopyValue(elem)
	}
	return copied
}

// ArrayTypeString returns the array type as a string (e.g., "array of String").
func (a *ArrayValue) ArrayTypeString() string {
	if a.ArrayType != nil {
		return a.ArrayType.String()
	}
	return "array"
}

// ArrayElementInitializer is a function type for initializing array elements.
// This allows the interp package to provide custom initialization logic
// for complex element types (records, nested arrays, etc.) without creating
// circular dependencies.
type ArrayElementInitializer func(elementType types.Type, index int) Value

// NewArrayValue creates a new ArrayValue with the given array type.
// For static arrays, pre-allocates elements (initialized to nil unless initializer provided).
// For dynamic arrays, creates an empty array.
//
// The optional initializer function is called for each element to provide custom
// initialization logic. If nil, elements are initialized to nil.
func NewArrayValue(arrayType *types.ArrayType, initializer ArrayElementInitializer) *ArrayValue {
	var elements []Value

	if arrayType.IsStatic() {
		// Static array: pre-allocate with size
		size := arrayType.Size()
		elements = make([]Value, size)

		// For nested arrays, initialize each element as an array
		// For record elements, initialize each element as a record
		if initializer != nil && arrayType.ElementType != nil {
			for i := 0; i < size; i++ {
				elements[i] = initializer(arrayType.ElementType, i)
			}
		}
		// Otherwise elements are nil (will be filled with zero values or explicit assignments)
	} else {
		// Dynamic array: start empty
		elements = make([]Value, 0)
	}

	return &ArrayValue{
		ArrayType: arrayType,
		Elements:  elements,
	}
}
