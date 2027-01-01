package evaluator

import (
	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// GlobalVars selects the host's store or the evaluator's default for this run.
func (e *Evaluator) GlobalVars() *builtins.GlobalVarStore {
	if e.HostAccess() != nil {
		return e.engineState.Stores.Globals(e.hostPlatform(), e.HostAccess())
	}
	if store := builtins.HostGlobals(e.engineState.Platform); store != nil {
		return store
	}
	return builtins.DefaultGlobalVars
}

// PrivateVars keeps a restricted run's unit partitions separate from globals.
func (e *Evaluator) PrivateVars() *builtins.PrivateVarStore {
	return e.engineState.Stores.Private(e.hostPlatform(), e.HostAccess())
}

// ============================================================================
// GlobalVars built-ins with var parameters
// ============================================================================
//
// TryReadGlobalVar and the four GlobalQueue read functions write their result
// into a caller-supplied variable. The registry hands built-ins already
// evaluated values, so these five are dispatched here, ahead of argument
// evaluation, where the lvalue is still available.
//
// All of them leave the target variable untouched when the global or queue
// entry is absent, matching DWScript.

// globalVarNameArgument evaluates the leading name argument shared by the
// var-parameter GlobalVars built-ins.
func (e *Evaluator) globalVarNameArgument(
	fnName string,
	arg ast.Expression,
	node ast.Node,
	ctx *ExecutionContext,
) (string, Value) {
	value := e.Eval(arg, ctx)
	if isError(value) {
		return "", value
	}
	if variant, ok := value.(*runtime.VariantValue); ok {
		value = variant.UnwrapVariant()
	}
	str, ok := value.(*runtime.StringValue)
	if !ok {
		return "", e.newError(node, "%s() expects a String name, got %s", fnName, value.Type())
	}
	return str.Value, nil
}

// globalVarResultTarget resolves the caller's var parameter into an assignment
// closure. It runs before the store is read so that a non-assignable target is
// rejected without consuming a queue entry.
func (e *Evaluator) globalVarResultTarget(
	fnName string,
	target ast.Expression,
	node ast.Node,
	ctx *ExecutionContext,
) (func(Value) error, Value) {
	_, assign, err := e.EvaluateLValue(target, ctx)
	if err != nil {
		return nil, e.newError(node, "%s() second argument must be a variable: %s", fnName, err.Error())
	}
	return assign, nil
}

// storeGlobalVarResult assigns a retrieved global value to the caller's
// variable and returns True. It is only called when a value was found.
func (e *Evaluator) storeGlobalVarResult(
	fnName string,
	assign func(Value) error,
	stored builtins.GlobalVarValue,
	node ast.Node,
) Value {
	if err := assign(stored.ToRuntimeValue()); err != nil {
		return e.newError(node, "%s() failed to update the target variable: %s", fnName, err.Error())
	}
	return &runtime.BooleanValue{Value: true}
}

// builtinTryReadGlobalVar implements TryReadGlobalVar(name, var value): Boolean.
func (e *Evaluator) builtinTryReadGlobalVar(args []ast.Expression, node ast.Node, ctx *ExecutionContext) Value {
	if err := e.HostAccess().CheckState(); err != nil {
		return e.newError(node, "%s", err)
	}
	const fnName = "TryReadGlobalVar"
	if len(args) != 2 {
		return e.newError(node, "%s() expects exactly 2 arguments, got %d", fnName, len(args))
	}
	name, errVal := e.globalVarNameArgument(fnName, args[0], node, ctx)
	if errVal != nil {
		return errVal
	}
	assign, errVal := e.globalVarResultTarget(fnName, args[1], node, ctx)
	if errVal != nil {
		return errVal
	}
	stored, found, err := e.GlobalVars().ReadForScript(e.HostAccess(), name)
	if err != nil {
		return e.newError(node, "%s", err)
	}
	if !found {
		return &runtime.BooleanValue{Value: false}
	}
	return e.storeGlobalVarResult(fnName, assign, stored, node)
}

// globalQueueReaders maps the lowercase built-in name onto the store operation
// it performs. Pull and Pop remove an entry; First and Peek do not.
var globalQueueReaders = map[string]struct {
	read func(*builtins.GlobalVarStore, string) (builtins.GlobalVarValue, bool)
	name string
}{
	"globalqueuepull":  {read: (*builtins.GlobalVarStore).QueuePull, name: "GlobalQueuePull"},
	"globalqueuepop":   {read: (*builtins.GlobalVarStore).QueuePop, name: "GlobalQueuePop"},
	"globalqueuefirst": {read: (*builtins.GlobalVarStore).QueueFirst, name: "GlobalQueueFirst"},
	"globalqueuepeek":  {read: (*builtins.GlobalVarStore).QueuePeek, name: "GlobalQueuePeek"},
}

// builtinGlobalQueueRead implements the four queue readers that write their
// result into a var parameter.
func (e *Evaluator) builtinGlobalQueueRead(
	op string,
	args []ast.Expression,
	node ast.Node,
	ctx *ExecutionContext,
) Value {
	if err := e.HostAccess().CheckState(); err != nil {
		return e.newError(node, "%s", err)
	}
	reader, ok := globalQueueReaders[op]
	if !ok {
		return e.newError(node, "unknown global queue operation %q", op)
	}
	if len(args) != 2 {
		return e.newError(node, "%s() expects exactly 2 arguments, got %d", reader.name, len(args))
	}
	name, errVal := e.globalVarNameArgument(reader.name, args[0], node, ctx)
	if errVal != nil {
		return errVal
	}
	assign, errVal := e.globalVarResultTarget(reader.name, args[1], node, ctx)
	if errVal != nil {
		return errVal
	}
	stored, found := reader.read(e.GlobalVars(), name)
	if !found {
		return &runtime.BooleanValue{Value: false}
	}
	return e.storeGlobalVarResult(reader.name, assign, stored, node)
}
