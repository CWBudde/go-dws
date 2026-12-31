package semantic

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// checkOrdinaryForward mirrors CompareFuncKinds and CompareFuncSymbolParams.
// Unlike overload selection, a mismatch here does not prevent binding.
func (a *Analyzer) checkOrdinaryForward(decl *ast.FunctionDecl, original, impl *types.FunctionType) {
	pos := decl.AfterSignaturePos
	if !pos.IsValid() {
		pos = decl.Name.Pos()
	}
	report := func(message string) {
		a.addStructuredError(NewGenericError(pos, message))
	}
	if kind := getFunctionKind(original); kind != getFunctionKind(impl) {
		report(fmt.Sprintf(`Declaration should be "%s"`, kind))
	}
	if original.ReturnType != types.VOID && !operatorBindingTypesCompatible(impl.ReturnType, original.ReturnType) {
		report(fmt.Sprintf(`Result type should be "%s"`, semanticTypeNameForDiagnostic(original.ReturnType)))
	}
	if len(original.Parameters) != len(impl.Parameters) {
		report(fmt.Sprintf("Expected %d parameters (instead of %d)", len(original.Parameters), len(impl.Parameters)))
		return
	}
	for i := range original.Parameters {
		if message := a.forwardParameterMismatch(original, impl, i); message != "" {
			report(message)
		}
	}
}

// CheckParams emits at most one diagnostic for each parameter.
func (a *Analyzer) forwardParameterMismatch(original, impl *types.FunctionType, i int) string {
	name := original.ParamNames[i]
	if !ident.Equal(name, impl.ParamNames[i]) {
		return fmt.Sprintf(`Parameter %d - Name "%s" expected`, i, name)
	}
	if !operatorBindingTypesCompatible(impl.Parameters[i], original.Parameters[i]) {
		return fmt.Sprintf(`Parameter %d - Type "%s" expected (instead of "%s")`, i,
			semanticTypeNameForDiagnostic(original.Parameters[i]), semanticTypeNameForDiagnostic(impl.Parameters[i]))
	}
	mode := parameterModeMismatch(original.VarParams[i], original.ConstParams[i], impl.VarParams[i], impl.ConstParams[i])
	if mode != "" {
		return fmt.Sprintf("Parameter %d (%s) - %s-parameter expected", i, name, mode)
	}
	if a.defaultConstants.mismatch(original, impl.DefaultValues[i], i) {
		return parameterDefaultMismatchMessage(i, name)
	}
	return ""
}
