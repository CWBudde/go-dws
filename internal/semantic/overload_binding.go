package semantic

import (
	"slices"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Keep the exact method selected before virtual dispatch. The source declaration
// supplies the declaring owner even when lookup began on a derived class.
func (a *Analyzer) bindMemberOverload(site ast.Node, receiver types.Type, selected *types.MethodInfo, count int) {
	delete(a.unusedPrivateMethods, selected)
	// A virtual method's static signature supplies omitted defaults, even
	// when it's the only visible method. Bind calls through implicit Self
	// in the same way as calls with an explicit receiver.
	virtual := selected.IsVirtual || selected.IsOverride || selected.IsAbstract
	if selected.IsConstructor && selected.DeclaringClass != nil {
		receiver = selected.DeclaringClass
	}
	if count < 2 && !selected.HasOverloadDirective && (!selected.IsConstructor || selected.IsSynthesized) &&
		(!virtual || selected.Signature == nil || requiredParamCount(selected.Signature) == len(selected.Signature.Parameters)) {
		return
	}
	a.semanticInfo.SetOverload(site, ast.OverloadBinding{
		Signature: selected.Signature, Owner: receiver, Method: selected,
	})
}

func (a *Analyzer) bindRoutineOverload(id *ast.Identifier, selected *Symbol, signature *types.FunctionType, reference bool) {
	a.recordExternalReference(id, signature)
	if selected.unitBody != nil {
		a.semanticInfo.SetUnitRoutine(id, selected.unitBody)
	}
	a.semanticInfo.SetOverload(id, ast.OverloadBinding{Signature: signature, Declaration: selected.unitBody, Reference: reference})
}

// An explicit overload directive can extend a builtin. Compare the registry's
// concrete parameter types with the checked script signatures. A tie goes to
// the script, and a lazy fallback must never be evaluated to choose a target.
func (a *Analyzer) builtinOverload(id *ast.Identifier, candidates []*Symbol, count int) *types.FunctionType {
	if len(candidates) == 0 || !candidates[0].HasOverloadDirective {
		return nil
	}
	sig, ok := a.builtinRegistry.GetSignature(id.Value)
	if !ok || sig.IsVariadic || sig.MaxArgs != len(sig.ParamTypes) ||
		!sig.AcceptsArgCount(count) && !overloadedBuiltins[ident.Normalize(id.Value)] {
		return nil
	}
	for _, candidate := range candidates {
		if !candidate.HasOverloadDirective {
			return nil
		}
	}
	result := sig.ReturnType
	if result == nil {
		result = types.VOID
	}
	fn := types.NewFunctionType(sig.ParamTypes, result)
	fn.Name = a.builtinCanonicalName(id.Value)
	copy(fn.VarParams, sig.VarParams)
	for i := sig.MinArgs; i < len(fn.Parameters); i++ {
		fn.DefaultValues[i] = struct{}{}
	}
	if ident.Equal(id.Value, "ReadPrivateVar") && len(fn.Parameters) == 2 {
		fn.LazyParams[1] = true
	}
	return fn
}

func (a *Analyzer) builtinOverloadWins(builtin *types.FunctionType, candidates []*Symbol, args []types.Type) bool {
	distance := types.SignatureDistance(args, builtin)
	if distance < 0 {
		return false
	}
	sig, _ := a.builtinRegistry.GetSignature(builtin.Name)
	if !sig.AcceptsArgCount(len(args)) {
		return false
	}
	for i, arg := range args {
		if !sig.AcceptsArgument(i, arg) {
			return false
		}
	}
	for _, candidate := range candidates {
		if fn, ok := candidate.Type.(*types.FunctionType); ok {
			if d := types.SignatureDistance(args, fn); d >= 0 && d <= distance {
				return false
			}
		}
	}
	return true
}

func (a *Analyzer) bindHelperOverload(member *ast.Identifier, owner *types.HelperType, signature *types.FunctionType, marked bool) {
	methods := owner.MethodOverloads[ident.Normalize(member.Value)]
	if !marked && len(methods) < 2 {
		return
	}
	index := max(0, slices.Index(methods, signature))
	a.semanticInfo.SetOverload(member, ast.OverloadBinding{Owner: owner, Signature: signature, HelperIndex: index})
}

// Preserve the declaration's selected helper or routine on every use. The
// signature pointer distinguishes shadowed operators with identical spelling.
func (a *Analyzer) bindOperator(decl *ast.OperatorDecl, sig *types.OperatorSignature, binding ast.OverloadBinding) {
	if a.operatorBindings == nil {
		a.operatorBindings = make(map[*types.OperatorSignature]ast.OverloadBinding)
	}
	if a.inUnitDecl && decl.Kind == ast.OperatorKindGlobal {
		binding.UnitOperator = decl
	}
	a.operatorBindings[sig] = binding
	if u := a.symbols.unitExport; u != nil && decl.Kind == ast.OperatorKindGlobal {
		if u.operators == nil {
			u.operators = make(map[*types.OperatorSignature]ast.OverloadBinding)
		}
		u.operators[sig] = binding
	}
	a.semanticInfo.SetOverload(decl, binding)
}

func (a *Analyzer) bindOperatorUse(site ast.Node, sig *types.OperatorSignature) {
	if binding, ok := a.operatorBindings[sig]; ok {
		a.semanticInfo.SetOverload(site, binding)
	}
}

// A unit extending a builtin must not steal an existing scalar callback.
// A typed reference still prefers an exact script overload. Without a
// receiving signature, keep the usual builtin type unless a local routine
// shadows it or a bare name denotes an actual zero-argument call.
func (a *Analyzer) extendedBuiltinReference(id *ast.Identifier, sym *Symbol, expected types.Type, address *ast.AddressOfExpression) types.Type {
	if !sym.IsOverloadSet && !sym.HasOverloadDirective {
		return nil
	}
	candidates := unitCandidates(sym)
	typed := types.IsPointerType(expected)
	if !typed && (sym.unitBody == nil || address == nil && (!a.isBuiltinFunction(id.Value) || overloadSetAcceptsNoArguments(candidates))) {
		return nil
	}
	pointer := a.builtinPointerForContext(id.Value, expected)
	if pointer == nil || typed && !pointer.IsCompatibleWith(expected) {
		return nil
	}
	builtin := a.builtinOverload(id, candidates, len(pointer.Parameters))
	if builtin == nil {
		return nil
	}
	if matchingRoutineReference(candidates, expected) != nil {
		return nil
	}
	if address != nil && !typed {
		sig, _ := a.builtinRegistry.GetSignature(id.Value)
		pointer = a.buildFunctionPointerTypeFromBuiltin(id.Value, sig, address)
	}
	a.semanticInfo.SetUnitRoutine(id, nil)
	a.semanticInfo.SetResolvedType(id, pointer)
	a.semanticInfo.SetOverload(id, ast.OverloadBinding{Signature: builtin, Builtin: true, Reference: true})
	return pointer
}

// A bare overloaded routine in value position has one call reading when the
// empty argument list selects a unique signature, including default arguments.
func (a *Analyzer) bareRoutineOverload(expr ast.Expression, id *ast.Identifier, sym *Symbol, expected types.Type) types.Type {
	if !sym.IsOverloadSet && !sym.HasOverloadDirective {
		return nil
	}
	if a.currentFunction != nil && ident.Equal(a.currentFunction.Name.Value, id.Value) {
		return nil
	}
	if pointer := a.extendedBuiltinReference(id, sym, expected, nil); pointer != nil {
		return pointer
	}
	if types.IsPointerType(expected) {
		return a.overloadedRoutineReference(id, sym, expected)
	}
	selected, err := ResolveOverload(unitCandidates(sym), nil)
	if err != nil {
		return nil
	}
	fn, ok := selected.Type.(*types.FunctionType)
	if !ok {
		return nil
	}
	if a.isBoundHelperMethod(id.Value, fn) {
		a.annotateHelperCall(a.currentHelperType, id, fn)
	} else {
		a.bindRoutineOverload(id, selected, fn, false)
	}
	a.semanticInfo.SetImplicitCall(expr)
	return fn.ReturnType
}

// A qualified routine has a namespace, not a receiver expression to evaluate.
func (a *Analyzer) unitOverloadReference(member *ast.MemberAccessExpression, expected types.Type) types.Type {
	if !types.IsPointerType(expected) {
		return nil
	}
	symbol := a.unitMember(member)
	if symbol == nil || !symbol.IsOverloadSet {
		return nil
	}
	pointer := a.overloadedRoutineReference(member.Member, symbol, expected)
	a.annotateMemberPointerType(member, pointer)
	return pointer
}

// Both routine and method addresses select the full signature before
// evaluation. A query infers its result from the chosen overload.
func referenceMatches(candidate, expected types.Type) bool {
	if expected == jsonIntoTarget {
		ptr, _ := implicitSignature(candidate)
		return validJSONProcessor(ptr)
	}
	compatible, _ := types.PointerCompatible(candidate, expected)
	return compatible
}

func matchingRoutineReference(candidates []*Symbol, expected types.Type) *Symbol {
	for _, candidate := range candidates {
		if sig, ok := candidate.Type.(*types.FunctionType); ok && referenceMatches(types.FunctionPointerFromFunctionType(sig), expected) {
			return candidate
		}
	}
	return nil
}

// ReadImplicitCall uses the delegate's parameter list only for a reference.
// Prefer a compatible signature, including parameter modes and result. If
// none fits, report a bad argument list or let assignment diagnose the
// selected pointer's incompatible type.
func (a *Analyzer) overloadedRoutineReference(id *ast.Identifier, sym *Symbol, expected types.Type) types.Type {
	if !sym.IsOverloadSet && !sym.HasOverloadDirective {
		return nil
	}
	target, _ := implicitSignature(expected)
	if target == nil {
		return nil
	}
	selected := matchingRoutineReference(unitCandidates(sym), expected)
	if selected == nil {
		if !sym.IsOverloadSet {
			return nil
		}
		var err error
		selected, err = ResolveOverload(sym.Overloads, target.Parameters)
		if err != nil {
			a.addStructuredError(NewNoOverloadMatchError(id.Pos(), sym.Name))
			return expected
		}
	}
	signature, ok := selected.Type.(*types.FunctionType)
	if !ok {
		return nil
	}
	a.bindRoutineOverload(id, selected, signature, true)
	pointer := types.FunctionPointerFromFunctionType(signature)
	pointer.Name = sym.Name
	a.semanticInfo.SetResolvedType(id, pointer)
	return pointer
}

func (a *Analyzer) bareClassOverload(member *ast.Identifier, class *types.ClassType, expected types.Type, classOnly bool) *types.MethodInfo {
	if types.IsPointerType(expected) {
		return nil
	}
	overloads := a.getMethodOverloadsInHierarchy(member.Value, class)
	if len(overloads) == 0 || len(overloads) == 1 && !overloads[0].HasOverloadDirective {
		return nil
	}
	count := len(overloads)
	for _, method := range a.visibleMethodOverloads(class, member.Value, overloads) {
		if requiredParamCount(method.Signature) == 0 {
			// Other overloads with this name may be class methods. Check
			// the selected signature before binding an implicit invocation.
			if classOnly && !method.IsClassMethod && !method.IsConstructor {
				a.addStructuredError(NewClassMethodOrConstructorExpectedError(member.Pos()))
				return nil
			}
			a.bindMemberOverload(member, class, method, count)
			return method
		}
	}
	return nil
}

func (a *Analyzer) bareRecordOverload(id *ast.Identifier, sym *Symbol, expected types.Type) types.Type {
	if a.currentRecord == nil || sym.Type == nil {
		return nil
	}
	name := ident.Normalize(id.Value)
	if sym.Type != a.currentRecord.Methods[name] && sym.Type != a.currentRecord.ClassMethods[name] {
		return nil
	}
	overloads := a.implicitRecordCallOverloads(name)
	if len(overloads) == 1 && !overloads[0].HasOverloadDirective || types.IsPointerType(expected) {
		for _, method := range overloads {
			if method.Signature == sym.Type {
				delete(a.unusedPrivateMethods, method)
				break
			}
		}
		return nil
	}
	for _, method := range overloads {
		if requiredParamCount(method.Signature) == 0 {
			a.bindMemberOverload(id, a.currentRecord, method, len(overloads))
			a.semanticInfo.SetImplicitCall(id)
			return method.Signature.ReturnType
		}
	}
	return nil
}

// An inherited call must keep lookup rooted at the selected parent helper.
func (a *Analyzer) inheritedHelperOverload(expr *ast.InheritedExpression, candidate *types.HelperType, name string, primary *types.FunctionType) (types.Type, bool) {
	owner, decl := a.helperSignatureDeclaration(candidate, name, primary)
	if decl == nil {
		return nil, false
	}
	overloads := owner.MethodOverloads[ident.Normalize(name)]
	if len(overloads) == 0 || len(overloads) == 1 && !decl.IsOverload {
		return nil, false
	}
	pos := expr.Pos()
	if expr.Method != nil {
		pos = expr.Method.Pos()
	}
	index := a.rankHelperCall(owner, overloads, decl.IsOverload, expr.Arguments, pos, name, nil)
	if index < 0 {
		return nil, true
	}
	method := overloads[index]
	a.semanticInfo.SetOverload(expr, ast.OverloadBinding{Owner: owner, Signature: method, HelperIndex: index})
	a.checkHelperArguments(owner.TargetType, name, method, expr.Arguments, pos)
	return method.ReturnType, true
}
