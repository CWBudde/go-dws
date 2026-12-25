package evaluator

import (
	"cmp"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func isComparisonOperator(op string) bool {
	return op == "=" || op == "<>" || op == "<" || op == "<=" || op == ">" || op == ">="
}

// DWScript stores enum and integer subrange values as integers in a
// Variant. Preserve the distinction between those integers and Floats.
func strictComparisonScalar(value Value) Value {
	value = runtime.JSONComparisonScalar(unwrapVariant(value))
	switch v := value.(type) {
	case *runtime.EnumValue:
		return &runtime.IntegerValue{Value: int64(v.OrdinalValue)}
	case *runtime.SubrangeValue:
		return &runtime.IntegerValue{Value: int64(v.Value)}
	default:
		return value
	}
}

func comparisonResult(op string, order int, ordered bool) Value {
	var result bool
	switch op {
	case "=":
		result = ordered && order == 0
	case "<>":
		result = !ordered || order != 0
	case "<":
		result = ordered && order < 0
	case "<=":
		result = ordered && order <= 0
	case ">":
		result = ordered && order > 0
	case ">=":
		result = ordered && order >= 0
	}
	return &runtime.BooleanValue{Value: result}
}

// membershipEqual preserves diagnostics for incompatible Variant operands.
func (e *Evaluator) membershipEqual(left, right Value, node ast.Node) Value {
	if runtime.KindOf(left) == runtime.KindVariant || runtime.KindOf(right) == runtime.KindVariant ||
		runtime.KindOf(left) == runtime.KindJSON || runtime.KindOf(right) == runtime.KindJSON {
		return e.evalVariantBinaryOp("=", left, right, node)
	}
	return &runtime.BooleanValue{Value: runtime.ValuesEqual(left, right)}
}

func (e *Evaluator) membershipRangeBound(op string, left, right Value, node ast.Node) Value {
	l, lerr := runtime.GetOrdinalValue64(runtime.JSONComparisonScalar(unwrapVariant(left)))
	r, rerr := runtime.GetOrdinalValue64(runtime.JSONComparisonScalar(unwrapVariant(right)))
	if lerr == nil && rerr == nil {
		return comparisonResult(op, cmp.Compare(l, r), true)
	}
	return e.evalVariantBinaryOp(op, left, right, node)
}

func (e *Evaluator) membershipRange(left Value, interval *ast.RangeExpression, ctx *ExecutionContext) Value {
	low := e.Eval(interval.Start, ctx)
	if isError(low) {
		return low
	}
	high := e.Eval(interval.RangeEnd, ctx)
	if isError(high) {
		return high
	}
	ge := e.membershipRangeBound(">=", left, low, interval)
	if isError(ge) {
		return ge
	}
	le := e.membershipRangeBound("<=", left, high, interval)
	if isError(le) {
		return le
	}
	return &runtime.BooleanValue{Value: VariantToBool(ge) && VariantToBool(le)}
}
