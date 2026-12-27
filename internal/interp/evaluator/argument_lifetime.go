package evaluator

import (
	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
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
		value = runtime.CopyValue(value)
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
	return e.evalTypedArguments(expressions, nil, ctx)
}

// Array insertion can supply a callback signature even in an unchecked
// program. Other unbound methods have no known parameter type yet.
func (e *Evaluator) evalMethodValues(obj Value, method string, expressions []ast.Expression, ctx *ExecutionContext) ([]Value, Value) {
	if arr, ok := obj.(*runtime.ArrayValue); ok && arr.ArrayType != nil && (ident.Equal(method, "Add") || ident.Equal(method, "Push")) {
		return e.evalTypedArguments(expressions, arr.ArrayType.ElementType, ctx)
	}
	return e.evalValueArguments(expressions, ctx)
}

func (e *Evaluator) evalTypedArguments(expressions []ast.Expression, element types.Type, ctx *ExecutionContext) ([]Value, Value) {
	args := make([]Value, len(expressions))
	for i, expr := range expressions {
		value := e.evalTypedValue(expr, element, ctx)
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

func (e *Evaluator) evalParameterValue(expr ast.Expression, param *ast.Parameter, ctx *ExecutionContext) Value {
	if id, ok := expr.(*ast.Identifier); ok && param != nil && param.Type != nil && e.resolvedSemanticType(id) == nil {
		if expected, err := e.ResolveTypeFromAnnotation(param.Type, ctx); err == nil {
			return e.evalTypedValue(expr, expected, ctx)
		}
	}
	return e.Eval(expr, ctx)
}

func (e *Evaluator) evalTypedValue(expr ast.Expression, expected types.Type, ctx *ExecutionContext) Value {
	if expected != nil {
		if callback := e.localCallback(expr, expected, ctx); callback != nil {
			return callback
		}
	}
	return e.Eval(expr, ctx)
}

// retainCallbacks keeps the captures of callback arguments alive until the
// returned function is called. Native code can invoke a callback repeatedly,
// and the first invocation may clear the variable that supplied it.
func retainCallbacks(args []Value, ctx *ExecutionContext) func() {
	var held []Value
	for _, arg := range args {
		if pointer, ok := arg.(*runtime.FunctionPointerValue); ok && runtime.HasManagedStorage(pointer) {
			held = append(held, ctx.RetainTemporary(pointer))
		}
	}
	return func() {
		for _, pointer := range held {
			ctx.RefCountManager().DecrementRef(pointer)
		}
	}
}

func (e *Evaluator) callBuiltin(fn builtins.BuiltinFunc, args []Value, ctx *ExecutionContext) Value {
	defer retainCallbacks(args, ctx)()
	return fn(e.builtinContext(ctx), args)
}
