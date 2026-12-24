package semantic

import (
	"slices"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// SignaturesEqual compares signatures using the shared type-system rules.
func SignaturesEqual(left, right *types.FunctionType) bool {
	return types.SignaturesEqual(left, right)
}

// ResolveOverload selects a semantic symbol using the shared type-system rules.
func ResolveOverload(candidates []*Symbol, argTypes []types.Type) (*Symbol, error) {
	signatures := make([]types.Type, len(candidates))
	for index, candidate := range candidates {
		signatures[index] = candidate.Type
	}
	index, err := types.ResolveOverload(signatures, argTypes)
	if err != nil {
		return nil, err
	}
	return candidates[index], nil
}

// resolveCallOverload is ResolveOverload for written arguments, whose form
// decides which var parameters they can fill.
func resolveCallOverload(candidates []*Symbol, args []ast.Expression, argTypes []types.Type) (*Symbol, error) {
	signatures := make([]types.Type, len(candidates))
	for index, candidate := range candidates {
		signatures[index] = candidate.Type
	}
	index, err := types.ResolveOverloadWithStorage(signatures, argTypes, argumentStorageTypes(args, argTypes))
	if err != nil {
		return nil, err
	}
	return candidates[index], nil
}

// argumentStorageTypes returns the slot type of each argument, or nil for
// @Routine, which supplies a fresh slot (see checkVarParameter).
func argumentStorageTypes(args []ast.Expression, argTypes []types.Type) []types.Type {
	storageTypes := slices.Clone(argTypes)
	for i, arg := range args {
		if isRoutineAddress(arg) {
			storageTypes[i] = nil
		}
	}
	return storageTypes
}

// declaredMethodName returns the original-cased declared name of a method or
// constructor in the class hierarchy, or "" if unknown.
func (a *Analyzer) declaredMethodName(classType *types.ClassType, name string) string {
	normalized := ident.Normalize(name)
	for current := classType; current != nil; current = current.Parent {
		if declared, ok := current.MethodDeclNames[normalized]; ok {
			return declared
		}
	}
	return ""
}

// analyzeOverloadArgument analyzes a call argument for overload resolution.
// An empty array literal carries no inherent element type; it gets an
// "array of Variant" placeholder so it can match any array-typed parameter
// (the winning overload's parameter type then applies at the call).
func (a *Analyzer) analyzeOverloadArgument(arg ast.Expression) types.Type {
	if lit, ok := arg.(*ast.ArrayLiteralExpression); ok && len(lit.Elements) == 0 {
		return types.NewDynamicArrayType(types.VARIANT)
	}
	return a.analyzeExpression(arg)
}

// requiredParamCount returns the number of parameters without default values,
// i.e. the minimum number of arguments a call must supply.
func requiredParamCount(sig *types.FunctionType) int {
	if len(sig.DefaultValues) != len(sig.Parameters) {
		return len(sig.Parameters)
	}
	required := 0
	for _, def := range sig.DefaultValues {
		if def == nil {
			required++
		}
	}
	return required
}

// mergeStrictParams keeps the strict (`type`) parameter flags of a declaration
// signature on the implementation signature that replaces it.
func mergeStrictParams(impl, decl *types.FunctionType) {
	if decl == nil || impl == nil || len(decl.StrictParams) != len(impl.StrictParams) {
		return
	}
	for i, strict := range decl.StrictParams {
		impl.StrictParams[i] = impl.StrictParams[i] || strict
	}
}

// mergeDefaultValues copies parameter default values from a declaration signature
// into an implementation signature for parameters where the implementation did not
// respecify them. DWScript allows (and expects) implementations to omit defaults
// that were declared in the class/interface declaration.
func mergeDefaultValues(impl, decl *types.FunctionType) {
	if decl == nil || impl == nil || len(decl.DefaultValues) != len(decl.Parameters) {
		return
	}
	if len(impl.DefaultValues) != len(impl.Parameters) || len(impl.Parameters) != len(decl.Parameters) {
		return
	}
	for i, def := range decl.DefaultValues {
		if impl.DefaultValues[i] == nil {
			impl.DefaultValues[i] = def
		}
	}
}

// visibleMethodOverloads filters after inheritance and hiding, before
// ranking argument conversions. An inherited overload retains its owner's
// access rules even when a descendant adds another signature.
func (a *Analyzer) visibleMethodOverloads(class *types.ClassType, name string, overloads []*types.MethodInfo) []*types.MethodInfo {
	return slices.DeleteFunc(overloads, func(method *types.MethodInfo) bool {
		if method.IsConstructor || method.Visibility == int(ast.VisibilityPublic) {
			return false
		}
		for owner := class; owner != nil; owner = owner.Parent {
			if slices.Contains(owner.GetMethodOverloads(name), method) {
				return !a.checkVisibility(owner, method.Visibility, name, "method")
			}
		}
		return false
	})
}
