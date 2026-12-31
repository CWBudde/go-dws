package semantic

import (
	"slices"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// isBoundHelperMethod recognizes the signature installed in a helper body.
// Comparing the resolved binding, rather than just its name, preserves local
// routines and parameters that shadow a helper member and source-order lookup.
func (a *Analyzer) isBoundHelperMethod(name string, signature *types.FunctionType) bool {
	key := ident.Normalize(name)
	for owner := a.currentHelperType; owner != nil; owner = owner.ParentHelper {
		if slices.Contains(owner.MethodOverloads[key], signature) {
			return true
		}
	}
	return false
}

// analyzeHelperCallArguments preserves the selected signature's receiver role.
// Instance helpers (including function helpers) and nonstatic class helpers for
// structured targets pass Self as argument zero upstream. Static methods and
// class helpers for primitive/interface targets have no receiver argument.
func (a *Analyzer) analyzeHelperCallArguments(receiver types.Type, member *ast.Identifier, signature *types.FunctionType, args []ast.Expression) {
	if binding, ok := a.semanticInfo.GetOverload(member); ok && binding.HelperReceiver != ast.HelperReceiverDefault {
		a.analyzeMemberCallArguments(signature, args, member.Pos(), binding.HelperReceiver != ast.HelperWrittenSelf)
		return
	}
	a.checkHelperArguments(receiver, member.Value, signature, args, member.Pos())
}

func (a *Analyzer) checkHelperArguments(receiver types.Type, name string, signature *types.FunctionType, args []ast.Expression, pos token.Position) {
	hasSelf := true
	key := ident.Normalize(name)
	for _, helper := range a.getHelpersForType(receiver) {
		for owner := helper; owner != nil; owner = owner.ParentHelper {
			if owner.StaticMethods[signature] {
				hasSelf = false
			} else if slices.Contains(owner.ClassMethodOverloads[key], signature) {
				switch types.GetUnderlyingType(owner.TargetType).(type) {
				case *types.ClassType, *types.RecordType:
					hasSelf = true
				default:
					hasSelf = false
				}
			}
		}
	}
	a.analyzeMemberCallArguments(signature, args, pos, hasSelf)
}
