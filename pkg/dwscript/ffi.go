package dwscript

import (
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/cwbudde/go-dws/internal/interp"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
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
// With [WithCapabilities], grant name in [Capabilities.HostCalls] on the
// executing engine. Each name is independent, even when two names refer
// to the same fn. The Go function itself retains the host's authority.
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
//	Objects:
//	- [Object] or a named struct embedding only Object ↔ a script class
//	- Optional leading [CallContext] is supplied by the engine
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
	wrapper, err := wrapFunction(name, fn)
	if err != nil {
		return err
	}
	// Register with the engine's registry
	if e.externalFunctions == nil {
		e.externalFunctions = interp.NewExternalFunctionRegistry()
	}

	return e.externalFunctions.Register(name, wrapper)
}

func wrapFunction(name string, fn any) (*externalFunctionWrapper, error) {
	// Use reflection to analyze the function
	fnValue := reflect.ValueOf(fn)
	if !fnValue.IsValid() || (fnValue.Kind() == reflect.Func && fnValue.IsNil()) {
		return nil, fmt.Errorf("cannot register nil function")
	}
	fnType := fnValue.Type()

	// Validate it's actually a function
	if fnType.Kind() != reflect.Func {
		return nil, fmt.Errorf("expected function, got %s", fnType.Kind())
	}

	// Detect the signature
	sig, err := detectSignature(name, fnType, make(map[reflect.Type]bool), false)
	if err != nil {
		return nil, fmt.Errorf("invalid function signature for %s: %w", name, err)
	}

	// Create a wrapper that handles marshaling
	return &externalFunctionWrapper{
		name:         name,
		goFunc:       fnValue,
		signature:    publicSignature(sig),
		functionType: sig,
	}, nil
}

// validateHostCalls runs before unit initialization or any script effects.
// Unchecked programs have no recorded bindings. Compare DWScript signatures
// so a different receiver or implementation with the same contract is valid.
func (e *Engine) validateHostCalls(calls map[*ast.Identifier]*types.FunctionType) error {
	// Map traversal is unordered. Report the first failing source offset,
	// breaking ties across units without sorting every successful run.
	var first *RuntimeError
	var offset int
	for callee, want := range calls {
		if first != nil && callee.Pos().Offset > offset {
			continue
		}
		if err := e.validateHostCall(callee, want); err != nil && (first == nil || callee.Pos().Offset < offset || err.Message < first.Message) {
			first, offset = err, callee.Pos().Offset
		}
	}
	if first != nil {
		return first
	}
	return nil
}

func (e *Engine) validateHostCall(callee *ast.Identifier, want *types.FunctionType) *RuntimeError {
	name := callee.Value
	if want != nil && want.ExternalName != "" {
		// Historically, declared externals are resolved dynamically at
		// invocation, even in checked scripts. Retain that default.
		if e.access == nil {
			return nil
		}
		name = want.ExternalName
	}
	fn, found := e.externalFunctions.Get(name)
	switch {
	case want == nil && found:
		return &RuntimeError{Message: fmt.Sprintf("host function %q shadows a compiled call", name)}
	case want == nil:
		return nil
	case !found:
		return &RuntimeError{Message: fmt.Sprintf("host function %q is not registered", name)}
	}
	wrapper, ok := fn.Wrapper.(*externalFunctionWrapper)
	if !ok || !matchesHostSignature(want, wrapper.functionType) {
		return &RuntimeError{Message: fmt.Sprintf("host function %q has an incompatible signature", name)}
	}
	if err := e.access.CheckHostCall(fn.Name); err != nil {
		pos := callee.Pos()
		return &RuntimeError{Message: fmt.Sprintf("%s [line: %d, column: %d]", err, pos.Line, pos.Column)}
	}
	return nil
}

// A direct Go call must keep its checked signature. A declared external
// can additionally pass a record by value to a compatible string-keyed
// map. This conversion is one-way, so never use it for var or result types.
func matchesHostSignature(want, actual *types.FunctionType) bool {
	if !slices.Equal(want.VarParams, actual.VarParams) || !slices.Equal(want.LazyParams, actual.LazyParams) {
		return false
	}
	if want.ExternalName == "" {
		return want.Equals(actual)
	}
	if want.IsVariadic || actual.IsVariadic || len(want.Parameters) != len(actual.Parameters) ||
		!want.ReturnType.Equals(actual.ReturnType) {
		return false
	}
	for i, from := range want.Parameters {
		to := actual.Parameters[i]
		if !from.Equals(to) && (actual.VarParams[i] || !hostRecordMatchesMap(from, to)) {
			return false
		}
	}
	return true
}

func hostRecordMatchesMap(from, to types.Type) bool {
	src, record := types.GetUnderlyingType(from).(*types.RecordType)
	dst, hostMap := types.GetUnderlyingType(to).(*types.RecordType)
	if !record || !hostMap || dst.MapElement == nil {
		return false
	}
	return src.FitsMap(dst.MapElement, func(field, element types.Type) bool {
		return types.IsCompatible(field, element) || hostRecordMatchesMap(field, element)
	})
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
	signature    *FunctionSignature
	functionType *types.FunctionType
	goFunc       reflect.Value
	name         string
	unit         bool
}

// Call implements ExternalFunction.Call for calls without script callbacks.
func (w *externalFunctionWrapper) Call(args []interp.Value) (interp.Value, error) {
	return w.CallWithInterpreter(nil, args)
}

// CallWithInterpreter binds callbacks to the calling execution. The wrapper is
// shared by all executions on the engine, so it must not retain the interpreter.
func (w *externalFunctionWrapper) CallWithInterpreter(caller *interp.Interpreter, args []interp.Value) (interp.Value, error) {
	frame := interp.NewHostCall(caller, w.unit)
	defer frame.Close()
	goArgs, varParamRefs, err := w.marshalArguments(frame, args)
	if err != nil {
		return nil, err
	}

	offset := contextOffset(w.goFunc.Type())
	if offset != 0 {
		goArgs[0] = reflect.ValueOf(CallContext{frame})
	}
	// Call the Go function
	var results []reflect.Value
	if w.signature.IsVariadic {
		// Use CallSlice for variadic functions - this unpacks the last argument
		results = w.goFunc.CallSlice(goArgs)
	} else {
		results = w.goFunc.Call(goArgs)
	}

	// A callback can fail to narrow its result after the host has already
	// modified its pointer arguments. Skip writeback if the host propagates
	// that failure, but preserve writeback on ordinary host errors.
	result, callErr := handleReturnValues(caller, results)
	if callErr != nil && slices.Contains(w.signature.VarParams, true) && errors.Is(callErr, interp.ErrIntegerOverflow) {
		return nil, callErr
	}

	// Update var parameters with modified values
	for i, ref := range varParamRefs {
		if ref != nil {
			// This was a var parameter - read the modified value and update the reference
			modifiedVal, err := interp.UnmarshalFromGoPtr(goArgs[i+offset])
			if err != nil {
				return nil, fmt.Errorf("unmarshaling var parameter %d: %w", i, err)
			}
			// Update the DWScript variable through the reference
			if err := ref.Assign(modifiedVal); err != nil {
				return nil, fmt.Errorf("updating var parameter %d: %w", i, err)
			}
		}
	}

	if frame.Propagate(callErr) {
		return interp.NewNilValue(), nil
	}
	return result, callErr
}

// marshalArguments uses the same caller for fixed and variadic callbacks and
// keeps references for writing back var parameters after the host call.
func (w *externalFunctionWrapper) marshalArguments(caller *interp.HostCall, args []interp.Value) ([]reflect.Value, []referenceArg, error) {
	fnType := w.goFunc.Type()
	offset := contextOffset(fnType)
	fixed := fnType.NumIn() - offset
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

		goArg, err := interp.MarshalToGo(arg, fnType.In(i+offset), caller)
		if err != nil {
			return nil, nil, fmt.Errorf("argument %d: %w", i, err)
		}
		goArgs[i+offset] = reflect.ValueOf(goArg)
	}

	if w.signature.IsVariadic {
		extra := args[fixed:]
		sliceType := fnType.In(fixed + offset)
		packed := reflect.MakeSlice(sliceType, len(extra), len(extra))
		for i, arg := range extra {
			goArg, err := interp.MarshalToGo(arg, sliceType.Elem(), caller)
			if err != nil {
				return nil, nil, fmt.Errorf("variadic argument %d: %w", i, err)
			}
			packed.Index(i).Set(reflect.ValueOf(goArg))
		}
		goArgs[fixed+offset] = packed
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

// FunctionType exposes the checked signature without exposing the Go callable.
func (w *externalFunctionWrapper) FunctionType() *types.FunctionType { return w.functionType }

// publicSignature keeps the textual API and unchecked evaluator descriptors
// separate from the richer record and callback types used by the compiler.
func publicSignature(fn *types.FunctionType) *FunctionSignature {
	sig := &FunctionSignature{Name: fn.Name, ReturnType: hostTypeName(fn.ReturnType), ParamTypes: make([]string, len(fn.Parameters)), VarParams: fn.VarParams, IsVariadic: fn.IsVariadic}
	for i, param := range fn.Parameters {
		sig.ParamTypes[i] = hostTypeName(param)
	}
	return sig
}

func hostTypeName(t types.Type) string {
	switch t := t.(type) {
	case *types.RecordType:
		return "record"
	case *types.FunctionPointerType:
		return "function"
	case *types.ArrayType:
		return "array of " + hostTypeName(t.ElementType)
	default:
		return t.String()
	}
}

// detectSignature builds the same typed signature for a host function and
// for a callback. A trailing error is the exception channel in both directions.
func detectSignature(name string, fn reflect.Type, path map[reflect.Type]bool, callback bool) (*types.FunctionType, error) {
	offset := 0
	if !callback {
		offset = contextOffset(fn)
	}
	sig := types.NewFunctionType(make([]types.Type, fn.NumIn()-offset), types.VOID)
	sig.Name = name
	for i := range sig.Parameters {
		param := fn.In(i + offset)
		if class := interp.HostObjectClass(param); class != "" {
			sig.Parameters[i] = types.NewClassType(class, nil)
			continue
		}
		// Only fixed host arguments can be writable. Their contents must
		// also marshal back into the script after the call.
		if !callback && param.Kind() == reflect.Pointer {
			sig.VarParams[i] = true
			sig.ParamNames[i] = fmt.Sprintf("arg%d", i)
			param = param.Elem()
		}
		t, err := goTypeToDWS(param, path, !callback && !sig.VarParams[i])
		if err != nil {
			return nil, fmt.Errorf("parameter %d: %w", i, err)
		}
		sig.Parameters[i] = t
	}
	if fn.IsVariadic() {
		tail, ok := sig.Parameters[len(sig.Parameters)-1].(*types.ArrayType)
		if !ok {
			return nil, fmt.Errorf("variadic parameter must be a slice")
		}
		sig.IsVariadic = true
		sig.VariadicType = tail.ElementType
	}
	result, err := hostResultType(fn, path, callback)
	if err != nil {
		return nil, err
	}
	sig.ReturnType = result
	return sig, nil
}

func hostResultType(fn reflect.Type, path map[reflect.Type]bool, callback bool) (types.Type, error) {
	n := fn.NumOut()
	if n > 2 {
		return nil, fmt.Errorf("functions can return at most 2 values (result, error)")
	}
	if n > 0 && fn.Out(n-1).Implements(reflect.TypeFor[error]()) {
		if callback && !reflect.TypeFor[error]().AssignableTo(fn.Out(n-1)) {
			return nil, fmt.Errorf("callback error result must accept error, got %s", fn.Out(n-1))
		}
		n--
	}
	if n == 2 {
		return nil, fmt.Errorf("second return value must be error type")
	}
	if n == 1 {
		if class := interp.HostObjectClass(fn.Out(0)); class != "" {
			return types.NewClassType(class, nil), nil
		}
		t, err := goTypeToDWS(fn.Out(0), path, callback)
		if err != nil {
			return nil, fmt.Errorf("return type: %w", err)
		}
		return t, nil
	}
	return types.VOID, nil
}

// goTypeToDWS validates each nested type in its direction of travel.
// Only script-to-Go conversions can construct Go callbacks.
func goTypeToDWS(t reflect.Type, path map[reflect.Type]bool, toGo bool) (types.Type, error) {
	// A named callback or container may refer back to itself.
	if path[t] {
		return nil, fmt.Errorf("unsupported recursive Go type: %s", t)
	}
	path[t] = true
	defer delete(path, t)
	if scalar := interp.GoScalarType(t.Kind()); scalar != nil {
		return scalar, nil
	}
	switch t.Kind() {
	case reflect.Slice:
		elem, err := goTypeToDWS(t.Elem(), path, toGo)
		if err != nil {
			return nil, fmt.Errorf("slice element: %w", err)
		}
		return types.NewDynamicArrayType(elem), nil
	case reflect.Map:
		if t.Key().Kind() != reflect.String {
			return nil, fmt.Errorf("only map[string]T is supported, got %s", t)
		}
		if t.Elem().Kind() == reflect.Interface && t.Elem().NumMethod() == 0 {
			return &types.RecordType{MapElement: types.VARIANT}, nil
		}
		elem, err := goTypeToDWS(t.Elem(), path, toGo)
		if err != nil {
			return nil, fmt.Errorf("map element: %w", err)
		}
		return &types.RecordType{MapElement: elem}, nil
	case reflect.Func:
		if !toGo {
			return nil, fmt.Errorf("unsupported Go type: %s", t)
		}
		sig, err := detectSignature("", t, path, true)
		if err != nil {
			return nil, fmt.Errorf("callback: %w", err)
		}
		return types.FunctionPointerFromFunctionType(sig), nil
	default:
		return nil, fmt.Errorf("unsupported Go type: %s", t)
	}
}

// handleReturnValues processes the results from a Go function call and converts to DWScript values.
func handleReturnValues(caller *interp.Interpreter, results []reflect.Value) (interp.Value, error) {
	if len(results) == 0 {
		// No return value -> Void
		return interp.NewNilValue(), nil
	}

	if len(results) == 1 {
		// Check if it's an error
		if results[0].Type().Implements(reflect.TypeFor[error]()) {
			if isNilHostError(results[0]) {
				return interp.NewNilValue(), nil
			}
			return nil, results[0].Interface().(error)
		}
		// Single non-error return value
		return caller.MarshalHostValue(results[0])
	}

	// Two return values: (result, error)
	if len(results) == 2 {
		// Check error first
		if !isNilHostError(results[1]) {
			return nil, results[1].Interface().(error)
		}
		// Return the result value
		return caller.MarshalHostValue(results[0])
	}

	return nil, fmt.Errorf("unexpected number of return values: %d", len(results))
}

// isNilHostError checks the declared return value before converting it to error.
// A nil pointer is a success, but an interface holding that pointer is non-nil.
func isNilHostError(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}
