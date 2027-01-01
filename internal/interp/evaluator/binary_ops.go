package evaluator

import (
	"math"
	"slices"
	"strings"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// This file contains binary operator evaluation methods for the Evaluator.

// ============================================================================
// Short-Circuit Operators
// ============================================================================

// evalCoalesceOp evaluates the coalesce operator (??) with short-circuit evaluation.
// Returns the left operand if it's "truthy", otherwise evaluates and returns the right operand.
func (e *Evaluator) evalCoalesceOp(node *ast.BinaryExpression, ctx *ExecutionContext) Value {
	// Evaluate left operand
	left := e.Eval(node.Left, ctx)
	if isError(left) || ctx.Exception() != nil {
		return left
	}
	if left == nil {
		return e.newError(node.Left, "left operand evaluated to nil")
	}

	// Check if left is "falsey" (default/zero value for its type)
	if !IsFalsey(left) {
		// Left is truthy, return it (don't evaluate right)
		return left
	}

	// Left is falsey, evaluate and return right operand
	right := e.Eval(node.Right, ctx)
	if isError(right) || ctx.Exception() != nil {
		return right
	}
	if right == nil {
		return e.newError(node.Right, "right operand evaluated to nil")
	}

	return right
}

// evalAndOp evaluates the 'and' operator with short-circuit evaluation.
// For booleans: left and right (short-circuit if left is false).
// For integers: bitwise AND.
func (e *Evaluator) evalAndOp(node *ast.BinaryExpression, ctx *ExecutionContext) Value {
	// Evaluate left operand
	left := e.evalValueContextExpression(node.Left, ctx)
	if isError(left) || ctx.Exception() != nil {
		return left
	}
	if left == nil {
		return e.newError(node.Left, "left operand evaluated to nil")
	}

	// For integers, 'and' is bitwise AND (not short-circuit)
	if runtime.KindOf(left) == runtime.KindInteger {
		// Need to evaluate right operand for bitwise operation
		right := e.evalValueContextExpression(node.Right, ctx)
		if isError(right) || ctx.Exception() != nil {
			return right
		}
		if right == nil {
			return e.newError(node.Right, "right operand evaluated to nil")
		}
		return e.evalIntegerBinaryOp("and", left, right, node)
	}

	// For booleans, short-circuit evaluation
	if runtime.KindOf(left) == runtime.KindBoolean {
		leftBool, ok := left.(*runtime.BooleanValue)
		if !ok {
			return e.newError(node.Left, "expected boolean for 'and' operator")
		}

		// Short-circuit: if left is false, return false without evaluating right
		if !leftBool.Value {
			return &runtime.BooleanValue{Value: false}
		}

		// Left is true, evaluate right
		right := e.evalValueContextExpression(node.Right, ctx)
		if isError(right) || ctx.Exception() != nil {
			return right
		}
		if right == nil {
			return e.newError(node.Right, "right operand evaluated to nil")
		}

		// Handle Variant on the right: unwrap and coerce to boolean
		var rightBoolValue bool
		var rightIsVariant bool
		if runtime.KindOf(right) == runtime.KindVariant {
			rightBoolValue = VariantToBool(right)
			rightIsVariant = true
		} else {
			rightBool, ok := right.(*runtime.BooleanValue)
			if !ok {
				return e.newError(node.Right, "expected boolean for 'and' operator, got %s", right.Type())
			}
			rightBoolValue = rightBool.Value
		}

		result := &runtime.BooleanValue{Value: rightBoolValue}
		// If right operand was a Variant, wrap the result in a Variant
		if rightIsVariant {
			return runtime.BoxVariant(result)
		}
		return result
	}

	// Handle Variant types
	if runtime.KindOf(left) == runtime.KindVariant {
		// Unwrap and try again
		left = unwrapVariant(left)
		if runtime.KindOf(left) == runtime.KindBoolean {
			leftBool, ok := left.(*runtime.BooleanValue)
			if ok && !leftBool.Value {
				// Short-circuit
				return &runtime.BooleanValue{Value: false}
			}
		}
		// Fall through to evaluate right operand
		right := e.evalValueContextExpression(node.Right, ctx)
		if isError(right) || ctx.Exception() != nil {
			return right
		}
		if right == nil {
			return e.newError(node.Right, "right operand evaluated to nil")
		}
		return e.evalVariantBinaryOp("and", left, right, node)
	}

	// Handle Enum types - bitwise AND (not short-circuit)
	if runtime.KindOf(left) == runtime.KindEnum {
		right := e.evalValueContextExpression(node.Right, ctx)
		if isError(right) || ctx.Exception() != nil {
			return right
		}
		if right == nil {
			return e.newError(node.Right, "right operand evaluated to nil")
		}
		return e.evalEnumBinaryOp("and", left, right, node)
	}

	return e.newError(node, "type mismatch: 'and' operator requires boolean or integer operands")
}

// evalOrOp evaluates the 'or' operator with short-circuit evaluation.
// For booleans: left or right (short-circuit if left is true).
// For integers: bitwise OR.
func (e *Evaluator) evalOrOp(node *ast.BinaryExpression, ctx *ExecutionContext) Value {
	// Evaluate left operand
	left := e.evalValueContextExpression(node.Left, ctx)
	if isError(left) || ctx.Exception() != nil {
		return left
	}
	if left == nil {
		return e.newError(node.Left, "left operand evaluated to nil")
	}

	// For integers, 'or' is bitwise OR (not short-circuit)
	if runtime.KindOf(left) == runtime.KindInteger {
		// Need to evaluate right operand for bitwise operation
		right := e.evalValueContextExpression(node.Right, ctx)
		if isError(right) || ctx.Exception() != nil {
			return right
		}
		if right == nil {
			return e.newError(node.Right, "right operand evaluated to nil")
		}
		return e.evalIntegerBinaryOp("or", left, right, node)
	}

	// For booleans, short-circuit evaluation
	if runtime.KindOf(left) == runtime.KindBoolean {
		leftBool, ok := left.(*runtime.BooleanValue)
		if !ok {
			return e.newError(node.Left, "expected boolean for 'or' operator")
		}

		// Short-circuit: if left is true, return true without evaluating right
		if leftBool.Value {
			return &runtime.BooleanValue{Value: true}
		}

		// Left is false, evaluate right
		right := e.evalValueContextExpression(node.Right, ctx)
		if isError(right) || ctx.Exception() != nil {
			return right
		}
		if right == nil {
			return e.newError(node.Right, "right operand evaluated to nil")
		}

		// Handle Variant on the right: unwrap and coerce to boolean
		var rightBoolValue bool
		var rightIsVariant bool
		if runtime.KindOf(right) == runtime.KindVariant {
			rightBoolValue = VariantToBool(right)
			rightIsVariant = true
		} else {
			rightBool, ok := right.(*runtime.BooleanValue)
			if !ok {
				return e.newError(node.Right, "expected boolean for 'or' operator, got %s", right.Type())
			}
			rightBoolValue = rightBool.Value
		}

		result := &runtime.BooleanValue{Value: rightBoolValue}
		// If right operand was a Variant, wrap the result in a Variant
		if rightIsVariant {
			return runtime.BoxVariant(result)
		}
		return result
	}

	// Handle Variant types
	if runtime.KindOf(left) == runtime.KindVariant {
		// Unwrap and try again
		left = unwrapVariant(left)
		if runtime.KindOf(left) == runtime.KindBoolean {
			leftBool, ok := left.(*runtime.BooleanValue)
			if ok && leftBool.Value {
				// Short-circuit
				return &runtime.BooleanValue{Value: true}
			}
		}
		// Fall through to evaluate right operand
		right := e.evalValueContextExpression(node.Right, ctx)
		if isError(right) || ctx.Exception() != nil {
			return right
		}
		if right == nil {
			return e.newError(node.Right, "right operand evaluated to nil")
		}
		return e.evalVariantBinaryOp("or", left, right, node)
	}

	// Handle Enum types - bitwise OR (not short-circuit)
	if runtime.KindOf(left) == runtime.KindEnum {
		right := e.evalValueContextExpression(node.Right, ctx)
		if isError(right) || ctx.Exception() != nil {
			return right
		}
		if right == nil {
			return e.newError(node.Right, "right operand evaluated to nil")
		}
		return e.evalEnumBinaryOp("or", left, right, node)
	}

	return e.newError(node, "type mismatch: 'or' operator requires boolean or integer operands")
}

// evalImpliesOp evaluates the logical implication operator with short-circuit
// evaluation: `a implies b` is equivalent to `(not a) or b`. When the left
// operand is False the result is True and the right operand is NOT evaluated.
func (e *Evaluator) evalImpliesOp(node *ast.BinaryExpression, ctx *ExecutionContext) Value {
	left := e.evalValueContextExpression(node.Left, ctx)
	if isError(left) {
		return left
	}
	if left == nil {
		return e.newError(node.Left, "left operand evaluated to nil")
	}

	// Coerce the left operand to a boolean (Variant is unwrapped).
	var leftBoolValue bool
	switch lv := left.(type) {
	case *runtime.BooleanValue:
		leftBoolValue = lv.Value
	default:
		if runtime.KindOf(left) == runtime.KindVariant {
			leftBoolValue = VariantToBool(left)
		} else {
			return e.newError(node.Left, "expected boolean for 'implies' operator, got %s", left.Type())
		}
	}

	// Short-circuit: a False antecedent makes the implication vacuously True.
	if !leftBoolValue {
		return &runtime.BooleanValue{Value: true}
	}

	// Antecedent is True, so the implication's value is the consequent.
	right := e.evalValueContextExpression(node.Right, ctx)
	if isError(right) {
		return right
	}
	if right == nil {
		return e.newError(node.Right, "right operand evaluated to nil")
	}

	// The result of `implies` is always a plain Boolean (the semantic analyzer
	// types it as Boolean), even when the consequent is a Variant.
	switch rv := right.(type) {
	case *runtime.BooleanValue:
		return &runtime.BooleanValue{Value: rv.Value}
	default:
		if runtime.KindOf(right) == runtime.KindVariant {
			return &runtime.BooleanValue{Value: VariantToBool(right)}
		}
		return e.newError(node.Right, "expected boolean for 'implies' operator, got %s", right.Type())
	}
}

// ============================================================================
// Type-Specific Binary Operations
// ============================================================================

// evalIntegerBinaryOp evaluates binary operations on integers.
func (e *Evaluator) evalIntegerBinaryOp(op string, left, right Value, node ast.Node) Value {
	// Unwrap Variant values before processing
	left = unwrapVariant(left)
	right = unwrapVariant(right)

	// Safe type assertions with error handling
	leftInt, ok := left.(*runtime.IntegerValue)
	if !ok {
		return e.newError(node, "type mismatch: %s %s %s", left.Type(), op, right.Type())
	}
	rightInt, ok := right.(*runtime.IntegerValue)
	if !ok {
		return e.newError(node, "type mismatch: %s %s %s", left.Type(), op, right.Type())
	}

	leftVal := leftInt.Value
	rightVal := rightInt.Value

	switch op {
	case "+":
		return &runtime.IntegerValue{Value: leftVal + rightVal}
	case "-":
		return &runtime.IntegerValue{Value: leftVal - rightVal}
	case "*":
		return &runtime.IntegerValue{Value: leftVal * rightVal}
	case "/":
		// `/` is always float division in DWScript, including for integer
		// operands, and DWScript runs with FPU exceptions masked: dividing by
		// zero yields ±Inf / NaN rather than raising. Only `div` and `mod`
		// report a division by zero.
		return &runtime.FloatValue{Value: float64(leftVal) / float64(rightVal)}
	case "div":
		if rightVal == 0 {
			// DWScript reports one sentence for both `div` and `mod`, with no
			// operands spelled out: "Division by zero". The compound forms in
			// compound_ops.go already say this.
			return e.newError(node, "Division by zero")
		}
		return &runtime.IntegerValue{Value: leftVal / rightVal}
	case "mod":
		if rightVal == 0 {
			return e.newError(node, "Division by zero")
		}
		return &runtime.IntegerValue{Value: leftVal % rightVal}
	case "shl":
		if rightVal < 0 {
			return e.newError(node, "negative shift amount")
		}
		return &runtime.IntegerValue{Value: leftVal << rightVal}
	case "shr":
		if rightVal < 0 {
			return e.newError(node, "negative shift amount")
		}
		return &runtime.IntegerValue{Value: leftVal >> rightVal}
	case "sar":
		if rightVal < 0 {
			return e.newError(node, "negative shift amount")
		}
		// Arithmetic shift right (sign-preserving)
		return &runtime.IntegerValue{Value: leftVal >> rightVal}
	case "and":
		// Bitwise AND for integers
		return &runtime.IntegerValue{Value: leftVal & rightVal}
	case "or":
		// Bitwise OR for integers
		return &runtime.IntegerValue{Value: leftVal | rightVal}
	case "xor":
		// Bitwise XOR for integers
		return &runtime.IntegerValue{Value: leftVal ^ rightVal}
	case "=":
		return &runtime.BooleanValue{Value: leftVal == rightVal}
	case "<>":
		return &runtime.BooleanValue{Value: leftVal != rightVal}
	case "<":
		return &runtime.BooleanValue{Value: leftVal < rightVal}
	case ">":
		return &runtime.BooleanValue{Value: leftVal > rightVal}
	case "<=":
		return &runtime.BooleanValue{Value: leftVal <= rightVal}
	case ">=":
		return &runtime.BooleanValue{Value: leftVal >= rightVal}
	default:
		return e.newError(node, "unknown operator: %s %s %s", left.Type(), op, right.Type())
	}
}

// evalFloatBinaryOp evaluates binary operations on floats.
// Handles mixed integer/float operations by converting to float.
func (e *Evaluator) evalFloatBinaryOp(op string, left, right Value, node ast.Node) Value {
	var leftVal, rightVal float64

	// Unwrap Variant values before processing
	left = unwrapVariant(left)
	right = unwrapVariant(right)

	// Convert left operand to float
	switch v := left.(type) {
	case *runtime.FloatValue:
		leftVal = v.Value
	case *runtime.IntegerValue:
		leftVal = float64(v.Value)
	default:
		return e.newError(node, "type error in float operation: expected FLOAT or INTEGER, got %s", left.Type())
	}

	// Convert right operand to float
	switch v := right.(type) {
	case *runtime.FloatValue:
		rightVal = v.Value
	case *runtime.IntegerValue:
		rightVal = float64(v.Value)
	default:
		return e.newError(node, "type error in float operation: expected FLOAT or INTEGER, got %s", right.Type())
	}

	switch op {
	case "+":
		return &runtime.FloatValue{Value: leftVal + rightVal}
	case "-":
		return &runtime.FloatValue{Value: leftVal - rightVal}
	case "*":
		return &runtime.FloatValue{Value: leftVal * rightVal}
	case "/":
		// DWScript float division by zero yields ±Inf / NaN (not an error),
		// matching IEEE-754 semantics. Go's float64 division does the same.
		return &runtime.FloatValue{Value: leftVal / rightVal}
	case "mod":
		// DWScript permits mod on floats (Delphi fmod semantics).
		m := math.Mod(leftVal, rightVal)
		if m == 0 {
			m = 0 // normalize negative zero to +0 (DWScript prints "0")
		}
		return &runtime.FloatValue{Value: m}
	case "=":
		return &runtime.BooleanValue{Value: leftVal == rightVal}
	case "<>":
		return &runtime.BooleanValue{Value: leftVal != rightVal}
	case "<":
		return &runtime.BooleanValue{Value: leftVal < rightVal}
	case ">":
		return &runtime.BooleanValue{Value: leftVal > rightVal}
	case "<=":
		return &runtime.BooleanValue{Value: leftVal <= rightVal}
	case ">=":
		return &runtime.BooleanValue{Value: leftVal >= rightVal}
	default:
		return e.newError(node, "unknown operator: %s %s %s", left.Type(), op, right.Type())
	}
}

// evalStringBinaryOp evaluates binary operations on strings.
func (e *Evaluator) evalStringBinaryOp(op string, left, right Value, node ast.Node) Value {
	// Unwrap Variant values before processing
	left = unwrapVariant(left)
	right = unwrapVariant(right)

	// Safe type assertions with error handling
	leftStr, ok := left.(*runtime.StringValue)
	if !ok {
		return e.newError(node, "expected string, got %s", left.Type())
	}
	rightStr, ok := right.(*runtime.StringValue)
	if !ok {
		return e.newError(node, "expected string, got %s", right.Type())
	}

	leftVal := leftStr.Value
	rightVal := rightStr.Value

	switch op {
	case "+":
		return &runtime.StringValue{Value: leftVal + rightVal}
	case "=":
		return &runtime.BooleanValue{Value: leftVal == rightVal}
	case "<>":
		return &runtime.BooleanValue{Value: leftVal != rightVal}
	case "<":
		return &runtime.BooleanValue{Value: leftVal < rightVal}
	case ">":
		return &runtime.BooleanValue{Value: leftVal > rightVal}
	case "<=":
		return &runtime.BooleanValue{Value: leftVal <= rightVal}
	case ">=":
		return &runtime.BooleanValue{Value: leftVal >= rightVal}
	default:
		return e.newError(node, "unknown operator: %s %s %s", left.Type(), op, right.Type())
	}
}

// evalBooleanBinaryOp evaluates binary operations on booleans.
func (e *Evaluator) evalBooleanBinaryOp(op string, left, right Value, node ast.Node) Value {
	// Unwrap Variant values before processing
	left = unwrapVariant(left)
	right = unwrapVariant(right)

	// Safe type assertions with error handling
	leftBool, ok := left.(*runtime.BooleanValue)
	if !ok {
		return e.newError(node, "expected boolean, got %s", left.Type())
	}
	rightBool, ok := right.(*runtime.BooleanValue)
	if !ok {
		return e.newError(node, "expected boolean, got %s", right.Type())
	}

	leftVal := leftBool.Value
	rightVal := rightBool.Value

	switch op {
	case "and":
		return &runtime.BooleanValue{Value: leftVal && rightVal}
	case "or":
		return &runtime.BooleanValue{Value: leftVal || rightVal}
	case "xor":
		return &runtime.BooleanValue{Value: leftVal != rightVal}
	case "=":
		return &runtime.BooleanValue{Value: leftVal == rightVal}
	case "<>":
		return &runtime.BooleanValue{Value: leftVal != rightVal}
	default:
		return e.newError(node, "unknown operator: %s %s %s", left.Type(), op, right.Type())
	}
}

// evalEnumBinaryOp evaluates binary operations on enum values.
// Enums support comparison operations (=, <>, <, >, <=, >=) and bitwise operations (and, or, xor).
// Equality requires the same declaration. Ordering uses ordinal values.
func (e *Evaluator) evalEnumBinaryOp(op string, left, right Value, node ast.Node) Value {
	// Safe type assertions with error handling
	leftEnum, ok := left.(*runtime.EnumValue)
	if !ok {
		return e.newError(node, "expected enum, got %s", left.Type())
	}
	rightEnum, ok := right.(*runtime.EnumValue)
	if !ok {
		return e.newError(node, "expected enum, got %s", right.Type())
	}

	leftVal := leftEnum.OrdinalValue
	rightVal := rightEnum.OrdinalValue

	switch op {
	// Comparison operators
	case "=", "<>":
		return &runtime.BooleanValue{Value: runtime.ValuesEqual(leftEnum, rightEnum) == (op == "=")}
	case "<":
		return &runtime.BooleanValue{Value: leftVal < rightVal}
	case ">":
		return &runtime.BooleanValue{Value: leftVal > rightVal}
	case "<=":
		return &runtime.BooleanValue{Value: leftVal <= rightVal}
	case ">=":
		return &runtime.BooleanValue{Value: leftVal >= rightVal}
	// Bitwise operations for enums (especially flags enums)
	case "and":
		// Bitwise AND on enum ordinal values, return enum of same type
		return &runtime.EnumValue{
			EnumType:     leftEnum.EnumType,
			TypeName:     leftEnum.TypeName,
			ValueName:    "", // No specific name for computed values
			OrdinalValue: leftVal & rightVal,
		}
	case "or":
		// Bitwise OR on enum ordinal values, return enum of same type
		return &runtime.EnumValue{
			EnumType:     leftEnum.EnumType,
			TypeName:     leftEnum.TypeName,
			ValueName:    "", // No specific name for computed values
			OrdinalValue: leftVal | rightVal,
		}
	case "xor":
		// Bitwise XOR on enum ordinal values, return enum of same type
		return &runtime.EnumValue{
			EnumType:     leftEnum.EnumType,
			TypeName:     leftEnum.TypeName,
			ValueName:    "", // No specific name for computed values
			OrdinalValue: leftVal ^ rightVal,
		}
	default:
		return e.newError(node, "unknown operator: %s %s %s", left.Type(), op, right.Type())
	}
}

// ============================================================================
// Complex Type Comparisons
// ============================================================================

// evalEqualityComparison handles = and <> operators for complex types.
// Supports nil, objects, interfaces, classes, RTTI and records.
func (e *Evaluator) evalEqualityComparison(op string, left, right Value, node ast.Node) Value {
	// Check type names to identify complex types
	leftType := runtime.KindOf(left)
	rightType := runtime.KindOf(right)

	switch {
	case runtime.IsNullish(left) || runtime.IsNullish(right),
		leftType == runtime.KindClass || rightType == runtime.KindClass,
		leftType == runtime.KindRTTITypeInfo && rightType == runtime.KindRTTITypeInfo,
		leftType == runtime.KindRecord && rightType == runtime.KindRecord,
		(leftType == runtime.KindObject || leftType == runtime.KindInterface) &&
			(rightType == runtime.KindObject || rightType == runtime.KindInterface):
		return &runtime.BooleanValue{Value: runtime.ValuesEqual(left, right) == (op == "=")}
	}
	return e.newError(node, "type mismatch: %s %s %s", left.Type(), op, right.Type())
}

// areEqualityCompatible checks if two values can be compared with = or <>
// Valid comparisons:
// - Same types (INTEGER=INTEGER, STRING=STRING, etc.)
// - Nil with objects/interfaces/classes
// - Objects with objects (same or different classes)
// - Interfaces with interfaces
// - Records with records (same or different types)
// - Classes with classes
// - RTTI_TYPE_INFO with RTTI_TYPE_INFO
func areEqualityCompatible(left, right Value) bool {
	leftType := runtime.KindOf(left)
	rightType := runtime.KindOf(right)

	// Same type always compatible
	if leftType == rightType {
		return true
	}

	// Nil can compare with objects, interfaces, classes
	if leftType == runtime.KindNil || rightType == runtime.KindNil {
		// Check if other side is object/interface/class
		otherType := rightType
		if rightType == runtime.KindNil {
			otherType = leftType
		}
		// Allow nil with OBJECT, INTERFACE, CLASS types
		return isObjectLike(otherType)
	}

	// Different object-like types can compare (for identity)
	// e.g., OBJECT[TFoo] = OBJECT[TBar], INTERFACE = OBJECT, etc.
	return isObjectLike(leftType) && isObjectLike(rightType)
}

// isObjectLike identifies reference-like runtime representations.
func isObjectLike(kind runtime.ValueKind) bool {
	switch kind {
	case runtime.KindNil, runtime.KindInterface, runtime.KindClass, runtime.KindObject, runtime.KindRTTITypeInfo:
		return true
	}
	return false
}

// ============================================================================
// Operator Overloading and Special Operators
// ============================================================================

// tryBinaryOperator attempts to use custom operator overloading.
// Returns (result, true) if operator found, or (nil, false) if not found.
func (e *Evaluator) tryBinaryOperator(operator string, left, right Value, leftExpr, rightExpr ast.Expression, node ast.Node, ctx *ExecutionContext) (Value, bool) {
	return e.evalTryBinaryOperator(operator, left, right, leftExpr, rightExpr, node, ctx)
}

// evalInBracketList compares conditions in source order. Materializing a set
// would discard nonordinal ranges and evaluate entries after a match.
func (e *Evaluator) evalInBracketList(left Value, elements []ast.Expression, ctx *ExecutionContext) Value {
	for _, elem := range elements {
		var equal Value
		if interval, ok := elem.(*ast.RangeExpression); ok {
			equal = e.membershipRange(left, interval, ctx)
		} else {
			value := e.Eval(elem, ctx)
			if isError(value) {
				return value
			}
			equal = e.membershipEqual(left, value, elem)
		}
		if isError(equal) {
			return equal
		}
		if VariantToBool(equal) {
			return equal
		}
	}
	return &runtime.BooleanValue{Value: false}
}

// evalInOperator evaluates the 'in' operator for membership testing.
// Supports: arrays, sets, strings, subranges.
func (e *Evaluator) evalInOperator(value, container Value, node ast.Node, ctx *ExecutionContext) Value {
	// Handle set membership
	if setVal, ok := container.(*runtime.SetValue); ok {
		// Value must be an ordinal type to be in a set
		ordinal, err := runtime.GetOrdinalValue64(value)
		if err != nil {
			return e.newError(node, "type mismatch: %s", err.Error())
		}
		// Check if the element is in the set using the ordinal value
		isInSet := setVal.HasElement(ordinal)
		return &runtime.BooleanValue{Value: isInSet}
	}

	// Handle string character/substring membership: 'x' in 'abc'
	if strContainer, ok := container.(*runtime.StringValue); ok {
		// Value must be a string (character)
		strValue, ok := value.(*runtime.StringValue)
		if !ok {
			return e.newError(node, "type mismatch: %s in STRING", value.Type())
		}
		// Check if the container string contains the value string
		if len(strValue.Value) > 0 {
			// Check substring containment
			contains := strings.Contains(strContainer.Value, strValue.Value)
			return &runtime.BooleanValue{Value: contains}
		}
		// Empty string is not in any string
		return &runtime.BooleanValue{Value: false}
	}

	// Associative array key membership: key in a (no insertion). The key goes
	// through the same coercion as reads, writes and Delete, so a Variant 123
	// tested against an `array [String] of ...` finds the stored '123' slot.
	if assoc, ok := container.(*runtime.AssociativeArrayValue); ok {
		key, errVal := e.coerceAssociativeKey(assoc, value, ctx)
		if errVal != nil {
			return errVal
		}
		return &runtime.BooleanValue{Value: assoc.Contains(key)}
	}

	// Handle array membership
	if arrVal, ok := container.(*runtime.ArrayValue); ok {
		for _, elem := range arrVal.Elements {
			equal := e.membershipEqual(value, elem, node)
			if isError(equal) {
				return equal
			}
			if VariantToBool(equal) {
				return &runtime.BooleanValue{Value: true}
			}
		}
		// Value not found in array
		return &runtime.BooleanValue{Value: false}
	}

	return e.newError(node, "type mismatch: %s in %s", value.Type(), container.Type())
}

// evalArrayBinaryOp evaluates binary operations on arrays.
// Supports: + (concatenation into a new dynamic array).
func (e *Evaluator) evalArrayBinaryOp(op string, left, right Value, node ast.Node) Value {
	leftArr, leftOk := left.(*runtime.ArrayValue)
	rightArr, rightOk := right.(*runtime.ArrayValue)
	if !leftOk || !rightOk {
		return e.newError(node, "array operations require array operands")
	}

	if op != "+" {
		return e.newError(node, "type mismatch: %s %s %s", left.Type(), op, right.Type())
	}

	result := &runtime.ArrayValue{
		ArrayType: concatArrayResultType(leftArr.ArrayType, rightArr.ArrayType),
		Elements:  make([]Value, 0, len(leftArr.Elements)+len(rightArr.Elements)),
	}
	for _, el := range leftArr.Elements {
		result.Elements = append(result.Elements, runtime.CopyValue(el))
	}
	for _, el := range rightArr.Elements {
		result.Elements = append(result.Elements, runtime.CopyValue(el))
	}
	return result
}

// concatArrayResultType determines the element type for an array concatenation.
// The result is always a dynamic array; when the element types differ the
// wider/variant one wins, defaulting to Variant for mixed element types.
func concatArrayResultType(left, right *types.ArrayType) *types.ArrayType {
	var leftElem, rightElem types.Type
	if left != nil {
		leftElem = left.ElementType
	}
	if right != nil {
		rightElem = right.ElementType
	}
	switch {
	case leftElem == nil && rightElem == nil:
		return types.NewDynamicArrayType(types.VARIANT)
	case leftElem == nil:
		return types.NewDynamicArrayType(rightElem)
	case rightElem == nil:
		return types.NewDynamicArrayType(leftElem)
	case leftElem.Equals(rightElem):
		return types.NewDynamicArrayType(leftElem)
	case types.GetUnderlyingType(leftElem).TypeKind() == "VARIANT" || types.GetUnderlyingType(rightElem).TypeKind() == "VARIANT":
		return types.NewDynamicArrayType(types.VARIANT)
	case types.IsCompatible(rightElem, leftElem):
		return types.NewDynamicArrayType(leftElem)
	case types.IsCompatible(leftElem, rightElem):
		return types.NewDynamicArrayType(rightElem)
	default:
		return types.NewDynamicArrayType(types.VARIANT)
	}
}

// evalSetBinaryOp evaluates binary operations on sets.
// Supports: + (union), - (difference), * (intersection).
func (e *Evaluator) evalSetBinaryOp(op string, left, right Value, node ast.Node) Value {
	// Type assert to SetValue
	leftSet, leftOk := left.(*runtime.SetValue)
	rightSet, rightOk := right.(*runtime.SetValue)

	if !leftOk || !rightOk {
		return e.newError(node, "set operations require set operands")
	}

	if leftSet == nil || rightSet == nil {
		return e.newError(node, "nil set operand")
	}

	// Verify both sets are of the same type
	if !leftSet.SetType.Equals(rightSet.SetType) {
		return e.newError(node, "type mismatch in set operation: %s vs %s",
			leftSet.SetType.String(), rightSet.SetType.String())
	}

	if len(leftSet.Ranges) != 0 || len(rightSet.Ranges) != 0 {
		return e.evalSetRangeOp(op, leftSet, rightSet, node)
	}

	// Comparison operators return a Boolean rather than a set:
	//   = / <>  : equality      <= : subset      >= : superset
	switch op {
	case "=", "<>", "<=", ">=":
		return e.evalSetComparison(op, leftSet, rightSet)
	}

	// Create result set with same type
	result := runtime.NewSetValue(leftSet.SetType)

	// Choose operation based on storage kind
	switch leftSet.SetType.StorageKind {
	case types.SetStorageBitmask:
		// Fast bitwise operations for bitmask storage
		var resultElements uint64

		switch op {
		case "+":
			// Union: bitwise OR
			resultElements = leftSet.Elements | rightSet.Elements

		case "-":
			// Difference: bitwise AND NOT
			resultElements = leftSet.Elements &^ rightSet.Elements

		case "*":
			// Intersection: bitwise AND
			resultElements = leftSet.Elements & rightSet.Elements

		default:
			return e.newError(node, "unsupported set operation: %s", op)
		}

		result.Elements = resultElements

	case types.SetStorageMap:
		// Map-based operations for large sets
		switch op {
		case "+":
			// Union: add all elements from both sets
			for ordinal := range leftSet.MapStore {
				result.MapStore[ordinal] = true
			}
			for ordinal := range rightSet.MapStore {
				result.MapStore[ordinal] = true
			}

		case "-":
			// Difference: elements in left but not in right
			for ordinal := range leftSet.MapStore {
				if !rightSet.MapStore[ordinal] {
					result.MapStore[ordinal] = true
				}
			}

		case "*":
			// Intersection: elements in both sets
			for ordinal := range leftSet.MapStore {
				if rightSet.MapStore[ordinal] {
					result.MapStore[ordinal] = true
				}
			}

		default:
			return e.newError(node, "unsupported set operation: %s", op)
		}
	}

	return result
}

// evalSetRangeOp keeps range operations proportional to the stored intervals.
func (e *Evaluator) evalSetRangeOp(op string, left, right *runtime.SetValue, node ast.Node) Value {
	a, b := left.NormalizedRanges(), right.NormalizedRanges()
	var spans runtime.SetRanges
	switch op {
	case "=", "<>":
		return &runtime.BooleanValue{Value: slices.Equal(a, b) == (op == "=")}
	case "<=":
		return &runtime.BooleanValue{Value: len(a.Difference(b)) == 0}
	case ">=":
		return &runtime.BooleanValue{Value: len(b.Difference(a)) == 0}
	case "+":
		spans = a.Union(b)
	case "-":
		spans = a.Difference(b)
	case "*":
		spans = a.Intersection(b)
	default:
		return e.newError(node, "unsupported set operation: %s", op)
	}
	result := runtime.NewSetValue(left.SetType)
	result.Ranges = spans
	return result
}

// evalSetComparison evaluates the Boolean-returning set comparison operators.
//
//	=  : the two sets contain exactly the same elements
//	<> : the two sets differ
//	<= : left is a subset of right (every element of left is in right)
//	>= : left is a superset of right (every element of right is in left)
func (e *Evaluator) evalSetComparison(op string, left, right *runtime.SetValue) Value {
	subset := func(a, b *runtime.SetValue) bool {
		if a.SetType.StorageKind == types.SetStorageBitmask {
			return a.Elements&^b.Elements == 0
		}
		for ord := range a.MapStore {
			if !b.HasElement(ord) {
				return false
			}
		}
		return true
	}

	var result bool
	switch op {
	case "=", "<>":
		equal := left.Elements == right.Elements && len(left.MapStore) == len(right.MapStore) && subset(left, right)
		result = equal == (op == "=")
	case "<=":
		result = subset(left, right)
	case ">=":
		result = subset(right, left)
	}

	return &runtime.BooleanValue{Value: result}
}

// evalVariantBinaryOp handles binary operations with Variant operands.
//
// Variant operations follow these rules:
//   - Unwrap operands to get actual runtime values
//   - Apply numeric promotion (Integer + Float → Float)
//   - Support string concatenation with + operator
//   - Raise runtime error if types are incompatible
//   - Special handling for uninitialized vs explicitly nullish variants
func (e *Evaluator) evalVariantBinaryOp(op string, left, right Value, node ast.Node) Value {
	if op == "=" || op == "<>" {
		equal, err := runtime.Equal(left, right)
		if err != nil {
			return e.newError(node, "%s", err)
		}
		return &runtime.BooleanValue{Value: equal == (op == "=")}
	}

	leftVal, rightVal := unwrapVariant(left), unwrapVariant(right)
	if isComparisonOperator(op) {
		leftVal = runtime.JSONComparisonScalar(leftVal)
		rightVal = runtime.JSONComparisonScalar(rightVal)
	}

	// Error if either operand is nullish for non-comparison operators
	if runtime.IsNullish(leftVal) {
		return e.newError(node, "cannot perform operation on unassigned Variant")
	}
	if runtime.IsNullish(rightVal) {
		return e.newError(node, "cannot perform operation on unassigned Variant")
	}

	if isComparisonOperator(op) {
		if order, ordered, handled := runtime.CompareVariantScalars(leftVal, rightVal); handled {
			return comparisonResult(op, order, ordered)
		}
	}

	leftType := runtime.KindOf(leftVal)
	rightType := runtime.KindOf(rightVal)

	// Dispatch based on unwrapped types
	switch {
	// Both integers
	case leftType == runtime.KindInteger && rightType == runtime.KindInteger:
		return e.evalIntegerBinaryOp(op, leftVal, rightVal, node)

	// Both strings
	case leftType == runtime.KindString && rightType == runtime.KindString:
		return e.evalStringBinaryOp(op, leftVal, rightVal, node)

	// Both booleans
	case leftType == runtime.KindBoolean && rightType == runtime.KindBoolean:
		return e.evalBooleanBinaryOp(op, leftVal, rightVal, node)

	// String concatenation takes precedence over Float promotion.
	case op == "+" && (leftType == runtime.KindString || rightType == runtime.KindString):
		leftStr := convertToString(leftVal)
		rightStr := convertToString(rightVal)
		return &runtime.StringValue{Value: leftStr + rightStr}

	// Either is float → promote to float
	case leftType == runtime.KindFloat || rightType == runtime.KindFloat:
		return e.evalFloatBinaryOp(op, leftVal, rightVal, node)

	// Numeric type mismatch → try conversion
	case isNumericKind(leftType) && isNumericKind(rightType):
		// This shouldn't happen since we handle Integer and Float above,
		// but included for completeness
		return e.evalFloatBinaryOp(op, leftVal, rightVal, node)

	// For comparison operators, try comparing as strings
	case isComparisonOperator(op):
		// Convert both to strings and compare
		leftStr := convertToString(leftVal)
		rightStr := convertToString(rightVal)
		return e.evalStringBinaryOp(op, &runtime.StringValue{Value: leftStr}, &runtime.StringValue{Value: rightStr}, node)

	// For boolean operators with mixed numeric/boolean types, coerce to boolean
	case (op == "and" || op == "or" || op == "xor") &&
		((leftType == runtime.KindBoolean && (rightType == runtime.KindInteger || rightType == runtime.KindFloat)) ||
			(rightType == runtime.KindBoolean && (leftType == runtime.KindInteger || leftType == runtime.KindFloat)) ||
			((leftType == runtime.KindInteger || leftType == runtime.KindFloat) && (rightType == runtime.KindInteger || rightType == runtime.KindFloat))):
		// Coerce both operands to boolean
		leftBool := VariantToBool(leftVal)
		rightBool := VariantToBool(rightVal)
		result := e.evalBooleanBinaryOp(op, &runtime.BooleanValue{Value: leftBool}, &runtime.BooleanValue{Value: rightBool}, node)
		// Wrap result in Variant since at least one operand was a Variant
		return runtime.BoxVariant(result)

	default:
		return e.newError(node, "incompatible Variant types for operator %s: %s and %s",
			op, leftVal.Type(), rightVal.Type())
	}
}

// convertToString converts a Value to its string representation.
func convertToString(val Value) string {
	if val == nil {
		return ""
	}
	return val.String()
}

// isNumericKind checks if a type name string is numeric (INTEGER or FLOAT).
func isNumericKind(kind runtime.ValueKind) bool {
	return kind == runtime.KindInteger || kind == runtime.KindFloat
}

// ============================================================================
// Unary Operators
// ============================================================================

// tryUnaryOperator attempts to use custom operator overloading for unary operators.
// Returns (result, true) if operator found, or (nil, false) if not found.
func (e *Evaluator) tryUnaryOperator(operator string, operand Value, operandExpr ast.Expression, node ast.Node, ctx *ExecutionContext) (Value, bool) {
	return e.evalTryUnaryOperator(operator, operand, operandExpr, node, ctx)
}

// evalMinusUnaryOp evaluates the unary minus operator (-x).
// Supports Integer and Float, with Variant unwrapping.
func (e *Evaluator) evalMinusUnaryOp(operand Value, node ast.Node) Value {
	// Unwrap Variant if necessary
	operand = unwrapVariant(operand)

	switch v := operand.(type) {
	case *runtime.IntegerValue:
		return &runtime.IntegerValue{Value: -v.Value}
	case *runtime.BigIntegerValue:
		n := v.BigInt()
		return runtime.NewBigInteger(n.Neg(n))
	case *runtime.FloatValue:
		return &runtime.FloatValue{Value: -v.Value}
	default:
		return e.newError(node, "expected integer or float for unary minus, got %s", operand.Type())
	}
}

// evalPlusUnaryOp evaluates the unary plus operator (+x).
// Identity operation for Integer and Float, with Variant unwrapping.
func (e *Evaluator) evalPlusUnaryOp(operand Value, node ast.Node) Value {
	// Unwrap Variant if necessary
	operand = unwrapVariant(operand)

	switch operand.(type) {
	case *runtime.IntegerValue, *runtime.FloatValue, *runtime.BigIntegerValue:
		return operand
	default:
		return e.newError(node, "expected integer or float for unary plus, got %s", operand.Type())
	}
}

// evalNotUnaryOp evaluates the not operator.
// For Boolean: logical NOT
// For Integer: bitwise NOT
// For Variant: convert to boolean, negate, wrap result in Variant
func (e *Evaluator) evalNotUnaryOp(operand Value, node ast.Node) Value {
	// Handle Variant: convert to bool using DWScript semantics, negate, wrap in Variant
	// Uses VariantToBool from helpers.go which handles unwrapping and type coercion
	if runtime.KindOf(operand) == runtime.KindVariant {
		boolResult := VariantToBool(operand)
		// Return the negated result as a Variant containing a Boolean
		return runtime.BoxVariant(&runtime.BooleanValue{Value: !boolResult})
	}

	// Handle boolean NOT
	if boolVal, ok := operand.(*runtime.BooleanValue); ok {
		return &runtime.BooleanValue{Value: !boolVal.Value}
	}

	// Handle bitwise NOT for integers
	if intVal, ok := operand.(*runtime.IntegerValue); ok {
		return &runtime.IntegerValue{Value: ^intVal.Value}
	}

	return e.newError(node, "NOT operator requires Boolean or Integer operand, got %s", operand.Type())
}
