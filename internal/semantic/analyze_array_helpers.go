package semantic

import (
	"slices"
	"strings"

	dwserrors "github.com/cwbudde/go-dws/internal/errors"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

func arrayHelperCanonicalName(methodName string) string {
	if member, ok := types.LookupBuiltinHelper("array", methodName); ok {
		return member.Name
	}
	return methodName
}

func semanticTypeNameForDiagnostic(t types.Type) string {
	if t == nil {
		return "nil"
	}
	if t == types.ARRAY_OF_CONST {
		return "array of const"
	}
	if t.Equals(types.NIL) {
		return "nil"
	}
	if t.Equals(types.VOID) {
		return "void"
	}
	if record, ok := t.(*types.RecordType); ok && record.Name == "" {
		return "anonymous record"
	}
	switch fn := types.GetUnderlyingType(t).(type) {
	case *types.FunctionPointerType:
		return semanticFunctionPointerName(fn)
	case *types.MethodPointerType:
		return semanticFunctionPointerName(&fn.FunctionPointerType)
	}
	return semanticDiagnosticTypeName(dwserrors.SimplifyTypeName(t.String()))
}

func semanticDeclaredTypeName(typeExpr ast.TypeExpression, resolved types.Type) string {
	// A `const` parameter declared `array of Variant` shares the open-array
	// type, but DWScript names it as declared: it is a dynamic array, and only
	// a literal `array of const` is the open array.
	if resolved == types.ARRAY_OF_CONST && (typeExpr == nil || declaresArrayOfConst(typeExpr)) {
		return "array of const"
	}
	if typeExpr != nil {
		if name := getTypeExpressionName(typeExpr); name != "" {
			// DWScript prints the declared type symbol's own spelling, so a
			// parameter written `string` is reported as "String".
			if resolved != nil && ident.Equal(name, resolved.String()) {
				return resolved.String()
			}
			return name
		}
	}
	return semanticTypeNameForDiagnostic(resolved)
}

// declaresArrayOfConst reports whether a type expression spells the open
// `array of const` type.
func declaresArrayOfConst(typeExpr ast.TypeExpression) bool {
	if annotation, ok := typeExpr.(*ast.TypeAnnotation); ok && annotation != nil && annotation.InlineType != nil {
		typeExpr = annotation.InlineType
	}
	if arrayNode, ok := typeExpr.(*ast.ArrayTypeNode); ok && arrayNode != nil {
		return arrayNode.IsDynamic() && ident.Equal(getTypeExpressionName(arrayNode.ElementType), "const")
	}
	return ident.Equal(strings.Join(strings.Fields(getTypeExpressionName(typeExpr)), " "), "array of const")
}

// A literal array of const can name an alias or a parameter, but cannot
// declare variable storage or a routine result. Keep the type for recovery.
func (a *Analyzer) checkOpenArrayStorage(expr ast.TypeExpression) {
	if annotation, ok := expr.(*ast.TypeAnnotation); ok && annotation != nil {
		expr = annotation.InlineType
	}
	if array, ok := expr.(*ast.ArrayTypeNode); ok && declaresArrayOfConst(array) {
		a.addStructuredError(NewGenericError(array.ElementType.Pos(), "Type expected"))
	}
}

// isOpenArrayOfConstParam reports whether parameter index of fn was declared
// `array of const` (not a `const` parameter of type `array of Variant`, which
// shares the analyzer's type but is a dynamic array).
func isOpenArrayOfConstParam(fn *types.FunctionType, index int) bool {
	return index >= 0 && index < len(fn.OpenArrayParams) && fn.OpenArrayParams[index]
}

func semanticFunctionParamTypeName(fn *types.FunctionType, index int, fallback types.Type) string {
	if types.IsPointerType(fallback) {
		return semanticTypeNameForDiagnostic(fallback)
	}
	if fn != nil && index >= 0 && index < len(fn.ParamTypeNames) {
		if name := fn.ParamTypeNames[index]; name != "" {
			return name
		}
	}
	return semanticTypeNameForDiagnostic(fallback)
}

func isArrayOfConstType(t types.Type) bool {
	return types.GetUnderlyingType(t) == types.ARRAY_OF_CONST
}

func semanticDiagnosticTypeName(typeName string) string {
	switch typeName {
	case "Void":
		return "void"
	case "Nil":
		return "nil"
	}
	if len(typeName) >= len("array[") && typeName[:len("array[")] == "array[" {
		return "array " + typeName[len("array"):]
	}
	return typeName
}

func semanticFunctionPointerName(fn *types.FunctionPointerType) string {
	if fn == nil {
		return "nil"
	}
	return semanticNamedFunctionPointerName(fn.Name, fn)
}

func semanticNamedFunctionPointerName(name string, fn *types.FunctionPointerType) string {
	if fn == nil {
		return name
	}
	kind := "function"
	switch {
	case fn.IsConstructor:
		kind = "constructor"
	case fn.IsDestructor:
		kind = "destructor"
	case fn.IsProcedure():
		kind = "procedure"
	}
	if fn.IsClassMethod {
		kind = "class " + kind
	}
	result := kind + " " + name
	if len(fn.Parameters) > 0 {
		result += "("
		for i, param := range fn.Parameters {
			if i > 0 {
				result += ", "
			}
			switch {
			case i < len(fn.ConstParams) && fn.ConstParams[i]:
				result += "const "
			case i < len(fn.VarParams) && fn.VarParams[i]:
				result += "var "
			case i < len(fn.LazyParams) && fn.LazyParams[i]:
				result += "lazy "
			}
			result += semanticTypeNameForDiagnostic(param)
		}
		result += ")"
	}
	if fn.IsFunction() && !fn.IsConstructor && !fn.IsDestructor {
		returnName := fn.ReturnTypeName
		if returnName == "" {
			returnName = semanticTypeNameForDiagnostic(fn.ReturnType)
		}
		result += ": " + returnName
	}
	return result
}

func semanticNamedFunctionSignature(name string, fn *types.FunctionType) string {
	if fn == nil {
		return name
	}
	return semanticNamedFunctionPointerName(name, functionPointerFromFunctionType(fn))
}

func previousColumn(pos token.Position) token.Position {
	if pos.Column > 1 {
		pos.Column--
	}
	if pos.Offset > 0 {
		pos.Offset--
	}
	return pos
}

func arrayHelperCallDiagnosticPos(node ast.Node) token.Position {
	if node == nil {
		return token.Position{}
	}
	switch node.(type) {
	case *ast.MemberAccessExpression:
		return node.End()
	}
	return previousColumn(node.End())
}

func (a *Analyzer) addArrayHelperCaseHint(method *ast.Identifier) {
	if method == nil {
		return
	}
	canonical := arrayHelperCanonicalName(method.Value)
	if canonical != method.Value && ident.Equal(canonical, method.Value) {
		a.addIdentifierCaseHint(method, canonical)
	}
}

func (a *Analyzer) addArrayHelperError(pos token.Position, message string) {
	a.addError("%s at %s", message, pos.String())
}

func (a *Analyzer) addArrayHelperTooFewArgs(expr ast.Node) {
	a.addArrayHelperError(arrayHelperCallDiagnosticPos(expr), "More arguments expected")
}

func (a *Analyzer) addArrayHelperTooManyArgs(expr ast.Node) {
	if hasUnparsedArgument(expr) {
		return
	}
	a.addArrayHelperError(arrayHelperCallDiagnosticPos(expr), "Too many arguments")
}

func (a *Analyzer) addArrayHelperNoArgs(expr ast.Node) {
	if hasUnparsedArgument(expr) {
		return
	}
	a.addArrayHelperError(arrayHelperCallDiagnosticPos(expr), "No arguments expected")
}

// hasUnparsedArgument reports whether a call's argument list holds the
// parser's recovery placeholder. The parser has already reported it, and the
// placeholder makes the argument count meaningless, so no count diagnostic
// follows (FailureScripts/dyn_array1: `a.Length(;`).
func hasUnparsedArgument(node ast.Node) bool {
	var args []ast.Expression
	switch call := node.(type) {
	case *ast.MethodCallExpression:
		args = call.Arguments
	case *ast.CallExpression:
		args = call.Arguments
	}
	for _, arg := range args {
		if _, invalid := arg.(*ast.InvalidExpression); invalid || arg == nil {
			return true
		}
	}
	return false
}

func (a *Analyzer) addArrayHelperIntegerExpectedAt(pos token.Position) {
	a.addArrayHelperError(pos, "Integer expression expected")
}

// addParameterTypeExpectedText reports DWScript's parameter-mismatch sentence.
// It is shared by every construct that checks an argument against a declared
// parameter type — array helpers, associative-array helpers and the set
// mutators Include/Exclude.
func (a *Analyzer) addParameterTypeExpectedText(pos token.Position, expected string, got string) {
	a.addArrayHelperError(pos,
		`Incompatible parameter types - "`+expected+`" expected (instead of "`+got+`")`)
}

func (a *Analyzer) addParameterTypeExpectedAt(pos token.Position, expected types.Type, got types.Type) {
	a.addArrayHelperError(pos,
		`Incompatible parameter types - "`+semanticTypeNameForDiagnostic(expected)+`" expected (instead of "`+semanticTypeNameForDiagnostic(got)+`")`)
}

func functionPointerFromFunctionType(fn *types.FunctionType) *types.FunctionPointerType {
	return types.FunctionPointerFromFunctionType(fn)
}

func (a *Analyzer) resolveNamedFunctionPointerType(name string) *types.FunctionPointerType {
	if name == "" {
		return nil
	}
	if sym, ok := a.symbols.Resolve(name); ok {
		if fn, ok := sym.Type.(*types.FunctionType); ok {
			return functionPointerFromFunctionType(fn)
		}
	}
	if fp := a.getBuiltinFunctionPointerType(name); fp != nil {
		return fp
	}
	if a.builtinRegistry != nil {
		if sig, ok := a.builtinRegistry.GetSignature(name); ok {
			var returnType types.Type
			if sig.ReturnType != nil && !sig.ReturnType.Equals(types.VOID) {
				returnType = sig.ReturnType
			}
			pointer := types.NewFunctionPointerType(sig.ParamTypes, returnType)
			pointer.Name = a.builtinDeclarationName(name)
			pointer.VarParams = slices.Clone(sig.VarParams)
			pointer.MinArgs = sig.MinArgs
			pointer.AllowedArgCounts = slices.Clone(sig.AllowedArgCounts)
			return pointer
		}
	}
	return nil
}

func (a *Analyzer) namedArrayHelperCallable(expr ast.Expression) (string, *types.FunctionPointerType, token.Position, bool) {
	switch e := expr.(type) {
	case *ast.Identifier:
		return e.Value, a.resolveNamedFunctionPointerType(e.Value), e.Token.Pos, false
	case *ast.AddressOfExpression:
		if identExpr, ok := e.Operator.(*ast.Identifier); ok {
			return identExpr.Value, a.resolveNamedFunctionPointerType(identExpr.Value), identExpr.Token.Pos, true
		}
	}
	return "", nil, token.Position{}, false
}

func callbackResultTypeName(fn *types.FunctionPointerType) string {
	if fn == nil || fn.ReturnType == nil {
		return "void"
	}
	return semanticTypeNameForDiagnostic(fn.ReturnType)
}

func (a *Analyzer) validateArrayIntegerArgAt(arg ast.Expression, pos token.Position) types.Type {
	argType := a.analyzeExpressionWithExpectedType(arg, types.INTEGER)
	if argType != nil && !a.canAssign(argType, types.INTEGER) {
		a.addArrayHelperIntegerExpectedAt(pos)
	}
	return argType
}

func isArrayNaturallySortable(elementType types.Type) bool {
	elementType = types.GetUnderlyingType(elementType)
	if elementType != nil && elementType.TypeKind() == "BOOLEAN" {
		// Boolean is an ordinal type (False < True) and has a natural sort order,
		// even though IsOrderedType excludes it for relational-operator purposes.
		return true
	}
	return types.IsOrderedType(elementType)
}

func (a *Analyzer) validateArrayIntegerArg(arg ast.Expression) types.Type {
	return a.validateArrayIntegerArgAt(arg, arg.Pos())
}

func (a *Analyzer) analyzeArrayMemberAccess(expr *ast.MemberAccessExpression, arrayType *types.ArrayType) types.Type {
	if expr == nil || expr.Member == nil {
		return nil
	}
	memberNameLower := ident.Normalize(expr.Member.Value)
	a.addArrayHelperCaseHint(expr.Member)

	member, isBuiltinHelper := types.LookupBuiltinHelper("array", memberNameLower)
	if a.checkDynamicArrayOnlyHelper(arrayType, expr.Member, member.Operation) {
		return nil
	}
	if a.checkArrayInstanceReceiver(expr.Object, arrayType, expr.Member, member.Operation, isBuiltinHelper) {
		return types.INTEGER
	}
	switch member.Operation {
	case types.HelperArrayLength, types.HelperArrayCount, types.HelperArrayHigh, types.HelperArrayLow:
		return types.INTEGER
	case types.HelperArrayReverse:
		return arrayType
	case types.HelperArrayClear:
		return types.VOID
	case types.HelperArrayPeek:
		return arrayType.ElementType
	case types.HelperArrayCopy:
		// Copy with no arguments duplicates the whole array.
		return arrayType
	case types.HelperArrayDelete, types.HelperArrayRemove, types.HelperArrayInsert, types.HelperArrayMove,
		types.HelperArraySwap, types.HelperArrayForEach, types.HelperArrayContains, types.HelperArrayFilter,
		types.HelperArrayAdd, types.HelperArrayPush, types.HelperArraySetLength, types.HelperArrayIndexOf,
		types.HelperArrayMap, types.HelperArrayJoin:
		// Every helper here needs at least one argument, so the bare member form
		// is always short of one. The remaining helpers answer from the array
		// alone and are legitimate without parentheses.
		a.addArrayHelperTooFewArgs(expr)
		if memberNameLower == "indexof" {
			return types.INTEGER
		}
		if memberNameLower == "join" {
			return types.STRING
		}
		if memberNameLower == "map" {
			return types.NewDynamicArrayType(arrayType.ElementType)
		}
		if memberNameLower == "remove" {
			return types.INTEGER
		}
		if memberNameLower == "contains" {
			return types.BOOLEAN
		}
		if memberNameLower == "filter" {
			return types.NewDynamicArrayType(arrayType.ElementType)
		}
		if memberNameLower == "swap" {
			return arrayType
		}
		return types.VOID
	case types.HelperArraySort:
		if !isArrayNaturallySortable(arrayType.ElementType) {
			a.addArrayHelperError(expr.Member.Token.Pos, "Array does not have a natural sort order")
		}
		return arrayType
	}

	return nil
}

// checkArrayAppend checks both the single element and sequence forms of
// Add, Push and +=. An array can itself be one element of a nested array.
func (a *Analyzer) checkArrayAppend(array *types.ArrayType, value types.Type, pos token.Position) bool {
	if array.ElementType == nil || value == nil || a.canAssign(value, array.ElementType) {
		return true
	}
	if seq, ok := types.GetUnderlyingType(value).(*types.ArrayType); ok {
		if seq.IsStatic() && seq.Size() == 0 || a.canAssign(seq.ElementType, array.ElementType) {
			return true
		}
	}
	a.addParameterTypeExpectedAt(pos, array.ElementType, value)
	return false
}

func (a *Analyzer) analyzeArrayMethodCall(expr *ast.MethodCallExpression, arrayType *types.ArrayType) types.Type {
	if expr == nil || expr.Method == nil {
		return nil
	}
	methodNameLower := ident.Normalize(expr.Method.Value)
	a.addArrayHelperCaseHint(expr.Method)

	member, isBuiltinHelper := types.LookupBuiltinHelper("array", methodNameLower)
	if !a.checkDynamicArrayOnlyHelper(arrayType, expr.Method, member.Operation) &&
		a.checkArrayInstanceReceiver(expr.Object, arrayType, expr.Method, member.Operation, isBuiltinHelper) {
		return types.VOID
	}
	switch member.Operation {
	case types.HelperArrayLength, types.HelperArrayCount, types.HelperArrayHigh, types.HelperArrayLow:
		if len(expr.Arguments) != 0 {
			a.addArrayHelperNoArgs(expr)
		}
		return types.INTEGER
	case types.HelperArrayAdd, types.HelperArrayPush:
		if len(expr.Arguments) == 0 {
			a.addArrayHelperTooFewArgs(expr)
			return types.VOID
		}
		elementType := arrayType.ElementType
		_, elementIsArray := types.GetUnderlyingType(elementType).(*types.ArrayType)
		for _, arg := range expr.Arguments {
			// Add/Push accept either an element or an array of elements to
			// append. Bracket literals passed to a non-array element type are
			// arrays of elements, so analyze them against the receiver type.
			expected := elementType
			if !elementIsArray {
				switch arg.(type) {
				case *ast.ArrayLiteralExpression, *ast.SetLiteral:
					expected = arrayType
				}
			}
			argType := a.analyzeExpressionWithExpectedType(arg, expected)
			a.checkArrayAppend(arrayType, argType, arg.Pos())
		}
		return types.VOID
	case types.HelperArraySetLength:
		if len(expr.Arguments) == 0 {
			a.addArrayHelperTooFewArgs(expr)
			return types.VOID
		}
		if len(expr.Arguments) > 1 {
			a.addArrayHelperTooManyArgs(expr)
			a.addArrayHelperError(expr.End(), "Expression expected")
		}
		a.validateArrayIntegerArg(expr.Arguments[0])
		return types.VOID
	case types.HelperArrayDelete:
		if len(expr.Arguments) == 0 {
			a.addArrayHelperTooFewArgs(expr)
			return types.VOID
		}
		if len(expr.Arguments) > 2 {
			a.addArrayHelperTooManyArgs(expr)
		}
		a.validateArrayIntegerArg(expr.Arguments[0])
		if len(expr.Arguments) > 1 {
			a.validateArrayIntegerArg(expr.Arguments[1])
		}
		return types.VOID
	case types.HelperArrayRemove:
		if len(expr.Arguments) == 0 {
			a.addArrayHelperTooFewArgs(expr)
			return types.INTEGER
		}
		if len(expr.Arguments) > 2 {
			a.addArrayHelperTooManyArgs(expr)
		}
		if argType := a.analyzeExpressionWithExpectedType(expr.Arguments[0], arrayType.ElementType); argType != nil && !a.canAssign(argType, arrayType.ElementType) {
			a.addParameterTypeExpectedAt(expr.Arguments[0].Pos(), arrayType.ElementType, argType)
		}
		if len(expr.Arguments) > 1 {
			a.validateArrayIntegerArgAt(expr.Arguments[1], expr.Arguments[0].Pos())
		}
		return types.INTEGER
	case types.HelperArrayIndexOf:
		if len(expr.Arguments) == 0 {
			a.addArrayHelperTooFewArgs(expr)
			return types.INTEGER
		}
		if len(expr.Arguments) > 2 {
			a.addArrayHelperTooManyArgs(expr)
		}
		if argType := a.analyzeExpressionWithExpectedType(expr.Arguments[0], arrayType.ElementType); argType != nil && !a.canAssign(argType, arrayType.ElementType) {
			a.addParameterTypeExpectedAt(expr.Arguments[0].Pos(), arrayType.ElementType, argType)
		}
		if len(expr.Arguments) > 1 {
			a.validateArrayIntegerArgAt(expr.Arguments[1], expr.Arguments[0].Pos())
		}
		return types.INTEGER
	case types.HelperArrayInsert:
		if len(expr.Arguments) < 2 {
			a.addArrayHelperTooFewArgs(expr)
			return types.VOID
		}
		if len(expr.Arguments) > 2 {
			a.addArrayHelperTooManyArgs(expr)
		}
		a.validateArrayIntegerArg(expr.Arguments[0])
		if argType := a.analyzeExpressionWithExpectedType(expr.Arguments[1], arrayType.ElementType); argType != nil && !a.canAssign(argType, arrayType.ElementType) {
			a.addParameterTypeExpectedAt(expr.Arguments[1].Pos(), arrayType.ElementType, argType)
		}
		return types.VOID
	case types.HelperArrayMove:
		if len(expr.Arguments) < 2 {
			a.addArrayHelperTooFewArgs(expr)
			return types.VOID
		}
		if len(expr.Arguments) > 2 {
			a.addArrayHelperTooManyArgs(expr)
		}
		a.validateArrayIntegerArg(expr.Arguments[0])
		a.validateArrayIntegerArg(expr.Arguments[1])
		return types.VOID
	case types.HelperArraySwap:
		if len(expr.Arguments) < 2 {
			a.addArrayHelperTooFewArgs(expr)
			return arrayType
		}
		if len(expr.Arguments) > 2 {
			a.addArrayHelperTooManyArgs(expr)
		}
		a.validateArrayIntegerArg(expr.Arguments[0])
		a.validateArrayIntegerArg(expr.Arguments[1])
		return arrayType
	case types.HelperArrayReverse:
		if len(expr.Arguments) != 0 {
			a.addArrayHelperNoArgs(expr)
		}
		return arrayType
	case types.HelperArrayClear:
		if len(expr.Arguments) != 0 {
			a.addArrayHelperNoArgs(expr)
		}
		return types.VOID
	case types.HelperArrayPeek:
		if len(expr.Arguments) != 0 {
			a.addArrayHelperNoArgs(expr)
		}
		return arrayType.ElementType
	case types.HelperArrayContains:
		if len(expr.Arguments) == 0 {
			a.addArrayHelperTooFewArgs(expr)
			return types.BOOLEAN
		}
		if len(expr.Arguments) > 1 {
			a.addArrayHelperTooManyArgs(expr)
		}
		if argType := a.analyzeExpressionWithExpectedType(expr.Arguments[0], arrayType.ElementType); argType != nil && !a.canAssign(argType, arrayType.ElementType) {
			a.addParameterTypeExpectedAt(expr.Arguments[0].Pos(), arrayType.ElementType, argType)
		}
		return types.BOOLEAN
	case types.HelperArrayFilter:
		if len(expr.Arguments) != 1 {
			if len(expr.Arguments) < 1 {
				a.addArrayHelperTooFewArgs(expr)
			} else {
				a.addArrayHelperTooManyArgs(expr)
			}
			return types.NewDynamicArrayType(arrayType.ElementType)
		}
		predicateType := types.NewFunctionPointerType([]types.Type{arrayType.ElementType}, types.BOOLEAN)
		arg := expr.Arguments[0]
		argType := a.analyzeArrayHelperCallbackArg(arg, predicateType)
		if argType != nil && !a.canAssign(argType, predicateType) {
			a.addParameterTypeExpectedAt(arg.Pos(), predicateType, argType)
		}
		return types.NewDynamicArrayType(arrayType.ElementType)
	case types.HelperArrayCopy:
		// Copy() / Copy(start) / Copy(start, count); zero args copies the whole array.
		if len(expr.Arguments) > 2 {
			a.addArrayHelperTooManyArgs(expr)
		}
		if len(expr.Arguments) >= 1 {
			a.validateArrayIntegerArg(expr.Arguments[0])
		}
		if len(expr.Arguments) > 1 {
			a.validateArrayIntegerArg(expr.Arguments[1])
		}
		return arrayType
	case types.HelperArrayForEach:
		callbackType := types.NewProcedurePointerType([]types.Type{arrayType.ElementType})
		if len(expr.Arguments) == 0 {
			a.addArrayHelperTooFewArgs(expr)
			return types.VOID
		}
		if len(expr.Arguments) > 1 {
			a.addArrayHelperTooManyArgs(expr)
		}
		arg := expr.Arguments[0]
		argType := a.analyzeArrayHelperCallbackArg(arg, callbackType)
		if argType != nil && !a.canAssign(argType, callbackType) {
			if name, fn, namePos, _ := a.namedArrayHelperCallable(arg); fn != nil {
				if len(fn.Parameters) != 1 || !a.canAssign(arrayType.ElementType, fn.Parameters[0]) {
					// The name that is no callback is compiled as a call. Only
					// one that needs arguments fails that call; a parameterless
					// one calls fine and just yields no callback
					// (FailureScripts/foreach_invalid_arg).
					if len(fn.Parameters) > 0 {
						a.addStructuredError(NewNoOverloadMatchError(namePos, name))
					}
					a.addParameterTypeExpectedText(arg.Pos(), semanticFunctionPointerName(callbackType), callbackResultTypeName(fn))
					return types.VOID
				}
				a.addParameterTypeExpectedText(arg.Pos(), semanticFunctionPointerName(callbackType), semanticNamedFunctionPointerName(name, fn))
				return types.VOID
			}
		}
		if argType != nil && !a.canAssign(argType, callbackType) {
			a.addParameterTypeExpectedAt(arg.Pos(), callbackType, argType)
		}
		return types.VOID
	case types.HelperArrayMap:
		if len(expr.Arguments) != 1 {
			if len(expr.Arguments) < 1 {
				a.addArrayHelperTooFewArgs(expr)
			} else {
				a.addArrayHelperTooManyArgs(expr)
			}
			return types.NewDynamicArrayType(arrayType.ElementType)
		}
		arg := expr.Arguments[0]
		// The callback receives the element type and may return any type. Pass
		// that as expected context so an untyped lambda parameter can be inferred
		// (`a.Map(lambda (e) => ...)`); a VARIANT result accepts any concrete
		// return type.
		expectedType := types.NewFunctionPointerType([]types.Type{arrayType.ElementType}, types.VARIANT)
		argType := a.analyzeArrayHelperCallbackArg(arg, expectedType)
		if argType == nil {
			return types.NewDynamicArrayType(arrayType.ElementType)
		}
		if identExpr, ok := arg.(*ast.Identifier); ok {
			if sym, exists := a.symbols.Resolve(identExpr.Value); exists {
				if fnType, ok := sym.Type.(*types.FunctionType); ok && len(fnType.Parameters) == 1 {
					if fnType.ConstParams != nil && len(fnType.ConstParams) > 0 && fnType.ConstParams[0] {
						a.addArrayHelperError(identExpr.Token.Pos, `More arguments expected`)
						a.addParameterTypeExpectedText(arg.Pos(),
							"function ("+semanticTypeNameForDiagnostic(arrayType.ElementType)+"): Any Type",
							semanticNamedFunctionSignature(identExpr.Value, fnType))
						return types.NewDynamicArrayType(arrayType.ElementType)
					}
				}
			}
		}
		if !a.canAssign(argType, expectedType) {
			a.addParameterTypeExpectedAt(arg.Pos(), expectedType, argType)
		}
		// The mapped array's element type is the callback's return type, whether
		// the callback is a lambda/function pointer or a named function.
		mappedElem := arrayType.ElementType
		switch cb := types.GetUnderlyingType(argType).(type) {
		case *types.FunctionPointerType:
			if cb.ReturnType != nil {
				mappedElem = cb.ReturnType
			}
		case *types.FunctionType:
			if cb.ReturnType != nil && cb.ReturnType != types.VOID {
				mappedElem = cb.ReturnType
			}
		}
		return types.NewDynamicArrayType(mappedElem)
	case types.HelperArraySort:
		if len(expr.Arguments) > 1 {
			a.addArrayHelperTooManyArgs(expr)
			return arrayType
		}
		if len(expr.Arguments) == 0 {
			if !isArrayNaturallySortable(arrayType.ElementType) {
				a.addArrayHelperError(expr.Method.Token.Pos, "Array does not have a natural sort order")
			}
			return arrayType
		}
		comparatorType := types.NewFunctionPointerType([]types.Type{arrayType.ElementType, arrayType.ElementType}, types.INTEGER)
		arg := expr.Arguments[0]
		argType := a.analyzeArrayHelperCallbackArg(arg, comparatorType)
		if argType != nil && !a.canAssign(argType, comparatorType) {
			if name, fn, namePos, isAddressOf := a.namedArrayHelperCallable(arg); fn != nil {
				if isAddressOf {
					a.addArrayHelperError(namePos, "More arguments expected")
					a.addArrayHelperError(arg.Pos(),
						`Incompatible types: "`+semanticTypeNameForDiagnostic(comparatorType)+`" and "`+semanticNamedFunctionPointerName(name, fn)+`"`)
					a.addParameterTypeExpectedText(arg.Pos(), semanticFunctionPointerName(comparatorType), "nil")
					return arrayType
				}
				a.addArrayHelperError(namePos, "More arguments expected")
				a.addParameterTypeExpectedText(arg.Pos(), semanticFunctionPointerName(comparatorType), callbackResultTypeName(fn))
				return arrayType
			}
			a.addArrayHelperError(arg.Pos(),
				`Incompatible types: "`+semanticTypeNameForDiagnostic(comparatorType)+`" and "`+semanticTypeNameForDiagnostic(argType)+`"`)
			a.addParameterTypeExpectedAt(arg.Pos(), comparatorType, argType)
		}
		return arrayType
	}

	return nil
}

// dynamicArrayOnlyHelpers are the array helpers upstream refuses on a static
// array: everything that grows, shrinks or reorders the storage, plus Copy,
// which yields a dynamic array. Low, High, Length and the read-only searching
// and mapping helpers stay available on both array kinds.
var dynamicArrayOnlyHelpers = map[types.BuiltinHelperOperation]bool{
	types.HelperArrayAdd:       true,
	types.HelperArrayPush:      true,
	types.HelperArrayPop:       true,
	types.HelperArrayPeek:      true,
	types.HelperArrayInsert:    true,
	types.HelperArrayDelete:    true,
	types.HelperArrayRemove:    true,
	types.HelperArrayClear:     true,
	types.HelperArraySetLength: true,
	types.HelperArraySwap:      true,
	types.HelperArrayMove:      true,
	types.HelperArrayCopy:      true,
}

// checkDynamicArrayOnlyHelper reports a helper that may not be used on a static
// array. It returns true when the diagnostic was emitted, in which case the
// caller must not go on to validate arguments: upstream stops at the
// restriction and says nothing further about the call.
func (a *Analyzer) checkDynamicArrayOnlyHelper(arrayType *types.ArrayType, method *ast.Identifier, op types.BuiltinHelperOperation) bool {
	if arrayType == nil || !arrayType.IsStatic() || method == nil || !dynamicArrayOnlyHelpers[op] {
		return false
	}
	a.addArrayHelperError(method.Token.Pos,
		`Array method "`+arrayHelperCanonicalName(method.Value)+`" is restricted to dynamic arrays`)
	return true
}

// helperReceiverIsTypeReference reports whether a helper was reached
// through the *type* rather than through a value of it, as in
// `TStrings.Add(...)`. A local of the same name shadows the type, so the symbol
// table is consulted first.
func (a *Analyzer) helperReceiverIsTypeReference(object ast.Expression) bool {
	objIdent, ok := object.(*ast.Identifier)
	if !ok {
		return false
	}
	if _, shadowed := a.symbols.Resolve(objIdent.Value); shadowed {
		return false
	}
	_, err := types.TypeFromString(objIdent.Value)
	return err == nil || a.hasType(objIdent.Value)
}

// typeOnlyArrayHelpers are the helpers answerable from the array type alone.
// Low is always one: it is 0 for every dynamic array. Length, Count and High
// need the actual storage, so they are type-only for static arrays, whose
// bounds are fixed at compile time.
func typeOnlyArrayHelper(op types.BuiltinHelperOperation, static bool) bool {
	if op == types.HelperArrayLow {
		return true
	}
	if !static {
		return false
	}
	return op == types.HelperArrayHigh || op == types.HelperArrayLength || op == types.HelperArrayCount
}

// checkArrayInstanceReceiver reports a helper that needs a value but was given
// the array type. It returns true when the diagnostic was emitted.
func (a *Analyzer) checkArrayInstanceReceiver(object ast.Expression, arrayType *types.ArrayType, method *ast.Identifier, op types.BuiltinHelperOperation, isBuiltinHelper bool) bool {
	// Only the intrinsic helpers are restricted. A user helper's class function
	// is *meant* to be called on the type (`TIntArray.Series(3)`), so a name the
	// intrinsic table does not know must fall through untouched.
	if !isBuiltinHelper || arrayType == nil || method == nil || !a.helperReceiverIsTypeReference(object) {
		return false
	}
	if typeOnlyArrayHelper(op, arrayType.IsStatic()) {
		return false
	}
	a.addArrayHelperError(method.Token.Pos, "Array instance expected")
	return true
}

// analyzeArrayHelperCallbackArg analyzes the callback argument of an intrinsic
// array helper.
//
// Upstream reads these through the array-method reader rather than through the
// ordinary assignment coercion, so a routine named here stays a reference and is
// reported against the callback signature — `a.ForEach(IntToStr)` draws
// `Incompatible parameter types … (instead of "function IntToStr(Integer): String")`,
// naming the routine's own signature, and never the implicit call's
// `More arguments expected`. It is the same separate reader that anchors the
// helpers' own arity diagnostics one column past the member name.
//
// The flag covers the whole argument expression, so a routine reference nested
// deeper inside it is suppressed too. That only ever withholds a diagnostic,
// never invents one, and no fixture nests a reference that far.
func (a *Analyzer) analyzeArrayHelperCallbackArg(arg ast.Expression, callbackType types.Type) types.Type {
	previous := a.inArrayHelperCallback
	a.inArrayHelperCallback = true
	defer func() { a.inArrayHelperCallback = previous }()
	return a.analyzeExpressionWithExpectedType(arg, callbackType)
}
