package evaluator

import (
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

// applyCompoundOperation reports whether to store the result. A class
// instance operator is a method call. Its return value (often an insertion
// index) is discarded, and the target must not be assigned a second time.
func (e *Evaluator) applyCompoundOperation(stmt *ast.AssignmentStatement, left Value, ctx *ExecutionContext) (Value, bool) {
	// All target forms borrow the value before evaluating the argument.
	// The argument may clear the receiver's last owner, just as in an
	// ordinary method call. FinishStatement releases it on every exit.
	object := runtime.KindOf(left) == runtime.KindObject
	if object {
		ctx.HoldTemporary(left)
	}
	right := e.Eval(stmt.Value, ctx)
	if isError(right) || ctx.Exception() != nil {
		return right, false
	}

	if object {
		var symbol string
		switch stmt.Operator {
		case token.PLUS_ASSIGN:
			symbol = "+="
		case token.MINUS_ASSIGN:
			symbol = "-="
		case token.TIMES_ASSIGN:
			symbol = "*="
		case token.DIVIDE_ASSIGN:
			symbol = "/="
		default:
			return e.newError(stmt, "unknown compound operator: %v", stmt.Operator), false
		}
		result, kind := e.evalTryOperator(symbol, []Value{left, right}, []ast.Expression{stmt.Target, stmt.Value}, stmt, ctx)
		if kind != noOperator {
			return result, kind != instanceOperator && !isError(result) && ctx.Exception() == nil
		}
		// An unchecked extension may supply a corresponding binary operator.
		if result, ok := e.evalTryBinaryOperator(symbol[:1], left, right, nil, nil, stmt, ctx); ok {
			return result, !isError(result) && ctx.Exception() == nil
		}
	}
	result := e.builtinCompoundOperation(stmt.Operator, left, right, stmt, ctx)
	return result, !isError(result) && ctx.Exception() == nil
}

func (e *Evaluator) builtinCompoundOperation(op token.TokenType, left, right Value, node ast.Node, ctx *ExecutionContext) Value {
	// Upstream converts a Variant RHS to the scalar target type before
	// executing the selected compound operator, just as for assignment.
	if _, variant := right.(runtime.VariantWrapper); variant {
		switch left.(type) {
		case *runtime.IntegerValue, *runtime.FloatValue:
			if converted, ok := e.TryImplicitConversion(right, runtime.LanguageType(left), ctx); ok {
				if isError(converted) {
					return converted
				}
				right = converted
			}
			if ctx.Exception() != nil {
				return &runtime.NilValue{}
			}
		}
	}

	if runtime.KindOf(left) == runtime.KindBigInteger {
		switch op {
		case token.PLUS_ASSIGN:
			return e.evalBigIntegerOp("+", left, right, node, ctx)
		case token.MINUS_ASSIGN:
			return e.evalBigIntegerOp("-", left, right, node, ctx)
		case token.TIMES_ASSIGN:
			return e.evalBigIntegerOp("*", left, right, node, ctx)
		}
	}
	switch op {
	case token.PLUS_ASSIGN:
		return e.evalPlusAssign(left, right, node, ctx)

	case token.MINUS_ASSIGN:
		return e.evalMinusAssign(left, right, node)

	case token.TIMES_ASSIGN:
		return e.evalTimesAssign(left, right, node)

	case token.DIVIDE_ASSIGN:
		return e.evalDivideAssign(left, right, node)

	default:
		return e.newError(node, "unknown compound operator: %v", op)
	}
}

// evalPlusAssign handles the += operator for various types.
func (e *Evaluator) evalPlusAssign(left, right Value, node ast.Node, ctx *ExecutionContext) Value {
	// Handle Variant values first - delegate to evalVariantBinaryOp
	if _, ok := left.(runtime.VariantWrapper); ok {
		result := e.evalVariantBinaryOp("+", left, right, node)
		if isError(result) {
			return result
		}
		return result
	}

	switch l := left.(type) {
	case *runtime.IntegerValue:
		if r, ok := right.(*runtime.IntegerValue); ok {
			return &runtime.IntegerValue{Value: l.Value + r.Value}
		}
		// Float to Integer conversion would lose precision, not allowed
		return e.newError(node, "type mismatch: cannot add %s to Integer", right.Type())

	case *runtime.FloatValue:
		// Support Float + Float and Float + Integer (with implicit conversion)
		switch r := right.(type) {
		case *runtime.FloatValue:
			return &runtime.FloatValue{Value: l.Value + r.Value}
		case *runtime.IntegerValue:
			// Implicit Integer to Float conversion
			return &runtime.FloatValue{Value: l.Value + float64(r.Value)}
		default:
			return e.newError(node, "type mismatch: cannot add %s to Float", right.Type())
		}

	case *runtime.StringValue:
		if r, ok := right.(*runtime.StringValue); ok {
			return &runtime.StringValue{Value: l.Value + r.Value}
		}
		// Handle Variant-to-String conversion for array of const elements
		if wrapper, ok := right.(runtime.VariantWrapper); ok {
			// Unwrap the variant and convert to string
			innerVal := wrapper.UnwrapVariant()
			if innerVal == nil {
				return e.newError(node, "failed to unbox variant")
			}
			strVal := convertToString(innerVal)
			return &runtime.StringValue{Value: l.Value + strVal}
		}
		return e.newError(node, "type mismatch: cannot add %s to String", right.Type())

	case *runtime.ArrayValue:
		// Dynamic array append: a += element or a += [elements].
		if l.ArrayType != nil && !l.ArrayType.IsDynamic() {
			return e.newError(node, "operator += not supported for static arrays")
		}
		e.appendArrayArgs(l, []Value{right}, ctx)
		return l

	default:
		return e.newError(node, "operator += not supported for type %s", left.Type())
	}
}

// evalMinusAssign handles the -= operator for numeric types.
func (e *Evaluator) evalMinusAssign(left, right Value, node ast.Node) Value {
	// Handle Variant values first
	if _, ok := left.(runtime.VariantWrapper); ok {
		result := e.evalVariantBinaryOp("-", left, right, node)
		if isError(result) {
			return result
		}
		return result
	}

	switch l := left.(type) {
	case *runtime.IntegerValue:
		if r, ok := right.(*runtime.IntegerValue); ok {
			return &runtime.IntegerValue{Value: l.Value - r.Value}
		}
		return e.newError(node, "type mismatch: cannot subtract %s from Integer", right.Type())

	case *runtime.FloatValue:
		// Support Float - Float and Float - Integer (with implicit conversion)
		switch r := right.(type) {
		case *runtime.FloatValue:
			return &runtime.FloatValue{Value: l.Value - r.Value}
		case *runtime.IntegerValue:
			// Implicit Integer to Float conversion
			return &runtime.FloatValue{Value: l.Value - float64(r.Value)}
		default:
			return e.newError(node, "type mismatch: cannot subtract %s from Float", right.Type())
		}

	default:
		return e.newError(node, "operator -= not supported for type %s", left.Type())
	}
}

// evalTimesAssign handles the *= operator for numeric types.
func (e *Evaluator) evalTimesAssign(left, right Value, node ast.Node) Value {
	// Handle Variant values first
	if _, ok := left.(runtime.VariantWrapper); ok {
		result := e.evalVariantBinaryOp("*", left, right, node)
		if isError(result) {
			return result
		}
		return result
	}

	switch l := left.(type) {
	case *runtime.IntegerValue:
		if r, ok := right.(*runtime.IntegerValue); ok {
			return &runtime.IntegerValue{Value: l.Value * r.Value}
		}
		return e.newError(node, "type mismatch: cannot multiply Integer by %s", right.Type())

	case *runtime.FloatValue:
		// Support Float * Float and Float * Integer (with implicit conversion)
		switch r := right.(type) {
		case *runtime.FloatValue:
			return &runtime.FloatValue{Value: l.Value * r.Value}
		case *runtime.IntegerValue:
			// Implicit Integer to Float conversion
			return &runtime.FloatValue{Value: l.Value * float64(r.Value)}
		default:
			return e.newError(node, "type mismatch: cannot multiply Float by %s", right.Type())
		}

	default:
		return e.newError(node, "operator *= not supported for type %s", left.Type())
	}
}

// evalDivideAssign handles the /= operator for numeric types.
// Includes enhanced error reporting with operand values.
func (e *Evaluator) evalDivideAssign(left, right Value, node ast.Node) Value {
	// Handle Variant values first
	if _, ok := left.(runtime.VariantWrapper); ok {
		result := e.evalVariantBinaryOp("/", left, right, node)
		if isError(result) {
			return result
		}
		return result
	}

	switch l := left.(type) {
	case *runtime.IntegerValue:
		if r, ok := right.(*runtime.IntegerValue); ok {
			if r.Value == 0 {
				// Enhanced error with operand values
				return e.newDivisionByZeroError(node, l.Value, r.Value)
			}
			return &runtime.IntegerValue{Value: l.Value / r.Value}
		}
		return e.newError(node, "type mismatch: cannot divide Integer by %s", right.Type())

	case *runtime.FloatValue:
		// Support Float / Float and Float / Integer (with implicit conversion)
		switch r := right.(type) {
		case *runtime.FloatValue:
			if r.Value == 0.0 {
				// Enhanced error with operand values
				return e.newFloatDivisionByZeroError(node, l.Value, r.Value)
			}
			return &runtime.FloatValue{Value: l.Value / r.Value}
		case *runtime.IntegerValue:
			// Implicit Integer to Float conversion
			if r.Value == 0 {
				// Enhanced error with operand values
				return e.newFloatIntDivisionByZeroError(node, l.Value, r.Value)
			}
			return &runtime.FloatValue{Value: l.Value / float64(r.Value)}
		default:
			return e.newError(node, "type mismatch: cannot divide Float by %s", right.Type())
		}

	default:
		return e.newError(node, "operator /= not supported for type %s", left.Type())
	}
}

// newDivisionByZeroError creates an enhanced division by zero error for integers.
func (e *Evaluator) newDivisionByZeroError(node ast.Node, left, right int64) Value {
	return e.newError(node, "Division by zero")
}

// newFloatDivisionByZeroError creates an enhanced division by zero error for floats.
func (e *Evaluator) newFloatDivisionByZeroError(node ast.Node, left, right float64) Value {
	return e.newError(node, "Division by zero")
}

// newFloatIntDivisionByZeroError creates an enhanced division by zero error for float/int.
func (e *Evaluator) newFloatIntDivisionByZeroError(node ast.Node, left float64, right int64) Value {
	return e.newError(node, "Division by zero")
}
