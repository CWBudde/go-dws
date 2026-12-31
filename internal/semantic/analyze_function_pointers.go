package semantic

import (
	"fmt"
	"slices"

	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// ============================================================================
// Function Pointer Type Declaration Analysis
// ============================================================================

// analyzeFunctionPointerTypeDeclaration analyzes a function pointer type declaration.
// Examples: type TComparator = function(a, b: Integer): Integer;
func (a *Analyzer) analyzeFunctionPointerTypeDeclaration(decl *ast.TypeDeclaration) {
	if decl == nil || decl.FunctionPointerType == nil {
		return
	}

	fpType := decl.FunctionPointerType

	// Check for duplicate parameter names (skip shorthand syntax with nil names)
	paramNames := make(map[string]bool)
	for _, param := range fpType.Parameters {
		if param.Name == nil {
			continue
		}
		if paramNames[param.Name.Value] {
			a.addError("duplicate parameter name '%s' in function pointer type at %s",
				param.Name.Value, param.Name.Token.Pos.String())
			return
		}
		paramNames[param.Name.Value] = true
	}

	funcPtrType, err := a.resolveTypeExpression(fpType)
	if err != nil {
		a.addError("%s", err)
		return
	}
	var signature *types.FunctionPointerType
	switch pointer := funcPtrType.(type) {
	case *types.MethodPointerType:
		signature = &pointer.FunctionPointerType
	case *types.FunctionPointerType:
		signature = pointer
	default:
		a.addError("invalid function pointer type at %s", fpType.Pos().String())
		return
	}
	signature.Name = decl.Name.Value

	// Register in the function pointers map
	if a.functionPointers == nil {
		a.functionPointers = make(map[string]*types.FunctionPointerType)
	}
	a.functionPointers[decl.Name.Value] = signature

	// Register as a type alias so resolveType can find it
	typeAlias := &types.TypeAlias{
		Name:        decl.Name.Value,
		AliasedType: funcPtrType,
	}
	a.registerTypeWithPos(decl.Name.Value, typeAlias, decl.Token.Pos)
}

// resolveFunctionPointerTypeNode keeps every nested signature's parameter modes
// and method ownership on its own AST node. Named declarations add identity and
// registration only after this shared construction.
func (a *Analyzer) resolveFunctionPointerTypeNode(node *ast.FunctionPointerTypeNode) (types.Type, error) {
	first := a.semanticInfo.GetResolvedType(node) == nil
	if first {
		a.hintLegacyCallableModifier(node.ReferenceToPos, "REFERENCE TO")
	}
	params := make([]types.Type, 0, len(node.Parameters))
	for _, param := range node.Parameters {
		paramType, err := a.resolveTypeExpression(param.Type)
		if err != nil {
			return nil, fmt.Errorf("unknown parameter type '%s' in function pointer type at %s",
				getTypeExpressionName(param.Type), param.Type.Pos().String())
		}
		a.analyzeParameterDeclaration(param, paramType)
		params = append(params, paramType)
	}
	var result types.Type
	if node.ReturnType != nil {
		var err error
		result, err = a.resolveTypeExpression(node.ReturnType)
		if err != nil {
			return nil, fmt.Errorf("unknown return type '%s' in function pointer type at %s",
				getTypeExpressionName(node.ReturnType), node.ReturnType.Pos().String())
		}
	}
	signature := types.NewFunctionPointerType(params, result)
	setPointerParameterMetadata(signature, node.Parameters)
	if node.OfObject {
		if first {
			a.hintLegacyCallableModifier(node.OfObjectPos, "OF OBJECT")
		}
		return &types.MethodPointerType{FunctionPointerType: *signature, OfObject: true}, nil
	}
	return signature, nil
}

// ============================================================================
// Address-of Expression Analysis
// ============================================================================

// analyzeAddressOfExpression analyzes an address-of expression (@FunctionName).
// Examples: @Ascending, @MyCallback, @TMyClass.MyMethod
func (a *Analyzer) analyzeAddressOfExpression(expr *ast.AddressOfExpression, expected types.Type) types.Type {
	if expr == nil || expr.Operator == nil {
		return nil
	}

	// Read a special child before attempting to expose it as a routine pointer.
	if a.stopSpecialFunctionAddress(expr.Operator) {
		return nil
	}

	// The operator should be an identifier or member access expression
	switch target := expr.Operator.(type) {
	case *ast.DebugBreakExpression:
		a.analyzeDebugBreak(target, false)
		if target.Incomplete {
			return types.VARIANT
		}
		a.addUnexpectedAddressOf(expr.Token.Pos)
		return nil
	case *ast.Identifier:
		// A member of the implicit Self shadows routines of the same name,
		// including builtins such as Length.
		if ptr, handled := a.analyzeAddressOfImplicitMember(target, expr, expected); handled {
			return ptr
		}
		return a.routineAddress(target, expr, expected)

	case *ast.MemberAccessExpression:
		if a.isDefaultNamespace(target.Object) {
			return a.analyzeDefaultNamespaceMember(target, nil, true)
		}
		// Bound method reference: @instance.MethodName
		return a.analyzeAddressOfMethod(target, expr, expected)

	case *ast.AddressOfExpression:
		// ReadAt has already requested a routine when it reaches the next @.
		a.addCompilerStop(NewGenericError(target.Pos(), `unexpected "@"`))
		return nil

	default:
		a.addUnexpectedAddressOf(expr.Pos())
		return nil
	}
}

func (a *Analyzer) routineAddress(target *ast.Identifier, expr *ast.AddressOfExpression, expected types.Type) types.Type {
	sym, found := a.symbols.Resolve(target.Value)
	if found {
		a.addIdentifierCaseHint(target, sym.Name)
	} else {
		a.addIdentifierCaseHint(target, a.builtinDeclarationName(target.Value))
	}
	if a.isBareTypeValue(target) {
		a.addStructuredError(NewGenericError(identifierLookaheadPos(target), `"(" expected`))
		a.addUnexpectedAddressOf(expr.Token.Pos)
		return nil
	}
	a.checkLocalDelegate(target)
	if found && types.IsPointerType(expected) {
		if ptr := a.overloadedRoutineReference(target, sym, expected); ptr != nil {
			a.recordSymbolUsage(target.Value, target.Pos())
			a.semanticInfo.SetType(expr, &ast.TypeAnnotation{Name: ptr.String()})
			return ptr
		}
	}
	return a.analyzeAddressOfFunction(target.Value, expr)
}

// analyzeAddressOfMethod resolves a bound method reference (@instance.Method)
// and produces a method pointer type describing the method's signature.
//
// Through a class name, the target must support a class receiver.
func (a *Analyzer) analyzeAddressOfMethod(target *ast.MemberAccessExpression, expr *ast.AddressOfExpression, expected types.Type) types.Type {
	if target.Member == nil {
		a.addError("address-of operator (@) requires a method name at %s", expr.Token.Pos.String())
		return nil
	}

	if pointer := a.unitOverloadReference(target, expected); pointer != nil {
		a.semanticInfo.SetType(expr, &ast.TypeAnnotation{Name: pointer.String()})
		return pointer
	}
	objectType := a.analyzeExpression(target.Object)
	if objectType == nil {
		// The receiver already produced a diagnostic; do not pile on.
		return nil
	}

	classType, isMetaclass, ok := addressOfReceiverClass(objectType)
	if !ok {
		a.addError("address-of operator (@) requires an object instance to bind a method, got %s at %s",
			objectType.String(), expr.Token.Pos.String())
		return nil
	}

	methodName := target.Member.Value

	// TObject's intrinsic class members (ClassName, ClassType) are not ordinary
	// methods; @TObject.ClassType captures one as a parameterless pointer.
	if ptrType, isIntrinsic := a.intrinsicMemberPointerType(classType, methodName, nil); isIntrinsic {
		a.semanticInfo.SetType(expr, &ast.TypeAnnotation{Name: ptrType.String()})
		a.semanticInfo.SetResolvedType(expr, ptrType)
		return ptrType
	}

	classMethodsOnly := isMetaclass
	if isMetaclass && !a.isClassMethodInHierarchy(classType, ident.Normalize(methodName)) {
		instanceMethod := a.firstBindableMethodOverload(methodName, classType, false)
		if instanceMethod != nil && instanceMethod.Signature.IsDestructor {
			a.addError("Destructor can only be invoked on instance at %s", target.Member.Token.Pos.String())
			classMethodsOnly = false
		} else {
			a.addStructuredError(NewClassMethodOrConstructorExpectedError(target.Member.Pos()))
			return nil
		}
	}

	method := a.methodReferenceOverload(target.Member, classType, expected, classMethodsOnly)
	if method == nil {
		method = a.firstBindableMethodOverload(methodName, classType, classMethodsOnly)
	}
	if method == nil {
		a.addError("'%s' is not a method of class '%s' at %s",
			methodName, classType.Name, expr.Token.Pos.String())
		return nil
	}

	return a.bindMethodAddress(classType, method, target.Member, expr)
}

// analyzeAddressOfImplicitMember resolves `@Name` against the members of the
// implicit Self inside a class method body. handled is false when Name is not
// such a member, leaving it to routine and builtin lookup.
func (a *Analyzer) analyzeAddressOfImplicitMember(target *ast.Identifier, expr *ast.AddressOfExpression, expected types.Type) (types.Type, bool) {
	classType := a.currentClass
	if classType == nil {
		return nil, false
	}
	if _, found := a.symbols.Resolve(target.Value); found {
		return nil, false
	}

	method := a.methodReferenceOverload(target, classType, expected, a.inClassMethod)
	if method == nil {
		method = a.firstBindableMethodOverload(target.Value, classType, false)
	}
	if method != nil {
		if a.inClassMethod && !method.IsClassMethod {
			a.addStructuredError(NewClassMethodOrConstructorExpectedError(target.Token.Pos))
			return nil, true
		}
		a.addIdentifierCaseHint(target, a.declaredMethodName(classType, target.Value))
		return a.bindMethodAddress(classType, method, target, expr), true
	}

	if !a.specialFunctionHasShadow(target.Value) || a.currentImplicitSelfType() != types.Type(classType) {
		return nil, false
	}
	// A member that is not a symbol here (class constants, or fields and
	// properties seen from a class method): reading it reports the member's own
	// diagnostics, and a value that already is a routine pointer is the identity.
	memberType := a.analyzeIdentifier(target)
	if memberType == nil {
		return nil, true
	}
	if funcPtrType, ok := types.GetUnderlyingType(memberType).(*types.FunctionPointerType); ok {
		return funcPtrType, true
	}
	if methodPtrType, ok := types.GetUnderlyingType(memberType).(*types.MethodPointerType); ok {
		return methodPtrType, true
	}
	a.addUnexpectedAddressOf(expr.Token.Pos)
	return nil, true
}

// bindMethodAddress produces the method pointer for a resolved method of
// classType, named by member.
func (a *Analyzer) bindMethodAddress(
	classType *types.ClassType,
	method *types.MethodInfo,
	member *ast.Identifier,
	expr *ast.AddressOfExpression,
) types.Type {
	methodName := member.Value

	// Taking a method's address is a member access and obeys the same visibility
	// rules: @obj.PrivateMethod must be rejected wherever obj.PrivateMethod() is.
	methodOwner := a.getMethodOwner(classType, methodName)
	if methodOwner != nil {
		visibility, hasVisibility := methodOwner.MethodVisibility[ident.Normalize(methodName)]
		if hasVisibility && !a.checkVisibility(methodOwner, visibility, methodName, "method") {
			a.addStructuredError(NewVisibilityScopeError(member.Token.Pos, member.Value))
			return nil
		}
	}

	delete(a.unusedPrivateOverloads, method)
	classType.MarkMethodUsed(methodName)

	methodPtrType := methodPointerFromFunctionType(method.Signature)
	if name := a.declaredMethodName(classType, methodName); name != "" {
		methodPtrType.Name = name
	}
	methodPtrType.IsClassMethod = method.IsClassMethod
	methodPtrType.IsConstructor = method.IsConstructor
	typeAnnotation := &ast.TypeAnnotation{
		Name: fmt.Sprintf("method pointer to %s.%s", classType.Name, methodName),
	}
	a.semanticInfo.SetType(expr, typeAnnotation)

	return methodPtrType
}

// addressOfReceiverClass resolves the class an address-of receiver binds against.
// A metaclass receiver (@TClass.Method) yields its class with isMetaclass set,
// which restricts the reference to the class side.
func addressOfReceiverClass(objectType types.Type) (classType *types.ClassType, isMetaclass bool, ok bool) {
	underlying := types.GetUnderlyingType(objectType)
	if metaclass, isMeta := underlying.(*types.ClassOfType); isMeta {
		if metaclass.ClassType == nil {
			return nil, true, false
		}
		return metaclass.ClassType, true, true
	}
	classType, ok = underlying.(*types.ClassType)
	return classType, false, ok
}

// methodReferenceOverload records the visible method matching a typed
// reference. Keep the receiver separate so a virtual slot is still dispatched
// on the object captured at the point of reference.
func (a *Analyzer) methodReferenceOverload(id *ast.Identifier, class *types.ClassType, expected types.Type, classOnly bool) *types.MethodInfo {
	if !types.IsPointerType(expected) {
		return nil
	}
	methods := a.getMethodOverloadsInHierarchy(id.Value, class)
	if len(methods) == 0 || len(methods) == 1 && !methods[0].HasOverloadDirective {
		return nil
	}
	for _, method := range a.visibleMethodOverloads(class, id.Value, methods) {
		if method.IsConstructor || classOnly && !method.IsClassMethod || !methodPointerFromFunctionType(method.Signature).IsCompatibleWith(expected) {
			continue
		}
		a.semanticInfo.SetOverload(id, ast.OverloadBinding{
			Owner: class, Signature: method.Signature, Method: method, Reference: true,
		})
		delete(a.unusedPrivateOverloads, method)
		class.MarkMethodUsed(id.Value)
		return method
	}
	return nil
}

// An untyped address keeps the first non-constructor on the requested side.
func (a *Analyzer) firstBindableMethodOverload(
	methodName string,
	classType *types.ClassType,
	classMethodsOnly bool,
) *types.MethodInfo {
	for _, candidate := range a.getMethodOverloadsInHierarchy(methodName, classType) {
		if candidate == nil || candidate.Signature == nil || candidate.IsConstructor {
			continue
		}
		if classMethodsOnly && !candidate.IsClassMethod {
			continue
		}
		return candidate
	}
	return nil
}

// analyzeAddressOfFunction resolves a function name and creates a function pointer type.
// Queries both symbol table and builtin registry.
func (a *Analyzer) analyzeAddressOfFunction(funcName string, expr *ast.AddressOfExpression) types.Type {
	sym, ok := a.symbols.Resolve(funcName)
	if !ok {
		// Print and PrintLn expose the upstream one-Variant procedure
		// signature even though direct Go calls accept multiple arguments.
		if ident.Equal(funcName, "Print") || ident.Equal(funcName, "PrintLn") {
			pointer := a.getBuiltinFunctionPointerType(funcName)
			a.semanticInfo.SetType(expr, &ast.TypeAnnotation{Name: pointer.String()})
			return pointer
		}
		// Query builtin registry for function signatures
		if sig, found := builtins.DefaultRegistry.GetSignature(funcName); found {
			if sig.IsVariadic {
				a.addError("cannot take address of variadic built-in function '%s' at %s",
					funcName, expr.Token.Pos.String())
				return nil
			}
			// Builtins with optional parameters allowed; validated at call time
			return a.buildFunctionPointerTypeFromBuiltin(funcName, sig, expr)
		}

		// Builtin without signature metadata - return generic function pointer type
		if builtins.DefaultRegistry.Has(funcName) {
			funcPtrType := types.NewFunctionPointerType(nil, types.VARIANT)
			typeAnnotation := &ast.TypeAnnotation{
				Name: fmt.Sprintf("function pointer to %s", funcName),
			}
			a.semanticInfo.SetType(expr, typeAnnotation)
			return funcPtrType
		}

		a.addCompilerStop(NewUnknownNameError(expr.Token.Pos, funcName))
		return nil
	}

	// Taking the address of a variable that already holds a function pointer is
	// the identity: `@f` and `f` denote the same value. Reading it through `@`
	// counts as a use, or the variable would draw an "unused" hint.
	if funcPtrType, ok := types.GetUnderlyingType(sym.Type).(*types.FunctionPointerType); ok {
		a.recordSymbolUsage(funcName, expr.Token.Pos)
		a.semanticInfo.SetType(expr, &ast.TypeAnnotation{
			Name: fmt.Sprintf("function pointer to %s", funcName),
		})
		return funcPtrType
	}

	// The symbol must be a function type
	funcType, ok := sym.Type.(*types.FunctionType)
	if !ok {
		a.recordSymbolUsage(funcName, expr.Token.Pos)
		a.addUnexpectedAddressOf(expr.Token.Pos)
		return nil
	}

	a.recordSymbolUsage(funcName, expr.Operator.Pos())
	return a.buildFunctionPointerType(sym.Name, funcType, expr)
}

// buildFunctionPointerTypeFromBuiltin creates a FunctionPointerType from a builtin signature.
func (a *Analyzer) buildFunctionPointerTypeFromBuiltin(funcName string, sig *builtins.FunctionSignature, expr *ast.AddressOfExpression) types.Type {
	var returnType types.Type
	if sig.ReturnType != nil && sig.ReturnType != types.VOID {
		returnType = sig.ReturnType
	}

	funcPtrType := types.NewFunctionPointerType(sig.ParamTypes, returnType)
	funcPtrType.Name = a.builtinDeclarationName(funcName)
	funcPtrType.VarParams = slices.Clone(sig.VarParams)
	// Builtins may declare optional trailing parameters. Record the required
	// count so a call through the pointer keeps every arity the builtin itself
	// accepts instead of demanding the fully expanded parameter list.
	funcPtrType.MinArgs = sig.MinArgs
	funcPtrType.Overloaded = sig.Overloaded
	// Disjoint arities (Trim's 1 or 3, RandG's 0 or 2) must survive as well,
	// or a call through the pointer could use a count the builtin rejects.
	funcPtrType.AllowedArgCounts = slices.Clone(sig.AllowedArgCounts)
	if name, ok := expr.Operator.(*ast.Identifier); ok {
		a.semanticInfo.SetUnitRoutine(name, nil)
	}
	typeAnnotation := &ast.TypeAnnotation{
		Name: fmt.Sprintf("function pointer to %s", funcName),
	}
	a.semanticInfo.SetType(expr, typeAnnotation)

	return funcPtrType
}

// resolvePointerRead follows ReadImplicitCall. Taking an overloaded address
// can defer selection, but reading the inferred value needs a delegate type.
// Check a copy so selecting one signature never narrows the original variable.
func (a *Analyzer) resolvePointerRead(expr ast.Expression, actual, expected types.Type) types.Type {
	ptr, ok := types.GetUnderlyingType(actual).(*types.FunctionPointerType)
	if !ok || !ptr.Overloaded {
		return actual
	}
	if target, ok := types.GetUnderlyingType(expected).(*types.FunctionPointerType); ok && ptr.AcceptsArgCount(len(target.Parameters)) {
		selected := *ptr
		selected.Parameters = ptr.Parameters[:len(target.Parameters)]
		selected.MinArgs = 0
		selected.AllowedArgCounts = nil
		selected.Overloaded = false
		if selected.Equals(target) {
			return &selected
		}
	}
	if _, takingAddress := expr.(*ast.AddressOfExpression); !takingAddress {
		a.addCompilerStop(NewGenericError(expr.Pos(), fmt.Sprintf(`Ambiguous matching overloads of "%s"`, ptr.Name)))
	}
	return actual
}

// buildFunctionPointerType creates a FunctionPointerType from a function signature.
func (a *Analyzer) buildFunctionPointerType(funcName string, funcType *types.FunctionType, expr *ast.AddressOfExpression) types.Type {
	funcPtrType := types.FunctionPointerFromFunctionType(funcType)
	funcPtrType.Name = funcName
	typeAnnotation := &ast.TypeAnnotation{
		Name: fmt.Sprintf("function pointer to %s", funcName),
	}
	a.semanticInfo.SetType(expr, typeAnnotation)

	return funcPtrType
}

// ============================================================================
// Function Pointer Assignment Validation
// ============================================================================

// NOTE: Function pointer assignment validation is handled by the IsCompatibleWith
// method in the types package, which is called from analyzer.canAssign().
// This provides automatic compatibility checking for all assignment types.

// ============================================================================
// Function Pointer Call Validation
// ============================================================================

// analyzeFunctionPointerCall analyzes a call to a function pointer variable.
// Validates argument types and infers the return type from the function pointer.
func (a *Analyzer) analyzeFunctionPointerCall(callExpr *ast.CallExpression, calleeType types.Type) types.Type {
	calleeType = a.resolvePointerRead(callExpr.Function, calleeType, nil)
	return a.analyzeFunctionPointerCallArgs(callExpr.Arguments, calleeType, callExpr.Token.Pos)
}

// analyzeFunctionPointerCallArgs validates a call to a function/method pointer
// value given the raw argument list and a call position. It is shared by the
// bare-variable call path (analyzeFunctionPointerCall) and the member-call path
// (a proc-typed field/property invoked as o.FEvent(x)).
func (a *Analyzer) analyzeFunctionPointerCallArgs(args []ast.Expression, calleeType types.Type, pos token.Position) types.Type {
	underlyingType := types.GetUnderlyingType(calleeType)

	// Extract function pointer type (could be FunctionPointerType or MethodPointerType)
	var funcPtr *types.FunctionPointerType
	if fp, ok := underlyingType.(*types.FunctionPointerType); ok {
		funcPtr = fp
	} else if mp, ok := underlyingType.(*types.MethodPointerType); ok {
		funcPtr = &mp.FunctionPointerType
	} else {
		return nil
	}

	// Validate argument count. Pointers to builtins with optional parameters
	// accept any arity between the required count and the full parameter list.
	required := funcPtr.RequiredParamCount()
	switch {
	case len(args) < required:
		a.addMoreArgumentsExpected(pos)
		return functionPointerCallResult(funcPtr)
	case len(args) > len(funcPtr.Parameters):
		// `Too many arguments` even when the pointer declares no parameters at
		// all: `No arguments expected` belongs to the intrinsic array helpers,
		// which upstream reaches through a different reader (func_ptr1 calls a
		// `procedure` pointer with one argument and gets `Too many arguments`).
		a.addTooManyArguments(pos)
		return functionPointerCallResult(funcPtr)
	case !funcPtr.AcceptsArgCount(len(args)):
		// A gap between disjoint arities always lies below a larger valid one.
		a.addMoreArgumentsExpected(pos)
		return functionPointerCallResult(funcPtr)
	}

	// Validate each argument type
	for i, arg := range args {
		expectedType := funcPtr.Parameters[i]
		mark := len(a.errors)
		argType := a.analyzeExpressionWithExpectedType(arg, expectedType)
		if argType == nil {
			continue
		}
		if i < len(funcPtr.VarParams) && funcPtr.VarParams[i] {
			if a.errorsSince(mark) {
				continue
			}
			if !a.argumentMatchesParameter(argType, expectedType, false) {
				a.addArgumentTypeError(i, semanticTypeNameForDiagnostic(expectedType), argType, arg.Pos())
				continue
			}
			var name string
			if i < len(funcPtr.ParamNames) {
				name = funcPtr.ParamNames[i]
			}
			a.checkVarParameter(i, name, arg, argType, expectedType, arg.Pos())
		} else if !a.canAssign(argType, expectedType) {
			a.addError("function pointer call argument %d type mismatch at %s: expected %s, got %s",
				i+1, pos.String(), expectedType.String(), argType.String())
		}
	}

	return functionPointerCallResult(funcPtr)
}

// functionPointerCallResult is the type a call through the pointer yields.
//
// A miscounted call still yields it rather than nil: callers read nil as "the
// callee was not a pointer at all" and go on to report `'p' is not a function`,
// which would double up on the arity diagnostic just raised. Upstream types the
// call from the signature and carries on to the next check the same way.
func functionPointerCallResult(funcPtr *types.FunctionPointerType) types.Type {
	if funcPtr.ReturnType != nil {
		return funcPtr.ReturnType
	}
	return types.VOID
}

// classCallableMemberType returns the function/method pointer type of a field,
// class var, or readable property named memberName on classType, or nil if the
// member is absent or not of pointer type. Used so a proc-typed member can be
// invoked directly: o.FEvent(1).
func (a *Analyzer) classCallableMemberType(classType *types.ClassType, memberName string) types.Type {
	if fieldType, found := classType.GetField(memberName); found {
		if isFunctionPointerType(fieldType) {
			return fieldType
		}
	}
	if classVarType, found := classType.GetClassVar(memberName); found {
		if isFunctionPointerType(classVarType) {
			return classVarType
		}
	}
	if propInfo, found := classType.GetProperty(memberName); found && propInfo.Type != nil {
		if propInfo.ReadKind != types.PropAccessNone && isFunctionPointerType(propInfo.Type) {
			return propInfo.Type
		}
	}
	return nil
}

// classCallableMemberVisible reports whether the callable proc-typed member
// (field or class var) named memberName on classType — as resolved by
// classCallableMemberType — is accessible from the current scope. It mirrors the
// field/class-var visibility rules of ordinary member access so a private or
// protected proc-typed member cannot be invoked from outside its declaring scope
// merely by adding parentheses (o.FEvent(...)). A visibility diagnostic is
// emitted at member's position when access is denied. Properties are not
// visibility-checked here, matching ordinary property member access.
func (a *Analyzer) classCallableMemberVisible(classType *types.ClassType, memberName string, member *ast.Identifier) bool {
	normalized := ident.Normalize(memberName)
	if _, found := classType.GetField(memberName); found {
		if owner := a.getFieldOwner(classType, memberName); owner != nil {
			if visibility, ok := owner.FieldVisibility[normalized]; ok &&
				!a.checkVisibility(owner, visibility, memberName, "field") {
				a.addStructuredError(NewVisibilityScopeError(member.Token.Pos, member.Value))
				return false
			}
		}
		return true
	}
	if _, found := classType.GetClassVar(memberName); found {
		if owner := a.getClassVarOwner(classType, memberName); owner != nil {
			if visibility, ok := owner.ClassVarVisibility[normalized]; ok &&
				!a.checkVisibility(owner, visibility, memberName, "class variable") {
				a.addStructuredError(NewVisibilityScopeError(member.Token.Pos, member.Value))
				return false
			}
		}
		return true
	}
	return true
}

// isFunctionPointerType reports whether t (after alias resolution) is a function
// or method pointer type.
func isFunctionPointerType(t types.Type) bool {
	return types.IsPointerType(t)
}

// ============================================================================
// Intrinsic Class Member Pointers (ClassName / ClassType)
// ============================================================================

// intrinsicClassMemberNaturalType returns the result type of one of TObject's
// intrinsic, parameterless class members when captured on classType:
//
//	ClassName -> String
//	ClassType -> class of <classType>
//
// It returns nil for any other member name, or when the class (or an ancestor)
// declares a real method of that name, which then owns the reference.
func (a *Analyzer) intrinsicClassMemberNaturalType(classType *types.ClassType, memberName string) types.Type {
	if classType == nil {
		return nil
	}
	switch {
	case ident.Equal(memberName, "ClassName"):
		// TObject's ClassName is registered as a synthesized overload; a
		// user-declared override is a real method and takes precedence.
		if info := a.firstNonSynthesizedMethod(classType, memberName); info != nil {
			return nil
		}
		return types.STRING
	case ident.Equal(memberName, "ClassType"):
		if info := a.firstNonSynthesizedMethod(classType, memberName); info != nil {
			return nil
		}
		return types.NewClassOfType(classType)
	default:
		return nil
	}
}

// firstNonSynthesizedMethod returns the first user-declared (non-synthesized)
// overload of memberName in classType's hierarchy, or nil when the name is only
// backed by a synthesized built-in.
func (a *Analyzer) firstNonSynthesizedMethod(classType *types.ClassType, memberName string) *types.MethodInfo {
	for _, candidate := range a.getMethodOverloadsInHierarchy(memberName, classType) {
		if candidate != nil && !candidate.IsSynthesized {
			return candidate
		}
	}
	return nil
}

// intrinsicMemberPointerType forms the parameterless function pointer produced by
// capturing an intrinsic class member (ClassName, ClassType) in a context that
// expects a pointer.
//
// The declared target type is adopted for the result when the intrinsic's own
// result is assignable to it: `TClassA.ClassType` yields `class of TClassA`, and
// storing it in a `function : TClass` slot must keep the slot's signature so the
// exact signature match performed by pointer assignability succeeds.
//
// `expected` may be nil (an inferred `var p := @TObject.ClassType`), in which
// case the intrinsic's natural signature is used.
func (a *Analyzer) intrinsicMemberPointerType(classType *types.ClassType, memberName string, expected types.Type) (*types.FunctionPointerType, bool) {
	naturalType := a.intrinsicClassMemberNaturalType(classType, memberName)
	if naturalType == nil {
		return nil, false
	}

	expectedPtr := parameterlessPointerTarget(expected)
	if expected != nil && expectedPtr == nil {
		return nil, false
	}
	if expectedPtr != nil {
		if expectedPtr.ReturnType == nil || !a.canAssign(naturalType, expectedPtr.ReturnType) {
			return nil, false
		}
		naturalType = expectedPtr.ReturnType
	}
	pointer := types.NewFunctionPointerType(nil, naturalType)
	pointer.IsClassMethod = true
	if ident.Equal(memberName, "ClassType") {
		pointer.Name = "ClassType"
		pointer.ReturnTypeName = "TClass"
	} else {
		pointer.Name = "ClassName"
	}
	return pointer, true
}

// parameterlessPointerTarget returns the function pointer signature behind a
// function or method pointer type, but only when it takes no parameters.
// Returns nil for every other type.
func parameterlessPointerTarget(t types.Type) *types.FunctionPointerType {
	if t == nil {
		return nil
	}
	var ptr *types.FunctionPointerType
	switch underlying := types.GetUnderlyingType(t).(type) {
	case *types.MethodPointerType:
		ptr = &underlying.FunctionPointerType
	case *types.FunctionPointerType:
		ptr = underlying
	default:
		return nil
	}
	if len(ptr.Parameters) != 0 {
		return nil
	}
	return ptr
}

// setPointerParameterMetadata records the names and passing modes in an AST signature.
func setPointerParameterMetadata(pointer *types.FunctionPointerType, params []*ast.Parameter) {
	pointer.ParamNames = make([]string, len(params))
	pointer.VarParams = make([]bool, len(params))
	pointer.ConstParams = make([]bool, len(params))
	pointer.LazyParams = make([]bool, len(params))
	for i, param := range params {
		if param.Name != nil {
			pointer.ParamNames[i] = param.Name.Value
		}
		pointer.VarParams[i] = param.ByRef
		pointer.ConstParams[i] = param.IsConst
		pointer.LazyParams[i] = param.IsLazy
	}
}

func (a *Analyzer) hintLegacyCallableModifier(pos token.Position, name string) {
	if pos.IsValid() && a.hintsLevelAt(pos) >= HintsLevelPedantic {
		a.addHintAt(pos, "%s modifier is legacy and ignored [line: %d, column: %d]", name, pos.Line, pos.Column)
	}
}
