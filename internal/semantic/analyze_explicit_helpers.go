package semantic

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

type explicitHelperSignature struct {
	typ    *types.FunctionType
	owner  *types.HelperType
	index  int
	marked bool
}

// explicitHelperSignatures describes the written arguments of a call through a
// helper name. Instance methods take an explicit first receiver; nonstatic class
// methods on structured targets take a type receiver instead.
func (a *Analyzer) explicitHelperSignatures(helper *types.HelperType, name string) ([]explicitHelperSignature, string) {
	for owner := helper; owner != nil; owner = owner.ParentHelper {
		decl, ok := owner.Decl.(*ast.HelperDecl)
		if !ok {
			continue
		}
		var signatures []explicitHelperSignature
		var declaredName string
		for _, method := range decl.Methods {
			if !ident.Equal(method.Name.Value, name) {
				continue
			}
			declaredName = method.Name.Value
			// Start from the checked signature. Re-reading the AST here would
			// restore rejected defaults and resolve names in the caller's scope.
			overloads := owner.MethodOverloads[ident.Normalize(name)]
			if len(signatures) >= len(overloads) {
				break
			}
			typ := overloads[len(signatures)]
			if receiver := explicitHelperReceiverType(owner.TargetType, method); receiver != nil && !method.IsHelper {
				typ = withHelperReceiver(typ, receiver)
			}
			signatures = append(signatures, explicitHelperSignature{typ: typ, owner: owner, index: len(signatures), marked: method.IsOverload})
		}
		if len(signatures) != 0 {
			return signatures, declaredName
		}
	}
	return nil, ""
}

// withHelperReceiver adds a written Self argument without changing the
// signature used by bound calls.
func withHelperReceiver(method *types.FunctionType, receiver types.Type) *types.FunctionType {
	view := types.NewFunctionType(append([]types.Type{receiver}, method.Parameters...), method.ReturnType)
	view.ParamNames[0] = "Self"
	_, view.StrictParams[0] = receiver.(*types.RecordMetaType)
	copy(view.ParamNames[1:], method.ParamNames)
	copy(view.ParamTypeNames[1:], method.ParamTypeNames)
	copy(view.DefaultValues[1:], method.DefaultValues)
	copy(view.VarParams[1:], method.VarParams)
	copy(view.ConstParams[1:], method.ConstParams)
	copy(view.LazyParams[1:], method.LazyParams)
	copy(view.StrictParams[1:], method.StrictParams)
	if method.OpenArrayParams != nil {
		view.OpenArrayParams = append([]bool{false}, method.OpenArrayParams...)
	}
	return view
}

func (a *Analyzer) analyzeExplicitHelperCall(helper *types.HelperType, member *ast.Identifier, args []ast.Expression) (types.Type, bool) {
	signatures, declaredName := a.explicitHelperSignatures(helper, member.Value)
	if len(signatures) == 0 {
		return nil, false
	}
	a.addIdentifierCaseHint(member, declaredName)
	selected, ok := a.selectExplicitHelperOverload(signatures, member, args, declaredName)
	if !ok {
		return nil, true
	}
	signature := signatures[selected].typ
	a.annotateExplicitHelperCall(member, signatures[selected])
	if signatures[selected].marked || len(signatures) > 1 {
		owner := signatures[selected].owner
		overloads := owner.MethodOverloads[ident.Normalize(member.Value)]
		if selected < len(overloads) {
			a.semanticInfo.LinkOverloadDeclaration(signature, overloads[selected])
		}
		a.semanticInfo.SetOverload(member, ast.OverloadBinding{Owner: owner, Signature: signature, HelperIndex: selected})
	}
	// Self is a written argument through a helper name, so its index and
	// position participate in the ordinary argument list without a shift.
	a.analyzeMemberCallArguments(signature, args, member.Token.Pos, false)
	return signature.ReturnType, true
}

func (a *Analyzer) selectExplicitHelperOverload(signatures []explicitHelperSignature, member *ast.Identifier, args []ast.Expression, declaredName string) (int, bool) {
	candidates := make([]*types.FunctionType, len(signatures))
	for i, signature := range signatures {
		candidates[i] = signature.typ
	}
	selected := a.rankHelperCall(signatures[0].owner, candidates, signatures[len(signatures)-1].marked, args, member.Token.Pos, declaredName, nil)
	return selected, selected >= 0
}

// DWScript's CreateSelfParameter uses the target's metaclass for a nonstatic
// class helper method. Primitive and interface class helpers have no receiver.
func explicitHelperReceiverType(target types.Type, method *ast.FunctionDecl) types.Type {
	if !types.HelperNeedsReceiver(target, method.IsClassMethod, method.IsStatic) {
		return nil
	}
	if !method.IsClassMethod {
		return target
	}
	switch target := types.GetUnderlyingType(target).(type) {
	case *types.ClassType:
		return types.NewClassOfType(target)
	case *types.RecordType:
		return types.NewRecordMetaType(target)
	default:
		return nil
	}
}
