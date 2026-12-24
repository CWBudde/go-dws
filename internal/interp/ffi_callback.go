package interp

import (
	"fmt"
	"reflect"
)

// callDWScriptFunction invokes a DWScript function from Go context.
//
// The function:
//  1. Marshals Go arguments to DWScript values
//  2. Calls the DWScript function using existing infrastructure
//  3. Handles exceptions and converts them to Go errors
//  4. Marshals the return value back to Go
//
// This enables Go functions to accept DWScript function pointers as parameters
// and call them back, supporting patterns like:
//
//	engine.RegisterFunction("ForEach", func(items []int64, callback func(int64)) {
//	    for _, item := range items {
//	        callback(item)
//	    }
//	})
//
// DWScript code:
//
//	ForEach([1, 2, 3], lambda(x: Integer) begin PrintLn(IntToStr(x)); end);
func (i *Interpreter) callDWScriptFunction(
	funcPtr *FunctionPointerValue,
	goArgs []reflect.Value,
	resultType reflect.Type,
) (any, error) {
	// 1. Marshal Go arguments to DWScript values
	dwsArgs := make([]Value, len(goArgs))
	for idx, arg := range goArgs {
		val, err := MarshalToDWS(arg.Interface())
		if err != nil {
			return nil, fmt.Errorf("callback argument %d: %w", idx, err)
		}
		dwsArgs[idx] = val
	}

	// 2. Save current interpreter state for re-entrancy
	// When Go calls back into DWScript, we need to preserve the current node
	// so that error messages show the correct location
	savedNode := i.ctx.CurrentNode()
	defer func() { i.ctx.SetCurrentNode(savedNode) }()

	// 3. Execute every callable through the evaluator, including builtin pointers.
	result := i.EvalFunctionPointer(funcPtr, dwsArgs)

	// 4. Check for exceptions
	// If the DWScript callback raised an exception, convert it to a Go error
	if exc := i.exceptionValue(); exc != nil {
		exceptionMsg := exc.Message
		// Use Metadata instead of ClassInfo (which is now any)
		exceptionClass := "Exception"
		if exc.Metadata != nil {
			exceptionClass = exc.Metadata.Name
		}

		// Clear exception for Go context
		// The exception has been converted to an error and will be returned
		i.clearException()

		// Convert to Go error
		return nil, fmt.Errorf("DWScript callback exception [%s]: %s", exceptionClass, exceptionMsg)
	}

	if isError(result) {
		return nil, fmt.Errorf("DWScript callback: %s", result.String())
	}
	if resultType == nil {
		return nil, nil
	}
	value, err := MarshalToGo(result, resultType, i)
	if err != nil {
		return nil, fmt.Errorf("callback result: %w", err)
	}
	return value, nil
}

// callDWScriptFunctionSafe is a wrapper around callDWScriptFunction with panic recovery.
//
// If the DWScript callback panics (e.g., nil pointer dereference in interpreter code),
// we catch it and convert to a Go error rather than crashing the Go program.
func (i *Interpreter) callDWScriptFunctionSafe(
	funcPtr *FunctionPointerValue,
	goArgs []reflect.Value,
	resultType reflect.Type,
) (result any, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic in DWScript callback: %v", r)
		}
	}()

	return i.callDWScriptFunction(funcPtr, goArgs, resultType)
}

// createGoFunctionWrapper binds callback arguments and results to the declared
// Go signature, with a trailing error for callbacks that can report failures.
func createGoFunctionWrapper(funcPtr *FunctionPointerValue, targetType reflect.Type, interp *Interpreter) any {
	n := targetType.NumOut()
	hasError := n > 0 && targetType.Out(n-1).Implements(reflect.TypeFor[error]())
	var resultType reflect.Type
	if n == 2 || (n == 1 && !hasError) {
		resultType = targetType.Out(0)
	}
	return reflect.MakeFunc(targetType, func(args []reflect.Value) []reflect.Value {
		result, err := interp.callDWScriptFunctionSafe(funcPtr, args, resultType)
		if err != nil && !hasError {
			panic(fmt.Sprintf("callback error: %v", err))
		}
		results := make([]reflect.Value, n)
		for i := range results {
			results[i] = reflect.Zero(targetType.Out(i))
		}
		if err != nil {
			results[n-1] = reflect.ValueOf(err)
		} else if resultType != nil {
			results[0] = reflect.ValueOf(result)
		}
		return results
	}).Interface()
}
