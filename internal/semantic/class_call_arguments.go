package semantic

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

// selectMemberCallOverload keeps overload directives meaningful even when only
// one declaration is visible. Unmarked single signatures defer to type checking.
func (a *Analyzer) selectMemberCallOverload(overloads []*types.MethodInfo, args []ast.Expression, name string, pos token.Position) *types.MethodInfo {
	if len(overloads) == 1 && !overloads[0].HasOverloadDirective {
		return overloads[0]
	}
	argTypes := make([]types.Type, len(args))
	failed := false
	for i, arg := range args {
		argTypes[i] = a.analyzeOverloadArgument(arg)
		if argTypes[i] == nil {
			failed = true
		}
	}
	if failed {
		return nil
	}
	if selected := rankMemberOverloads(overloads, args, argTypes); selected != nil {
		return selected
	}
	diagnostic := NewNoOverloadMatchError(pos, name)
	diagnostic.AfterChildren = true
	a.addStructuredError(diagnostic)
	return nil
}

func rankMemberOverloads(overloads []*types.MethodInfo, args []ast.Expression, argTypes []types.Type) *types.MethodInfo {
	candidates := make([]types.Type, len(overloads))
	for i, method := range overloads {
		candidates[i] = method.Signature
	}
	matches, _ := types.BestOverloadsWithStorage(candidates, argTypes, argumentStorageTypes(args, argTypes))
	return nearestMember(overloads, matches)
}

// CollectMethodOverloads visits the closest class first. Only the declaring
// class breaks a distance tie, so copied signatures in empty subclasses
// never outrank local declarations. Preserve ambiguity within one owner.
func nearestMember(overloads []*types.MethodInfo, matches []int) *types.MethodInfo {
	if len(matches) == 0 {
		return nil
	}
	first := overloads[matches[0]]
	for _, index := range matches[1:] {
		other := overloads[index]
		if first.DeclaringClass == nil || other.DeclaringClass == nil ||
			first.DeclaringClass == other.DeclaringClass || !types.IsSubclassOf(first.DeclaringClass, other.DeclaringClass) {
			return nil
		}
	}
	return first
}

// analyzeClassCallArguments reads every supplied argument before validating the
// signature. Upstream records child errors while reading arguments, then checks
// types and finally counts; only errors from that type check suppress arity.
func (a *Analyzer) analyzeClassCallArguments(signature *types.FunctionType, args []ast.Expression, pos token.Position) {
	a.analyzeMemberCallArguments(signature, args, pos, false)
}

// analyzeMemberCallArguments also handles record methods, whose implicit Self
// occupies argument 0 upstream. It shifts both diagnostic indices and the lookup
// into written argument positions; the final argument falls back to the method.
func (a *Analyzer) analyzeMemberCallArguments(signature *types.FunctionType, args []ast.Expression, pos token.Position, hasSelfArgument bool) {
	if a.checkMemberCallArguments(signature, args, pos, hasSelfArgument) {
		a.addMemberCallCountError(signature, len(args), pos)
	}
}

// checkMemberCallArguments reads every child before the signature check.
// A mismatch in that check suppresses the call's own count diagnostic.
// Stored pointers share this order but may accept disjoint argument counts.
func (a *Analyzer) checkMemberCallArguments(signature *types.FunctionType, args []ast.Expression, pos token.Position, hasSelfArgument bool) bool {
	argTypes := make([]types.Type, len(args))
	failed := make([]bool, len(args))
	for i, arg := range args {
		mark := len(a.errors)
		if i < len(signature.Parameters) {
			strict := i < len(signature.StrictParams) && signature.StrictParams[i]
			argTypes[i] = a.analyzeArgumentForParameter(arg, signature.Parameters[i], strict)
		} else {
			argTypes[i] = a.analyzeExpression(arg)
		}
		failed[i] = argTypes[i] == nil || a.errorsSince(mark)
	}

	mark := len(a.errors)
	for i, argType := range argTypes {
		if i >= len(signature.Parameters) {
			break
		}
		strict := i < len(signature.StrictParams) && signature.StrictParams[i]
		if failed[i] {
			continue
		}
		index, argPos := i, args[i].Pos()
		if hasSelfArgument {
			index++
			argPos = pos
			if index < len(args) {
				argPos = args[index].Pos()
			}
		}

		expected := signature.Parameters[i]
		if !a.argumentMatchesParameter(argType, expected, strict) {
			a.addArgumentTypeError(index, semanticTypeNameForDiagnostic(expected), argType, argPos)
			continue
		}
		if i < len(signature.VarParams) && signature.VarParams[i] {
			a.checkVarParameter(index, functionParameterName(signature, i), args[i], argType, expected, argPos)
		}
	}
	return !a.errorsSince(mark)
}

// addMemberCallCountError is for ordinary named members. Unlike specialized
// array helpers, upstream uses Too many arguments even for parameterless methods.
func (a *Analyzer) addMemberCallCountError(signature *types.FunctionType, count int, pos token.Position) {
	var message string
	switch {
	case count < requiredParamCount(signature):
		message = msgMoreArgumentsExpected
	case count > len(signature.Parameters):
		message = msgTooManyArguments
	default:
		return
	}
	a.addCallCountAfterChildren(pos, message)
}
