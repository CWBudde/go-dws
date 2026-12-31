package semantic

import (
	"cmp"
	"slices"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// helperLookupOrder reproduces FindLocal and AddSymbolDirect for one name.
// In the pinned compiler every method declaration first searches the member
// table. An equal name is inserted at that search's midpoint. The next lookup
// can therefore hit a different overload even after adding another name.
// Keep source slots intact for forward implementations and runtime dispatch.
func (a *Analyzer) helperLookupOrder(owner *types.HelperType, key string, count int) (int, []int) {
	decl, ok := owner.Decl.(*ast.HelperDecl)
	if !ok || count < 2 {
		return 0, nil
	}
	var inline *ast.FunctionDecl
	if owner == a.currentHelperType {
		inline = a.currentFunction
	}
	names := helperMemberNames(decl, inline)
	// Only the sizes of the two surrounding ranges affect this search.
	before, total := 0, 0
	order := make([]int, 0, count)
	for _, name := range names {
		switch cmp.Compare(ident.Normalize(name.Value), key) {
		case -1:
			before++
		case 0:
			if len(order) == count {
				continue
			}
			order = slices.Insert(order, helperMidpoint(before, len(order), total), len(order))
		}
		total++
	}
	if len(order) != count {
		return 0, nil
	}
	// TSymbolTable's enumerator walks the table from the end. On a
	// score tie the first enumerated candidate supplies the body.
	primary := order[helperMidpoint(before, len(order), total)]
	slices.Reverse(order)
	return primary, order
}

func helperMemberNames(decl *ast.HelperDecl, inline *ast.FunctionDecl) []*ast.Identifier {
	var names []*ast.Identifier
	limit := -1
	for _, m := range decl.Methods {
		names = append(names, m.Name)
		if m == inline {
			limit = m.Name.Pos().Offset
			break // inline bodies cannot see later declarations
		}
	}
	for _, field := range decl.ClassVars {
		names = append(names, field.Name)
	}
	for _, c := range decl.ClassConsts {
		names = append(names, c.Name)
	}
	for _, p := range decl.Properties {
		names = append(names, p.Name)
	}
	slices.SortStableFunc(names, func(x, y *ast.Identifier) int {
		return cmp.Compare(x.Pos().Offset, y.Pos().Offset)
	})
	if limit >= 0 {
		names = slices.DeleteFunc(names, func(id *ast.Identifier) bool {
			return id.Pos().Offset > limit
		})
	}
	return names
}

func helperMidpoint(before, group, total int) int {
	lo, hi := 0, total-1
	for lo <= hi {
		mid := lo + (hi-lo)/2
		switch {
		case mid < before:
			lo = mid + 1
		case mid >= before+group:
			hi = mid - 1
		default:
			return mid - before
		}
	}
	return 0
}

// selectBoundHelperOverload applies the receiver rule once, before ranking.
// ReadTypeHelper converts instances to metatypes for a class method, whereas
// ReadSelfMethod passes the enclosing method's Self unchanged.
func (a *Analyzer) selectBoundHelperOverload(owner *types.HelperType, member *ast.Identifier, methods []*types.FunctionType, marked bool, args []ast.Expression, receiver types.Type, lexical bool) *types.FunctionType {
	key := ident.Normalize(member.Value)
	if len(methods) < 2 || !owner.ClassMethods[key] {
		index := a.rankHelperCall(owner, methods, marked, args, member.Pos(), owner.MethodDeclNames[key], nil)
		if index < 0 {
			return nil
		}
		a.annotateHelperCall(owner, member, methods[index])
		return methods[index]
	}
	primary, _ := a.helperLookupOrder(owner, key, len(methods))
	views, name := a.explicitHelperSignatures(owner, key)
	if len(views) < len(methods) {
		return nil
	}
	candidates := make([]*types.FunctionType, len(methods))
	for i := range methods {
		candidates[i] = views[i].typ
	}
	var self types.Type
	if candidates[primary] != methods[primary] {
		self = receiver
		if !lexical && methods[primary].IsClassMethod {
			self = candidates[primary].Parameters[0]
			if class, ok := types.GetUnderlyingType(receiver).(*types.ClassType); ok {
				self = types.NewClassOfType(class)
			}
		}
	}
	index := a.rankHelperCall(owner, candidates, marked, args, member.Pos(), name, self)
	if index < 0 {
		return nil
	}
	return a.bindMixedHelperCall(owner, member, methods[index], candidates[index], self != nil, methods[primary].IsClassMethod && !lexical)
}

func (a *Analyzer) bindMixedHelperCall(owner *types.HelperType, member *ast.Identifier, method, view *types.FunctionType, injected, converted bool) *types.FunctionType {
	a.annotateHelperCall(owner, member, method)
	binding, ok := a.semanticInfo.GetOverload(member)
	if !ok {
		return method
	}
	switch {
	case !injected && view != method:
		binding.HelperReceiver = ast.HelperWrittenSelf
		binding.Signature = view
	case injected && view == method:
		binding.HelperReceiver = ast.HelperFirstArgument
		if converted {
			binding.HelperReceiver = ast.HelperClassArgument
		}
		binding.Signature = withoutHelperReceiver(method)
	default:
		return method
	}
	a.semanticInfo.LinkOverloadDeclaration(binding.Signature, method)
	a.semanticInfo.SetOverload(member, binding)
	return binding.Signature
}

// withoutHelperReceiver projects a signature onto the arguments still
// written at the call site. The checked declaration remains immutable.
func withoutHelperReceiver(method *types.FunctionType) *types.FunctionType {
	view := *method
	view.Parameters = method.Parameters[1:]
	view.ParamNames = method.ParamNames[1:]
	view.ParamTypeNames = method.ParamTypeNames[1:]
	view.DefaultValues = method.DefaultValues[1:]
	view.VarParams = method.VarParams[1:]
	view.ConstParams = method.ConstParams[1:]
	view.LazyParams = method.LazyParams[1:]
	view.StrictParams = method.StrictParams[1:]
	if method.OpenArrayParams != nil {
		view.OpenArrayParams = method.OpenArrayParams[1:]
	}
	return &view
}
