package semantic

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

func ungroupOperand(expr ast.Expression) ast.Expression {
	for {
		group, ok := expr.(*ast.GroupedExpression)
		if !ok {
			return expr
		}
		expr = group.Expression
	}
}

// implicitSignature retains the minimum arity of a named routine, including
// defaults that would be lost if only its pointer type were inspected.
func implicitSignature(actual types.Type) (*types.FunctionPointerType, int) {
	switch t := types.GetUnderlyingType(actual).(type) {
	case *types.FunctionType:
		return types.FunctionPointerFromFunctionType(t), requiredParamCount(t)
	case *types.FunctionPointerType:
		if !t.Overloaded {
			return t, t.RequiredParamCount()
		}
	case *types.MethodPointerType:
		return &t.FunctionPointerType, t.RequiredParamCount()
	}
	return nil, 0
}

// readValueOperand reads one implicit call in an expression with no expected
// delegate type. An explicit address or a pointer returned by another call
// is already a value. The caller supplies the diagnostic position because
// the comparison reader has advanced to the token after a callback.
func (a *Analyzer) readValueOperand(expr ast.Expression, actual types.Type, arityPos token.Position) types.Type {
	typ := actual
	if id, ok := expr.(*ast.Identifier); ok {
		// Prefer the declaration for default arguments lost on conversion
		// to a pointer. A routine's Result alias is already a value.
		if a.currentFunction != nil && ident.Equal(a.currentFunction.Name.Value, id.Value) {
			return actual
		}
		if sym, found := a.symbols.Resolve(id.Value); found && !sym.IsOverloadSet {
			typ = sym.Type
		}
	} else if _, routine := actual.(*types.FunctionType); !routine && !a.isAssignmentCallableReference(expr) {
		return actual
	}
	pointer, required := implicitSignature(typ)
	if pointer == nil || a.semanticInfo.IsImplicitCall(expr) {
		return actual
	}
	result := functionPointerCallResult(pointer)
	if required > 0 {
		a.addMoreArgumentsExpected(arityPos)
	} else if types.IsPointerType(typ) {
		a.bindCallback(expr, pointer, 0)
	}
	a.semanticInfo.SetImplicitCall(expr)
	a.semanticInfo.SetResolvedType(expr, result)
	return result
}

// readNilOperand follows ReadImplicitCall. Only Assigned supplies an expected
// delegate context. A nil literal across a comparison does not. Keep track
// of the call even when the result type alone cannot distinguish it from
// an ordinary value, e.g. nil = f() versus nil = aStoredReference.
func (a *Analyzer) readNilOperand(expr ast.Expression, actual types.Type) (types.Type, bool) {
	operand := ungroupOperand(expr)
	switch operand.(type) {
	case *ast.CallExpression, *ast.MethodCallExpression:
		return actual, true
	}
	if a.semanticInfo.IsImplicitCall(operand) {
		return actual, true
	}
	if _, routine := actual.(*types.FunctionType); !routine && !types.IsPointerType(actual) {
		return actual, false
	}
	return a.readGroupedValueOperand(expr, actual, ast.CallbackPosition(operand)), true
}

// readGroupedValueOperand records implicit calls on the operand itself
// and propagates the resulting type through any enclosing parentheses.
func (a *Analyzer) readGroupedValueOperand(expr ast.Expression, actual types.Type, arityPos token.Position) types.Type {
	result := a.readValueOperand(ungroupOperand(expr), actual, arityPos)
	for group, ok := expr.(*ast.GroupedExpression); ok; group, ok = group.Expression.(*ast.GroupedExpression) {
		a.semanticInfo.SetResolvedType(group, result)
	}
	return result
}

// checkImplicitCallArity reports a statement that names a routine without an
// argument list when that routine requires arguments. DWScript reads a bare
// routine name in statement position as a call — `Test;` is `Test()` — so a
// routine with required parameters produces `More arguments expected`, anchored
// at the name.
//
// Only statement position is covered. In an expression the same name may be a
// reference rather than a call (`var f := Test`), and which one it is depends on
// the expected type.
func (a *Analyzer) checkImplicitCallArity(expr ast.Expression) {
	// A failed parse leaves recovered fragments behind whose shape says nothing
	// about the source; upstream stops at the syntax error and never reaches the
	// implicit call. The constant-instruction hint is suppressed for the same
	// reason.
	if expr == nil || a.parseHadErrors || a.semanticInfo.IsImplicitCall(expr) {
		return
	}
	switch e := expr.(type) {
	case *ast.GroupedExpression:
		a.checkImplicitCallArity(e.Expression)
	case *ast.Identifier:
		if pos, missing := a.implicitCallNeedsArguments(e); missing {
			if sym, ok := a.symbols.Resolve(e.Value); ok && len(sym.Overloads) > 0 && sym.Overloads[0].unitBody != nil {
				a.addNoOverloadedVersion(sym.Name, pos)
				return
			}
			if overloadedBuiltins[ident.Normalize(e.Value)] {
				a.addNoOverloadedVersion(a.builtinCanonicalName(e.Value), pos)
				return
			}
			a.addMoreArgumentsExpected(pos)
		}
	case *ast.MemberAccessExpression:
		if pos, missing := a.implicitMemberCallNeedsArguments(e); missing {
			a.addMoreArgumentsExpected(pos)
		}
	}
}

// implicitCallNeedsArguments reports a bare name that resolves to a routine with
// required parameters.
func (a *Analyzer) implicitCallNeedsArguments(identifier *ast.Identifier) (token.Position, bool) {
	pos := identifier.Token.Pos

	if sym, ok := a.symbols.Resolve(identifier.Value); ok {
		// Inside a function's own body the name is an alias for Result, not a
		// recursive call.
		if a.currentFunction != nil && ident.Equal(a.currentFunction.Name.Value, identifier.Value) {
			return pos, false
		}
		// An overload set has no type of its own, so it is answered from its
		// members: the bare name is a call to whichever overload takes none.
		if sym.IsOverloadSet {
			return pos, !overloadSetAcceptsNoArguments(a.symbols.GetOverloadSet(identifier.Value))
		}
		funcType, isFunc := sym.Type.(*types.FunctionType)
		if !isFunc {
			return pos, false
		}
		return pos, requiredParamCount(funcType) > 0
	}

	// A method of the enclosing class, reachable by bare name.
	if a.currentClass != nil {
		if _, found := a.currentClass.GetMethod(identifier.Value); found {
			return pos, !a.classAcceptsNoArguments(a.currentClass, identifier.Value)
		}
	}

	// A built-in. The registry is the only source that knows the minimum arity;
	// isBuiltinFunction answers a different question and would misreport the
	// names it does not describe.
	if sig, ok := a.builtinRegistry.GetSignature(identifier.Value); ok {
		return pos, sig.MinArgs > 0
	}

	return pos, false
}

// implicitMemberCallNeedsArguments reports `Obj.Method;` where Method requires
// arguments. Generic array intrinsics have their own diagnostic anchor, handled
// in analyzeArrayMemberAccess; type-specific helpers use ordinary signatures.
func (a *Analyzer) implicitMemberCallNeedsArguments(expr *ast.MemberAccessExpression) (token.Position, bool) {
	if expr.Member == nil || expr.Object == nil {
		return token.Position{}, false
	}
	pos := expr.Member.Token.Pos

	objectType := a.implicitMemberReceiverType(expr.Object)
	if objectType == nil {
		return pos, false
	}
	if _, isArray := types.GetUnderlyingType(objectType).(*types.ArrayType); isArray {
		if _, generic := types.LookupBuiltinHelper("array", expr.Member.Value); generic {
			return pos, false
		}
	}
	classType := metaExprClassType(objectType)
	if classType == nil {
		if underlying, isClass := types.GetUnderlyingType(objectType).(*types.ClassType); isClass {
			classType = underlying
		}
	}
	if classType == nil {
		return pos, a.implicitBuiltinHelperCallNeedsArguments(objectType, expr.Member.Value)
	}
	if classType.HasConstructor(expr.Member.Value) {
		return pos, false
	}
	if _, found := classType.GetMethod(expr.Member.Value); !found {
		return pos, false
	}
	return pos, !a.classAcceptsNoArguments(classType, expr.Member.Value)
}

// implicitMemberReceiverType mirrors member analysis's implicit receiver calls
// using cached types, so a parenless receiver does not need to be analyzed twice.
func (a *Analyzer) implicitMemberReceiverType(object ast.Expression) types.Type {
	objectType := a.semanticInfo.GetResolvedType(object)
	if objectType == nil {
		objectType = a.inferMemberObjectType(object)
	}
	objectType = a.applyImplicitCallType(object, objectType)
	if implicitType := implicitValueContextType(objectType); implicitType != nil {
		return implicitType
	}
	return objectType
}

// implicitBuiltinHelperCallNeedsArguments checks the selected helper without analyzing
// the receiver again or treating an expression-position method reference as a call.
func (a *Analyzer) implicitBuiltinHelperCallNeedsArguments(objectType types.Type, name string) bool {
	if a.hasHelperProperty(objectType, name) != nil {
		return false
	}
	helpers := a.getHelpersForType(objectType)
	key := ident.Normalize(name)
	for idx := len(helpers) - 1; idx >= 0; idx-- {
		helper := helpers[idx]
		if method := findMethodCaseInsensitive(helper.Methods, name); method != nil {
			// User helper signatures currently omit default parameter metadata.
			// Preserve their existing behavior rather than rejecting valid defaults.
			if _, builtin := helper.BuiltinMethods[key]; !builtin {
				return false
			}
			return requiredParamCount(method) > 0
		}
	}
	return false
}

// classAcceptsNoArguments applies the same hiding rules to a bare call as
// to one with an explicit argument list.
func (a *Analyzer) classAcceptsNoArguments(classType *types.ClassType, name string) bool {
	for _, overload := range a.getMethodOverloadsInHierarchy(name, classType) {
		if requiredParamCount(overload.Signature) == 0 {
			return true
		}
	}
	return false
}

// inferMemberObjectType types a member access's receiver without emitting
// diagnostics for it. The receiver has already been analyzed by the time the
// implicit-call check runs, so re-analyzing it here would duplicate every
// diagnostic it produced.
func (a *Analyzer) inferMemberObjectType(object ast.Expression) types.Type {
	if _, isSelf := object.(*ast.SelfExpression); isSelf {
		if a.currentSelfType != nil {
			return a.currentSelfType
		}
		if a.currentRecord != nil && !a.inClassMethod {
			return a.currentRecord
		}
		if a.currentClass == nil {
			return nil
		}
		if a.inClassMethod {
			return types.NewClassOfType(a.currentClass)
		}
		return a.currentClass
	}
	objIdent, ok := object.(*ast.Identifier)
	if !ok {
		return nil
	}
	if sym, found := a.symbols.Resolve(objIdent.Value); found {
		return sym.Type
	}
	if classType := a.getClassType(objIdent.Value); classType != nil {
		return types.NewClassOfType(classType)
	}
	if typ, err := a.resolveType(objIdent.Value); err == nil {
		return recordTypeValueType(typ)
	}
	return nil
}

// builtinCanonicalName returns a built-in's declared spelling, which upstream
// quotes in diagnostics whatever casing the source used.
func (a *Analyzer) builtinCanonicalName(name string) string {
	if a.builtinRegistry != nil {
		if info, ok := a.builtinRegistry.Get(name); ok && info.Name != "" {
			return info.Name
		}
	}
	return name
}

// overloadSetAcceptsNoArguments reports whether any member of an overload set
// can be called without arguments.
func overloadSetAcceptsNoArguments(overloads []*Symbol) bool {
	for _, overload := range overloads {
		funcType, isFunc := overload.Type.(*types.FunctionType)
		if isFunc && requiredParamCount(funcType) == 0 {
			return true
		}
	}
	return false
}

// checkPointerContextArity reports a routine reference that the surrounding
// context has just rejected.
//
// DWScript reads a routine name as a call and converts it back to a reference
// only where the context wants a function pointer the routine's signature
// actually fits. Where that conversion does not apply the call reading stands,
// so a routine with required parameters draws `More arguments expected` before
// the type error the context goes on to report — `p := Proc2` against
// `TMyProc = procedure` reports both, while `p := Proc4` reports only the type
// error, because `Proc4` takes no arguments and the call itself is well-formed.
//
// go-dws has the opposite default: analyzeIdentifier hands back a pointer type
// and each site opts into the call reading. So the rule is applied here, at the
// point where the context has already decided the reference does not fit, rather
// than by re-reading the name.
func (a *Analyzer) checkPointerContextArity(expr ast.Expression, actual, expected types.Type) {
	if a.parseHadErrors || a.inArrayHelperCallback || actual == nil || expected == nil {
		return
	}
	if a.canAssign(actual, expected) {
		return
	}
	a.reportImplicitCallArity(expr)
}

// reportImplicitCallArity emits the arity half of the implicit call for a
// routine reference, whatever syntax named it.
func (a *Analyzer) reportImplicitCallArity(expr ast.Expression) {
	switch e := expr.(type) {
	case *ast.AddressOfExpression:
		// `@Test` names the same routine as `Test`; the address-of operator only
		// says which reading the author intended, and upstream overrides it the
		// same way (func_ptr4 reports the arity error at `IntToHex`, one column
		// past the `@`).
		a.reportImplicitCallArity(e.Operator)
	case *ast.Identifier:
		if pos, missing := a.implicitCallNeedsArguments(e); missing {
			a.addMoreArgumentsExpected(pos)
		}
	case *ast.MemberAccessExpression:
		if pos, missing := a.implicitMemberCallNeedsArguments(e); missing {
			a.addMoreArgumentsExpected(pos)
		}
	}
}

// reportOperandImplicitCallArity applies the same rule to a binary operand,
// which has no name token of its own to anchor at.
//
// Comparisons against nil already read the call and its result in readNilOperand.
// Comparisons between two pointers retain their existing arity check.
func (a *Analyzer) reportOperandImplicitCallArity(pos token.Position, operandTypes ...types.Type) bool {
	reported := false
	for _, operandType := range operandTypes {
		if pointerRequiresArguments(operandType) {
			a.addMoreArgumentsExpected(pos)
			reported = true
		}
	}
	return reported
}

// pointerRequiresArguments reports a function- or method-pointer type whose
// call would be short of arguments.
func pointerRequiresArguments(operandType types.Type) bool {
	if operandType == nil {
		return false
	}
	switch pointer := types.GetUnderlyingType(operandType).(type) {
	case *types.FunctionPointerType:
		return pointer.RequiredParamCount() > 0
	case *types.MethodPointerType:
		return pointer.RequiredParamCount() > 0
	}
	return false
}
