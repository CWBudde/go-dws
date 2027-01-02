package semantic

import (
	"cmp"
	"strings"

	"github.com/cwbudde/go-dws/internal/errors"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

type hostCallSet struct {
	bindings       map[*ast.Identifier]*types.FunctionType
	unitReferences map[*ast.Identifier]*types.FunctionType
}

// SetHostFunctions installs the immutable signature snapshot shared by the
// program and its units. Each analyzer records its lookups in calls.
func (a *Analyzer) SetHostFunctions(functions map[string]*types.FunctionType, calls map[*ast.Identifier]*types.FunctionType) {
	a.hostFunctions = functions
	a.hostCalls = nil
	if calls != nil {
		a.hostCalls = &hostCallSet{bindings: calls}
	}
}

// SetHostUnit scopes this analyzer's external routines to a single host unit.
func (a *Analyzer) SetHostUnit(name string) { a.hostUnit = name }

// An external declaration resolves as a script routine, so it never goes
// through hostFunction. Record only the selected declaration at each call
// or reference. Unused declarations and shadowed names need no grant.
func (a *Analyzer) recordExternalReference(id *ast.Identifier, typ types.Type) {
	fn, ok := typ.(*types.FunctionType)
	if !ok || a.hostCalls == nil {
		return
	}
	if a.hostCalls.unitReferences != nil {
		// In an implementation cycle the peer's public signature can
		// acquire its external name after we have selected this overload.
		a.hostCalls.unitReferences[id] = fn
		return
	}
	a.recordDeclaredHostCall(id, fn)
}

// ResolveUnitHostCalls publishes selected bindings after every unit body
// has been linked to its public signature, including implementation cycles.
func (a *Analyzer) ResolveUnitHostCalls() {
	if a.hostCalls == nil {
		return
	}
	for id, fn := range a.hostCalls.unitReferences {
		a.recordDeclaredHostCall(id, fn)
	}
	a.hostCalls.unitReferences = nil
}

func (a *Analyzer) recordDeclaredHostCall(id *ast.Identifier, fn *types.FunctionType) {
	// Unit bindings are checked as a group when the unit is installed.
	if fn.ExternalName == "" || fn.ExternalUnit != "" {
		return
	}
	// A declared routine passes its final dynamic array as one
	// argument. Only direct Go calls spread a variadic tail.
	if fn.IsVariadic {
		declared := *fn
		declared.IsVariadic, declared.VariadicType = false, nil
		fn = &declared
	}
	a.hostCalls.bindings[id] = fn
}

// hostFunction follows VisitCallExpression: special calls that prepare their
// own arguments take precedence over Go, ordinary builtins come afterwards.
func (a *Analyzer) hostFunction(callee *ast.Identifier, argc int) *types.FunctionType {
	if a.hostCalls == nil && len(a.hostFunctions) == 0 {
		return nil
	}
	key := ident.Normalize(callee.Value)
	switch key {
	case "inc", "dec", "setlength", "insert", "swap", "varclear", "include", "exclude", "divmod",
		"declared", "conditionaldefined", "sizeof", "tryreadglobalvar", "readprivatevar", "globalqueuepull",
		"globalqueuepop", "globalqueuefirst", "globalqueuepeek", "trystrtoint", "trystrtofloat",
		"decodedate", "decodetime":
		return nil
	case "currentsourcecodelocation", "callersourcecodelocation", "currentstacktrace":
		if argc == 0 {
			return nil
		}
	case "delete":
		if argc == 3 {
			return nil
		}
	}
	sig := a.hostFunctions[key]
	if a.hostCalls != nil {
		// A miss matters too. A later registration could intercept a
		// builtin that was selected when this call was checked.
		a.hostCalls.bindings[callee] = sig
	}
	return sig
}

func (a *Analyzer) analyzeHostCall(callee *ast.Identifier, expr *ast.CallExpression) (types.Type, bool) {
	host := a.hostFunction(callee, len(expr.Arguments))
	if host == nil {
		return nil, false
	}
	// A Go object wrapper supplies only a class name. Bind the result to
	// this program's declaration so inferred values retain their members
	// and ancestry. The registered signature is shared by all programs.
	if result, ok := host.ReturnType.(*types.ClassType); ok {
		if class := a.getClassType(result.Name); class != nil && result.Equals(class) {
			resolved := *host
			resolved.ReturnType = class
			host = &resolved
		}
	}
	a.addIdentifierCaseHint(callee, host.Name)
	a.semanticInfo.SetResolvedType(callee, host)
	if a.inUnitDecl || len(a.unitSymbols) > 0 {
		a.semanticInfo.SetUnitRoutine(callee, nil)
	}
	return a.checkFunctionArguments(expr, callee, host, nil, false), true
}

func (a *Analyzer) argumentMatchesParameter(argType, paramType types.Type, strict bool) bool {
	if _, valueless := types.GetUnderlyingType(argType).(*types.VoidType); valueless {
		return false
	}
	if strict {
		return types.IsIdentical(argType, paramType)
	}
	return a.canAssign(argType, paramType) || a.canWidenClassArray(argType, paramType)
}

// addArgumentTypeError reports an argument that does not fit its parameter in
// DWScript's words, anchored on the argument. The index is 0-based. A
// procedure call has no value to name, so it draws the short sentence without
// "instead of" (FailureScripts/use_proc_result2, assign_untyped).
func (a *Analyzer) addArgumentTypeError(index int, expected string, got types.Type, pos token.Position) {
	if _, valueless := got.(*types.VoidType); valueless {
		a.addError("%s", errors.FormatValuelessArgumentError(index, expected, pos.Line, pos.Column))
		return
	}
	a.addError("%s", errors.FormatArgumentError(index, expected, got.String(), pos.Line, pos.Column))
}

// analyzeCallArgument analyzes one argument in the context of its parameter
// and reports a mismatch with addArgumentTypeError. An argument whose own
// analysis already failed is not checked again.
func (a *Analyzer) analyzeCallArgument(index int, arg ast.Expression, expected types.Type, strict ...bool) {
	a.analyzeCallArgumentAt(index, arg, expected, arg.Pos(), len(strict) > 0 && strict[0])
}

// analyzeSelfCallArgument is analyzeCallArgument for a record instance method
// or a helper method, whose receiver DWScript passes as argument 0. The
// reported index is therefore one past the written one, and DWScript looks the
// anchor up in the written arguments' positions by that shifted index: the
// next written argument, or the call when there is none
// (HelpersFail/function_helper: `('hello').Test2(456)` → Argument 1 at Test2).
func (a *Analyzer) analyzeSelfCallArgument(index int, args []ast.Expression, expected types.Type, callPos token.Position, strict ...bool) {
	pos := callPos
	if index+1 < len(args) {
		pos = args[index+1].Pos()
	}
	a.analyzeCallArgumentAt(index+1, args[index], expected, pos, len(strict) > 0 && strict[0])
}

func (a *Analyzer) analyzeCallArgumentAt(index int, arg ast.Expression, expected types.Type, pos token.Position, strict bool) {
	mark := len(a.errors)
	argType := a.analyzeArgumentForParameter(arg, expected, strict)
	if argType != nil && expected != nil && !a.errorsSince(mark) && !a.argumentMatchesParameter(argType, expected, strict) {
		a.addArgumentTypeError(index, semanticTypeNameForDiagnostic(expected), argType, pos)
	}
}

// checkArrayOfConstArgument checks a non-literal argument to an
// ARRAY_OF_CONST parameter; anything that is no array at all is reported at
// the call. When the parameter was declared `array of const` (open), DWScript's
// TOpenArraySymbol.IsCompatible admits only static arrays and open arrays, so
// a dynamic array is reported at the argument (FailureScripts/open_array2). A
// `const` parameter declared `array of Variant` is a dynamic array and takes
// one (ArrayPass/array_concat2).
func (a *Analyzer) checkArrayOfConstArgument(index int, expected string, open bool, arg ast.Expression, argType types.Type, callPos token.Position) {
	array, isArray := types.GetUnderlyingType(argType).(*types.ArrayType)
	switch {
	case !isArray:
		a.addArgumentTypeError(index, expected, argType, callPos)
	case open && array.IsDynamic() && !isArrayOfConstType(array):
		a.addArgumentTypeError(index, expected, argType, arg.Pos())
	}
}

// isProcedureCall reports whether an argument is syntactically a call — an
// explicit call, or a bare name that resolves to a routine and so is an
// implicit one. Only such an argument is known to be valueless when it types
// as void.
func (a *Analyzer) isProcedureCall(arg ast.Expression) bool {
	if a.semanticInfo.IsImplicitCall(arg) {
		return true
	}
	switch e := arg.(type) {
	case *ast.GroupedExpression:
		return a.isProcedureCall(e.Expression)
	case *ast.CallExpression, *ast.MethodCallExpression:
		return true
	case *ast.Identifier:
		sym, ok := a.symbols.Resolve(e.Value)
		if !ok {
			return false
		}
		_, isRoutine := sym.Type.(*types.FunctionType)
		return isRoutine
	}
	return false
}

// errorsSince reports whether an error (not a hint or warning) was recorded
// after the first `mark` diagnostics. An argument whose own analysis failed has
// already been reported; checking its fallback type against the parameter would
// only repeat the failure (FailureScripts/method_param_error*).
func (a *Analyzer) errorsSince(mark int) bool {
	for _, diagnostic := range a.errors[mark:] {
		if !strings.HasPrefix(diagnostic, "Hint: ") && !strings.HasPrefix(diagnostic, "Warning: ") {
			return true
		}
	}
	return false
}

func (a *Analyzer) analyzeArgumentForParameter(arg ast.Expression, paramType types.Type, strict bool) types.Type {
	if strict {
		return a.analyzeExpression(arg)
	}
	actual := a.analyzeExpressionWithExpectedType(arg, paramType)
	if paramType != nil && !types.IsPointerType(paramType) {
		return a.readBareStoredCallback(arg, actual)
	}
	return actual
}

// analyzeTruncatedCall handles any call form the parser marked as truncated: a
// compiler stop cut its argument list short. Upstream's ReadArguments compiles
// each argument as it reads it, so the completed arguments the parser kept are
// analyzed once the callee lookup has succeeded. No argument-count,
// argument-type or end-of-program checks run on an interrupted call.
func (a *Analyzer) analyzeTruncatedCall(args []ast.Expression) types.Type {
	a.skipEndOfProgramChecks = true
	previous := a.inTruncatedArgument
	defer func() { a.inTruncatedArgument = previous }()
	a.inTruncatedArgument = true
	for _, arg := range args {
		a.analyzeExpression(arg)
	}
	return nil
}

func (a *Analyzer) analyzeCallExpression(expr *ast.CallExpression) types.Type {
	if expr.Truncated {
		if name, ok := expr.Function.(*ast.Identifier); ok && expr.Interruption != nil {
			if result, handled := a.analyzeImplicitPropertyCompatibilityRead(expr, name, nil); handled {
				return result
			}
			if expr.Interruption.ByDirective {
				a.stopAnalysis()
			}
			a.stopAtCallBoundary(expr.ParenPos, expr.Interruption.First)
		}
		if member, ok := ungroupOperand(expr.Function).(*ast.MemberAccessExpression); ok {
			a.bindTruncatedUnitCall(member.Object, member.Member)
		}
		return a.analyzeTruncatedCall(expr.Arguments)
	}
	// The parser represents old P(...) with old P as the callee. ReadNameOld
	// checks the complete call and substitutes a Variant for a missing value.
	if old, ok := expr.Function.(*ast.OldExpression); ok && old.Identifier != nil {
		call := *expr
		call.Function = old.Identifier
		mark := len(a.errors)
		result := a.analyzeCallExpression(&call)
		if result == types.VOID || result == nil && !a.errorsSince(mark) {
			a.addStructuredError(NewGenericError(expr.End(), "Function or value expected"))
			return types.VARIANT
		}
		return result
	}
	// Handle member access expressions (method calls like obj.Method())
	if memberAccess, ok := expr.Function.(*ast.MemberAccessExpression); ok {
		if name, symbols := a.unitReceiver(memberAccess.Object); symbols != nil {
			typ := symbols.exportedType(memberAccess.Member.Value)
			if _, class := typ.(*types.ClassType); class || typ == types.BigInteger {
				a.semanticInfo.SetResolvedType(memberAccess.Member, typ)
				if target, handled := a.analyzeTypeCast(name+"."+memberAccess.Member.Value, expr.Arguments, expr); handled {
					return target
				}
			}
			// Reuse regular call checking, including overloads and defaults, in the unit namespace.
			oldSymbols := a.symbols
			a.symbols = NewEnclosedSymbolTable(oldSymbols)
			if symbol, found := symbols.symbols.Get(memberAccess.Member.Value); found {
				if symbol.storageUnit != "" {
					a.semanticInfo.SetUnitStorage(memberAccess.Member, symbol.storageUnit)
				}
				a.symbols.symbols.Set(memberAccess.Member.Value, symbol)
			} else {
				a.symbols = oldSymbols
				a.addCompilerStop(NewUnknownNameError(memberAccess.Member.Token.Pos, name+"."+memberAccess.Member.Value))
				return nil
			}
			defer func() { a.symbols = oldSymbols }()
			call := *expr
			call.Function = memberAccess.Member
			return a.analyzeCallExpression(&call)
		}
		// JSON namespace calls (JSON.Parse/Stringify/...) must be recognized before
		// the `JSON` identifier is analyzed as an ordinary (undefined) symbol.
		if a.isJSONNamespace(memberAccess.Object) {
			return a.analyzeJSONNamespaceResult(memberAccess.Object, memberAccess.Member.Value, expr.Arguments)
		}
		if unit := a.builtinNamespace(memberAccess.Object); unit != "" {
			return a.analyzeUnitBuiltinCall(unit, memberAccess.Object, memberAccess.Member, expr)
		}

		objectType := a.analyzeExpression(memberAccess.Object)
		if objectType == nil {
			return nil
		}

		if a.filterScript && types.GetUnderlyingType(objectType) == types.VARIANT {
			return a.analyzeScriptCall(expr.Arguments)
		}
		// Method call on a JSONVariant receiver (v.TypeName(), v.Add(x), ...).
		if types.IsJSONVariant(objectType) {
			return a.analyzeJSONMethodResult(memberAccess.Member.Value, expr.Arguments, expr.ParenPos)
		}
		// Method call on a ByteBuffer receiver spelled as a call expression.
		if types.IsByteBuffer(objectType) {
			return a.analyzeByteBufferMethodResult(memberAccess.Member.Value, expr.Arguments)
		}

		// Constructor call on an instance: obj.Create(args)
		if classType, isClassType := objectType.(*types.ClassType); isClassType {
			return a.analyzeConstructorCall(expr, classType, memberAccess, false)
		}

		// Static method call on record: TRecord.Method(args)
		if recordType, meta := recordReceiverType(objectType); recordType != nil {
			if meta && recordType.HasClassMethod(memberAccess.Member.Value) {
				return a.analyzeRecordStaticMethodCall(expr, recordType, memberAccess.Member)
			}
			return a.analyzeMethodCallExpression(&ast.MethodCallExpression{
				BaseNode: expr.BaseNode, Object: memberAccess.Object, Method: memberAccess.Member, Arguments: expr.Arguments,
			})
		}

		// Constructor via metaclass variable: cls.Create(args)
		if metaclassType, isMetaclassType := objectType.(*types.ClassOfType); isMetaclassType {
			return a.analyzeConstructorCall(expr, metaclassType.ClassType, memberAccess, true)
		}

		// Normal method call
		methodType := a.analyzeMemberAccessExpression(memberAccess)
		if methodType == nil {
			return nil
		}

		funcType, ok := methodType.(*types.FunctionType)
		if !ok {
			a.addError("cannot call non-function type %s at %s",
				methodType.String(), expr.Token.Pos.String())
			return nil
		}

		a.analyzeClassCallArguments(funcType, expr.Arguments, memberAccess.Member.Pos())
		return funcType.ReturnType
	}

	// Handle regular function calls (identifier-based)
	if _, isIdent := expr.Function.(*ast.Identifier); !isIdent {
		// Check if callee is a function pointer
		calleeType := a.analyzeExpression(expr.Function)
		if calleeType == nil {
			return nil
		}
		if a.filterScript && types.GetUnderlyingType(calleeType) == types.VARIANT {
			return a.analyzeScriptCall(expr.Arguments)
		}
		if funcPtrType := a.analyzeFunctionPointerCall(expr, calleeType); funcPtrType != nil {
			return funcPtrType
		}
		diagnostic := NewGenericError(expr.Token.Pos, "Not a method")
		a.addCompilerStop(diagnostic)
		return nil
	}

	funcIdent, ok := expr.Function.(*ast.Identifier)
	if !ok {
		a.addError("Not a method at %s", expr.Token.Pos.String())
		return nil
	}

	if result, handled := a.analyzeImplicitPropertyCompatibilityRead(expr, funcIdent, nil); handled {
		return result
	}

	sym, ok := a.symbols.Resolve(funcIdent.Value)
	if pointer, stored := a.implicitStoredMember(funcIdent, sym); stored {
		return a.storedMemberCall(expr, funcIdent, expr.Arguments, pointer)
	}
	// Only signatures injected into the record scope are implicit methods.
	// Keep real parameters and local routines ahead of those members.
	var recordMethod string
	if ok && sym.Type != nil && a.currentRecord != nil {
		name := ident.Normalize(funcIdent.Value)
		if sym.Type == a.currentRecord.Methods[name] || sym.Type == a.currentRecord.ClassMethods[name] {
			// ReadName checks special keywords first. Self.Ord names a
			// method, while bare Ord(x) uses the intrinsic's operand rules.
			if specialFunctionName(name) == "" {
				recordMethod = name
			} else {
				ok = false
			}
		}
	}
	if ok && !sym.methodResultAlias {
		a.addIdentifierCaseHint(funcIdent, sym.Name)
		a.warnDeprecatedSymbolUsage(sym, funcIdent.Token.Pos)
	}
	if recordMethod != "" {
		if overloads := a.implicitRecordCallOverloads(recordMethod); len(overloads) > 0 {
			return a.analyzeRecordCall(overloads, expr.Arguments, funcIdent, a.currentRecord)
		}
	}
	if !ok {
		if result, handled := a.analyzeHostCall(funcIdent, expr); handled {
			return result
		}
		// Check built-in functions. The callee's case-mismatch hint is emitted
		// before the arguments are analyzed so hints appear in source order.
		a.addIdentifierCaseHint(funcIdent, a.builtinDeclarationName(funcIdent.Value))
		a.warnDeprecatedBuiltinUsage(funcIdent)
		if resultType, isBuiltin := a.analyzeBuiltinFunction(funcIdent.Value, expr.Arguments, expr); isBuiltin {
			// A later declaration cannot shadow the builtin selected at
			// this source position.
			a.semanticInfo.SetUnitRoutine(funcIdent, nil)
			return resultType
		}

		if resultType, handled := a.analyzeImplicitHelperCall(funcIdent, expr.Arguments); handled {
			return resultType
		}
	}

	if !ok || sym.methodResultAlias {
		// Check implicit Self method call within a class
		if a.currentClass != nil {
			methodNameLower := ident.Normalize(funcIdent.Value)
			overloads := a.getMethodOverloadsInHierarchy(methodNameLower, a.currentClass)
			if len(overloads) > 0 {
				allCandidates := len(overloads)
				if allCandidates > 1 || overloads[0].HasOverloadDirective {
					overloads = a.visibleMethodOverloads(a.currentClass, methodNameLower, overloads)
				}
				selectedMethod := a.selectMemberCallOverload(overloads, expr.Arguments, funcIdent.Value, funcIdent.Pos())
				if selectedMethod == nil {
					return nil
				}
				if a.inClassMethod && !selectedMethod.IsClassMethod {
					a.addStructuredError(NewClassMethodOrConstructorExpectedError(funcIdent.Token.Pos))
					return nil
				}
				a.addIdentifierCaseHint(funcIdent, a.declaredMethodName(a.currentClass, funcIdent.Value))
				if selectedMethod.IsConstructor && !a.inClassMethod {
					a.warnConstructorOnInstance(funcIdent.Pos())
				}
				a.bindMemberOverload(funcIdent, a.currentClass, selectedMethod, allCandidates)
				methodType := selectedMethod.Signature

				if a.semanticInfo != nil && len(overloads) < allCandidates {
					a.semanticInfo.SetResolvedType(funcIdent, methodType)
				}
				if allCandidates == 1 && !selectedMethod.HasOverloadDirective &&
					!a.checkClassMethodReference(a.getMethodOwner(a.currentClass, methodNameLower), funcIdent) {
					return nil
				}

				a.analyzeClassCallArguments(methodType, expr.Arguments, funcIdent.Token.Pos)
				return methodType.ReturnType
			}
		}

		if a.currentRecord != nil {
			if overloads := a.implicitRecordCallOverloads(funcIdent.Value); len(overloads) > 0 {
				return a.analyzeRecordCall(overloads, expr.Arguments, funcIdent, a.currentRecord)
			}
		}

		if ident.Equal(funcIdent.Value, "Assert") {
			return a.analyzeAssert(expr)
		}

		// Insert: Insert(source, targetVar, position)
		if ident.Equal(funcIdent.Value, "Insert") {
			if len(expr.Arguments) != 3 {
				a.addError("function 'Insert' expects 3 arguments, got %d at %s",
					len(expr.Arguments), expr.Token.Pos.String())
				return types.VOID
			}
			sourceType := a.analyzeExpression(expr.Arguments[0])
			if sourceType != nil && sourceType != types.STRING {
				a.addError("function 'Insert' first argument must be String, got %s at %s",
					sourceType.String(), expr.Token.Pos.String())
			}
			if _, ok := expr.Arguments[1].(*ast.Identifier); !ok {
				a.addError("function 'Insert' second argument must be a variable at %s",
					expr.Token.Pos.String())
			} else {
				targetType := a.analyzeExpression(expr.Arguments[1])
				if targetType != nil && targetType != types.STRING {
					a.addError("function 'Insert' second argument must be String, got %s at %s",
						targetType.String(), expr.Token.Pos.String())
				}
			}
			posType := a.analyzeExpression(expr.Arguments[2])
			if posType != nil && posType != types.INTEGER {
				a.addError("function 'Insert' third argument must be Integer, got %s at %s",
					posType.String(), expr.Token.Pos.String())
			}
			return types.VOID
		}

		// Higher-order functions: Map, Filter, Reduce, ForEach, Every, Some, Find, FindIndex, Slice
		if ident.Equal(funcIdent.Value, "Map") {
			if len(expr.Arguments) != 2 {
				a.addError("function 'Map' expects 2 arguments (array, lambda), got %d at %s",
					len(expr.Arguments), expr.Token.Pos.String())
				return types.VOID
			}
			arrayType := a.analyzeExpression(expr.Arguments[0])
			a.analyzeExpression(expr.Arguments[1])
			if arrType, ok := arrayType.(*types.ArrayType); ok {
				return arrType
			}
			return types.VOID
		}

		if ident.Equal(funcIdent.Value, "Filter") {
			if len(expr.Arguments) != 2 {
				a.addError("function 'Filter' expects 2 arguments (array, predicate), got %d at %s",
					len(expr.Arguments), expr.Token.Pos.String())
				return types.VOID
			}
			arrayType := a.analyzeExpression(expr.Arguments[0])
			a.analyzeExpression(expr.Arguments[1])
			if arrType, ok := arrayType.(*types.ArrayType); ok {
				return arrType
			}
			return types.VOID
		}

		if ident.Equal(funcIdent.Value, "Reduce") {
			if len(expr.Arguments) != 3 {
				a.addError("function 'Reduce' expects 3 arguments (array, lambda, initial), got %d at %s",
					len(expr.Arguments), expr.Token.Pos.String())
				return types.VOID
			}
			a.analyzeExpression(expr.Arguments[0])
			a.analyzeExpression(expr.Arguments[1])
			return a.analyzeExpression(expr.Arguments[2])
		}

		if ident.Equal(funcIdent.Value, "ForEach") {
			if len(expr.Arguments) != 2 {
				a.addError("function 'ForEach' expects 2 arguments (array, lambda), got %d at %s",
					len(expr.Arguments), expr.Token.Pos.String())
				return types.VOID
			}
			a.analyzeExpression(expr.Arguments[0])
			a.analyzeExpression(expr.Arguments[1])
			return types.VOID
		}

		if ident.Equal(funcIdent.Value, "Every") {
			if len(expr.Arguments) != 2 {
				a.addError("function 'Every' expects 2 arguments (array, predicate), got %d at %s",
					len(expr.Arguments), expr.Token.Pos.String())
				return types.VOID
			}
			a.analyzeExpression(expr.Arguments[0])
			a.analyzeExpression(expr.Arguments[1])
			return types.BOOLEAN
		}

		if ident.Equal(funcIdent.Value, "Some") {
			if len(expr.Arguments) != 2 {
				a.addError("function 'Some' expects 2 arguments (array, predicate), got %d at %s",
					len(expr.Arguments), expr.Token.Pos.String())
				return types.VOID
			}
			a.analyzeExpression(expr.Arguments[0])
			a.analyzeExpression(expr.Arguments[1])
			return types.BOOLEAN
		}

		if ident.Equal(funcIdent.Value, "Find") {
			if len(expr.Arguments) != 2 {
				a.addError("function 'Find' expects 2 arguments (array, predicate), got %d at %s",
					len(expr.Arguments), expr.Token.Pos.String())
				return types.VOID
			}
			arrayType := a.analyzeExpression(expr.Arguments[0])
			a.analyzeExpression(expr.Arguments[1])
			if arrType, ok := arrayType.(*types.ArrayType); ok {
				return arrType.ElementType
			}
			return types.VARIANT
		}

		if ident.Equal(funcIdent.Value, "FindIndex") {
			if len(expr.Arguments) != 2 {
				a.addError("function 'FindIndex' expects 2 arguments (array, predicate), got %d at %s",
					len(expr.Arguments), expr.Token.Pos.String())
				return types.VOID
			}
			a.analyzeExpression(expr.Arguments[0])
			a.analyzeExpression(expr.Arguments[1])
			return types.INTEGER
		}

		if ident.Equal(funcIdent.Value, "Slice") {
			if len(expr.Arguments) != 3 {
				a.addError("function 'Slice' expects 3 arguments (array, start, end), got %d at %s",
					len(expr.Arguments), expr.Token.Pos.String())
				return types.VOID
			}
			arrayType := a.analyzeExpression(expr.Arguments[0])
			a.analyzeExpression(expr.Arguments[1])
			a.analyzeExpression(expr.Arguments[2])
			if arrType, ok := arrayType.(*types.ArrayType); ok {
				return arrType
			}
			return types.VOID
		}

		// Implicit class method call (fallback check)
		if a.currentClass != nil {
			if methodType, found := a.currentClass.GetMethod(funcIdent.Value); found {
				if !a.checkClassMethodReference(a.getMethodOwner(a.currentClass, funcIdent.Value), funcIdent) {
					return nil
				}
				a.analyzeClassCallArguments(methodType, expr.Arguments, funcIdent.Token.Pos)
				return methodType.ReturnType
			}
		}

		// GetStackTrace() returns String
		if ident.Equal(funcIdent.Value, "GetStackTrace") {
			if len(expr.Arguments) != 0 {
				a.addError("function 'GetStackTrace' expects 0 arguments, got %d at %s",
					len(expr.Arguments), expr.Token.Pos.String())
			}
			return types.STRING
		}

		// GetCallStack() returns array of stack frame records
		if ident.Equal(funcIdent.Value, "GetCallStack") {
			if len(expr.Arguments) != 0 {
				a.addError("function 'GetCallStack' expects 0 arguments, got %d at %s",
					len(expr.Arguments), expr.Token.Pos.String())
			}
			return types.NewDynamicArrayType(types.VARIANT)
		}

		// A direct empty call retains its closing token. Only consider
		// types after ruling out callable values and implicit methods.
		if len(expr.Arguments) == 0 && expr.ParenPos.IsValid() {
			if target, err := a.resolveType(funcIdent.Value); err == nil {
				if types.IsPointerType(target) {
					a.addStructuredError(NewGenericError(funcIdent.Pos(), "Function expected"))
				} else {
					a.addPunctuationStop(expr.Token.Pos, "Expression expected")
				}
				return nil
			}
		}

		// Type cast: TypeName(expression)
		if castType, handled := a.analyzeTypeCast(funcIdent.Value, expr.Arguments, expr); handled {
			return castType
		}

		a.addCompilerStop(NewUnknownNameError(funcIdent.Token.Pos, funcIdent.Value))
		return nil
	}

	// The call references the resolved symbol (marks nested/local functions as used).
	a.recordSymbolUsage(sym.Name, funcIdent.Token.Pos)

	// Bound helper calls retain declaration-order visibility from their symbol
	// bindings, while sharing candidate diagnostics with receiver/name calls.
	if result, handled := a.analyzeBoundHelperCall(funcIdent, expr.Arguments, sym); handled {
		return result
	}

	// Resolve overloaded functions
	var funcType *types.FunctionType
	candidates := unitCandidates(sym)
	builtin := a.builtinOverload(funcIdent, candidates, len(expr.Arguments))
	if sym.IsOverloadSet || builtin != nil {
		if len(candidates) == 0 {
			a.addError("no overload candidates found for '%s' at %s", funcIdent.Value, expr.Token.Pos.String())
			return nil
		}

		// Lambda type inference not yet supported for overloaded functions
		hasLambdas, lambdaIndices := detectOverloadedCallWithLambdas(expr.Arguments)
		if hasLambdas {
			a.addError("lambda type inference not yet supported for overloaded function '%s' - please provide explicit parameter types for lambda at argument position(s) %v at %s",
				funcIdent.Value, lambdaIndices, expr.Token.Pos.String())
			return nil
		}

		argTypes := make([]types.Type, len(expr.Arguments))
		for i, arg := range expr.Arguments {
			argType := a.analyzeOverloadArgument(arg)
			if argType == nil {
				return nil
			}
			argTypes[i] = argType
		}

		if builtin != nil && a.builtinOverloadWins(builtin, candidates, argTypes) {
			if ident.Equal(builtin.Name, "Abs") {
				builtin.ReturnType = a.absResult(argTypes[0], expr)
			}
			a.semanticInfo.SetOverload(funcIdent, ast.OverloadBinding{Signature: builtin, Builtin: true})
			if a.inUnitDecl || len(a.unitSymbols) > 0 {
				a.semanticInfo.SetUnitRoutine(funcIdent, nil)
			}
			return builtin.ReturnType
		}
		selected, err := resolveCallOverload(candidates, expr.Arguments, argTypes)
		if err != nil {
			if builtin != nil && overloadedBuiltins[ident.Normalize(builtin.Name)] {
				a.addNoOverloadedVersion(builtin.Name, funcIdent.Pos())
				return builtin.ReturnType
			}
			diagnostic := NewNoOverloadMatchError(funcIdent.Token.Pos, funcIdent.Value)
			diagnostic.AfterChildren = true
			a.addStructuredError(diagnostic)
			return nil
		}

		var ok bool
		funcType, ok = selected.Type.(*types.FunctionType)
		if !ok {
			a.addError("selected overload for '%s' is not a function type at %s", funcIdent.Value, expr.Token.Pos.String())
			return nil
		}
		a.bindRoutineOverload(funcIdent, selected, funcType, false)
	} else {
		if sym.unitBody != nil {
			a.semanticInfo.SetUnitRoutine(funcIdent, sym.unitBody)
		}
		if a.filterScript && types.GetUnderlyingType(sym.Type) == types.VARIANT {
			return a.analyzeScriptCall(expr.Arguments)
		}
		// Check function pointer first
		if funcPtrType := a.analyzeFunctionPointerCall(expr, sym.Type); funcPtrType != nil {
			return funcPtrType
		}

		var ok bool
		funcType, ok = sym.Type.(*types.FunctionType)
		if !ok {
			// Some declared types resolve as symbols, unlike builtin types.
			// Go dispatch still precedes the evaluator's type cast fallback.
			if _, err := a.resolveType(funcIdent.Value); err == nil {
				if result, handled := a.analyzeHostCall(funcIdent, expr); handled {
					return result
				}
			}
			// Check type cast before reporting error
			if castType, handled := a.analyzeTypeCast(funcIdent.Value, expr.Arguments, expr); handled {
				return castType
			}
			if _, object := types.GetUnderlyingType(sym.Type).(*types.ClassType); object && expr.ParenPos.IsValid() {
				a.addPunctuationStop(expr.ParenPos, "Not a method")
				return nil
			}
			a.addError("'%s' is not a function at %s", funcIdent.Value, expr.Token.Pos.String())
			return nil
		}
		if sym.HasOverloadDirective {
			a.bindRoutineOverload(funcIdent, sym, funcType, false)
		}
	}
	a.recordExternalReference(funcIdent, funcType)
	return a.checkFunctionArguments(expr, funcIdent, funcType, sym, sym.IsOverloadSet)
}

// checkFunctionArguments shares script and host argument checking, including
// the storage checks for var parameters. Only Go variadics accept a spread of
// individual arguments. A script's final dynamic array remains one argument.
func (a *Analyzer) checkFunctionArguments(expr *ast.CallExpression, funcIdent *ast.Identifier, funcType *types.FunctionType, sym *Symbol, hasOverloads bool) types.Type {
	required, fixed := requiredParamCount(funcType), len(funcType.Parameters)
	variadic := sym == nil && funcType.IsVariadic
	if variadic {
		fixed--
		required = fixed
	}

	// A type mismatch in a supplied argument takes precedence over a
	// missing argument. Analyze excess expressions before the count error.
	mark := len(a.errors)
	count := len(expr.Arguments)
	for i := range min(count, fixed) {
		a.checkFixedArgument(expr, funcType, i, hasOverloads)
	}
	if variadic {
		for i := fixed; i < count; i++ {
			a.analyzeCallArgument(i, expr.Arguments[i], funcType.VariadicType)
		}
	}
	if count >= required && (variadic || count <= fixed) {
		return funcType.ReturnType
	}
	declaredArgsFit := !a.errorsSince(mark)
	for i := fixed; i < count; i++ {
		a.analyzeExpression(expr.Arguments[i])
	}
	if !declaredArgsFit {
		return nil
	}
	a.addArgumentCountError(funcIdent.Token.Pos, count, required, fixed, sym)
	if expr == a.assignmentCallRecovery && !hasOverloads {
		return cmp.Or[types.Type](funcType.ReturnType, types.VOID)
	}
	return nil
}

func (a *Analyzer) checkFixedArgument(expr *ast.CallExpression, fn *types.FunctionType, i int, overloaded bool) {
	arg, expected := expr.Arguments[i], fn.Parameters[i]
	strict := !overloaded && parameterFlag(fn.StrictParams, i)
	isVar := parameterFlag(fn.VarParams, i)
	if isVar {
		a.markVarArgumentWritten(arg)
	}
	if parameterFlag(fn.LazyParams, i) {
		a.checkLazyArgument(arg, fn, i, strict)
		return
	}

	mark := len(a.errors)
	var actual types.Type
	if overloaded {
		// Selection already ranked this operand. A Variant overload can
		// receive a method pointer when a competing var slot cannot.
		// Rechecking its type must not turn it into a zero-argument call.
		actual = a.analyzeExpressionWithExpectedType(arg, expected)
	} else {
		actual = a.analyzeArgumentForParameter(arg, expected, strict)
	}
	if actual == nil || a.errorsSince(mark) {
		return
	}
	expectedName := semanticFunctionParamTypeName(fn, i, expected)
	if _, literal := arg.(*ast.ArrayLiteralExpression); !literal && !isVar && isArrayOfConstType(expected) {
		a.checkArrayOfConstArgument(i, expectedName, isOpenArrayOfConstParam(fn, i), arg, actual, expr.Token.Pos)
		return
	}
	// Convertible arrays still receive the var diagnostic, but the
	// element types and bounds must match to share storage.
	fits := a.argumentMatchesParameter(actual, expected, strict) || (isVar && a.areArrayTypesCompatibleForVarParam(actual, expected))
	if !fits {
		a.addArgumentTypeError(i, expectedName, actual, arg.Pos())
	} else if isVar {
		a.checkVarParameter(i, functionParameterName(fn, i), arg, actual, expected, arg.Pos())
	}
}

func (a *Analyzer) checkLazyArgument(arg ast.Expression, fn *types.FunctionType, i int, strict bool) {
	expected := fn.Parameters[i]
	mark := len(a.errors)
	var actual types.Type
	if !strict && types.IsPointerType(expected) {
		// A bare factory may supply the callback within the delayed expression.
		actual = a.analyzeCallableValue(arg, expected, false)
	} else {
		actual = a.analyzeArgumentForParameter(arg, expected, strict)
		if implicit := a.getImplicitCallType(arg); implicit != nil {
			actual = implicit
		}
	}
	if actual != nil && !a.errorsSince(mark) && !a.argumentMatchesParameter(actual, expected, strict) {
		a.addArgumentTypeError(i, semanticFunctionParamTypeName(fn, i, expected), actual, arg.Pos())
	}
}

func (a *Analyzer) currentImplicitSelfType() types.Type {
	if a.currentSelfType != nil {
		return a.currentSelfType
	}
	if a.currentClass != nil {
		return a.currentClass
	}
	if a.currentRecord != nil {
		if a.inClassMethod {
			return types.NewRecordMetaType(a.currentRecord)
		}
		return a.currentRecord
	}
	return nil
}

func (a *Analyzer) analyzeImplicitHelperCall(member *ast.Identifier, args []ast.Expression) (types.Type, bool) {
	selfType := a.currentImplicitSelfType()
	if selfType == nil {
		return nil, false
	}

	methodType, found := a.resolveHelperMethodForCall(selfType, nil, member, args)
	if methodType == nil {
		return nil, found
	}

	a.analyzeHelperCallArguments(selfType, member, methodType, args)

	return methodType.ReturnType, true
}

// getImplicitCallType returns the return type when a parameterless function
// identifier is used as a lazy argument (implicit call).
func (a *Analyzer) getImplicitCallType(arg ast.Expression) types.Type {
	identExpr, declared, implicitType := a.resolveImplicitCall(arg)
	if identExpr == nil {
		return nil
	}
	a.addIdentifierCaseHint(identExpr, declared)
	return implicitType
}

// resolveImplicitCall reports whether arg is a parameterless function
// identifier and, if so, returns the identifier, the symbol's declared
// spelling and the type its implicit call yields. It records no diagnostics,
// so callers can probe an implicit call before committing to it; a nil
// identifier means no implicit call applies.
func (a *Analyzer) resolveImplicitCall(arg ast.Expression) (*ast.Identifier, string, types.Type) {
	identExpr, ok := arg.(*ast.Identifier)
	if !ok {
		return nil, "", nil
	}

	sym, symOk := a.symbols.Resolve(identExpr.Value)
	if !symOk {
		return nil, "", nil
	}

	funcType, isFuncType := sym.Type.(*types.FunctionType)
	if !isFuncType || len(funcType.Parameters) > 0 {
		return nil, "", nil
	}

	if funcType.IsProcedure() {
		return identExpr, sym.Name, types.VOID
	}
	return identExpr, sym.Name, funcType.ReturnType
}

// applyImplicitCallType unwraps a parameterless function reference into the
// type of its result, so that `Test.Member` and `Test[Index]` operate on the
// value the call yields rather than on the function itself. expr is the
// expression that produced typ; typ is returned unchanged when no implicit
// call applies.
func (a *Analyzer) applyImplicitCallType(expr ast.Expression, typ types.Type) types.Type {
	identExpr, declared, implicitType := a.resolveImplicitCall(expr)
	if identExpr != nil {
		a.addIdentifierCaseHint(identExpr, declared)
	}
	if implicitType != nil {
		return implicitType
	}
	return a.implicitCallTypeFallback(expr, typ)
}

// implicitCallTypePreview answers what applyImplicitCallType would yield
// without its identifier-case-hint side effect, so a caller that only wants to
// know whether the implicit result has a particular shape leaves no hint
// behind for receivers it then ignores.
func (a *Analyzer) implicitCallTypePreview(expr ast.Expression, typ types.Type) types.Type {
	if _, _, implicitType := a.resolveImplicitCall(expr); implicitType != nil {
		return implicitType
	}
	return a.implicitCallTypeFallback(expr, typ)
}

// implicitCallTypeFallback covers the implicit calls that a bare identifier
// lookup does not: a function-typed expression, and an overload set.
func (a *Analyzer) implicitCallTypeFallback(expr ast.Expression, typ types.Type) types.Type {
	if implicitType := implicitCallReturnTypeFromType(typ); implicitType != nil {
		return implicitType
	}
	// Overload-set symbols deliberately carry no type of their own, so the
	// caller sees a nil type. The implicit call still has a result type when
	// the set holds exactly one parameterless overload.
	if typ == nil {
		if funcType := a.parameterlessOverloadType(expr); funcType != nil {
			if funcType.IsProcedure() {
				return types.VOID
			}
			return funcType.ReturnType
		}
	}
	return typ
}

// parameterlessOverloadType returns the signature of the single parameterless
// overload of expr's overload set, or nil when expr is not an overload set or
// the set has no unique parameterless overload.
func (a *Analyzer) parameterlessOverloadType(expr ast.Expression) *types.FunctionType {
	identExpr, ok := expr.(*ast.Identifier)
	if !ok {
		return nil
	}
	sym, symOk := a.symbols.Resolve(identExpr.Value)
	if !symOk || !sym.IsOverloadSet {
		return nil
	}

	var found *types.FunctionType
	for _, overload := range a.symbols.GetOverloadSet(identExpr.Value) {
		funcType, isFuncType := overload.Type.(*types.FunctionType)
		if !isFuncType || len(funcType.Parameters) > 0 {
			continue
		}
		if found != nil {
			// Ambiguous: leave the call to regular overload resolution.
			return nil
		}
		found = funcType
	}
	return found
}

func implicitCallReturnTypeFromType(typ types.Type) types.Type {
	funcType, ok := types.GetUnderlyingType(typ).(*types.FunctionType)
	if !ok || len(funcType.Parameters) > 0 {
		return nil
	}
	if funcType.IsProcedure() {
		return types.VOID
	}
	return funcType.ReturnType
}

// analyzeConstructorCall analyzes constructor calls like TClass.Create(args).
// Handles overload resolution, visibility, and argument validation.
func (a *Analyzer) analyzeConstructorCall(expr *ast.CallExpression, classType *types.ClassType, member *ast.MemberAccessExpression, isMetaclass bool) types.Type {
	constructorName := member.Member.Value
	if classType.IsStatic {
		a.rejectStaticConstructor(classType, constructorName, constructorCallPosition(expr))
		return classType
	}

	constructorOverloads := a.getMethodOverloadsInHierarchy(constructorName, classType)
	if len(constructorOverloads) == 0 {
		if len(expr.Arguments) > 0 {
			a.addError("class '%s' has no constructor named '%s' at %s",
				classType.Name, constructorName, expr.Token.Pos.String())
			return classType
		}
		a.checkConstructorReceiver(classType, member.Object, expr.Token.Pos)
		return classType
	}

	selectedConstructor := a.selectMemberCallOverload(constructorOverloads, expr.Arguments,
		constructorName, callNamePos(expr.Function, expr.Token.Pos))
	if selectedConstructor == nil {
		return classType
	}
	if selectedConstructor.IsConstructor && !isMetaclass {
		a.warnConstructorOnInstance(constructorCallPosition(expr))
	}
	a.bindMemberOverload(expr, classType, selectedConstructor, len(constructorOverloads))
	selectedSignature := selectedConstructor.Signature

	// HasConstructor includes inherited constructors.
	if classType.HasConstructor(constructorName) {
		visibility := selectedConstructor.Visibility
		if !a.checkVisibility(classType, visibility, constructorName, "constructor") {
			visibilityStr := ast.Visibility(visibility).String()
			a.addError("cannot access %s constructor '%s' of class '%s' at %s",
				visibilityStr, constructorName, classType.Name, expr.Token.Pos.String())
			return classType
		}
		a.recordClassMethodUsage(classType, constructorName)
	}

	a.analyzeClassCallArguments(selectedSignature, expr.Arguments, callNamePos(expr.Function, expr.Token.Pos))

	a.checkConstructorReceiver(classType, member.Object, expr.Token.Pos)
	return classType
}

// analyzeOldExpression analyzes an 'old' expression in postconditions.
func (a *Analyzer) analyzeOldExpression(expr *ast.OldExpression) types.Type {
	if expr.Identifier == nil {
		return nil
	}
	sym, ok := a.symbols.Resolve(expr.Identifier.Value)
	if !ok {
		if class := a.getClassType(expr.Identifier.Value); class != nil {
			return types.NewClassOfType(class)
		}
		return nil
	}
	return sym.Type
}

// isLambdaNeedingInference checks if a lambda has untyped parameters or return type.
func isLambdaNeedingInference(expr ast.Expression) bool {
	lambda, ok := expr.(*ast.LambdaExpression)
	if !ok {
		return false
	}
	for _, param := range lambda.Parameters {
		if param.Type == nil {
			return true
		}
	}
	return lambda.ReturnType == nil
}

// detectOverloadedCallWithLambdas returns indices of lambdas needing type inference.
func detectOverloadedCallWithLambdas(args []ast.Expression) (bool, []int) {
	lambdaIndices := []int{}
	for i, arg := range args {
		if isLambdaNeedingInference(arg) {
			lambdaIndices = append(lambdaIndices, i)
		}
	}
	return len(lambdaIndices) > 0, lambdaIndices
}

// analyzeTypeCast analyzes type cast expressions like Integer(x) or TMyClass(obj).
// Returns the target type and whether this was handled as a cast attempt.
func (a *Analyzer) analyzeTypeCast(typeName string, args []ast.Expression, expr *ast.CallExpression) (types.Type, bool) {
	if len(args) != 1 {
		return nil, false
	}

	targetType, err := a.resolveType(typeName)
	if err != nil {
		return nil, false
	}

	declaredTarget := targetType
	if typeAlias, ok := targetType.(*types.TypeAlias); ok {
		targetType = typeAlias.AliasedType
	}

	argType := a.analyzeExpression(args[0])
	if argType == nil {
		return nil, true
	}

	// A browser external describes an existing JS value. Its native
	// prototype may expose methods even on a primitive such as a string.
	if target, ok := targetType.(*types.ClassType); ok && target.IsExternal && a.filterScript {
		return targetType, true
	}

	// ReadTypeCast recovers with a typed result for invalid scalar
	// operands. Keep go-dws's numeric formatting extension for String.
	if message := scalarCastError(types.GetUnderlyingType(argType), types.GetUnderlyingType(targetType)); message != "" {
		a.addStructuredError(NewGenericError(expressionStart(args[0]), message))
		return targetType, true
	}
	if !a.isValidCast(argType, targetType, expressionStart(args[0])) {
		return nil, true
	}
	if types.GetUnderlyingType(targetType) == types.BigInteger {
		// Record a checked cast, including unit-qualified names and aliases.
		a.semanticInfo.SetResolvedType(expr.Function, types.BigInteger)
	}
	// ReadTypeCast preserves the written ordinal type. A strict helper
	// distinguishes Alias(i) from Integer(i) even when the value is unchanged.
	if types.GetUnderlyingType(targetType) == types.INTEGER {
		return declaredTarget, true
	}
	return targetType, true
}

// maxSetIntegerCastOrdinal is the highest element ordinal a set may hold and
// still have an integer representation.
//
// The integer form of a set is a bitmask in which an element's *absolute*
// ordinal is the bit index — `castToSet` and the `Integer(set)` cast both index
// by ordinal, not by an offset from the base type's low bound. So the rule is
// about the highest reachable ordinal, not about how many elements the base
// type spans: `set of (h33 = 33, h64 = 64)` spans only 32 values but needs bit
// 64, which no mask holds.
//
// The bound itself is pinned by the corpus rather than by upstream source
// (`reference/dwscript-original/` is empty in this checkout):
// `SetOfPass/set_to_integer` and `set_to_integer2` cast base types with ordinals
// 0..1 and must succeed, while `SetOfFail/integer_vs_set` casts
// `(one = 1, fifty = 50)` and must fail. That places the limit somewhere in
// 1..49, so the mask is a 32-bit one and the highest usable bit is 31.
const maxSetIntegerCastOrdinal = 31

// checkSetIntegerCastWidth validates a set <-> Integer cast against the ordinal
// range of the set's base type, reporting DWScript's diagnostic when the set has
// no integer representation.
func (a *Analyzer) checkSetIntegerCastWidth(setType *types.SetType, pos token.Position) bool {
	if setType == nil || setType.ElementType == nil {
		return true
	}

	// An unbounded ordinal base (`set of Integer`) has no bitmask form at all:
	// the set itself works, backed by map storage, but a cast would silently
	// drop every element outside the mask.
	low, high, ok := types.OrdinalBounds(setType.ElementType)
	if !ok || low < 0 || high > maxSetIntegerCastOrdinal {
		a.addError("Set has too many elements for cast to integer at %s", pos.String())
		return false
	}

	return true
}

// isValidCast checks if casting from sourceType to targetType is valid.
func (a *Analyzer) isValidCast(sourceType, targetType types.Type, pos token.Position) bool {
	sourceType = types.GetUnderlyingType(sourceType)
	targetType = types.GetUnderlyingType(targetType)

	// Same type always valid
	if sourceType.Equals(targetType) {
		return true
	}

	if targetType == types.BigInteger && (sourceType == types.INTEGER || sourceType == types.FLOAT || sourceType == types.STRING) ||
		sourceType == types.BigInteger && (targetType == types.INTEGER || targetType == types.FLOAT) {
		return true
	}

	// Numeric conversions (Integer <-> Float)
	if a.isNumericType(sourceType) && a.isNumericType(targetType) {
		return true
	}

	if targetType == types.BOOLEAN && a.isNumericType(sourceType) {
		return true
	}
	if targetType == types.STRING {
		return true
	}
	if _, record := targetType.(*types.RecordType); record && sourceType == types.VARIANT {
		a.addCompilerStop(NewGenericError(pos, "Invalid typecast"))
	}

	// Variant conversions
	if sourceType == types.VARIANT || targetType == types.VARIANT {
		return true
	}

	// JSONVariant conversions are valid only to/from base types and Variant
	// (validated at runtime). Casts to unrelated types (e.g. class/interface)
	// are not permitted and fall through to the checks below.
	if types.IsJSONVariant(sourceType) || types.IsJSONVariant(targetType) {
		other := sourceType
		if types.IsJSONVariant(sourceType) {
			other = targetType
		}
		switch other.TypeKind() {
		case "INTEGER", "FLOAT", "STRING", "BOOLEAN", "VARIANT", "JSON_VARIANT":
			return true
		}
	}

	// ByteBuffer(s) builds a buffer from a data string; ByteBuffer to ByteBuffer
	// is an identity cast. Nothing else converts.
	if types.IsByteBuffer(targetType) {
		return sourceType.TypeKind() == "STRING"
	}
	if types.IsByteBuffer(sourceType) {
		return false
	}

	// nil can be cast to any reference type: class, interface, metaclass
	if sourceType.TypeKind() == "NIL" {
		switch targetType.TypeKind() {
		case "CLASS", "INTERFACE", "CLASSOF":
			return true
		}
	}

	// Class casts (must be related by inheritance)
	sourceClass, sourceIsClass := sourceType.(*types.ClassType)
	targetClass, targetIsClass := targetType.(*types.ClassType)
	if sourceIsClass && targetIsClass {
		if types.IsSubclassOf(sourceClass, targetClass) ||
			types.IsSubclassOf(targetClass, sourceClass) {
			return true
		}
		a.addStructuredError(NewIncompatibleTypesPairError(pos, sourceType.String(), targetType.String()))
		return false
	}

	// Interface casts (checked at runtime)
	_, sourceIsInterface := sourceType.(*types.InterfaceType)
	_, targetIsInterface := targetType.(*types.InterfaceType)
	if sourceIsInterface || targetIsInterface {
		return true
	}

	// Enum <-> Integer casts. A Float source is accepted on the way in and
	// truncated to its ordinal, so `TEnum(IntPower(10, i))` compiles.
	_, sourceIsEnum := sourceType.(*types.EnumType)
	_, targetIsEnum := targetType.(*types.EnumType)
	if (sourceIsEnum && targetType == types.INTEGER) ||
		((sourceType == types.INTEGER || sourceType == types.FLOAT) && targetIsEnum) {
		return true
	}

	// Set <-> Integer casts (a set's integer form is its ordinal bitmask). The
	// bitmask only exists for a set narrow enough to fit one, so a wider base
	// type is rejected the way DWScript rejects it.
	sourceSet, sourceIsSet := sourceType.(*types.SetType)
	targetSet, targetIsSet := targetType.(*types.SetType)
	if sourceIsSet && targetType == types.INTEGER {
		return a.checkSetIntegerCastWidth(sourceSet, pos)
	}
	if sourceType == types.INTEGER && targetIsSet {
		return a.checkSetIntegerCastWidth(targetSet, pos)
	}

	if _, isEnum := targetType.(*types.EnumType); isEnum {
		a.addError("Syntax Error: Cannot cast this type to \"Integer\" [line: %d, column: %d]",
			pos.Line, pos.Column)
		return false
	}

	a.addStructuredError(NewIncompatibleTypesPairError(pos, sourceType.String(), targetType.String()))
	return false
}

// scalarCastError is shared by the registered Integer conversion and
// casts resolved from type names. Inputs are unaliased.
func scalarCastError(source, target types.Type) string {
	switch target {
	case types.INTEGER:
		if source == types.STRING {
			return `Cannot cast this type to "Integer"`
		}
	case types.FLOAT:
		if source == types.BOOLEAN || source == types.STRING {
			return "Numerical operand expected"
		}
	case types.BOOLEAN:
		if source == types.STRING {
			return "Boolean or integer operand expected"
		}
	case types.STRING:
		if source == types.BOOLEAN {
			return "Simple type expected"
		}
	}
	return ""
}

// isNumericType checks if a type is Integer or Float.
func (a *Analyzer) isNumericType(t types.Type) bool {
	t = types.GetUnderlyingType(t)
	return t == types.INTEGER || t == types.FLOAT
}

// analyzeRecordStaticMethodCall analyzes static method calls like TRecord.Method(args).
func (a *Analyzer) analyzeRecordStaticMethodCall(expr *ast.CallExpression, recordType *types.RecordType, member *ast.Identifier) types.Type {
	methodName := member.Value
	overloads := recordType.GetClassMethodOverloads(ident.Normalize(methodName))
	if len(overloads) == 0 {
		a.addCompilerStop(NewAccessibleMemberError(member.Token.Pos, methodName, recordType.Name))
		return nil
	}
	return a.analyzeRecordCall(overloads, expr.Arguments, member, recordType)
}

// analyzeAssert follows ReadSpecialFunction. Check the condition and optional
// message before diagnosing an unexpected comma. The evaluator converts a
// Variant condition to Boolean.
func (a *Analyzer) analyzeAssert(expr *ast.CallExpression) types.Type {
	args := expr.Arguments
	if len(args) == 0 {
		a.addPunctuationStop(expr.Token.Pos, "Expression expected")
		return types.VOID
	}
	switch types.GetUnderlyingType(a.analyzeExpression(args[0])) {
	case nil, types.BOOLEAN, types.VARIANT:
	case types.VOID:
		a.addCompilerStop(NewInvalidOperandsError(expressionStart(args[0])))
	default:
		a.addBooleanExpected(expressionStart(args[0]))
	}
	if len(args) >= 2 {
		msg := types.GetUnderlyingType(a.analyzeExpression(args[1]))
		if msg != nil && msg != types.STRING {
			a.addStringExpected(expressionStart(args[1]))
		}
	}
	if len(args) > 2 {
		a.stopExtraIntrinsicArgument(args, expr.ArgumentCommas, 2)
	}
	return types.VOID
}

// stopExtraIntrinsicArgument anchors a missing closer at its separating comma.
// Synthetic calls without parser punctuation use the extra argument itself.
func (a *Analyzer) stopExtraIntrinsicArgument(args []ast.Expression, commas []token.Position, limit int) {
	pos := expressionStart(args[limit])
	if len(commas) >= limit {
		pos = commas[limit-1]
	}
	a.addPunctuationStop(pos, `")" expected`)
}
