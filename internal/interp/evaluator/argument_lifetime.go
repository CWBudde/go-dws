package evaluator

import (
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// captureOperand preserves a value computed before a sibling expression.
// A later expression can overwrite the source or mutate inline storage.
// Dynamic arrays keep sharing their elements. A var operand already
// denotes a live slot, so only its receiver needs protection.
func captureOperand(value Value, byValue bool, ctx *ExecutionContext) Value {
	if !runtime.HasManagedStorage(value) {
		return value
	}
	if byValue {
		switch value.(type) {
		case *runtime.RecordValue, *runtime.ArrayValue:
			value = runtime.CopyValue(value)
		}
	}
	ctx.HoldTemporary(value)
	return value
}

func captureArgument(value Value, i, count int, params []*ast.Parameter, ctx *ExecutionContext) Value {
	if i+1 >= max(count, len(params)) {
		return value
	}
	return captureOperand(value, i >= len(params) || !params[i].IsConst, ctx)
}

// evalValueArguments evaluates an ordinary list, preserving left-to-right
// value semantics. Signatures with var or lazy operands use their own
// preparation so capturing an argument never forces a lazy expression.
func (e *Evaluator) evalValueArguments(expressions []ast.Expression, ctx *ExecutionContext) ([]Value, Value) {
	args := make([]Value, len(expressions))
	for i, expr := range expressions {
		value := e.Eval(expr, ctx)
		if isError(value) {
			return nil, value
		}
		if ctx.Exception() != nil {
			return nil, e.nilValue()
		}
		args[i] = captureArgument(value, i, len(args), nil, ctx)
	}
	return args, nil
}
