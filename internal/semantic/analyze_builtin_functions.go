package semantic

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// ============================================================================
// Built-in Function Analysis
// ============================================================================

// analyzeBuiltinFunction analyzes built-in function calls.
// Returns (resultType, true) if the function is a recognized built-in,
// or (nil, false) if it's not a built-in function.
func (a *Analyzer) analyzeBuiltinFunction(name string, args []ast.Expression, callExpr *ast.CallExpression) (types.Type, bool) {
	// Normalize function name to lowercase for case-insensitive matching
	lowerName := ident.Normalize(name)

	// AST-dependent and polymorphic intrinsics retain explicit analyzers.
	// Ordinary calls consume registry signatures and diagnostic policies.

	// Emit a hint when the case of a built-in differs from its declaration.
	if lowerName == "assigned" && name != "Assigned" {
		if identifier, ok := callExpr.Function.(*ast.Identifier); ok {
			a.addIdentifierCaseHint(identifier, "Assigned")
		}
	}

	// Dispatch only where specialized semantic rules are needed.
	switch lowerName {
	// These calls have dedicated analysis later in analyzeFunctionCall. Their
	// result depends on argument types (array elements or the accumulator), or
	// their AST/diagnostic rules require that path before ordinary validation.
	case "map", "filter", "reduce", "foreach", "every", "some", "find", "findindex", "slice",
		"getcallstack", "assert":
		return nil, false

	// FloatToStrF is a compile-time compatibility intrinsic without a runtime
	// implementation or callable registry entry.
	case "floattostrf":
		return a.analyzeFloatToStrF(args, callExpr), true
	case "trystrtoint":
		return a.analyzeTryStrToInt(args, callExpr), true
	case "trystrtofloat":
		return a.analyzeTryStrToFloat(args, callExpr), true
	case "default":
		return a.analyzeDefault(args, callExpr), true
	case "sizeof":
		callee, ok := callExpr.Function.(*ast.Identifier)
		if !ok {
			return nil, false
		}
		return a.analyzeSizeOf(callee, callExpr), true
	// Compile-time predicates: resolved during analysis and folded to a constant.
	case "declared":
		return a.analyzeDeclared(name, args, callExpr), true
	case "conditionaldefined":
		return a.analyzeConditionalDefined(name, args, callExpr), true
	case "assigned":
		return a.analyzeAssigned(name, args, callExpr), true
	case "charat":
		return a.analyzeCharAt(args, callExpr), true

	// Array Functions
	case "low":
		return a.analyzeBound("Low", args, callExpr), true
	case "high":
		return a.analyzeBound("High", args, callExpr), true
	case "setlength":
		return a.analyzeSetLength(args, callExpr), true
	case "add":
		return a.analyzeAdd(args, callExpr), true
	case "delete":
		return a.analyzeDelete(args, callExpr), true
	case "include", "exclude":
		return a.analyzeIncludeExclude(name, args, callExpr), true

	// String Functions
	case "length":
		return a.analyzeLength(args, callExpr), true
	case "copy":
		return a.analyzeCopy(args, callExpr), true
	case "concat":
		return a.analyzeConcat(args, callExpr), true
	case "stringofchar":
		return a.analyzeStringOfChar(args, callExpr), true
	case "format":
		return a.analyzeFormat(args, callExpr), true
	case "insert":
		return a.analyzeInsert(args, callExpr), true

	// Math Functions - Basic
	case "abs":
		return a.analyzeAbs(args, callExpr), true
	case "min":
		return a.analyzeMin(args, callExpr), true
	case "max":
		return a.analyzeMax(args, callExpr), true
	case "sqr":
		return a.analyzeSqr(args, callExpr), true

	// By-reference arithmetic
	case "divmod":
		return a.analyzeDivMod(args, callExpr), true

	// Math Functions - Ordinal
	case "inc":
		return a.analyzeInc(args, callExpr), true
	case "dec":
		return a.analyzeDec(args, callExpr), true
	case "succ":
		return a.analyzeSucc(args, callExpr), true
	case "pred":
		return a.analyzePred(args, callExpr), true
	case "swap":
		return a.analyzeSwap(args, callExpr), true

	// Date/Time Functions - Decoding
	case "decodedate":
		return a.analyzeDecodeDate(args, callExpr), true
	case "decodetime":
		return a.analyzeDecodeTime(args, callExpr), true

	// Variant Functions
	case "vartype":
		return a.analyzeVarType(args, callExpr), true
	case "vartostr":
		return a.analyzeVarToStr(args, callExpr)

	// Integer() reaches a set through the conversion registry rather than the
	// type-cast path, so the set's bitmask-width rule is applied here.
	case "integer":
		if len(args) == 0 && callExpr.ParenPos.IsValid() {
			// Let empty casts report a missing operand at the closing token.
			return nil, false
		}
		result, handled := a.analyzeRegisteredBuiltin(name, args, callExpr)
		if handled && len(args) == 1 {
			if argType := a.semanticInfo.GetResolvedType(args[0]); argType != nil {
				source := types.GetUnderlyingType(argType)
				if setType, isSet := source.(*types.SetType); isSet {
					a.checkSetIntegerCastWidth(setType, args[0].Pos())
				} else if message := scalarCastError(source, types.INTEGER); message != "" {
					a.addStructuredError(NewGenericError(expressionStart(args[0]), message))
				}
			}
		}
		return result, handled

	default:
		return a.analyzeRegisteredBuiltin(name, args, callExpr)
	}
}

// getBuiltinReturnType looks up the declared result without analyzing arguments.
// Intrinsics without runtime signatures retain their compile-time result here.
func (a *Analyzer) getBuiltinReturnType(name string) (types.Type, bool) {
	switch ident.Normalize(name) {
	case "sizeof":
		return types.INTEGER, true
	case "floattostrf":
		return types.STRING, true
	case "trystrtoint", "trystrtofloat", "declared", "conditionaldefined":
		return types.BOOLEAN, true
	case "default":
		return types.VARIANT, true
	case "include", "exclude", "insert", "divmod", "inc", "dec", "swap", "decodedate", "decodetime":
		return types.VOID, true
	}
	signature, ok := a.builtinRegistry.GetSignature(name)
	if !ok {
		return nil, false
	}
	if signature.ReturnType == nil {
		return types.VOID, true
	}
	return signature.ReturnType, true
}

// analyzeSizeOf follows ReadSpecialFunction. Check the expression normally
// but retain only its static slot count for evaluation and code generation.
func (a *Analyzer) analyzeSizeOf(callee *ast.Identifier, call *ast.CallExpression) types.Type {
	a.addIdentifierCaseHint(callee, "SizeOf")
	args := call.Arguments
	if len(args) == 0 {
		a.addPunctuationStop(call.Token.Pos, "Expression expected")
		return types.INTEGER
	}
	mark := len(a.errors)
	typ := a.analyzeExpression(args[0])
	operand := ungroupOperand(args[0])
	if id, ok := operand.(*ast.Identifier); ok && a.isBareTypeValue(id) {
		if _, intf := types.GetUnderlyingType(typ).(*types.InterfaceType); !intf {
			a.addStructuredError(NewGenericError(identifierLookaheadPos(id), `"(" expected`))
		}
	}
	if !a.errorsSince(mark) {
		typ = a.readValueOperand(operand, typ, operand.Pos())
	}
	if !a.errorsSince(mark) {
		slots, ok := types.VariantSlots(typ)
		if !ok {
			a.addCompilerStop(NewInvalidOperandsError(expressionStart(args[0])))
		}
		a.semanticInfo.SetFoldedInteger(callee, slots)
	}
	if len(args) > 1 {
		a.stopExtraIntrinsicArgument(args, call.ArgumentCommas, 1)
	}
	return types.INTEGER
}

// analyzeAssigned checks that Assigned's argument is something that can be
// unassigned: an object, interface, class reference, routine or nil (a Variant
// is only known at run time). Anything else is DWScript's `Invalid argument
// type`, anchored on the argument (FailureScripts/assigned). A call with the
// wrong argument count keeps the registry's arity diagnostics.
func (a *Analyzer) analyzeAssigned(name string, args []ast.Expression, callExpr *ast.CallExpression) types.Type {
	if len(args) != 1 {
		result, _ := a.analyzeRegisteredBuiltin(name, args, callExpr)
		return result
	}
	mark := len(a.errors)
	argType := a.analyzeExpression(args[0])
	if argType == nil || a.errorsSince(mark) {
		return types.BOOLEAN
	}
	switch types.GetUnderlyingType(argType).(type) {
	case *types.ClassType, *types.InterfaceType, *types.ClassOfType, *types.NilType,
		*types.FunctionPointerType, *types.MethodPointerType, *types.FunctionType, *types.VariantType:
	default:
		a.reportInvalidSpecialArgument(args[0], argType)
	}
	return types.BOOLEAN
}

// reportInvalidSpecialArgument follows ReadSpecialFunction. A procedure call
// has no operand type and stops compilation. A value of an unsupported type
// allows subsequent checks to run.
func (a *Analyzer) reportInvalidSpecialArgument(arg ast.Expression, typ types.Type) {
	pos := expressionStart(arg)
	if typ == types.VOID {
		a.addCompilerStop(NewInvalidOperandsError(pos))
	}
	a.addError("Invalid argument type at %s", pos.String())
}
