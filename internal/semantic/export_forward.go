package semantic

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Only a routine at this lexical level may implement a pending forward.
// The returned symbol is the only one registration may consume.
func (st *SymbolTable) matchingForward(name string, impl *types.FunctionType, defaults parameterDefaults) *Symbol {
	local, ok := st.symbols.Get(name)
	if !ok {
		return nil
	}
	for _, candidate := range unitCandidates(local) {
		sig, ok := candidate.Type.(*types.FunctionType)
		if !ok || !candidate.IsForward {
			continue
		}
		if candidate.HasOverloadDirective {
			if sameOverloadDeclaration(sig, impl, defaults) {
				return candidate
			}
		} else if !local.IsOverloadSet || SignaturesEqual(sig, impl) && sig.ReturnType.Equals(impl.ReturnType) && defaultParametersMatch(sig, impl) {
			// Ordinary forwards bind by name before CheckParams diagnoses a mismatch.
			return candidate
		}
	}
	return nil
}

// sameOverloadDeclaration follows IsSameOverloadOf and SameParam. This is
// directional: the body may omit a default. Calls and references have their
// own selection rules and do not compare parameter names.
func sameOverloadDeclaration(decl, impl *types.FunctionType, defaults parameterDefaults) bool {
	if decl.IsConstructor != impl.IsConstructor || decl.IsDestructor != impl.IsDestructor || decl.IsClassMethod != impl.IsClassMethod ||
		!decl.ReturnType.Equals(impl.ReturnType) || !SignaturesEqual(decl, impl) {
		return false
	}
	for i := range impl.Parameters {
		if !ident.Equal(functionParameterName(decl, i), functionParameterName(impl, i)) ||
			parameterFlag(decl.StrictParams, i) != parameterFlag(impl.StrictParams, i) ||
			parameterFlag(decl.OpenArrayParams, i) != parameterFlag(impl.OpenArrayParams, i) {
			return false
		}
		if i < len(impl.DefaultValues) && defaults.mismatch(decl, impl.DefaultValues[i], i) {
			return false
		}
	}
	return true
}

func parameterFlag(flags []bool, i int) bool { return i < len(flags) && flags[i] }
