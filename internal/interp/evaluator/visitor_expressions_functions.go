package evaluator

import (
	"fmt"
	"math"

	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/errors"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// This file contains visitor methods for function call and object creation AST nodes.

// VisitCallExpression evaluates a function call expression.
// Handles multiple call types: function pointers, member access, user functions,
// built-in functions, type casts, implicit self methods, and record static methods.
// Supports lazy parameters (Jensen's Device) and var parameters (pass-by-reference).
func (e *Evaluator) VisitCallExpression(node *ast.CallExpression, ctx *ExecutionContext) Value {
	if value, bound := e.evalBoundPropertyRead(node, ctx); bound {
		return value
	}
	if node.Function == nil {
		return e.newError(node, "call expression missing function")
	}
	if len(node.Arguments) == 1 && e.resolvedSemanticType(node.Function) == types.BigInteger {
		return e.castBigInteger(node.Arguments[0], ctx)
	}
	if member, ok := node.Function.(*ast.Identifier); ok {
		if info := e.SemanticInfo(); info != nil && info.IsStoredMember(node) {
			return e.callStoredPointer(e.readImplicitStoredMember(member, ctx), node.Arguments, node, ctx)
		}
		if result, bound := e.evalSelectedBoundHelperCall(member, node.Arguments, node, ctx); bound {
			return result
		}
	}

	// Nested (scoped) function declarations hide all same-named outer
	// functions and methods unless the analyzer selected a builtin that
	// the local overloads extend.
	binding, bound := e.overloadBinding(node)
	if funcIdent, ok := node.Function.(*ast.Identifier); ok && !binding.Builtin {
		if set := visibleLocalFunctions(ctx.Env(), funcIdent.Value, true); set != nil {
			return e.callLocalFunctionSet(set, node.Arguments, node, ctx)
		}
	}

	// Function pointer calls: lambdas, function pointers, method pointers
	if funcIdent, ok := node.Function.(*ast.Identifier); ok {
		if valRaw, exists := e.identifierSlot(funcIdent, ctx).get(); exists {
			val := valRaw.(Value)
			switch val.(type) {
			case ReferenceAccessor, LazyEvaluator:
				// Read the callback at each invocation. A var can be rebound
				// and a lazy argument can supply a different callback each time.
				val = e.VisitIdentifier(funcIdent, ctx)
				if isError(val) || ctx.Exception() != nil {
					return val
				}
			}
			if isCallablePointerValue(val) {
				return e.callStoredPointer(val, node.Arguments, node, ctx)
			}
		}
	}

	// Member access calls: obj.Method(), UnitName.Func(), TClass.Create()
	if memberAccess, ok := node.Function.(*ast.MemberAccessExpression); ok {
		// JSON namespace call: JSON.Parse(s), JSON.Stringify(x), ...
		if e.isJSONNamespaceObject(memberAccess.Object, ctx) {
			return e.evalJSONNamespaceCall(memberAccess.Member.Value, node.Arguments, node, ctx)
		}
		if unit := e.builtinNamespace(memberAccess.Object, ctx); unit != "" {
			return e.evalUnitBuiltinCall(unit, memberAccess.Member, node.Arguments, node, ctx)
		}

		if unit := e.unitReceiver(memberAccess.Object, ctx); unit != "" {
			return e.executeQualifiedFunctionCall(unit, memberAccess.Member, node.Arguments, node, ctx)
		}
		if identNode, ok := memberAccess.Object.(*ast.Identifier); ok {
			if _, exists := ctx.Env().Get(identNode.Value); !exists {
				// Class constructor or static method
				if e.typeSystem.HasClass(identNode.Value) {
					mc := &ast.MethodCallExpression{
						BaseNode: ast.BaseNode{
							Token: node.Token,
						},
						Object:    identNode,
						Method:    memberAccess.Member,
						Arguments: node.Arguments,
					}
					return e.VisitMethodCallExpression(mc, ctx)
				}
			}
		}

		objVal := e.Eval(memberAccess.Object, ctx)
		if isError(objVal) {
			return objVal
		}

		if len(node.Arguments) > 0 {
			ctx.HoldTemporary(objVal)
		}
		// Method call on a JSON value receiver: v.TypeName(), v.Add(x), ...
		if jv := jsonValueOf(objVal); jv != nil || isJSONBoxed(objVal) {
			args, failure := e.evalValueArguments(node.Arguments, ctx)
			if failure != nil {
				return failure
			}
			return e.evalJSONMethodCall(objVal, memberAccess.Member.Value, args, node, ctx)
		}

		if runtime.KindOf(objVal) == runtime.KindRecordType {
			recordType, ok := objVal.(*RecordTypeValue)
			if !ok {
				return e.newError(node, "record type '%s' has invalid runtime metadata", memberAccess.Object.String())
			}
			return e.evalRecordStaticCall(recordType, memberAccess.Member.Value, node, ctx)
		}

		// Record, interface, or object method calls
		_, isRecordInstance := objVal.(RecordInstanceValue)
		if isRecordInstance || runtime.KindOf(objVal) == runtime.KindInterface || runtime.KindOf(objVal) == runtime.KindObject {
			// Create synthetic MethodCallExpression for error reporting
			mc := &ast.MethodCallExpression{
				BaseNode: ast.BaseNode{
					Token: node.Token,
				},
				Object:    memberAccess.Object,
				Method:    memberAccess.Member,
				Arguments: node.Arguments,
			}
			if result, handled := e.tryMixedRecordCall(objVal, memberAccess.Member.Value, node.Arguments, mc, ctx); handled {
				return result
			}

			if selected, args, handled, err := e.prepareMethodArguments(objVal, mc, ctx); handled {
				if ctx.Exception() != nil {
					return e.nilValue()
				}
				if err != nil {
					return e.callPreparationError(node, err)
				}
				if record, ok := objVal.(RecordInstanceValue); ok {
					return e.callRecordMethod(record, selected, args, mc, ctx)
				}
				return e.DispatchMethodCall(objVal, memberAccess.Member.Value, args, mc, ctx)
			}

			if recordVal, ok := objVal.(RecordInstanceValue); ok {
				methodDecl, found := recordVal.GetRecordMethod(memberAccess.Member.Value)
				// Overload-aware: pick the best-matching overload for the
				// provided arguments instead of the first registered one.
				if rec, ok := objVal.(*runtime.RecordValue); ok {
					if overloads := rec.GetRecordMethodOverloads(memberAccess.Member.Value); len(overloads) > 1 {
						argVals, failure := e.evalValueArguments(node.Arguments, ctx)
						if failure != nil {
							return failure
						}
						if selected, err := e.selectOverload(rec.GetRecordTypeName(), memberAccess.Member.Value, overloads, argVals, ctx); err == nil {
							return e.callRecordMethod(recordVal, selected, argVals, mc, ctx)
						}
					}
				}
				if found {
					args, err := e.prepareRecordArgs(methodDecl.Parameters, node.Arguments, ctx)
					if err != nil {
						return e.newError(node, "%s", err.Error())
					}
					return e.callRecordMethod(recordVal, methodDecl, args, mc, ctx)
				}
			}

			args, failure := e.evalMethodValues(objVal, memberAccess.Member.Value, node.Arguments, ctx)
			if failure != nil {
				return failure
			}

			return e.DispatchMethodCall(objVal, memberAccess.Member.Value, args, mc, ctx)
		}

		return e.newError(node, "cannot call member expression that is not a method or unit-qualified function")
	}

	// Value-callee dispatch: the callee is an expression that yields a callable
	// value — an index result (a[i]('!')), a function/method that returns a
	// pointer and is called immediately (MyPrint(True)('x'), o.GetProc1()('get')).
	// Evaluate it and, if it is a pointer/lambda, invoke it.
	switch node.Function.(type) {
	case *ast.CallExpression, *ast.MethodCallExpression, *ast.InheritedExpression, *ast.IndexExpression, *ast.GroupedExpression:
		calleeVal := e.Eval(node.Function, ctx)
		if isError(calleeVal) || ctx.Exception() != nil {
			return calleeVal
		}
		if isCallablePointerValue(calleeVal) {
			return e.callStoredPointer(calleeVal, node.Arguments, node, ctx)
		}
		// The callee is syntactically valid (e.g. f()() or a[i]()), but its
		// runtime value is not callable. Report that directly instead of falling
		// through to the misleading "requires identifier" error below.
		return e.newError(node, "expression is not callable")
	}

	// Remaining call types require a simple identifier
	funcName, ok := node.Function.(*ast.Identifier)
	if !ok {
		return e.newError(node, "function call requires identifier or qualified name, got %T", node.Function)
	}

	// User-defined functions with overload resolution
	funcNameLower := ident.Normalize(funcName.Value)
	if overloads := e.unqualifiedFunctions(funcName, ctx); len(overloads) > 0 && !binding.Builtin {
		if !bound {
			if result, handled := e.maybeCallBuiltinOverload(funcNameLower, overloads, node, ctx); handled {
				return result
			}
		}
		fn, args, err := e.prepareRoutineCall(funcNameLower, overloads, node.Arguments, node, ctx)
		if err != nil {
			return e.callPreparationError(node, err)
		}

		return e.ExecuteUserFunctionDirect(fn, args, ctx)
	}

	// A bare special keyword can select an intrinsic even when a record
	// declares a method of the same name (Ord vs Self.Ord).
	intrinsic := binding.Builtin
	if info := e.SemanticInfo(); info != nil {
		body, selected := info.UnitRoutine(funcName)
		intrinsic = intrinsic || selected && body == nil
	}
	if !intrinsic {
		// Inside an instance record method, a same-named class method joins Self's
		// overload set instead of taking priority over every instance signature.
		if selfRaw, exists := ctx.Env().Get("Self"); exists {
			if result, handled := e.tryMixedRecordCall(selfRaw, funcName.Value, node.Arguments, node, ctx); handled {
				return result
			}
		}

		// The implicit type receiver is supplied by the executing record method.
		if current, ok := ctx.Env().Get("__CurrentRecord__"); ok {
			if recordType, ok := current.(*RecordTypeValue); ok && recordType.HasStaticMethod(funcName.Value) {
				return e.evalRecordStaticCall(recordType, funcName.Value, node, ctx)
			}
		}

	}

	if result, handled := e.evalUnqualifiedIntrinsic(node, funcName, funcNameLower, ctx); handled {
		return result
	}
	if result, handled := e.evalSyntaxBuiltin(node, funcName, funcNameLower, ctx); handled {
		return result
	}

	if signature, ok := e.directHostCall(funcName); ok {
		return e.callExternalFunction(funcName.Value, node, signature, ctx)
	}

	// Integer bounds depend only on the argument's static type. Even a
	// function call supplying that type must not run.
	if (funcNameLower == "low" || funcNameLower == "high") && len(node.Arguments) == 1 &&
		types.GetUnderlyingType(e.resolvedSemanticType(node.Arguments[0])) == types.INTEGER {
		if funcNameLower == "low" {
			return &runtime.IntegerValue{Value: math.MinInt64}
		}
		return &runtime.IntegerValue{Value: math.MaxInt64}
	}

	// Default uses the static result type and never evaluates its operand.
	if funcNameLower == "default" && len(node.Arguments) == 1 {
		if typ := e.resolvedSemanticType(node); typ != nil {
			return e.createZeroValueForResolvedType(typ, ctx)
		}
		// Unchecked callers have only the original type-name spelling.
		return e.builtinDefault(node.Arguments)
	}

	// Type casts: TypeName(expression) for single-argument calls
	if len(node.Arguments) == 1 {
		result := e.evalTypeCast(funcName.Value, node.Arguments[0], ctx)
		if result != nil {
			return result
		}
		// Check if an exception was raised during type cast (e.g., invalid downcast)
		if ctx.Exception() != nil {
			return &runtime.NilValue{}
		}
	}

	// Resolve implicit Self methods before evaluating arguments so their var
	// and lazy parameters use the same preparation as explicit method calls.
	if _, builtin := builtins.DefaultRegistry.Lookup(funcName.Value); !builtin {
		if self, exists := ctx.Env().Get("Self"); exists {
			if object, ok := self.(ObjectValue); ok {
				if field := object.GetField(funcName.Value); isCallablePointerValue(field) {
					return e.callStoredPointer(field, node.Arguments, node, ctx)
				}
			}
			return e.executeImplicitSelfCall(node, funcName, ctx)
		}
	}

	return e.evalRegisteredBuiltin(node, funcName, funcNameLower, ctx)
}

// These intrinsics belong to the compiler, outside the implicit unit tables.
func (e *Evaluator) evalUnqualifiedIntrinsic(node *ast.CallExpression, funcName *ast.Identifier, funcNameLower string, ctx *ExecutionContext) (Value, bool) {
	switch funcNameLower {
	case "inc":
		return e.builtinInc(node.Arguments, ctx), true
	case "dec":
		return e.builtinDec(node.Arguments, ctx), true
	case "swap":
		return e.builtinSwap(node.Arguments, ctx), true
	case "currentsourcecodelocation", "callersourcecodelocation", "currentstacktrace":
		if len(node.Arguments) == 0 {
			if result, handled := e.evalDebugBuiltin(funcName.Value, node.Function, ctx); handled {
				return result, true
			}
		}
	case "include", "exclude":
		return e.builtinIncludeExclude(funcNameLower, node.Arguments, ctx), true
	case "declared", "conditionaldefined":
		return e.builtinCompileTimePredicate(funcName, node, ctx), true
	case "sizeof":
		if info := e.SemanticInfo(); info != nil {
			if slots, ok := info.FoldedInteger(funcName); ok {
				return &runtime.IntegerValue{Value: slots}, true
			}
		}
		return e.newError(node, "SizeOf requires a statically checked operand"), true
	}
	return nil, false
}

// evalSyntaxBuiltin handles intrinsics that need unevaluated arguments,
// including writable operands. It performs no lexical or host lookup.
func (e *Evaluator) evalSyntaxBuiltin(node *ast.CallExpression, funcName *ast.Identifier, funcNameLower string, ctx *ExecutionContext) (Value, bool) {
	switch funcNameLower {
	case "setlength":
		return e.builtinSetLength(node.Arguments, ctx), true
	case "insert":
		return e.builtinInsert(node.Arguments, ctx), true
	case "varclear":
		return e.builtinVarClear(node, node.Arguments, ctx), true
	case "divmod":
		return e.builtinDivMod(node.Arguments, ctx), true
	case "tryreadglobalvar":
		return e.builtinTryReadGlobalVar(node.Arguments, node, ctx), true
	case "readprivatevar":
		return e.builtinReadPrivateVar(node, funcName, ctx), true
	case "globalqueuepull", "globalqueuepop", "globalqueuefirst", "globalqueuepeek":
		return e.builtinGlobalQueueRead(funcNameLower, node.Arguments, node, ctx), true
	case "trystrtoint":
		return e.builtinTryStrToInt(node.Arguments, ctx), true
	case "trystrtofloat":
		return e.builtinTryStrToFloat(node.Arguments, ctx), true
	case "decodedate":
		return e.builtinDecodeDate(node.Arguments, ctx), true
	case "decodetime":
		return e.builtinDecodeTime(node.Arguments, ctx), true
	case "delete":
		// 3-parameter form modifies string in place
		if len(node.Arguments) == 3 {
			return e.builtinDeleteString(node.Arguments, ctx), true
		}
	}

	return nil, false
}

func (e *Evaluator) evalRegisteredBuiltin(node *ast.CallExpression, funcName *ast.Identifier, funcNameLower string, ctx *ExecutionContext) Value {
	// Standard built-in functions
	args := make([]Value, len(node.Arguments))
	for idx, arg := range node.Arguments {
		var val Value
		if funcNameLower == "print" || funcNameLower == "println" {
			val = e.evalValueContextExpression(arg, ctx)
		} else {
			val = e.Eval(arg, ctx)
		}
		if isError(val) {
			return val
		}
		if ctx.Exception() != nil {
			return e.nilValue()
		}
		args[idx] = captureArgument(val, idx, len(args), nil, ctx)
	}

	// Call built-in function from registry
	if fn, ok := builtins.DefaultRegistry.Lookup(funcName.Value); ok {
		// Variant-typed values reach builtins as their dynamic type; coerce
		// them to the declared parameter types (DWScript variant casts).
		if errVal := e.coerceBuiltinArgsToSignature(funcName, node.Arguments, args, ctx); errVal != nil {
			return errVal
		}
		if ctx.Exception() != nil {
			return &runtime.NilValue{}
		}
		return e.callBuiltin(fn, args, ctx)
	}

	// Not found in any registry or context
	return e.newError(node, "undefined function: %s", funcName.Value)
}

func pointerParameters(val Value) []*ast.Parameter {
	pointer, ok := val.(FunctionPointerCallable)
	if !ok {
		return nil
	}
	if fn, ok := pointer.GetFunctionDecl().(*ast.FunctionDecl); ok && fn != nil {
		return fn.Parameters
	}
	if lambda, ok := pointer.GetLambdaExpr().(*ast.LambdaExpression); ok && lambda != nil {
		return lambda.Parameters
	}
	return nil
}

// callStoredPointer captures the callee before its arguments can replace
// the variable, field or element that owned the bound receiver.
func (e *Evaluator) callStoredPointer(val Value, arguments []ast.Expression, node ast.Node, ctx *ExecutionContext) Value {
	if isError(val) || ctx.Exception() != nil {
		return val
	}
	if len(arguments) > 0 {
		ctx.HoldTemporary(val)
	}
	params := pointerParameters(val)
	args := make([]Value, len(arguments))
	for i, arg := range arguments {
		var param *ast.Parameter
		if i < len(params) {
			param = params[i]
		}
		switch {
		case param != nil && param.IsLazy:
			args[i] = e.wrapLazyArg(arg, ctx)
		case param != nil && param.ByRef:
			ref, err := e.prepareByRefArgument(arg, ctx)
			if err != nil {
				return e.newError(arg, "%s", err.Error())
			}
			args[i] = ref
		default:
			value := e.evalParameterValue(arg, param, ctx)
			if isError(value) || ctx.Exception() != nil {
				return value
			}
			args[i] = captureArgument(value, i, len(args), params, ctx)
		}
	}
	return e.executeFunctionPointerDirect(val, args, node, ctx)
}

// isCallablePointerValue reports whether v is a function pointer, method
// pointer, or lambda that can be invoked via executeFunctionPointerDirect.
func isCallablePointerValue(v Value) bool {
	if v == nil {
		return false
	}
	switch runtime.KindOf(v) {
	case runtime.KindFunctionPointer, runtime.KindMethodPointer, runtime.KindLambda:
		return true
	default:
		return false
	}
}

// PrepareUserFunctionArgs prepares arguments for user function invocation.
// Handles lazy parameters (thunks), var parameters (references), and regular parameters.
// Uses cached argument values from overload resolution to prevent double-evaluation.
func (e *Evaluator) PrepareUserFunctionArgs(
	fn *ast.FunctionDecl,
	argExprs []ast.Expression,
	cachedArgs []Value,
	ctx *ExecutionContext,
	node ast.Node,
) ([]Value, error) {
	args := make([]Value, len(argExprs))

	for idx, arg := range argExprs {
		if ctx.Exception() != nil {
			return nil, fmt.Errorf("argument evaluation raised an exception")
		}
		isLazy := idx < len(fn.Parameters) && fn.Parameters[idx].IsLazy
		isByRef := idx < len(fn.Parameters) && fn.Parameters[idx].ByRef

		if isLazy {
			// Lazy parameter: wrap in thunk for delayed evaluation
			args[idx] = e.wrapLazyArg(arg, ctx)

		} else if isByRef {
			if idx < len(cachedArgs) {
				if _, ok := cachedArgs[idx].(ReferenceAccessor); ok {
					args[idx] = cachedArgs[idx]
					continue
				}
			}
			ref, err := e.prepareByRefArgument(arg, ctx)
			if err != nil {
				return nil, err
			}
			args[idx] = ref

		} else {
			// Regular parameter: use cached value
			args[idx] = cachedArgs[idx]
		}
		if ctx.Exception() != nil {
			return nil, fmt.Errorf("argument evaluation raised an exception")
		}
	}

	return args, nil
}

func (e *Evaluator) prepareByRefArgument(arg ast.Expression, ctx *ExecutionContext) (Value, error) {
	for {
		group, ok := arg.(*ast.GroupedExpression)
		if !ok {
			break
		}
		arg = group.Expression
	}
	if address, ok := arg.(*ast.AddressOfExpression); ok {
		// TAnonymousFuncRefExpr.GetDataPtr allocates a single writable
		// slot for this evaluation. Nothing is written back to the routine.
		pointer := e.Eval(address, ctx)
		if err := argumentEvaluationError(pointer, ctx); err != nil {
			return nil, err
		}
		return ctx.TemporaryReference(address.String(), pointer, nil, nil), nil
	}
	if slot, ok := e.variableSlot(arg, ctx); ok {
		return e.variableReference(slot, ctx)
	}

	// Array element by reference: bind to (array, index) so later resizes of
	// the array are observed, with bounds re-checked on every access
	// (DWScript raises "Upper/Lower bound exceeded!" at access time).
	if idxExpr, ok := arg.(*ast.IndexExpression); ok {
		if ref, handled, err := e.prepareArrayElementReference(idxExpr, ctx); handled {
			return ref, err
		}
	}

	// When the receiver is a forwarded var parameter, re-read its slot
	// on each access so that a stale array index is detected.
	if memberExpr, ok := arg.(*ast.MemberAccessExpression); ok {
		if ref, handled, err := e.prepareMemberFieldReference(memberExpr, ctx); handled {
			return ref, err
		}
		return e.prepareCapturedMemberArgument(memberExpr, ctx)
	}

	current, assign, err := e.EvaluateLValue(arg, ctx)
	if err != nil {
		return nil, fmt.Errorf("var parameter requires a variable, got %T", arg)
	}

	if refVal, isRef := current.(ReferenceAccessor); isRef {
		return refVal.(Value), nil
	}

	return ctx.TemporaryReference(arg.String(), current, nil, runtime.SetterCallback(assign)), nil
}

// raiseBoundExceededError converts a boundExceededError from a stale array
// element reference into a catchable script exception with the plain message
// (DWScript omits the source location for var-param bound violations).
func (e *Evaluator) raiseBoundExceededError(err error, ctx *ExecutionContext) (Value, bool) {
	be, ok := err.(boundExceededError)
	if !ok {
		return nil, false
	}
	if ctx != nil {
		ctx.SetException(e.createException("Exception", be.msg, nil, ctx))
	}
	return e.nilValue(), true
}

// boundExceededError marks an array-element var-param access whose index is no
// longer within the (possibly resized) array. Consumers convert it into a
// catchable DWScript exception with the plain message (no source location).
type boundExceededError struct{ msg string }

func (b boundExceededError) Error() string { return b.msg }

// arrayElementBounds reports the logical bounds of an array value.
func arrayElementBounds(arr *runtime.ArrayValue) (low, high int) {
	if arr.ArrayType != nil && arr.ArrayType.IsStatic() {
		return *arr.ArrayType.LowBound, *arr.ArrayType.HighBound
	}
	return 0, len(arr.Elements) - 1
}

// arrayElementPhysicalIndex converts a logical index into a physical index,
// returning a boundExceededError when out of range.
func arrayElementPhysicalIndex(arr *runtime.ArrayValue, index int) (int, error) {
	low, high := arrayElementBounds(arr)
	if index < low {
		return 0, boundExceededError{msg: fmt.Sprintf("Lower bound exceeded! Index %d", index)}
	}
	// Since index >= low, a negative offset means the difference overflowed.
	offset := index - low
	if index > high || offset < 0 || offset >= len(arr.Elements) {
		return 0, boundExceededError{msg: fmt.Sprintf("Upper bound exceeded! Index %d", index)}
	}
	return offset, nil
}

// prepareArrayElementReference binds a var parameter to an array element as a
// live (array, index) or (map, key) reference. Arrays re-check bounds on
// every access, so resizes of the underlying array are observed (DWScript
// raises "Upper/Lower bound exceeded!" on stale accesses). Returns
// handled=false when the argument is not a plain array element (e.g. string
// index or default property), letting the generic lvalue path take over.
func (e *Evaluator) prepareArrayElementReference(idxExpr *ast.IndexExpression, ctx *ExecutionContext) (Value, bool, error) {
	// The container goes through the lvalue resolver so that binding
	// `P(a['missing'][0])` vivifies the associative slot instead of handing the
	// var parameter a throwaway zero array whose writes are lost.
	arrRaw := e.resolveLValueContainer(idxExpr.Left, ctx)
	if err := argumentEvaluationError(arrRaw, ctx); err != nil {
		return nil, true, err
	}
	if ref, isRef := arrRaw.(ReferenceAccessor); isRef {
		deref, err := ref.Dereference()
		if err != nil {
			e.raiseBoundExceededError(err, ctx)
			return nil, true, err
		}
		arrRaw = deref
	}
	if err := argumentEvaluationError(arrRaw, ctx); err != nil {
		return nil, true, err
	}
	container := unwrapVariant(arrRaw)
	arr, array := container.(*runtime.ArrayValue)
	assoc, associative := container.(*runtime.AssociativeArrayValue)
	if !array && !associative {
		return nil, false, nil
	}
	if array && arr.ArrayType == nil {
		return nil, true, fmt.Errorf("array has no type information")
	}

	idxVal := e.evalIndexOperand(container, idxExpr.Index, ctx)
	if err := argumentEvaluationError(idxVal, ctx); err != nil {
		return nil, true, err
	}
	if associative {
		key, errVal := e.coerceAssociativeKey(assoc, idxVal, ctx)
		if errVal != nil {
			return nil, true, argumentEvaluationError(errVal, ctx)
		}
		ref, err := e.bindAssociativeReference(assoc, key, idxExpr, ctx)
		return ref, true, err
	}
	index, ok := e.ExtractIndexWithVariantCast(idxVal, idxExpr.End(), ctx)
	if !ok {
		if err := argumentEvaluationError(idxVal, ctx); err != nil {
			return nil, true, err
		}
		return nil, true, fmt.Errorf("array index must be an integer, got %T", idxVal)
	}
	_, ref, err := e.bindArrayElementReference(arr, index, idxExpr, ctx)
	return ref, true, err
}

// bindArrayElementReference returns the raw slot and a live reference. A nil
// slot tells a member assignment to initialize a record in place. A later
// read through the reference instead gets the element type's zero value.
func (e *Evaluator) bindArrayElementReference(arr *runtime.ArrayValue, index int, idxExpr *ast.IndexExpression, ctx *ExecutionContext) (Value, ReferenceAccessor, error) {
	// Bind-time bounds check raises a catchable exception at the call site.
	physical, err := arrayElementPhysicalIndex(arr, index)
	if err != nil {
		low, _ := arrayElementBounds(arr)
		e.raiseIndexBoundExceededAt(idxExpr.End(), int64(index), index >= low, ctx)
		return nil, nil, err
	}

	getter := func() (runtime.Value, error) {
		phys, err := arrayElementPhysicalIndex(arr, index)
		if err != nil {
			return nil, err
		}
		el := arr.Elements[phys]
		if el == nil {
			return e.getZeroValueForType(arr.ArrayType.ElementType, ctx), nil
		}
		return el, nil
	}
	setter := func(val runtime.Value) error {
		phys, err := arrayElementPhysicalIndex(arr, index)
		if err != nil {
			return err
		}
		arr.SetElement(phys, val)
		return nil
	}

	return arr.Elements[physical], runtime.NewStorageReference(idxExpr.String(), getter, setter).WithOwner(arr), nil
}

// prepareVarHelperReceiver keeps the address of a helper's receiver across
// argument evaluation or later callback invocations. Follow plain record
// fields through their owner slots so a replacement record is visible.
// Ordinary var arguments capture their immediate container instead.
func (e *Evaluator) prepareVarHelperReceiver(expr ast.Expression, ctx *ExecutionContext) (Value, error) {
	if group, ok := expr.(*ast.GroupedExpression); ok {
		return e.prepareVarHelperReceiver(group.Expression, ctx)
	}
	member, ok := expr.(*ast.MemberAccessExpression)
	if !ok || member.Member == nil {
		return e.prepareByRefArgument(expr, ctx)
	}
	record, ok := types.GetUnderlyingType(e.resolvedSemanticType(member.Object)).(*types.RecordType)
	if !ok || record.MapElement != nil || !record.HasField(member.Member.Value) {
		return e.prepareByRefArgument(expr, ctx)
	}
	owner, err := e.prepareVarHelperReceiver(member.Object, ctx)
	if err != nil {
		return nil, err
	}
	ref, ok := owner.(ReferenceAccessor)
	if !ok {
		return nil, fmt.Errorf("cannot reference owner of %s", member.String())
	}
	return memberFieldReference(member, ref), nil
}

// prepareMemberFieldReference builds a live reference for obj.field byref
// arguments whose base is itself a reference (var parameter). Each access
// re-dereferences the base, so bound violations of a stale base propagate.
// Returns handled=false when the base is not a reference or the member is not
// a plain record/object field.
func (e *Evaluator) prepareMemberFieldReference(memberExpr *ast.MemberAccessExpression, ctx *ExecutionContext) (Value, bool, error) {
	baseIdent, ok := memberExpr.Object.(*ast.Identifier)
	if !ok || memberExpr.Member == nil {
		return nil, false, nil
	}
	baseRaw, exists := e.identifierSlot(baseIdent, ctx).get()
	if !exists {
		return nil, false, nil
	}
	baseRef, ok := baseRaw.(ReferenceAccessor)
	if !ok {
		return nil, false, nil
	}

	// Only handle plain record/object field access; anything else (properties,
	// helpers) goes through the generic lvalue path.
	fieldName := memberExpr.Member.Value
	if cur, err := baseRef.Dereference(); err == nil && !memberFieldExists(cur, fieldName) {
		return nil, false, nil
	}

	return memberFieldReference(memberExpr, baseRef), true, nil
}

func memberFieldReference(member *ast.MemberAccessExpression, ref ReferenceAccessor) Value {
	field := member.Member.Value
	return runtime.NewStorageReference(member.String(), makeMemberFieldGetter(ref, field), makeMemberFieldSetter(ref, field)).WithOwner(ref)
}

// memberFieldExists reports whether cur is a record/object with a plain field
// of the given name.
func memberFieldExists(cur Value, fieldName string) bool {
	switch base := cur.(type) {
	case RecordInstanceValue:
		_, found := base.GetRecordField(fieldName)
		return found
	case ObjectValue:
		return base.GetField(fieldName) != nil
	default:
		return false
	}
}

func makeMemberFieldGetter(baseRef ReferenceAccessor, fieldName string) func() (runtime.Value, error) {
	return func() (runtime.Value, error) {
		cur, err := baseRef.Dereference()
		if err != nil {
			return nil, err
		}
		switch base := cur.(type) {
		case RecordInstanceValue:
			if val, found := base.GetRecordField(fieldName); found {
				return val, nil
			}
		case ObjectValue:
			if val := base.GetField(fieldName); val != nil {
				return val, nil
			}
		}
		return nil, fmt.Errorf("field '%s' not found", fieldName)
	}
}

func makeMemberFieldSetter(baseRef ReferenceAccessor, fieldName string) func(runtime.Value) error {
	return func(val runtime.Value) error {
		cur, err := baseRef.Dereference()
		if err != nil {
			return err
		}
		if setterVal, ok := cur.(RecordFieldSetter); ok {
			if setterVal.SetRecordField(fieldName, val) {
				return nil
			}
		}
		if setterVal, ok := cur.(ObjectFieldSetter); ok {
			setterVal.SetField(fieldName, val)
			return nil
		}
		return fmt.Errorf("cannot assign field '%s'", fieldName)
	}
}

func (e *Evaluator) prepareArgsForParameters(
	parameters []*ast.Parameter,
	argExprs []ast.Expression,
	ctx *ExecutionContext,
) ([]Value, error) {
	if len(argExprs) != len(parameters) {
		return nil, fmt.Errorf("wrong number of arguments: expected %d, got %d", len(parameters), len(argExprs))
	}

	args := make([]Value, len(argExprs))
	for idx, arg := range argExprs {
		if ctx.Exception() != nil {
			return nil, fmt.Errorf("argument evaluation raised an exception")
		}
		param := parameters[idx]
		if param.IsLazy {
			args[idx] = e.wrapLazyArg(arg, ctx)
			continue
		}
		if param.ByRef {
			ref, err := e.prepareByRefArgument(arg, ctx)
			if err != nil {
				return nil, err
			}
			args[idx] = ref
			continue
		}
		val := e.evalParameterValue(arg, param, ctx)
		if isError(val) {
			return nil, fmt.Errorf("%s", val.String())
		}
		args[idx] = captureArgument(val, idx, len(args), parameters, ctx)
	}
	if ctx.Exception() != nil {
		return nil, fmt.Errorf("argument evaluation raised an exception")
	}
	return args, nil
}

// A lazy argument can itself escape via a closure. Keep its lexical origin
// available for capture analysis without forcing the expression.
type lazyArgument struct {
	*runtime.LazyThunk
	expr ast.Expression
	env  *runtime.Environment
}

func (e *Evaluator) wrapLazyArg(arg ast.Expression, ctx *ExecutionContext) Value {
	caller := ctx.Env()
	return &lazyArgument{
		expr: arg,
		env:  caller,
		LazyThunk: runtime.NewLazyThunk(arg, func() runtime.Value {
			defer ctx.SetEnv(ctx.Env())
			ctx.SetEnv(caller)
			return e.Eval(arg, ctx)
		}),
	}
}

// directHostCall distinguishes a checked Go call from a script routine with
// an external implementation. The latter uses ordinary script dispatch for
// its parameters and defaults. Unchecked calls use dynamic registry lookup.
func (e *Evaluator) directHostCall(name *ast.Identifier) (*types.FunctionType, bool) {
	if calls := e.engineState.HostCalls; calls != nil {
		sig := calls[name]
		return sig, sig != nil && sig.ExternalName == ""
	}
	registry := e.ExternalFunctions()
	return nil, registry != nil && registry.Has(name.Value)
}

// callExternalFunction prepares runtime arguments for an external Go function,
// then delegates value-level invocation to the interpreter shell.
func (e *Evaluator) callExternalFunction(
	funcName string,
	node *ast.CallExpression,
	checked *types.FunctionType,
	ctx *ExecutionContext,
) Value {
	argExprs := node.Arguments
	registry := e.ExternalFunctions()
	if registry == nil {
		return e.newError(node, "external function registry not initialized")
	}

	signature, ok := registry.Signature(funcName)
	if !ok {
		return e.newError(node, "external function '%s' not found", funcName)
	}

	args := make([]Value, len(argExprs))
	for idx, arg := range argExprs {
		isVarParam := idx < len(signature.VarParams) && signature.VarParams[idx]
		if isVarParam {
			ref, err := e.prepareByRefArgument(arg, ctx)
			if err != nil {
				return e.newError(arg, "%s", err.Error())
			}
			args[idx] = ref
			continue
		}

		var val Value
		switch {
		case checked != nil:
			val = e.evalHostArgument(arg, idx, checked, ctx)
			if ctx.Exception() != nil {
				return e.nilValue()
			}
		case idx < len(signature.ParamTypes):
			expectedType, err := e.ResolveTypeFromAnnotation(signature.ParamTypes[idx], ctx)
			if err == nil {
				val = e.evalWithExpectedType(arg, expectedType, ctx)
			} else {
				val = e.Eval(arg, ctx)
			}
		default:
			val = e.Eval(arg, ctx)
		}
		if isError(val) {
			return val
		}
		args[idx] = captureArgument(val, idx, len(args), nil, ctx)
	}

	return e.callExternalFunctionViaEngineState("", funcName, args, node, ctx)
}

// Checked calls carry concrete record literal fields and the element
// context for every individual variadic argument.
func (e *Evaluator) evalHostArgument(arg ast.Expression, index int, fn *types.FunctionType, ctx *ExecutionContext) Value {
	val := e.evalWithExpectedType(arg, e.resolvedSemanticType(arg), ctx)
	if isError(val) || ctx.Exception() != nil {
		return val
	}
	expected := fn.VariadicType
	if !fn.IsVariadic || index < len(fn.Parameters)-1 {
		expected = fn.Parameters[index]
	}
	return e.convertHostArgument(val, expected, ctx)
}

// convertHostArgument applies the same value conversions accepted by the
// analyzer. A record passed to a Go map is converted field by field without
// changing the caller's storage, including when a field itself holds a map.
func (e *Evaluator) convertHostArgument(val Value, expected types.Type, ctx *ExecutionContext) Value {
	if dst, ok := expected.(*types.RecordType); ok && dst.MapElement != nil {
		if record, ok := val.(*runtime.RecordValue); ok {
			fields := make(map[string]Value, len(record.Fields))
			for key, field := range record.Fields {
				converted := e.convertHostArgument(field, dst.MapElement, ctx)
				if isError(converted) || ctx.Exception() != nil {
					return converted
				}
				fields[key] = converted
			}
			return &runtime.RecordValue{Fields: fields, RecordType: dst}
		}
	}
	converted, _ := e.TryImplicitConversion(val, expected, ctx)
	return converted
}

func (e *Evaluator) evalWithExpectedType(node ast.Node, expectedType types.Type, ctx *ExecutionContext) Value {
	if expectedType == nil {
		return e.Eval(node, ctx)
	}

	switch typed := types.GetUnderlyingType(expectedType).(type) {
	case *types.ArrayType:
		prev := ctx.ArrayTypeContext()
		ctx.SetArrayTypeContext(typed)
		defer ctx.SetArrayTypeContext(prev)
	case *types.RecordType:
		prev := ctx.RecordTypeContext()
		ctx.SetRecordTypeContext(typed)
		defer ctx.SetRecordTypeContext(prev)
	}

	return e.Eval(node, ctx)
}

// newOperandNode returns the AST node that denotes the constructed class for a
// `new` expression — the parenthesized operand when present, otherwise the bare
// class-name identifier. Used for error positioning.
func newOperandNode(node *ast.NewExpression) ast.Node {
	if node.Operand != nil {
		return node.Operand
	}
	if node.ClassName != nil {
		return node.ClassName
	}
	return node
}

// classInfoFromTypeName resolves a type name (possibly an alias) to the class
// info it denotes: a plain class type or a `class of X` metaclass. Returns nil
// when the name is not a class reference.
func (e *Evaluator) classInfoFromTypeName(node *ast.Identifier, ctx *ExecutionContext) runtime.IClassInfo {
	resolved, err := e.resolveTypeReference(node, node.Value, ctx)
	if err != nil || resolved == nil {
		return nil
	}
	className := ""
	switch tt := types.GetUnderlyingType(resolved).(type) {
	case *types.ClassOfType:
		if tt.ClassType != nil {
			className = tt.ClassType.Name
		}
	case *types.ClassType:
		className = tt.Name
	}
	if className == "" {
		return nil
	}
	if ci := e.typeSystem.LookupClass(className); ci != nil {
		if info, ok := ci.(runtime.IClassInfo); ok {
			return info
		}
	}
	return nil
}

// resolveNewMetaclass handles the class-reference forms of `new`:
//
//	new (expr)(args)   — Operand is an expression yielding a metaclass value
//	new classRefVar    — a bare identifier bound to a `class of` variable
//	new TAlias         — a bare identifier aliasing a class
//
// It returns the resolved class info and its runtime class name. handled is
// false for an ordinary `new ClassName(...)`, which the normal lookup path
// serves. isNil is true when the reference evaluated to a nil class reference
// (`var c: TClass; new c`), which the caller turns into a catchable
// "ClassType is nil" exception. Constructor dispatch then runs on the resolved
// (dynamic) class, so `r` holding TSubClass constructs TSubClass.
func (e *Evaluator) resolveNewMetaclass(node *ast.NewExpression, ctx *ExecutionContext) (info runtime.IClassInfo, name string, handled, isNil bool, errVal Value) {
	switch {
	case node.Operand != nil:
		val := e.Eval(node.Operand, ctx)
		if isError(val) {
			return nil, "", true, false, val
		}
		if cm, ok := val.(ClassMetaValue); ok {
			if ci := cm.GetClassInfo(); ci != nil {
				return ci, cm.GetClassName(), true, false, nil
			}
			return nil, "", true, true, nil
		}
		if _, ok := val.(*runtime.NilValue); ok {
			return nil, "", true, true, nil
		}
		// The operand may be a type/alias identifier that did not evaluate to a
		// metaclass value; resolve it as a type name.
		if id, ok := node.Operand.(*ast.Identifier); ok {
			if ci := e.classInfoFromTypeName(id, ctx); ci != nil {
				return ci, ci.GetName(), true, false, nil
			}
		}
		return nil, "", true, false, e.newError(node.Operand, "'new' requires a class reference")

	case node.ClassName != nil:
		// Attribute shorthand keeps its written spelling. Construct the exact
		// class selected by the checker, including for imported specializations.
		if node.Token.Type == token.LBRACK {
			if typ, ok := e.resolvedSemanticType(node).(*types.ClassType); ok {
				if ctx.RTTI != nil {
					if class := ctx.RTTI.ByType[typ]; class != nil {
						return class, typ.Name, true, false, nil
					}
				}
				if class := e.lookupVisibleClass(typ.Name, ctx); class != nil {
					return class, typ.Name, true, false, nil
				}
			}
			return nil, "", true, false, e.newError(node, "unknown attribute class %q", node.ClassName.Value)
		}
		name := node.ClassName.Value
		if e.lookupVisibleClass(name, ctx) != nil {
			return nil, "", false, false, nil // ordinary class name — normal path
		}
		if v, ok := ctx.Env().Get(name); ok {
			if cm, ok := v.(ClassMetaValue); ok {
				if ci := cm.GetClassInfo(); ci != nil {
					return ci, cm.GetClassName(), true, false, nil
				}
			}
			if _, ok := v.(*runtime.NilValue); ok {
				return nil, "", true, true, nil
			}
		}
		if ci := e.classInfoFromTypeName(node.ClassName, ctx); ci != nil {
			return ci, ci.GetName(), true, false, nil
		}
		return nil, "", false, false, nil // let the normal path report "not found"
	}
	return nil, "", false, false, nil
}

// VisitNewExpression evaluates a 'new' expression (object instantiation).
// Handles class lookup, field initialization, and constructor execution.
// Validates abstract/external classes and supports implicit parameterless constructors.
// declaringClassOfCurrentMethod returns the class that lexically declares the
// method being executed, or nil when there is none or it is not registered.
func (e *Evaluator) declaringClassOfCurrentMethod(ctx *ExecutionContext) runtime.IClassInfo {
	declaring := currentMethodClassName(ctx)
	if declaring == "" {
		return nil
	}
	return e.lookupVisibleClass(declaring, ctx)
}

// lookupNestedClassInHierarchy applies nestedIn to a class and its ancestors,
// returning the first nested type found.
func (e *Evaluator) lookupNestedClassInHierarchy(start runtime.IClassInfo, nestedIn func(ClassMetaValue) any) any {
	for info := start; info != nil; info = info.GetParent() {
		classValue, err := e.typeSystem.CreateClassValue(info.GetName())
		if err != nil || classValue == nil {
			continue
		}
		classMeta, ok := classValue.(ClassMetaValue)
		if !ok {
			continue
		}
		if nested := nestedIn(classMeta); nested != nil {
			return nested
		}
	}
	return nil
}

// lookupNestedClassInScope resolves a class name against the nested types of the
// class currently executing, which shadow a global class of the same name.
// Returns nil when the name is not a nested type in scope.
func (e *Evaluator) lookupNestedClassInScope(className string, ctx *ExecutionContext) any {
	if ctx == nil || ctx.Env() == nil {
		return nil
	}

	nestedIn := func(meta ClassMetaValue) any {
		if meta == nil {
			return nil
		}
		nested, ok := meta.GetNestedClass(className).(ClassMetaValue)
		if !ok || nested == nil {
			return nil
		}
		return nested.GetClassInfo()
	}

	// A nested type name is resolved lexically: it is in scope for the class
	// that declares the executing method and for that class's ancestors. The
	// receiver's dynamic class must not take part, or an inherited base method
	// naming a global class would pick up a same-named nested type declared by
	// the derived class it happens to run on.
	if declaringInfo := e.declaringClassOfCurrentMethod(ctx); declaringInfo != nil {
		return e.lookupNestedClassInHierarchy(declaringInfo, nestedIn)
	}

	// No declaring class recorded or resolvable (e.g. a class-expression
	// context): fall back to the class currently bound for member resolution.
	if currentClassRaw, ok := ctx.Env().Get("__CurrentClass__"); ok {
		if classMeta, ok := currentClassRaw.(ClassMetaValue); ok {
			if info := nestedIn(classMeta); info != nil {
				return info
			}
		}
	}

	if selfRaw, ok := ctx.Env().Get("Self"); ok {
		if objVal, ok := selfRaw.(ObjectValue); ok {
			if classMeta, ok := objVal.GetClassType().(ClassMetaValue); ok {
				if info := nestedIn(classMeta); info != nil {
					return info
				}
			}
		}
	}

	return nil
}

// A checked call keeps its static constructor name through metaclass
// dispatch. For an unchecked new, prefer a class's own default or Create
// before looking at its parent. A written .Create always names Create.
func (e *Evaluator) constructorName(node *ast.NewExpression, class runtime.IClassInfo) string {
	if binding, ok := e.overloadBinding(node); ok && binding.Method != nil && binding.Method.IsConstructor && binding.Signature.Name != "" {
		return binding.Signature.Name
	}
	if !node.ConstructorPos.IsValid() {
		for current := class; current != nil; current = current.GetParent() {
			if name := current.GetDefaultConstructor(); name != "" {
				return name
			}
			if create := current.GetConstructor("Create"); create != nil && create.Owner == current {
				break
			}
		}
	}
	return "Create"
}

func (e *Evaluator) VisitNewExpression(node *ast.NewExpression, ctx *ExecutionContext) Value {
	var className string
	var classInfoAny any

	// Class-reference forms: new (expr)(args), new classRefVar, new TAlias.
	// These resolve the constructed class from a metaclass value / alias rather
	// than a bare class name in the registry.
	metaInfo, metaName, metaHandled, metaNil, metaErr := e.resolveNewMetaclass(node, ctx)
	if metaErr != nil {
		return metaErr
	}
	if metaNil {
		// `var c: TClass; new c` with a nil class reference raises a catchable
		// exception positioned at the class-reference operand.
		return e.newError(newOperandNode(node), "ClassType is nil")
	}
	if metaHandled {
		classInfoAny = metaInfo
		className = metaName
	} else {
		className = node.ClassName.Value
	}

	// Evaluate arguments once, in source order, preserving checked parameter modes.
	// Deferred until the constructor declaration is known so that var/lazy
	// parameters can be wrapped instead (see below).
	argsEvaluated := false
	var args []Value
	evalConstructorArgs := func() Value {
		if argsEvaluated {
			return nil
		}
		argsEvaluated = true
		if binding, ok := e.overloadBinding(node); ok && binding.Method != nil && binding.Declaration != nil {
			var err error
			_, args, err = e.prepareRoutineCall(className, []*ast.FunctionDecl{binding.Declaration}, node.Arguments, node, ctx)
			if ctx.Exception() != nil {
				return e.nilValue()
			}
			if err != nil {
				return e.callPreparationError(node, err)
			}
			return nil
		}
		var failure Value
		args, failure = e.evalValueArguments(node.Arguments, ctx)
		return failure
	}

	// Look up the class (unless a metaclass reference already resolved it). A
	// nested type of the class being executed shadows a global class of the
	// same name, so it has to be tried first.
	if classInfoAny == nil {
		classInfoAny = e.lookupNestedClassInScope(className, ctx)
	}

	// `new ByteBuffer` instantiates the built-in buffer type, which has no entry
	// in the class registry. A user class of the same name wins — including a
	// nested one, which the lookup above has already resolved.
	if classInfoAny == nil && ident.Equal(className, "ByteBuffer") && e.typeSystem.LookupClass(className) == nil {
		// There is no constructor overload taking arguments; reject them here so
		// the call never looks like it silently discarded its operands.
		if len(node.Arguments) > 0 {
			return e.newError(node, "'ByteBuffer' has no constructor that accepts %d arguments", len(node.Arguments))
		}
		return runtime.NewByteBufferValue()
	}

	// Look up class in type system (unless a metaclass reference already resolved it)
	if classInfoAny == nil {
		classInfoAny = e.lookupVisibleClass(className, ctx)
	}
	if classInfoAny == nil {
		if recordTypeRaw := e.typeSystem.LookupRecord(className); recordTypeRaw != nil {
			if recordTypeRaw.HasStaticMethod("Create") {
				if errVal := evalConstructorArgs(); errVal != nil {
					return errVal
				}
				return e.callRecordStaticMethod(recordTypeRaw, "Create", args, node, ctx)
			}
		}
		if node.ConstructorPos.Line > 0 {
			if receiver, found := ctx.Env().Get(className); found {
				if meta, ok := receiver.(*runtime.TypeMetaValue); ok {
					if method, bound := e.boundHelperMethod(node, "Create"); bound {
						return e.evalSelectedHelperCall(method, meta, node.Arguments, node, ctx)
					}
					if helper := e.FindHelperMethod(ctx, meta, "Create"); helper != nil && helper.Method != nil && helper.Method.IsClassMethod {
						methodToken := node.ClassName.Token
						methodToken.Pos = node.ConstructorPos
						methodToken.Literal = "Create"
						return e.VisitMethodCallExpression(&ast.MethodCallExpression{
							BaseNode:  node.BaseNode,
							Object:    node.ClassName,
							Method:    &ast.Identifier{BaseNode: ast.BaseNode{Token: methodToken}, Value: "Create"},
							Arguments: node.Arguments,
						}, ctx)
					}
				}
			}
		}
		return e.newError(node, "class '%s' not found", className)
	}

	classInfo, ok := classInfoAny.(runtime.IClassInfo)
	if !ok {
		return e.newError(node, "class '%s' has invalid type", className)
	}

	// The "TClass.Create(args)" sugar (node token is the class name, not "new")
	// can resolve to a class method named Create rather than a constructor.
	if node.Token.Type != token.LBRACK && !ident.Equal(node.Token.Literal, "new") {
		if classOverloads := classInfo.GetClassMethodOverloads("Create"); len(classOverloads) > 0 {
			if errVal := evalConstructorArgs(); errVal != nil {
				return errVal
			}
			merged := append(classInfo.GetConstructorOverloads("Create"), classOverloads...)
			if selected, err := e.selectConstructorOverload(classInfo.GetName(), "Create", merged, args, node, ctx); err == nil &&
				selected.IsClassMethod && !selected.IsConstructor {
				classValAny, cvErr := e.typeSystem.CreateClassValue(classInfo.GetName())
				if cvErr != nil {
					return e.newError(node, "failed to get class value: %s", cvErr.Error())
				}
				if cm, ok := classValAny.(ClassMetaValue); ok {
					return e.executeClassMethodDirect(cm, selected, args, node, ctx)
				}
			}
		}
	}

	// Validate class can be instantiated
	if classInfo.IsAbstract() {
		return e.newError(node, errors.AbstractClassMessage)
	}
	if classInfo.IsExternal() {
		return e.newError(node, "cannot instantiate external class '%s' - external classes are not supported", className)
	}

	ctorName := e.constructorName(node, classInfo)

	// Execute constructor: when the declaration is unambiguous and declares
	// var/lazy parameters, wrap the arguments (by-ref references / lazy
	// thunks) so writes inside the constructor reach the caller's variable
	// (see fixture oop_field). Otherwise evaluate them by value.
	constructor := runtime.MethodDeclaration(classInfo.GetConstructor(ctorName))
	if constructor != nil && !constructor.IsOverload && len(constructor.Parameters) == len(node.Arguments) && hasVarOrLazyParams(constructor) {
		preparedArgs, err := e.prepareArgsForParameters(constructor.Parameters, node.Arguments, ctx)
		if err != nil {
			return e.newError(node, "%s", err.Error())
		}
		args = preparedArgs
		argsEvaluated = true
	} else if errVal := evalConstructorArgs(); errVal != nil {
		return errVal
	}

	// Create object instance
	obj := runtime.NewObjectInstance(classInfo)

	if initErr := e.initializeObjectFields(classInfo, obj, node, ctx); initErr != nil {
		return initErr
	}

	if constructor != nil {
		if err := e.executeConstructorForObject(obj, ctorName, args, node, ctx); err != nil {
			return e.newError(node, "constructor failed: %v", err)
		}
	} else if len(args) == 1 && e.typeSystem.IsClassDescendantOf(className, "Exception") {
		if strVal, ok := args[0].(*runtime.StringValue); ok {
			obj.SetField("Message", &runtime.StringValue{Value: strVal.Value})
		} else {
			obj.SetField("Message", &runtime.StringValue{Value: args[0].String()})
		}
	} else if len(args) == 2 && e.typeSystem.IsClassDescendantOf(className, "EDelphi") {
		obj.SetFieldFromClass("FExceptionClass", args[0], "EDelphi")
		obj.SetFieldFromClass("Message", args[1], "Exception")
	} else if len(args) == 2 && e.typeSystem.IsClassDescendantOf(className, "EHost") {
		excClass := args[0].String()
		if strVal, ok := args[0].(*runtime.StringValue); ok {
			excClass = strVal.Value
		}
		message := args[1].String()
		if strVal, ok := args[1].(*runtime.StringValue); ok {
			message = strVal.Value
		}
		obj.SetField("ExceptionClass", &runtime.StringValue{Value: excClass})
		obj.SetField("Message", &runtime.StringValue{Value: message})
	} else if len(args) > 0 {
		obj.ReleaseFields()
		return e.newError(node, "no constructor found for class '%s' with %d arguments", className, len(args))
	}

	if ctx.Exception() != nil {
		return e.nilValue()
	}
	return obj
}

// VisitNewArrayExpression evaluates a new array expression.
// Resolves element type, evaluates dimensions, and creates multi-dimensional array.
func (e *Evaluator) VisitNewArrayExpression(node *ast.NewArrayExpression, ctx *ExecutionContext) Value {
	if node == nil {
		return e.newError(node, "nil new array expression")
	}
	if node.ElementTypeName == nil {
		return e.newError(node, "new array expression missing element type")
	}

	// Resolve element type
	elementTypeName := node.ElementTypeName.Value
	elementType, typeErr := e.resolveTypeReference(node.ElementTypeName, elementTypeName, ctx)
	if typeErr != nil {
		return e.newError(node, "unknown element type '%s': %s", elementTypeName, typeErr)
	}

	// Evaluate dimensions
	dimensions, evalErr := e.evaluateDimensions(node.Dimensions, ctx, node)
	if evalErr != nil {
		return evalErr
	}

	return e.CreateMultiDimArray(elementType, dimensions, ctx)
}

// VisitLambdaExpression evaluates a lambda expression (closure).
// Captures the current environment in the lambda's closure.
func (e *Evaluator) VisitLambdaExpression(node *ast.LambdaExpression, ctx *ExecutionContext) Value {
	// Keep the checked signature when the closure becomes a value, including
	// inside typed array literals whose elements are coerced after evaluation.
	closure := &runtime.FunctionPointerValue{Lambda: node, Closure: ctx.Env()}
	if info := e.SemanticInfo(); info != nil {
		if signature, ok := info.GetResolvedType(node).(*types.FunctionPointerType); ok {
			closure.PointerType = signature
		}
	}
	e.captureClosure(closure, ctx.Env(), ctx)
	return closure
}
