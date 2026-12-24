package evaluator

import (
	"errors"
	"fmt"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// externalSymbolMessage is what DWScript raises when script code calls a routine
// declared `external` with no host implementation bound to it. The sentence ends
// in "from" because the call site follows it as the usual
// "[line: L, column: C]" anchor (SimpleScripts/external).
func externalSymbolMessage(name string) string {
	return fmt.Sprintf("Unhandled call to external symbol %q from", name)
}

// evaluateDefaultsInEnv evaluates only omitted arguments in the declaring
// scope. Supplied arguments have already been evaluated in the caller.
func (e *Evaluator) evaluateDefaultsInEnv(env *runtime.Environment, method *ast.FunctionDecl, args []Value, ctx *ExecutionContext) ([]Value, error) {
	if len(args) < len(method.Parameters) && env != nil {
		callerEnv := ctx.Env()
		ctx.SetEnv(env)
		defer ctx.SetEnv(callerEnv)
	}
	return e.EvaluateDefaultParameters(method, args, ctx)
}

// EvaluateDefaultParameters fills in missing optional arguments with default values.
// The active environment supplies names used in the default expressions.
// Returns error if argument count is invalid or evaluation fails.
func (e *Evaluator) EvaluateDefaultParameters(
	fn *ast.FunctionDecl,
	args []Value,
	ctx *ExecutionContext,
) ([]Value, error) {
	// Calculate required parameter count (parameters without defaults)
	requiredParams := 0
	for _, param := range fn.Parameters {
		if param.DefaultValue == nil {
			requiredParams++
		}
	}

	// Check argument count is within valid range
	if len(args) < requiredParams {
		return nil, fmt.Errorf("wrong number of arguments: expected at least %d, got %d",
			requiredParams, len(args))
	}
	if len(args) > len(fn.Parameters) {
		return nil, fmt.Errorf("wrong number of arguments: expected at most %d, got %d",
			len(fn.Parameters), len(args))
	}

	// If all arguments provided, return as-is
	if len(args) == len(fn.Parameters) {
		return args, nil
	}

	// Fill in missing optional arguments with default values
	result := make([]Value, len(fn.Parameters))
	copy(result, args)

	for idx := len(args); idx < len(fn.Parameters); idx++ {
		param := fn.Parameters[idx]
		if param.DefaultValue == nil {
			// This should never happen due to requiredParams check above
			return nil, fmt.Errorf("internal error: missing required parameter at index %d", idx)
		}

		defaultVal := e.Eval(param.DefaultValue, ctx)
		if isError(defaultVal) {
			return nil, fmt.Errorf("error evaluating default for parameter '%s': %v",
				param.Name.Value, defaultVal)
		}
		result[idx] = defaultVal
	}

	return result, nil
}

// ImplicitConversionFunc is a callback type for implicit type conversion.
type ImplicitConversionFunc func(value Value, targetType ast.TypeExpression) (Value, bool)

// BindFunctionParameters binds function parameters to arguments with implicit conversion.
// Var (ByRef) parameters skip conversion to preserve ReferenceValue.
func (e *Evaluator) BindFunctionParameters(
	fn *ast.FunctionDecl,
	args []Value,
	ctx *ExecutionContext,
	converter ImplicitConversionFunc,
) error {
	env := ctx.Env()

	for idx, param := range fn.Parameters {
		arg := args[idx]

		// For var parameters, arg should already be a ReferenceValue
		// Don't apply implicit conversion to references - they need to stay as references
		if !param.ByRef {
			// Apply implicit conversion if parameter has a type and converter is provided
			if param.Type != nil && converter != nil {
				paramTypeName := param.Type
				if converted, ok := converter(arg, paramTypeName); ok {
					arg = converted
				}
			}
			if !param.IsConst {
				arg = runtime.CopyValue(arg)
			}
		}

		// Store the argument in the function's environment
		// For var parameters, this will be a ReferenceValue
		// For regular parameters, this will be the actual value (possibly converted)
		arg = e.retainValueForBinding(arg, ctx)
		env.Define(param.Name.Value, arg)
	}

	return nil
}

// DefaultValueFunc is a callback type for getting the default value for a return type.
type DefaultValueFunc func(returnType ast.TypeExpression) Value

// FunctionNameAliasFunc is a callback type for creating the function name alias.
// In DWScript, assigning to either Result or the function name sets the return value.
type FunctionNameAliasFunc func(funcName string, funcEnv *runtime.Environment) Value

// InitializeResultVariable initializes the Result variable for functions (not procedures).
// Creates function name alias to point to Result.
func (e *Evaluator) InitializeResultVariable(
	fn *ast.FunctionDecl,
	ctx *ExecutionContext,
	defaultValueGetter DefaultValueFunc,
	aliasCreator FunctionNameAliasFunc,
) error {
	// Procedures (no return type) don't have a Result variable
	if fn.ReturnType == nil {
		return nil
	}

	env := ctx.Env()

	// Get the default value for the return type
	var resultValue Value
	if defaultValueGetter != nil {
		resultValue = defaultValueGetter(fn.ReturnType)
	} else {
		// Default to NilValue if no callback provided
		resultValue = &runtime.NilValue{}
	}

	// Define Result in the function's environment
	env.Define("Result", resultValue)

	// Create function name alias if callback provided
	// In DWScript, assigning to either Result or the function name sets the return value
	if aliasCreator != nil {
		aliasValue := aliasCreator(fn.Name.Value, env)
		env.Define(fn.Name.Value, aliasValue)
	}

	return nil
}

// CleanupInterfaceReferencesFunc is a callback type for cleaning up interface references.
type CleanupInterfaceReferencesFunc func(env *runtime.Environment)

// TryImplicitConversionReturnFunc is a callback type for implicit return type conversion.
type TryImplicitConversionReturnFunc func(returnValue Value, expectedReturnType ast.TypeExpression) (Value, bool)

// IncrementInterfaceRefCountFunc is a callback type for incrementing interface reference counts.
type IncrementInterfaceRefCountFunc func(returnValue Value)

// UserFunctionCallbacks holds all callback functions needed for user function execution.
type UserFunctionCallbacks struct {
	ImplicitConversion   ImplicitConversionFunc
	DefaultValueGetter   DefaultValueFunc
	FunctionNameAlias    FunctionNameAliasFunc
	ReturnValueConverter TryImplicitConversionReturnFunc
	InterfaceRefCounter  IncrementInterfaceRefCountFunc
	InterfaceCleanup     CleanupInterfaceReferencesFunc
}

func (e *Evaluator) defaultUserFunctionCallbacks(ctx *ExecutionContext) *UserFunctionCallbacks {
	return &UserFunctionCallbacks{
		ImplicitConversion: func(value Value, targetType ast.TypeExpression) (Value, bool) {
			target, err := e.ResolveTypeFromAnnotation(targetType, ctx)
			if err != nil {
				return value, false
			}
			converted, ok := e.TryImplicitConversion(value, target, ctx)
			// A Variant parameter holds a boxed value, as a Variant variable
			// does, so a later store into a typed location can tell it apart
			// from a statically typed value and convert it.
			if types.GetUnderlyingType(target).TypeKind() == "VARIANT" {
				if _, boxed := converted.(runtime.VariantWrapper); !boxed && converted != nil {
					return runtime.BoxVariant(converted), true
				}
			}
			return converted, ok
		},
		DefaultValueGetter: func(returnType ast.TypeExpression) Value {
			return e.createZeroValue(returnType, currentNode(ctx), ctx)
		},
		FunctionNameAlias: func(funcName string, funcEnv *runtime.Environment) Value {
			getter := func() (Value, error) {
				val, ok := funcEnv.Get("Result")
				if !ok {
					return &runtime.NilValue{}, fmt.Errorf("Result variable not found")
				}
				return val.(Value), nil
			}
			setter := func(val Value) error {
				return funcEnv.Set("Result", val)
			}
			return runtime.NewReferenceValue("Result", getter, setter)
		},
		ReturnValueConverter: func(returnValue Value, expectedReturnType ast.TypeExpression) (Value, bool) {
			return e.TryImplicitConversionFromAnnotation(returnValue, expectedReturnType, ctx)
		},
		InterfaceRefCounter: func(returnValue Value) {
			if intfInst, ok := returnValue.(*runtime.InterfaceInstance); ok && intfInst.Object != nil && e.engineState.RefCountManager != nil {
				e.engineState.RefCountManager.IncrementRef(intfInst.Object)
			}
		},
		InterfaceCleanup: func(env *runtime.Environment) {
			e.cleanupInterfaceReferences(env)
		},
	}
}

func (e *Evaluator) raiseRecursionExceeded(ctx *ExecutionContext) Value {
	message := fmt.Sprintf("Maximal recursion exceeded (%d)", e.MaxRecursionDepth())
	exc := e.createException("EScriptStackOverflow", message, nil, ctx)
	ctx.SetException(exc)
	return &runtime.NilValue{}
}

func (e *Evaluator) ExecuteUserFunctionDirect(fn *ast.FunctionDecl, args []Value, ctx *ExecutionContext) Value {
	return e.callWithParent(fn, args, ctx, ctx.UnitEnv(fn.Body))
}

// callWithParent keeps argument evaluation in the caller and supplies the
// lexical parent explicitly. Inline methods can lack a ClassName, so only
// the dispatch site knows when the receiver scope is already installed.
func (e *Evaluator) callWithParent(fn *ast.FunctionDecl, args []Value, ctx *ExecutionContext, parent *runtime.Environment) Value {
	result, err := e.ExecuteUserFunction(fn, args, ctx, e.defaultUserFunctionCallbacks(ctx), parent)
	if err != nil {
		if err.Error() == "maximum recursion depth exceeded" {
			return e.raiseRecursionExceeded(ctx)
		}
		return e.newError(currentNode(ctx), "%s", err.Error())
	}
	return result
}

// ExecuteUserFunction executes a user-defined function with all necessary setup and cleanup.
// Handles parameter binding, result initialization, preconditions, body execution,
// postconditions, and cleanup via callbacks. The parent supplies lexical bindings
// while the caller's context remains available for argument evaluation.
func (e *Evaluator) ExecuteUserFunction(
	fn *ast.FunctionDecl,
	args []Value,
	ctx *ExecutionContext,
	callbacks *UserFunctionCallbacks,
	parent *runtime.Environment,
) (Value, error) {
	// Validate argument count
	requiredParams := 0
	for _, param := range fn.Parameters {
		if param.DefaultValue == nil {
			requiredParams++
		}
	}
	if len(args) < requiredParams {
		return nil, fmt.Errorf("wrong number of arguments: expected at least %d, got %d",
			requiredParams, len(args))
	}
	if len(args) > len(fn.Parameters) {
		return nil, fmt.Errorf("wrong number of arguments: expected at most %d, got %d",
			len(fn.Parameters), len(args))
	}

	// Fill in missing optional arguments with default values
	// Note: Defaults may already be filled by evaluator.EvaluateDefaultParameters
	// in some call paths. This code handles other paths where defaults aren't filled.
	if len(args) < len(fn.Parameters) && callbacks.DefaultValueGetter != nil {
		for idx := len(args); idx < len(fn.Parameters); idx++ {
			param := fn.Parameters[idx]
			if param.DefaultValue == nil {
				return nil, fmt.Errorf("internal error: missing required parameter at index %d", idx)
			}
			// Evaluate default value in caller's context
			defaultVal := e.Eval(param.DefaultValue, ctx)
			if isError(defaultVal) {
				return nil, fmt.Errorf("error evaluating default value: %v", defaultVal)
			}
			args = append(args, defaultVal)
		}
	}

	// The declared overload has already prepared its arguments. Dispatch
	// the bound external symbol without evaluating the arguments again.
	if fn.IsExternal && e.ExternalFunctions() != nil {
		name := fn.ExternalName
		if name == "" {
			name = fn.Name.Value
		}
		if e.ExternalFunctions().Has(name) {
			return e.callExternalFunctionViaEngineState(name, args, fn), nil
		}
	}

	// Create new environment for function scope
	funcEnv := runtime.NewEnclosedEnvironment(parent)

	// Create new context with function environment.
	// Clone preserves shared execution state while allowing the environment
	// to be swapped for the function scope.
	funcCtx := ctx.Clone()
	funcCtx.SetEnv(funcEnv)
	unitName, _ := e.typeSystem.NodeUnit(fn)
	funcCtx.SetCurrentUnit(unitName)

	// Set return type context for return/exit statements
	if fn.ReturnType != nil {
		if returnType, err := e.ResolveTypeFromAnnotation(fn.ReturnType, funcCtx); err == nil {
			funcCtx.SetCurrentFunctionReturnType(returnType)
		}
	}

	// Check recursion depth
	if funcCtx.GetCallStack().WillOverflow() {
		return nil, fmt.Errorf("maximum recursion depth exceeded")
	}

	// Push function name onto call stack with call-site position when available.
	// Methods are qualified with their class name (e.g. "TMyObj.Proc") to match
	// DWScript's runtime error and stack trace format.
	pos := callSitePosOf(currentNode(ctx))
	frameName := qualifiedRoutineName(fn)
	if err := funcCtx.GetCallStack().PushWithUnit(frameName, e.SourceFile(), pos, unitName); err != nil {
		return nil, err
	}
	defer funcCtx.GetCallStack().Pop()

	// Bind parameters to arguments with implicit conversion
	if err := e.BindFunctionParameters(fn, args, funcCtx, callbacks.ImplicitConversion); err != nil {
		return nil, err
	}

	// Initialize Result variable for functions (not procedures)
	if err := e.InitializeResultVariable(fn, funcCtx, callbacks.DefaultValueGetter, callbacks.FunctionNameAlias); err != nil {
		return nil, err
	}

	// Check preconditions before executing function body, including any the
	// method inherits from an ancestor declaration.
	contracts := e.contractChain(fn, funcCtx)
	if preSources := preconditionSources(contracts, fn); len(preSources) > 0 {
		if err := e.checkContractPreconditions(preSources, fn, funcCtx); isError(err) {
			return nil, fmt.Errorf("precondition failed: %v", err)
		}
		// If exception was raised during precondition checking, propagate it
		if funcCtx.Exception() != nil {
			ctx.SetException(funcCtx.Exception())
			return &runtime.NilValue{}, nil
		}
	}

	// Capture old values for postcondition evaluation, inherited ones included:
	// an ancestor's `old x` must be captured before the body runs too.
	postSources := postconditionSources(contracts, fn)
	oldValues := e.captureOldValuesForSources(postSources, fn, funcCtx)
	// Convert to map[string]interface{} for PushOldValues
	oldValuesInterface := make(map[string]interface{}, len(oldValues))
	for k, v := range oldValues {
		oldValuesInterface[k] = v
	}
	funcCtx.PushOldValues(oldValuesInterface)
	defer funcCtx.PopOldValues()

	// Execute function body. A routine declared with the "empty;" directive has
	// no body and is a no-op: it simply returns its result type's zero value
	// (Result is already zero-initialized in the function environment).
	if fn.Body == nil && !fn.IsEmpty {
		if fn.IsExternal {
			return nil, errors.New(externalSymbolMessage(fn.Name.Value))
		}
		return nil, fmt.Errorf("function '%s' has no body", fn.Name.Value)
	}

	if fn.Body != nil {
		// Execute function body through the evaluator.
		// This now stays on evaluator-owned execution paths instead of unconditionally
		// round-tripping through interpreter EvalNode dispatch.
		bodyResult := e.Eval(fn.Body, funcCtx)

		// A runtime error raised in the body becomes a catchable script exception,
		// with the routine name spliced into the message ("<msg> in <routine> [line: ...]").
		if isError(bodyResult) && funcCtx.Exception() == nil {
			e.raiseErrorValueAsException(bodyResult, frameName, funcCtx)
		}
	}

	// If exception was raised, propagate it to caller's context
	if funcCtx.Exception() != nil {
		ctx.SetException(funcCtx.Exception())
		return &runtime.NilValue{}, nil
	}

	// If exit was called, clear the signal (don't propagate to caller)
	if funcCtx.ControlFlow().IsExit() {
		funcCtx.ControlFlow().Clear()
	}

	// Ensure var (ByRef) parameters are written back to the caller even when the
	// interpreter-backed body execution doesn't propagate assignments.
	for idx, param := range fn.Parameters {
		if !param.ByRef || idx >= len(args) {
			continue
		}

		// Only attempt write-back when the original argument is a reference.
		refArg, ok := args[idx].(ReferenceAccessor)
		if !ok {
			continue
		}

		// Fetch the current value of the parameter from the function environment.
		if paramVal, exists := funcEnv.Get(param.Name.Value); exists {
			switch v := paramVal.(type) {
			case ReferenceAccessor:
				if cur, err := v.Dereference(); err == nil {
					_ = refArg.Assign(cur)
				}
			case Value:
				_ = refArg.Assign(v)
			}
		}
	}

	// Extract return value
	var returnValue Value
	if fn.ReturnType != nil {
		// Get Result from function environment
		resultVal, resultOk := funcEnv.Get("Result")
		if resultOk {
			returnValue = resultVal
		} else {
			returnValue = &runtime.NilValue{}
		}

		// Apply implicit conversion if return type doesn't match (if callback provided)
		if callbacks.ReturnValueConverter != nil && runtime.KindOf(returnValue) != runtime.KindNil {
			expectedReturnType := fn.ReturnType
			if converted, ok := callbacks.ReturnValueConverter(returnValue, expectedReturnType); ok {
				returnValue = converted
			}
		}

		// Result owns the object or interface through local cleanup.
		switch returnValue.(type) {
		case *runtime.ObjectInstance, *runtime.InterfaceInstance:
		default:
			returnValue = e.retainValueForBinding(returnValue, funcCtx)
		}
	} else {
		// Procedure - no return value
		returnValue = &runtime.NilValue{}
	}

	// Check postconditions after function body executes. The executing
	// declaration's own conditions run before any it inherits: when both fail,
	// DWScript reports the derived one.
	if len(postSources) > 0 {
		if err := e.checkContractPostconditions(postSources, fn, funcCtx); isError(err) {
			return nil, fmt.Errorf("postcondition failed: %v", err)
		}
		// If exception was raised during postcondition checking, propagate it
		if funcCtx.Exception() != nil {
			ctx.SetException(funcCtx.Exception())
			return &runtime.NilValue{}, nil
		}
	}

	// Clean up interface references
	if callbacks.InterfaceCleanup != nil {
		callbacks.InterfaceCleanup(funcEnv)
	}

	if obj, ok := returnValue.(*runtime.ObjectInstance); ok && ctx.RefCountManager() != nil {
		// A call used as the entire instruction discards its result.
		if stmt, ok := ctx.CurrentStatement().(*ast.ExpressionStatement); ok && stmt.Expression == ctx.CurrentNode() {
			ctx.RefCountManager().ReleaseObject(obj)
		} else {
			ctx.RefCountManager().TransferObjectResult(obj)
		}
	}

	// Clear return type context
	funcCtx.ClearCurrentFunctionReturnType()

	// Environment is automatically restored by using funcCtx instead of modifying e.ctx

	return returnValue, nil
}
