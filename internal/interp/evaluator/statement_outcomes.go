package evaluator

import "github.com/cwbudde/go-dws/internal/interp/runtime"

// Statements return a runtime value and can also leave a signal on the
// execution context. Ordinary values (including nil) allow fallthrough.
// An ErrorValue or a pending script exception stops execution before any
// further statement, condition or loop update. A try boundary promotes an
// ErrorValue only if there is no exception object to preserve. Conversion
// to a Go error belongs to the engine.
func statementFailed(value Value, ctx *ExecutionContext) bool {
	return isError(value) || ctx.Exception() != nil
}

// Blocks propagate all control flow. A finally block suspends it during
// cleanup and restores it only if cleanup completes normally.
func statementStopped(value Value, ctx *ExecutionContext) bool {
	return statementFailed(value, ctx) || ctx.ControlFlow().IsActive()
}

// loopStopped consumes only signals owned by the innermost loop. Continue
// reaches the normal loop update (including the condition of repeat-until).
// Exit stays pending until the enclosing routine returns.
func loopStopped(value Value, ctx *ExecutionContext) bool {
	if statementFailed(value, ctx) {
		return true
	}
	flow := ctx.ControlFlow()
	switch flow.Kind() {
	case FlowBreak:
		flow.Clear()
		return true
	case FlowContinue:
		flow.Clear()
		return false
	default:
		return flow.IsActive()
	}
}

// finishRoutine consumes a local Exit before the caller resumes. A cloned
// context shares control flow but keeps its own exception slot. Return nil
// on success so the caller can extract Result, otherwise propagate failure.
func finishRoutine(value Value, body, caller *ExecutionContext) Value {
	if body.ControlFlow().IsExit() {
		body.ControlFlow().Clear()
	}
	if exc := body.Exception(); exc != nil {
		caller.SetException(exc)
		return &runtime.NilValue{}
	}
	if isError(value) {
		return value
	}
	return nil
}
