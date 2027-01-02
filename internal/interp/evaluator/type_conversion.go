// Package evaluator provides type conversion helpers for implicit type conversions.
package evaluator

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	interptypes "github.com/cwbudde/go-dws/internal/interp/types"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// ConversionCallbacks holds the callbacks needed for executing conversion functions.
// These callbacks are provided by the interpreter to handle interpreter-dependent operations.
type ConversionCallbacks struct {
	// ImplicitConversion is used for parameter type conversion during the function call.
	// Can be nil if no parameter conversion is needed.
	ImplicitConversion ImplicitConversionFunc
}

// ExecuteConversionFunction executes a user-defined conversion function with a single argument.
//
// This helper enables the evaluator to execute implicit conversion operators
// that are defined as functions (via the 'implicit operator' syntax).
//
// The conversion function is expected to:
//   - Take a single parameter (the value to convert)
//   - Return the converted value
//
// This method uses ExecuteUserFunction with a minimal callback set since conversion
// functions typically don't need complex features like return type initialization
// (they're simple single-argument functions).
//
// Parameters:
//   - fn: The conversion function declaration (must have exactly 1 parameter)
//   - arg: The value to convert
//   - ctx: The execution context
//   - callbacks: Optional callbacks for interpreter-dependent operations
//
// Returns:
//   - The converted value, or nil if an error occurred
//   - An error if the conversion fails
func (e *Evaluator) ExecuteConversionFunction(
	fn *ast.FunctionDecl,
	arg Value,
	ctx *ExecutionContext,
	callbacks *ConversionCallbacks,
) (Value, error) {
	// Validate that the function has exactly one parameter
	if len(fn.Parameters) != 1 {
		return nil, fmt.Errorf("conversion function '%s' must have exactly 1 parameter, got %d",
			fn.Name.Value, len(fn.Parameters))
	}

	// Validate that the function has a return type (conversions must return a value)
	if fn.ReturnType == nil {
		return nil, fmt.Errorf("conversion function '%s' must have a return type", fn.Name.Value)
	}

	// Prepare arguments as a slice
	args := []Value{arg}

	// Create a minimal callback set for conversion function execution
	// Conversion functions are simple: one parameter in, one value out
	userCallbacks := &UserFunctionCallbacks{
		// DefaultValueGetter returns the default for the return type
		DefaultValueGetter: func(returnType ast.TypeExpression) Value {
			// For conversion functions, we need to create proper instances for record types
			// so that the function body can assign fields to Result
			return e.createZeroValue(returnType, currentNode(ctx), ctx)
		},
	}

	// Copy callbacks from ConversionCallbacks if provided
	if callbacks != nil {
		if callbacks.ImplicitConversion != nil {
			userCallbacks.ImplicitConversion = callbacks.ImplicitConversion
		}
	}

	// Execute the conversion function
	result, err := e.ExecuteUserFunction(fn, args, ctx, userCallbacks, ctx.UnitEnv(fn.Body))
	if err != nil {
		return nil, fmt.Errorf("conversion function '%s' failed: %w", fn.Name.Value, err)
	}

	// Check for exceptions
	if ctx.Exception() != nil {
		return nil, fmt.Errorf("conversion function '%s' raised an exception", fn.Name.Value)
	}

	return result, nil
}

// ExecuteConversionFunctionSimple is a simplified version of ExecuteConversionFunction
// that uses the evaluator's native TryImplicitConversion for parameter conversion.
//
// Parameters:
//   - fn: The conversion function declaration (must have exactly 1 parameter)
//   - arg: The value to convert
//   - ctx: The execution context
//
// Returns:
//   - The converted value, or nil if an error occurred
//   - An error if the conversion fails
func (e *Evaluator) ExecuteConversionFunctionSimple(
	fn *ast.FunctionDecl,
	arg Value,
	ctx *ExecutionContext,
) (Value, error) {
	// Use evaluator's native TryImplicitConversion for parameter conversion if needed
	implicitConversion := func(value Value, targetType ast.TypeExpression) (Value, bool) {
		return e.TryImplicitConversionFromAnnotation(value, targetType, ctx)
	}

	callbacks := &ConversionCallbacks{
		ImplicitConversion: implicitConversion,
	}

	return e.ExecuteConversionFunction(fn, arg, ctx, callbacks)
}

// TryImplicitConversion attempts to apply an implicit conversion from value to targetTypeName.
//
// The conversion logic follows this priority order:
//  1. Direct conversion: Look up a registered implicit conversion from source to target type
//  2. Chained conversion: Find a path of implicit conversions (max 3 steps)
//  3. Built-in conversions: Integer→Float (widening), Enum→Integer (ordinal)
//
// Parameters:
//   - value: The value to convert
//   - targetTypeName: The target type name (as it appears in type annotations)
//   - ctx: The execution context for function calls
//
// Returns:
//   - (convertedValue, true) if conversion was found and applied
//   - (original value, false) if no conversion was needed or available
func (e *Evaluator) TryImplicitConversion(value Value, targetType types.Type, ctx *ExecutionContext) (Value, bool) {
	// JSONVariant is a declared connector representation, even when the source
	// is a Variant with a compatible dynamic type. Materialize it at the same
	// conversion boundary for initializers, parameters and function results.
	if types.IsJSONVariant(targetType) {
		converted := coerceToJSONVariant(value)
		return converted, converted != value
	}

	// Handle nil value
	if value == nil {
		return nil, false
	}

	// A subrange is a scalar. Rebinding the destination preserves copies
	// already read from the source, including by-value parameters.
	target := types.GetUnderlyingType(targetType)
	if bounds, ok := target.(*types.SubrangeType); ok {
		return e.subrangeConversion(value, bounds, ctx), true
	}
	if v, ok := value.(*runtime.SubrangeValue); ok && target == types.INTEGER {
		return &runtime.IntegerValue{Value: int64(v.Value)}, true
	}

	if signature, ok := target.(*types.FunctionPointerType); ok {
		if callback, converted := runtime.CallbackView(signature, value); converted {
			return callback, true
		}
	}
	sourceType := runtime.LanguageType(value)
	if targetType == nil || types.OperatorTypesEqual(sourceType, targetType) {
		return value, false
	}

	// Try direct conversion first (using TypeSystem's ConversionRegistry)
	entry, found := e.typeSystem.Conversions().FindImplicit(sourceType, targetType)
	if found {
		result, ok := e.executeConversionEntry(entry, value, ctx)
		if ok {
			return result, true
		}
		// A raised conversion is final: preserve the exception and do not
		// execute the same converter again through a fallback chain.
		if ctx != nil && ctx.Exception() != nil {
			return value, false
		}
		// If conversion function execution failed, continue to try other methods
	}

	// Try chained conversion if direct conversion not found
	const maxConversionChainDepth = 3
	path := e.typeSystem.Conversions().FindConversionPath(sourceType, targetType, maxConversionChainDepth)
	if len(path) >= 2 {
		result, ok := e.executeConversionChain(path, value, ctx)
		if ok {
			return result, true
		}
		if ctx != nil && ctx.Exception() != nil {
			return value, false
		}
	}

	// Built-in conversions (no registry entry needed)

	// User-defined implicit operators take precedence over ordinary boxing.
	if target == types.VARIANT {
		box := runtime.BoxVariant(value)
		return box, box != value
	}

	// A conversion constructs a view. Only the binding that stores the view
	// obtains a reference, for declarations and value parameters alike.
	if iface, ok := target.(*types.InterfaceType); ok {
		if info := e.typeSystem.LookupInterface(iface.Name); info != nil {
			if box, ok := value.(*runtime.VariantValue); ok {
				return e.variantInterfaceView(box, info, ctx), true
			}
			if view, ok := runtime.InterfaceView(info, value); ok {
				return view, true
			}
		}
	}

	// A compatible static array stored in a dynamic location gets its own
	// element storage and the destination's type metadata. This also handles
	// empty constants at initializer and var-parameter assignment boundaries.
	if source, ok := value.(*runtime.ArrayValue); ok && source.ArrayType != nil && source.ArrayType.IsStatic() {
		if destination, ok := target.(*types.ArrayType); ok && destination.IsDynamic() && types.IsCompatible(sourceType, targetType) {
			converted, ok := source.Copy().(*runtime.ArrayValue)
			if !ok {
				return value, false
			}
			converted.ArrayType = destination
			return converted, true
		}
	}

	// Integer → Float is always allowed in Pascal/Delphi (automatic widening)
	if types.OperatorTypesEqual(sourceType, types.INTEGER) && types.OperatorTypesEqual(targetType, types.FLOAT) {
		if intVal, ok := value.(*runtime.IntegerValue); ok {
			return &runtime.FloatValue{Value: float64(intVal.Value)}, true
		}
	}

	// A Variant bound to a typed scalar takes the destination type before
	// the callee uses it. In particular, String parameters must concatenate
	// even when the caller supplied a boxed number.
	if isVariantOperand(value) {
		if target == types.BigInteger {
			return e.convertBigInteger(value, currentNode(ctx), ctx), true
		}
		inner := unwrapVariant(value)
		switch {
		case types.OperatorTypesEqual(targetType, types.BOOLEAN):
			if b, _ := coerceToBoolean(inner); b != nil {
				return b, true
			}
		case types.OperatorTypesEqual(targetType, types.STRING):
			if text, ok := inner.(*runtime.StringValue); ok {
				return text, true
			}
			if text, _ := coerceToString(inner); text != nil {
				return text, true
			}
		case types.OperatorTypesEqual(targetType, types.INTEGER):
			if n, ok := scalarToInt64(inner); ok {
				return &runtime.IntegerValue{Value: n}, true
			}
		case types.OperatorTypesEqual(targetType, types.FLOAT):
			if f, ok := scalarToFloat64(inner); ok {
				return &runtime.FloatValue{Value: f}, true
			}
		}
	}

	// Enum → Integer implicit conversion
	if enumVal, ok := value.(*runtime.EnumValue); ok && types.OperatorTypesEqual(targetType, types.INTEGER) {
		return &runtime.IntegerValue{Value: enumVal.OrdinalValue}, true
	}

	// JSON node → scalar: a JSON immediate assigned to a typed variable becomes
	// that type, so `var f : Float := jsonNode` really holds a Float (and prints
	// and rounds like one) instead of staying a JSON node.
	if converted, ok := tryJSONScalarConversion(value, targetType); ok {
		return converted, true
	}

	return value, false
}

// tryJSONScalarConversion narrows a (possibly variant-boxed) JSON node to a base
// scalar type. String conversion uses the JSON connector's textual form;
// numeric conversion leaves containers and undefined nodes to the caller.
func tryJSONScalarConversion(value Value, targetType types.Type) (Value, bool) {
	if !isJSONBoxed(value) {
		return value, false
	}
	jv := jsonValueOf(value)
	switch {
	case types.OperatorTypesEqual(targetType, types.STRING):
		return &runtime.StringValue{Value: unwrapVariant(value).String()}, true
	case types.OperatorTypesEqual(targetType, types.BOOLEAN):
		return &runtime.BooleanValue{Value: !jv.IsFalsey()}, true
	case types.OperatorTypesEqual(targetType, types.FLOAT):
		if f, ok := jsonScalarFloat(jv); ok {
			return &runtime.FloatValue{Value: f}, true
		}
	case types.OperatorTypesEqual(targetType, types.INTEGER):
		if i, ok := jsonScalarInteger(jv); ok {
			return &runtime.IntegerValue{Value: i}, true
		}
	}
	return value, false
}

// A boxed value has no static guarantee that it implements the interface.
// Validate it with the same rules as an explicit cast before changing any
// owner. Empty Variants clear the reference but keep the destination type.
func (e *Evaluator) variantInterfaceView(box *runtime.VariantValue, target runtime.IInterfaceInfo, ctx *ExecutionContext) Value {
	if box == nil || box.Value == nil {
		return &runtime.InterfaceInstance{Interface: target}
	}
	switch box.Value.(type) {
	case *runtime.NilValue, *runtime.NullValue, *runtime.UnassignedValue:
		return &runtime.InterfaceInstance{Interface: target}
	}
	node := currentNode(ctx)
	view, err := e.castType(box.Value, target.GetName(), node, ctx)
	if err == nil {
		return view
	}
	if node != nil {
		e.raiseTypeCastException(err.Error(), node, ctx)
	} else if ctx != nil {
		ctx.SetException(e.createException("Exception", err.Error(), nil, ctx))
	}
	return e.nilValue()
}

// subrangeConversion checks before the caller publishes a new binding.
// Report writes at the target, initializers at the declaration.
func (e *Evaluator) subrangeConversion(value Value, bounds *types.SubrangeType, ctx *ExecutionContext) Value {
	var n int64
	var err error
	switch v := value.(type) {
	case *runtime.IntegerValue:
		n = v.Value
	case *runtime.SubrangeValue:
		if v.SubrangeType == bounds {
			return v
		}
		n = int64(v.Value)
	default:
		err = fmt.Errorf("cannot convert %s to subrange type %s", value.Type(), bounds.Name)
	}
	if err == nil {
		var result *runtime.SubrangeValue
		result, err = runtime.NewSubrangeValue(bounds, n)
		if err == nil {
			return result
		}
	}
	node := currentNode(ctx)
	if stmt, ok := node.(*ast.AssignmentStatement); ok {
		node = stmt.Target
	}
	failure := e.newError(node, "%s", err)
	if ctx != nil {
		e.raiseErrorValueAsException(failure, currentRoutineName(ctx), ctx)
	}
	return failure
}

// coerceTypedStorageValue applies declared storage conversions to aggregate slots.
func (e *Evaluator) coerceTypedStorageValue(value Value, targetType types.Type, ctx *ExecutionContext) Value {
	if targetType == nil {
		return value
	}
	target := types.GetUnderlyingType(targetType)
	_, subrangeTarget := target.(*types.SubrangeType)
	_, subrangeSource := value.(*runtime.SubrangeValue)
	rangeConversion := subrangeTarget || subrangeSource && target == types.INTEGER
	arrayConversion := false
	if source, ok := value.(*runtime.ArrayValue); ok && source.ArrayType != nil && source.ArrayType.IsStatic() {
		if destination, ok := target.(*types.ArrayType); ok && destination.IsDynamic() {
			arrayConversion = true
		}
	}
	_, interfaceTarget := target.(*types.InterfaceType)
	if !arrayConversion && !rangeConversion && !interfaceTarget && target != types.FLOAT && target != types.VARIANT &&
		target != types.BigInteger &&
		!isJSONBoxed(value) && !types.IsJSONVariant(targetType) {
		return value
	}
	if converted, ok := e.TryImplicitConversion(value, targetType, ctx); ok {
		return converted
	}
	return value
}

// executeConversionEntry executes a single conversion entry (direct conversion).
//
// This helper looks up the conversion function by its binding name and executes it.
//
// Returns:
//   - (convertedValue, true) if conversion succeeded
//   - (nil, false) if conversion failed
func (e *Evaluator) executeConversionEntry(entry *interptypes.ConversionEntry, value Value, ctx *ExecutionContext) (Value, bool) {
	if entry == nil {
		return nil, false
	}

	// Look up the conversion function using TypeSystem's FunctionRegistry
	overloads := e.typeSystem.LookupFunctions(entry.BindingName)
	if len(overloads) == 0 {
		if builtin, ok := builtins.DefaultRegistry.Lookup(entry.BindingName); ok {
			result := builtin(e.builtinContext(ctx), []Value{value})
			return result, !isErrorValue(result)
		}
		return nil, false
	}
	fn := overloads[0]

	// Execute the conversion function using our existing helper
	result, err := e.ExecuteConversionFunctionSimple(fn, value, ctx)
	if err != nil {
		// Conversion function execution failed
		return nil, false
	}

	// Check if result is an error value
	if isErrorValue(result) {
		return nil, false
	}

	return result, true
}

// executeConversionChain applies a sequence of conversions along a path.
//
// This helper iterates through the conversion path, applying each step sequentially.
// The path is a slice of type names where each adjacent pair represents a conversion.
//
// Example: path = ["integer", "mytype", "float"] means:
//  1. Convert integer → mytype
//  2. Convert mytype → float
//
// Returns:
//   - (convertedValue, true) if all conversions in the chain succeeded
//   - (nil, false) if any conversion in the chain failed
func (e *Evaluator) executeConversionChain(path []types.Type, value Value, ctx *ExecutionContext) (Value, bool) {
	if len(path) < 2 {
		return nil, false
	}

	currentValue := value
	for idx := 0; idx < len(path)-1; idx++ {
		fromType := path[idx]
		toType := path[idx+1]

		// Find the conversion function for this step
		stepEntry, stepFound := e.typeSystem.Conversions().FindImplicit(fromType, toType)
		if !stepFound {
			// Path is broken - this shouldn't happen if findConversionPath worked correctly
			return nil, false
		}

		// Execute this conversion step
		result, ok := e.executeConversionEntry(stepEntry, currentValue, ctx)
		if !ok {
			return nil, false
		}

		currentValue = result
	}

	return currentValue, true
}

// isErrorValue checks if a value is an error value.
// This is a local helper to avoid importing the full interp package.
func isErrorValue(val Value) bool {
	if val == nil {
		return false
	}
	return runtime.KindOf(val) == runtime.KindError
}

// TryImplicitConversionFromAnnotation resolves a declared target before conversion.
func (e *Evaluator) TryImplicitConversionFromAnnotation(value Value, annotation ast.TypeExpression, ctx *ExecutionContext) (Value, bool) {
	target, err := e.ResolveTypeFromAnnotation(annotation, ctx)
	if err != nil {
		return value, false
	}
	return e.TryImplicitConversion(value, target, ctx)
}
