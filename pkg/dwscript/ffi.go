package dwscript

import (
	"fmt"
	"reflect"

	"github.com/cwbudde/go-dws/internal/interp"
)

// FunctionSignature describes the type signature of an external function.
// It specifies the parameter types and return type for validation and marshaling.
type FunctionSignature struct {
	Name       string
	ReturnType string
	ParamTypes []string
	VarParams  []bool
	IsVariadic bool
}

// String returns a human-readable representation of the signature.
func (sig *FunctionSignature) String() string {
	if len(sig.ParamTypes) == 0 {
		return fmt.Sprintf("%s(): %s", sig.Name, sig.ReturnType)
	}

	// Format params, marking last param as variadic if applicable
	paramsStr := fmt.Sprintf("%v", sig.ParamTypes)
	if sig.IsVariadic && len(sig.ParamTypes) > 0 {
		// Show the last param as "...Type" instead of "array of Type"
		lastParam := sig.ParamTypes[len(sig.ParamTypes)-1]
		modifiedParams := make([]string, len(sig.ParamTypes))
		copy(modifiedParams, sig.ParamTypes)
		modifiedParams[len(modifiedParams)-1] = "..." + lastParam
		paramsStr = fmt.Sprintf("%v", modifiedParams)
	}

	return fmt.Sprintf("%s(%s): %s", sig.Name, paramsStr, sig.ReturnType)
}

// ExternalFunction represents a Go function that can be called from DWScript.
// Implementations wrap Go functions with appropriate marshaling and error handling.
type ExternalFunction interface {
	// Call invokes the function with DWScript values and returns a DWScript value.
	Call(args []interp.Value) (interp.Value, error)

	// Signature returns the function's type signature for validation.
	Signature() *FunctionSignature
}

type referenceArg interface {
	interp.Value
	Dereference() (interp.Value, error)
	Assign(interp.Value) error
}

// RegisterFunction registers a Go function to be callable from DWScript.
// The function's signature is automatically detected via reflection.
// Register before concurrent engine use. Executions may call fn concurrently.
// Invoke script callbacks synchronously on the calling goroutine before fn
// returns. Each callback re-enters the execution that supplied it.
//
// Calling Convention:
// Go functions are called with type-safe marshaling. Arguments are automatically
// converted from DWScript values to the appropriate Go types based on the
// function signature. This is safer and more idiomatic than using []any.
//
// The wrapper:
//  1. Validates argument count at call time
//  2. Marshals each DWScript Value to the expected Go type
//  3. Calls the Go function with native types
//  4. Marshals the return value(s) back to DWScript Values
//  5. Converts errors to EHost exceptions automatically
//
// Type Mapping (Go ↔ DWScript):
//
//	Primitives:
//	- int, int32, int64, int16, int8 ↔ Integer
//	- float64, float32 ↔ Float
//	- string ↔ String
//	- bool ↔ Boolean
//
//	Collections:
//	- []T ↔ array of T (dynamic arrays, also supports variadic-like behavior)
//	- map[string]T ↔ record-like structure (associative array)
//
//	Error Handling:
//	- error ↔ EHost exception (Go errors are raised as DWScript exceptions)
//	- Go panics are also caught and converted to EHost exceptions
//
// Function Signatures:
//   - func(params...) T              - returns value
//   - func(params...) (T, error)     - returns value, error becomes exception
//   - func(params...) error          - procedure with error handling
//   - func(params...)                - void procedure
//   - func(params, ...T)             - variadic function (Go's ...T syntax supported)
//
// Example:
//
//	engine.RegisterFunction("Add", func(a, b int64) int64 {
//	    return a + b
//	})
//
//	engine.RegisterFunction("GetScores", func() []int64 {
//	    return []int64{95, 87, 92}
//	})
//
// DWScript code can then call:
//
//	var sum := Add(40, 2);
//	var scores := GetScores();
func (e *Engine) RegisterFunction(name string, fn any) error {
	if fn == nil {
		return fmt.Errorf("cannot register nil function")
	}

	// Use reflection to analyze the function
	fnValue := reflect.ValueOf(fn)
	fnType := fnValue.Type()

	// Validate it's actually a function
	if fnType.Kind() != reflect.Func {
		return fmt.Errorf("expected function, got %s", fnType.Kind())
	}

	// Detect the signature
	sig, err := detectSignature(name, fnType)
	if err != nil {
		return fmt.Errorf("invalid function signature for %s: %w", name, err)
	}

	// Create a wrapper that handles marshaling
	wrapper := &externalFunctionWrapper{
		name:      name,
		goFunc:    fnValue,
		signature: sig,
	}

	// Register with the engine's registry
	if e.externalFunctions == nil {
		e.externalFunctions = interp.NewExternalFunctionRegistry()
	}

	return e.externalFunctions.Register(name, wrapper)
}

// RegisterMethod registers a Go method from a struct to be callable from DWScript.
// This is a convenience wrapper that makes method registration more explicit than
// using method values directly with RegisterFunction.
//
// The method is looked up by name on the receiver's type, validated, and then
// registered using the existing RegisterFunction infrastructure. The receiver
// is automatically bound to the method (captured in a closure), so when DWScript
// calls the function, it operates on the original receiver instance.
// The concurrency and callback rules of [Engine.RegisterFunction] apply.
// Synchronize access to mutable state on a shared receiver.
//
// Parameters:
//   - name: The name to register the function under in DWScript
//   - receiver: The instance (struct or pointer to struct) that has the method
//   - methodName: The name of the method to register (must be exported)
//
// Example:
//
//	type Calculator struct {
//	    result int64
//	}
//
//	func (c *Calculator) Add(x int64) {
//	    c.result += x
//	}
//
//	func (c *Calculator) GetResult() int64 {
//	    return c.result
//	}
//
//	calc := &Calculator{}
//	engine.RegisterMethod("Add", calc, "Add")
//	engine.RegisterMethod("GetResult", calc, "GetResult")
//
// DWScript code can then call:
//
//	Add(42);
//	var result := GetResult();  // Returns 42
//
// Receiver Types:
//   - Pointer receivers (*T): Can modify the receiver's state (most common)
//   - Value receivers (T): Operate on a copy; modifications are not visible
//
// Alternative Approach:
// You can also use method values directly with RegisterFunction:
//
//	calc := &Calculator{}
//	engine.RegisterFunction("Add", calc.Add)           // Method value
//	engine.RegisterFunction("GetResult", calc.GetResult)
//
// Both approaches work identically; use whichever is clearer for your use case.
func (e *Engine) RegisterMethod(name string, receiver any, methodName string) error {
	if receiver == nil {
		return fmt.Errorf("cannot register method on nil receiver")
	}
	if methodName == "" {
		return fmt.Errorf("method name cannot be empty")
	}

	// Get receiver value and type
	recvValue := reflect.ValueOf(receiver)
	recvType := recvValue.Type()

	// Look up method by name
	method, ok := recvType.MethodByName(methodName)
	if !ok {
		return fmt.Errorf("method %s not found on type %s", methodName, recvType)
	}

	// Get the method as a function value (with receiver bound)
	// This creates a closure that captures the receiver
	methodValue := recvValue.Method(method.Index)

	// Use existing RegisterFunction with the bound method
	// The method value appears as a regular function in reflection,
	// but the receiver is captured in the closure
	return e.RegisterFunction(name, methodValue.Interface())
}

// externalFunctionWrapper wraps a Go function with marshaling logic.
type externalFunctionWrapper struct {
	signature *FunctionSignature
	goFunc    reflect.Value
	name      string
}

// Call implements ExternalFunction.Call for calls without script callbacks.
func (w *externalFunctionWrapper) Call(args []interp.Value) (interp.Value, error) {
	return w.CallWithInterpreter(nil, args)
}

// CallWithInterpreter binds callbacks to the calling execution. The wrapper is
// shared by all executions on the engine, so it must not retain the interpreter.
func (w *externalFunctionWrapper) CallWithInterpreter(caller *interp.Interpreter, args []interp.Value) (interp.Value, error) {
	goArgs, varParamRefs, err := w.marshalArguments(caller, args)
	if err != nil {
		return nil, err
	}

	// Call the Go function
	var results []reflect.Value
	if w.signature.IsVariadic {
		// Use CallSlice for variadic functions - this unpacks the last argument
		results = w.goFunc.CallSlice(goArgs)
	} else {
		results = w.goFunc.Call(goArgs)
	}

	// Update var parameters with modified values
	for i, ref := range varParamRefs {
		if ref != nil {
			// This was a var parameter - read the modified value and update the reference
			modifiedVal, err := interp.UnmarshalFromGoPtr(goArgs[i])
			if err != nil {
				return nil, fmt.Errorf("unmarshaling var parameter %d: %w", i, err)
			}
			// Update the DWScript variable through the reference
			if err := ref.Assign(modifiedVal); err != nil {
				return nil, fmt.Errorf("updating var parameter %d: %w", i, err)
			}
		}
	}

	// Handle return values
	return handleReturnValues(results)
}

// marshalArguments uses the same caller for fixed and variadic callbacks and
// keeps references for writing back var parameters after the host call.
func (w *externalFunctionWrapper) marshalArguments(caller *interp.Interpreter, args []interp.Value) ([]reflect.Value, []referenceArg, error) {
	fnType := w.goFunc.Type()
	fixed := fnType.NumIn()
	if w.signature.IsVariadic {
		fixed--
		if len(args) < fixed {
			return nil, nil, fmt.Errorf("function %s expects at least %d arguments, got %d",
				w.name, fixed, len(args))
		}
	} else if len(args) != fixed {
		return nil, nil, fmt.Errorf("function %s expects %d arguments, got %d",
			w.name, fixed, len(args))
	}

	goArgs := make([]reflect.Value, fnType.NumIn())
	varParamRefs := make([]referenceArg, fixed)
	for i, arg := range args[:fixed] {
		if i < len(w.signature.VarParams) && w.signature.VarParams[i] {
			ref, ok := arg.(referenceArg)
			if !ok {
				return nil, nil, fmt.Errorf("var parameter %d must be a reference, got %T", i, arg)
			}
			varParamRefs[i] = ref
			actual, err := ref.Dereference()
			if err != nil {
				return nil, nil, fmt.Errorf("var parameter %d: %w", i, err)
			}
			arg = actual
		}

		goArg, err := interp.MarshalToGo(arg, fnType.In(i), caller)
		if err != nil {
			return nil, nil, fmt.Errorf("argument %d: %w", i, err)
		}
		goArgs[i] = reflect.ValueOf(goArg)
	}

	if w.signature.IsVariadic {
		extra := args[fixed:]
		sliceType := fnType.In(fixed)
		packed := reflect.MakeSlice(sliceType, len(extra), len(extra))
		for i, arg := range extra {
			goArg, err := interp.MarshalToGo(arg, sliceType.Elem(), caller)
			if err != nil {
				return nil, nil, fmt.Errorf("variadic argument %d: %w", i, err)
			}
			packed.Index(i).Set(reflect.ValueOf(goArg))
		}
		goArgs[fixed] = packed
	}

	return goArgs, varParamRefs, nil
}

// Signature implements ExternalFunction.Signature
func (w *externalFunctionWrapper) Signature() *FunctionSignature {
	return w.signature
}

// GetVarParams implements ExternalFunctionWrapper.GetVarParams
// Returns which parameters are by-reference (pointers in Go).
func (w *externalFunctionWrapper) GetVarParams() []bool {
	return w.signature.VarParams
}

// GetParamTypes implements ExternalFunctionWrapper.GetParamTypes
// Returns the parameter type names for type inference during argument evaluation.
func (w *externalFunctionWrapper) GetParamTypes() []string {
	return w.signature.ParamTypes
}

// detectSignature analyzes a Go function's type and creates a FunctionSignature.
func detectSignature(name string, fnType reflect.Type) (*FunctionSignature, error) {
	sig := &FunctionSignature{
		Name:       name,
		ParamTypes: make([]string, 0, fnType.NumIn()),
		ReturnType: "Void",
		IsVariadic: fnType.IsVariadic(),
		VarParams:  make([]bool, 0, fnType.NumIn()),
	}

	// Analyze parameters
	for i := 0; i < fnType.NumIn(); i++ {
		paramType := fnType.In(i)

		// Check if this parameter is a pointer (var parameter)
		isVarParam := paramType.Kind() == reflect.Pointer
		sig.VarParams = append(sig.VarParams, isVarParam)

		dwsType, err := goTypeToDWS(paramType)
		if err != nil {
			return nil, fmt.Errorf("parameter %d: %w", i, err)
		}
		sig.ParamTypes = append(sig.ParamTypes, dwsType)
	}

	// Analyze return type(s)
	numOut := fnType.NumOut()
	if numOut > 2 {
		return nil, fmt.Errorf("functions can return at most 2 values (result, error)")
	}

	if numOut >= 1 {
		// Check if last return is error
		lastType := fnType.Out(numOut - 1)
		isError := lastType.Implements(reflect.TypeOf((*error)(nil)).Elem())

		switch numOut {
		case 1:
			if isError {
				// func() error -> Void (error raised as exception)
				sig.ReturnType = "Void"
			} else {
				// func() T -> T
				dwsType, err := goTypeToDWS(lastType)
				if err != nil {
					return nil, fmt.Errorf("return type: %w", err)
				}
				sig.ReturnType = dwsType
			}
		case 2:
			if !isError {
				return nil, fmt.Errorf("second return value must be error type")
			}
			// func() (T, error) -> T
			dwsType, err := goTypeToDWS(fnType.Out(0))
			if err != nil {
				return nil, fmt.Errorf("return type: %w", err)
			}
			sig.ReturnType = dwsType
		}
	}

	return sig, nil
}

// goTypeToDWS maps Go types to DWScript type names.
func goTypeToDWS(goType reflect.Type) (string, error) {
	switch goType.Kind() {
	case reflect.Int, reflect.Int64, reflect.Int32, reflect.Int16, reflect.Int8:
		return "Integer", nil
	case reflect.Float64, reflect.Float32:
		return "Float", nil
	case reflect.String:
		return "String", nil
	case reflect.Bool:
		return "Boolean", nil
	case reflect.Slice:
		// []T -> "array of T"
		elemType, err := goTypeToDWS(goType.Elem())
		if err != nil {
			return "", fmt.Errorf("slice element: %w", err)
		}
		return "array of " + elemType, nil
	case reflect.Map:
		// map[string]T -> "record" (associative array)
		if goType.Key().Kind() != reflect.String {
			return "", fmt.Errorf("only map[string]T is supported, got %s", goType)
		}
		// Could include value type info, but "record" is generic enough
		return "record", nil
	case reflect.Pointer:
		// *T -> var T (by-reference parameter)
		// Pointers indicate var parameters that can be modified by the Go function
		elemType, err := goTypeToDWS(goType.Elem())
		if err != nil {
			return "", fmt.Errorf("pointer element: %w", err)
		}
		return elemType, nil // Return the pointed-to type
	case reflect.Func:
		// For callbacks, we just return "function" as the type descriptor
		// The actual marshaling will handle signature matching at runtime
		return "function", nil
	default:
		return "", fmt.Errorf("unsupported Go type: %s", goType)
	}
}

// handleReturnValues processes the results from a Go function call and converts to DWScript values.
func handleReturnValues(results []reflect.Value) (interp.Value, error) {
	if len(results) == 0 {
		// No return value -> Void
		return interp.NewNilValue(), nil
	}

	if len(results) == 1 {
		// Check if it's an error
		if results[0].Type().Implements(reflect.TypeOf((*error)(nil)).Elem()) {
			if results[0].IsNil() {
				return interp.NewNilValue(), nil
			}
			return nil, results[0].Interface().(error)
		}
		// Single non-error return value
		return interp.MarshalToDWS(results[0].Interface())
	}

	// Two return values: (result, error)
	if len(results) == 2 {
		// Check error first
		if !results[1].IsNil() {
			return nil, results[1].Interface().(error)
		}
		// Return the result value
		return interp.MarshalToDWS(results[0].Interface())
	}

	return nil, fmt.Errorf("unexpected number of return values: %d", len(results))
}
