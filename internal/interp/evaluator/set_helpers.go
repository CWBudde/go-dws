package evaluator

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// ============================================================================
// Set Literal Evaluation
// ============================================================================

// evalSetLiteralDirect evaluates a set literal expression directly.
// Examples: [Red, Blue], [one..five], []
//
// This handles:
//   - Simple elements: [Red, Blue, Green]
//   - Range elements: [1..10], [one..five]
//   - Mixed elements: [1, 5..10, 20]
//   - Empty sets: [] (requires type context)
//
// Returns:
//   - A *runtime.SetValue on success
//   - An error Value if evaluation fails
func (e *Evaluator) evalSetLiteralDirect(node *ast.SetLiteral, ctx *ExecutionContext) Value {
	if node == nil {
		return e.newError(node, "nil set literal")
	}

	resolved := types.GetUnderlyingType(e.resolvedExpressionType(node, ctx))
	var annotatedSetType *types.SetType
	if setType, ok := resolved.(*types.SetType); ok {
		annotatedSetType = setType
	}
	if arrayType, ok := resolved.(*types.ArrayType); ok {
		arrayLit := &ast.ArrayLiteralExpression{Elements: node.Elements}
		return e.evalArrayLiteralWithType(arrayLit, arrayType, ctx)
	}

	// Evaluate all elements and determine the ordinal type
	var elementType types.Type
	var enumType *types.EnumType
	ordinals := make(map[int64]bool)
	var ranges []runtime.IntRange

	for _, elem := range node.Elements {
		// Check if this is a range expression
		if rangeExpr, ok := elem.(*ast.RangeExpression); ok {
			result := e.evalSetRangeElement(rangeExpr, ctx, &elementType, &enumType, &ranges)
			if isError(result) {
				return result
			}
		} else {
			// Simple element (not a range)
			result := e.evalSetSimpleElement(elem, ctx, &elementType, &enumType, ordinals)
			if isError(result) {
				return result
			}
		}
	}

	// If we couldn't determine element type from elements, fall back to annotated type.
	if elementType == nil && annotatedSetType != nil {
		elementType = annotatedSetType.ElementType
	}

	// Handle empty set - if no element type determined, we can't infer it.
	if elementType == nil && len(node.Elements) == 0 {
		if annotatedSetType != nil {
			return runtime.NewSetValue(annotatedSetType)
		}
		return e.newError(node, "cannot infer type for empty set literal")
	}

	if annotatedSetType != nil && elementType != nil &&
		!types.GetUnderlyingType(annotatedSetType.ElementType).Equals(types.GetUnderlyingType(elementType)) {
		return e.newError(node, "type mismatch in set literal: expected set of %s, got set of %s",
			annotatedSetType.ElementType.String(), elementType.String())
	}

	// Create the SetType (automatically selects storage strategy)
	setType := annotatedSetType
	if setType == nil {
		setType = types.NewSetType(elementType)
	}

	// Create SetValue and populate the correct storage backend
	setValue := runtime.NewSetValue(setType)

	// Populate storage based on strategy
	switch setType.StorageKind {
	case types.SetStorageBitmask:
		// Cast endpoints can lie outside the enum. Check the upper end before
		// expanding. Negative ordinals are never members, as for single elements.
		for _, span := range ranges {
			if max(span.Start, span.End) >= 64 {
				return e.newError(node, "enum range out of bounds for bitmask storage")
			}
			if max(span.Start, span.End) < 0 {
				continue
			}
			span.Start, span.End = max(span.Start, 0), max(span.End, 0)
			span.AddTo(ordinals)
		}
		var elements uint64
		for ordinal := range ordinals {
			if ordinal >= 64 {
				return e.newError(node, "enum ordinal %d out of range for bitmask storage", ordinal)
			}
			elements |= (1 << uint(ordinal))
		}
		setValue.Elements = elements

	case types.SetStorageMap:
		setValue.Ranges = ranges
		if enumType != nil && !enumType.Flags && len(ranges) != 0 {
			// Ordinary enums historically expand for formatting and JSON.
			// Bound the total work and leave larger spans lazy. Flag ranges
			// stay lazy because a single span can cover 2^62 ordinals.
			// Merge overlaps before charging the budget. Single elements
			// already in ordinals need no expansion.
			spans := setValue.NormalizedRanges()
			budget := uint64(types.MaxImplicitEnumElements)
			setValue.Ranges = nil
			for _, span := range spans {
				distance := uint64(span.End) - uint64(span.Start)
				if distance >= budget {
					setValue.Ranges = append(setValue.Ranges, span)
					continue
				}
				span.AddTo(ordinals)
				budget -= distance + 1
			}
		}
		setValue.MapStore = ordinals
	}

	return setValue
}

// evalSetRangeElement evaluates a range expression as a set element.
// Example: 1..10, 'a'..'z', one..five
func (e *Evaluator) evalSetRangeElement(
	rangeExpr *ast.RangeExpression,
	ctx *ExecutionContext,
	elementType *types.Type,
	enumType **types.EnumType,
	ranges *[]runtime.IntRange,
) Value {
	// Evaluate range endpoints
	startVal := e.Eval(rangeExpr.Start, ctx)
	if isError(startVal) {
		return startVal
	}

	endVal := e.Eval(rangeExpr.RangeEnd, ctx)
	if isError(endVal) {
		return endVal
	}

	// Extract ordinal values
	startOrd, err1 := runtime.GetOrdinalValue64(startVal)
	endOrd, err2 := runtime.GetOrdinalValue64(endVal)

	if err1 != nil {
		return e.newError(rangeExpr.Start, "range start must be ordinal type: %s", err1.Error())
	}
	if err2 != nil {
		return e.newError(rangeExpr.RangeEnd, "range end must be ordinal type: %s", err2.Error())
	}

	// Determine element type from first range
	if *elementType == nil {
		if enumVal, isEnum := startVal.(*runtime.EnumValue); isEnum {
			// Get enum type from environment
			et, err := e.lookupEnumType(enumVal.TypeName)
			if err != nil {
				return e.newError(rangeExpr, "%s", err.Error())
			}
			*enumType = et
			*elementType = et
		} else {
			*elementType = runtime.GetOrdinalType(startVal)
		}
	}

	// Verify both endpoints are same type
	if enumVal1, ok1 := startVal.(*runtime.EnumValue); ok1 {
		if enumVal2, ok2 := endVal.(*runtime.EnumValue); ok2 {
			if enumVal1.TypeName != enumVal2.TypeName {
				return e.newError(rangeExpr, "range endpoints must be same enum type")
			}
		} else {
			return e.newError(rangeExpr, "range endpoints type mismatch")
		}
	}

	*ranges = append(*ranges, runtime.IntRange{Start: startOrd, End: endOrd})
	return nil
}

// evalSetSimpleElement evaluates a simple (non-range) set element.
func (e *Evaluator) evalSetSimpleElement(
	elem ast.Expression,
	ctx *ExecutionContext,
	elementType *types.Type,
	enumType **types.EnumType,
	ordinals map[int64]bool,
) Value {
	elemVal := e.Eval(elem, ctx)
	if isError(elemVal) {
		return elemVal
	}

	// Extract ordinal value
	ordinal, err := runtime.GetOrdinalValue64(elemVal)
	if err != nil {
		return e.newError(elem, "set element must be ordinal type: %s", err.Error())
	}

	// Determine element type from first element
	if *elementType == nil {
		if enumVal, isEnum := elemVal.(*runtime.EnumValue); isEnum {
			// Get enum type from environment
			et, lookupErr := e.lookupEnumType(enumVal.TypeName)
			if lookupErr != nil {
				return e.newError(elem, "%s", lookupErr.Error())
			}
			*enumType = et
			*elementType = et
		} else {
			*elementType = runtime.GetOrdinalType(elemVal)
		}
	} else {
		// Verify all elements are of the same type
		if *enumType != nil {
			if enumVal, ok := elemVal.(*runtime.EnumValue); ok {
				if enumVal.TypeName != (*enumType).Name {
					return e.newError(elem, "type mismatch in set literal: expected %s, got %s",
						(*enumType).Name, enumVal.TypeName)
				}
			} else {
				return e.newError(elem, "type mismatch in set literal: expected enum %s, got %s",
					(*enumType).Name, elemVal.Type())
			}
		}
	}

	// Add element to ordinals map
	ordinals[ordinal] = true

	return nil
}

// lookupEnumType looks up an enum type by name from the TypeSystem.
func (e *Evaluator) lookupEnumType(typeName string) (*types.EnumType, error) {
	// Enum types are stored in TypeSystem
	// LookupEnumMetadata is case-insensitive by default
	enumMetadata := e.typeSystem.LookupEnumMetadata(typeName)
	if enumMetadata == nil {
		return nil, fmt.Errorf("unknown enum type '%s'", typeName)
	}

	return enumMetadata.GetEnumType(), nil
}

// evalBracketLiteralAsSet evaluates a bracket literal the parser classified as an
// array constructor against a set-typed context, e.g. the `[]` in
// `var s : set of TElem = [];`. A non-empty `[a, b]` already reaches the
// evaluator as an *ast.SetLiteral, so in practice this covers the empty literal
// and any literal whose elements defeated the parser's heuristic.
func (e *Evaluator) evalBracketLiteralAsSet(
	lit *ast.ArrayLiteralExpression,
	setType *types.SetType,
	ctx *ExecutionContext,
) Value {
	setLit := &ast.SetLiteral{
		Elements: lit.Elements,
		BaseNode: lit.BaseNode,
	}

	// Annotate the synthetic node so evalSetLiteralDirect can materialize the
	// typed empty set instead of failing to infer an element type.
	if e.SemanticInfo() != nil {
		e.SemanticInfo().SetType(setLit, &ast.TypeAnnotation{Token: setLit.Token, Name: setType.String()})
		e.SemanticInfo().SetResolvedType(setLit, setType)
		defer e.SemanticInfo().ClearType(setLit)
	}

	return e.evalSetLiteralDirect(setLit, ctx)
}
