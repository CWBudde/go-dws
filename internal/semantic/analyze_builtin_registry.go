package semantic

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// analyzeRegisteredBuiltin checks ordinary calls against shared signatures.
// Diagnostic policies preserve expression-error order and recovery behavior.
func (a *Analyzer) analyzeRegisteredBuiltin(name string, args []ast.Expression, call *ast.CallExpression) (types.Type, bool) {
	info, ok := a.builtinRegistry.Get(name)
	if !ok || info.Signature == nil {
		return nil, false
	}
	sig := info.Signature
	style := builtinDiagnosticStyles[ident.Normalize(name)]
	diagnosticName := info.Name
	if style.name != "" {
		diagnosticName = style.name
	}
	result := sig.ReturnType
	if result == nil && !style.nilProcedureResult {
		result = types.VOID
	}
	if !sig.AcceptsArgCount(len(args)) {
		a.reportBuiltinArity(sig, style, diagnosticName, len(args), call)
		if style.variantArityResult {
			result = types.VARIANT
		}
		if style.arityRecovery == stopAfterArityError {
			return result, true
		}
	}
	analyzedArgs := args
	if style.arityRecovery == recoverDeclaredArguments && len(args) > len(sig.ParamTypes) {
		analyzedArgs = args[:len(sig.ParamTypes)]
	}
	if style.analyzeAllFirst {
		actual := make([]types.Type, len(analyzedArgs))
		for index, arg := range analyzedArgs {
			mark := len(a.errors)
			actual[index] = a.analyzeBuiltinArgument(sig, index, arg)
			a.checkBuiltinVarArgument(sig, diagnosticName, index, arg)
			if a.checkValuelessBuiltinArgument(sig, index, arg, actual[index], mark) {
				actual[index] = nil
			}
		}
		a.checkBuiltinArguments(sig, style, diagnosticName, actual, call)
	} else {
		for index, arg := range analyzedArgs {
			mark := len(a.errors)
			actual := a.analyzeBuiltinArgument(sig, index, arg)
			a.checkBuiltinVarArgument(sig, diagnosticName, index, arg)
			if a.checkValuelessBuiltinArgument(sig, index, arg, actual, mark) {
				continue
			}
			a.checkBuiltinArgument(sig, style, diagnosticName, index, actual, call)
		}
	}
	return result, true
}

// A bare parameterless routine supplies its result when a builtin needs a
// value. Preserve explicit addresses and arguments accepted as references.
func (a *Analyzer) analyzeBuiltinArgument(sig *builtins.FunctionSignature, index int, arg ast.Expression) types.Type {
	actual := a.analyzeExpression(arg)
	if index < len(sig.ParamTypes) && !sig.IsVarParam(index) && !types.IsPointerType(sig.ParamTypes[index]) {
		actual = a.readBareStoredCallback(arg, actual)
	}
	if !types.IsPointerType(actual) || sig.IsVarParam(index) || sig.AcceptsArgument(index, actual) {
		return actual
	}
	if _, _, result := a.resolveImplicitCall(arg); result != nil && result != types.VOID {
		a.semanticInfo.SetImplicitCall(arg)
		a.semanticInfo.SetResolvedType(arg, result)
		return result
	}
	return actual
}

// checkValuelessBuiltinArgument reports a procedure call passed where a
// builtin parameter needs a value, in DWScript's short sentence anchored on the
// argument (FailureScripts/use_proc_result2: `Print(Print(”))`). Even a
// Variant parameter cannot take the result of a procedure. It reports whether
// the argument was valueless, so no second diagnostic follows for it.
//
// Only a call whose own analysis succeeded counts: the analyzer also types
// names it cannot resolve as void, and an argument that already failed has
// been reported (FailureScripts/array_error6).
func (a *Analyzer) checkValuelessBuiltinArgument(sig *builtins.FunctionSignature, index int, arg ast.Expression, actual types.Type, mark int) bool {
	// Output procedures read a bare parameterless routine as a call.
	// Explicit addresses remain references.
	if sig.IsVariadic && sig.ReturnType == nil && types.IsPointerType(actual) {
		if _, _, result := a.resolveImplicitCall(arg); result == types.VOID {
			actual = result
		}
	}
	if _, valueless := actual.(*types.VoidType); !valueless || !a.isProcedureCall(arg) || a.errorsSince(mark) {
		return false
	}
	paramIndex := index
	if paramIndex >= len(sig.ParamTypes) && sig.IsVariadic {
		paramIndex = len(sig.ParamTypes) - 1
	}
	if paramIndex < 0 || paramIndex >= len(sig.ParamTypes) {
		return false
	}
	a.addArgumentTypeError(index, semanticTypeNameForDiagnostic(sig.ParamTypes[paramIndex]), actual, arg.Pos())
	return true
}

// checkBuiltinVarArgument reports an argument passed to a by-reference builtin
// parameter that is not assignable. Its exact type is checked separately by the
// signature constraint attached alongside the var marker.
func (a *Analyzer) checkBuiltinVarArgument(sig *builtins.FunctionSignature, name string, index int, arg ast.Expression) {
	if !sig.IsVarParam(index) {
		return
	}
	a.markVarArgumentWritten(arg)
	if a.isLValue(arg) {
		return
	}
	a.addError("var parameter %d to function '%s' requires a variable (identifier, array element, or field), got %s at %s",
		index+1, name, arg.String(), arg.Pos().String())
}

func (a *Analyzer) reportBuiltinArity(sig *builtins.FunctionSignature, style builtinDiagnosticStyle, name string, count int, call *ast.CallExpression) {
	if style.excessDiagnostic != excessDefault && sig.MaxArgs >= 0 && count > sig.MaxArgs {
		pos := callNamePos(call.Function, call.Token.Pos)
		if style.excessDiagnostic == excessOverload {
			a.addNoOverloadedVersion(name, pos)
		} else {
			a.addTooManyArguments(pos)
		}
		return
	}
	if style.silentMissingArguments && count == 0 {
		return
	}
	if style.arityFormat != "" {
		a.addError(style.arityFormat, call.Token.Pos.String())
		return
	}
	a.addError("function '%s' expects %s%s, got %d at %s", name,
		builtinArityDescription(sig, style), style.aritySuffix, count, call.Token.Pos.String())
}

func builtinArityDescription(sig *builtins.FunctionSignature, style builtinDiagnosticStyle) string {
	if len(sig.AllowedArgCounts) != 0 {
		counts := make([]string, len(sig.AllowedArgCounts))
		for index, count := range sig.AllowedArgCounts {
			counts[index] = strconv.Itoa(count)
		}
		return strings.Join(counts, " or ") + " arguments"
	}
	switch {
	case sig.MinArgs == sig.MaxArgs:
		if sig.MinArgs == 1 {
			return "1 argument"
		}
		if sig.MinArgs == 0 && style.noArguments {
			return "no arguments"
		}
		return fmt.Sprintf("%d arguments", sig.MinArgs)
	case sig.MaxArgs < 0:
		return fmt.Sprintf("at least %d arguments", sig.MinArgs)
	case style.optionalOr:
		return fmt.Sprintf("%d or %d arguments", sig.MinArgs, sig.MaxArgs)
	default:
		return fmt.Sprintf("%d to %d arguments", sig.MinArgs, sig.MaxArgs)
	}
}

func (a *Analyzer) checkBuiltinArguments(sig *builtins.FunctionSignature, style builtinDiagnosticStyle, name string, actual []types.Type, call *ast.CallExpression) {
	if style.groupFormat != "" {
		valid := true
		values := make([]any, 0, len(actual)+1)
		for index, typ := range actual {
			if typ == nil {
				return
			}
			values = append(values, typ.String())
			valid = sig.AcceptsArgument(index, typ) && valid
		}
		if !valid {
			values = append(values, call.Token.Pos.String())
			a.addError(style.groupFormat, values...)
		}
		return
	}
	for index, typ := range actual {
		a.checkBuiltinArgument(sig, style, name, index, typ, call)
	}
}

func (a *Analyzer) checkBuiltinArgument(sig *builtins.FunctionSignature, style builtinDiagnosticStyle, name string, index int, actual types.Type, call *ast.CallExpression) {
	paramIndex := index
	if paramIndex >= len(sig.ParamTypes) && (sig.IsVariadic || style.arityRecovery == recoverAllArguments) {
		paramIndex = len(sig.ParamTypes) - 1
	}
	// Print and PrintLn take Variant values. A class reference cannot
	// be boxed, including one retained after a coalescing error.
	if _, meta := types.GetUnderlyingType(actual).(*types.ClassOfType); meta &&
		(ident.Equal(name, "Print") || ident.Equal(name, "PrintLn")) {
		a.addArgumentTypeErrorAfterChildren(index, types.VARIANT, actual, expressionStart(call.Arguments[index]))
		return
	}
	if paramIndex < 0 || sig.AcceptsArgument(paramIndex, actual) {
		return
	}
	if style.invalidOperands {
		a.addStructuredError(NewInvalidOperandsError(expressionStart(call.Arguments[index])))
		return
	}
	if style.argumentTypeErrors {
		a.addArgumentTypeError(index, semanticTypeNameForDiagnostic(sig.ParamTypes[paramIndex]), actual, call.Arguments[index].Pos())
		return
	}
	pos := call.Token.Pos.String()
	if style.arrayElementFormat != "" && paramIndex == 0 {
		if array, ok := actual.(*types.ArrayType); ok {
			a.addError(style.arrayElementFormat, array.ElementType.String(), pos)
			return
		}
	}
	if format := builtinArgumentFormat(style, paramIndex, index); format != "" {
		a.addError(format, actual.String(), pos)
		return
	}
	expected := sig.ParamTypes[paramIndex]
	description := expected.String()
	if expected == types.FLOAT {
		description = "Integer or Float"
	}
	position := "argument"
	if len(sig.ParamTypes) > 1 {
		position = fmt.Sprintf("argument %d", index+1)
	}
	expectation := description + " as " + position
	if paramIndex < len(style.arguments) && style.arguments[paramIndex] != "" {
		expectation = style.arguments[paramIndex]
	}
	a.addError("function '%s' expects %s, got %s at %s", name, expectation, actual.String(), pos)
}

// parameterlessBuiltinType returns the result type of a builtin that can be
// called without arguments, so a bare identifier such as `Random`, `Now` or
// `RandG` types as an implicit call (`Random*0`, `var t := Now`) instead of
// falling back to VOID.
//
// Every parameter must be optional and the signature non-variadic. A bare name
// with optional parameters cannot mean a reference instead: such signatures are
// never expressible as function pointers (registrySignatureAsFunctionPointer),
// so, as in DWScript, the name is a call with the defaults. Procedures
// qualify the same way — `CleanupGlobalVars;` is a statement exactly like
// `Randomize;` — and type as VOID.
func (a *Analyzer) parameterlessBuiltinType(name string) (types.Type, bool) {
	sig, ok := a.builtinRegistry.GetSignature(name)
	if !ok || sig.IsVariadic || sig.MinArgs != 0 {
		return nil, false
	}
	if len(sig.AllowedArgCounts) > 0 && !slices.Contains(sig.AllowedArgCounts, 0) {
		return nil, false
	}
	if sig.ReturnType == nil {
		return types.VOID, true
	}
	return sig.ReturnType, true
}

func builtinArgumentFormat(style builtinDiagnosticStyle, paramIndex, index int) string {
	formatIndex := paramIndex
	repeat := style.arityRecovery == recoverAllArguments
	if len(style.argumentFormats) == 1 && strings.Contains(style.argumentFormats[0], "{index}") {
		repeat = true
	}
	if formatIndex >= len(style.argumentFormats) && repeat {
		formatIndex = len(style.argumentFormats) - 1
	}
	if formatIndex < 0 || formatIndex >= len(style.argumentFormats) {
		return ""
	}
	return strings.ReplaceAll(style.argumentFormats[formatIndex], "{index}", strconv.Itoa(index+1))
}
