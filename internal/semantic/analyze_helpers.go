package semantic

import (
	"slices"
	"sort"

	"github.com/cwbudde/go-dws/internal/errors"
	"github.com/cwbudde/go-dws/internal/property"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// ============================================================================
// Helper Type Analysis
// ============================================================================

// findPropertyCaseInsensitive searches for a property by name using case-insensitive comparison.
func findPropertyCaseInsensitive(props map[string]*types.PropertyInfo, name string) *types.PropertyInfo {
	for key, prop := range props {
		if ident.Equal(key, name) {
			return prop
		}
	}
	return nil
}

// findMethodCaseInsensitive searches for a method by name using case-insensitive comparison.
func findMethodCaseInsensitive(methods map[string]*types.FunctionType, name string) *types.FunctionType {
	for key, method := range methods {
		if ident.Equal(key, name) {
			return method
		}
	}
	return nil
}

// checkHelperTarget reports each qualifier mismatch at the for keyword.
func (a *Analyzer) checkHelperTarget(decl *ast.HelperDecl, target types.Type) {
	if types.IsPointerType(target) {
		a.addStructuredError(NewGenericError(decl.ForPos, "Helpers not allowed for delegates or function pointers"))
	}
	target = types.GetUnderlyingType(target)
	switch {
	case decl.IsClassHelper:
		switch target.(type) {
		case *types.ClassType, *types.ClassOfType:
		default:
			a.addStructuredError(NewGenericError(decl.ForPos, "Class reference expected"))
		}
	case decl.IsInterfaceHelper:
		if _, ok := target.(*types.InterfaceType); !ok {
			a.addStructuredError(NewGenericError(decl.ForPos, "Interface expected"))
		}
	case decl.IsRecordHelper:
		switch target.(type) {
		case *types.RecordType, *types.IntegerType, *types.StringType, *types.FloatType,
			*types.BooleanType, *types.VariantType, *types.DateTimeType:
		default:
			a.addStructuredError(NewGenericError(decl.ForPos, "Record type expected"))
		}
	}
}

// analyzeHelperDecl analyzes a helper type declaration.
// Helpers extend existing types with additional methods, properties, and class members.
func (a *Analyzer) analyzeHelperDecl(decl *ast.HelperDecl) {
	if decl == nil {
		return
	}

	helperName := decl.Name.Value

	// Resolve the target type (the type being extended)
	targetTypeName := getTypeExpressionName(decl.ForType)
	targetType, err := a.resolveTypeExpression(decl.ForType)
	if _, ok := err.(notATypeError); ok {
		a.addStructuredError(NewGenericError(decl.ForType.Pos(), err.Error()))
		// Preserve the name for later diagnostics without extending Variant.
		a.symbols.Define(helperName, types.NewHelperType(helperName, types.VARIANT, decl.IsRecordHelper), decl.Token.Pos)
		return
	}
	if err != nil {
		a.addError("unknown target type '%s' for helper '%s' at %s",
			targetTypeName, helperName, decl.Token.Pos.String())
		return
	}

	if targetType == nil {
		return
	}
	a.checkHelperTarget(decl, targetType)
	a.checkVisibilitySectionRedundancy(decl.VisibilitySections, visibilityInEffectInRecord, HintsLevelNormal,
		func(section ast.RecordVisibilitySection) {
			a.addStructuredError(NewGenericError(section.Pos,
				`Helpers do not supported "protected" visibility specifier`))
		})

	// Create the helper type
	helperType := types.NewHelperType(helperName, targetType, decl.IsRecordHelper)
	helperType.IsClassHelper = decl.IsClassHelper
	helperType.IsStrict = decl.IsStrict
	helperType.Decl = decl // Store AST declaration for runtime

	// Resolve parent helper if specified
	if decl.ParentHelper != nil {
		parentHelperName := decl.ParentHelper.Value

		// Look up the parent helper in the symbol table
		parentSymbol, exists := a.symbols.Resolve(parentHelperName)
		if !exists {
			a.addError("unknown parent helper '%s' for helper '%s' at %s",
				parentHelperName, helperName, decl.ParentHelper.Token.Pos.String())
		} else {
			// Verify that the parent is actually a helper type
			parentHelper, ok := parentSymbol.Type.(*types.HelperType)
			if !ok {
				a.addError("'%s' is not a helper type (used as parent for helper '%s') at %s",
					parentHelperName, helperName, decl.ParentHelper.Token.Pos.String())
			} else {
				// Verify that the parent helper extends the same target type
				if !parentHelper.TargetType.Equals(targetType) {
					a.addError("parent helper '%s' extends type '%s', but child helper '%s' extends type '%s' at %s",
						parentHelperName, parentHelper.TargetType.String(),
						helperName, targetType.String(), decl.ParentHelper.Token.Pos.String())
				} else {
					// All validations passed - set up the inheritance chain
					helperType.ParentHelper = parentHelper
					a.semanticInfo.SetResolvedType(decl.ParentHelper, parentHelper)
				}
			}
		}
	}

	for _, classConst := range decl.ClassConsts {
		a.analyzeHelperClassConst(classConst, helperType, helperName)
	}
	// First collect the complete helper surface. Bodies are analyzed only after
	// every member is registered so inline methods can call later helper members.
	for _, method := range decl.Methods {
		a.analyzeHelperMethod(method, helperType, helperName)
	}
	for _, prop := range decl.Properties {
		a.analyzeHelperProperty(prop, helperType, helperName)
	}
	for _, classVar := range decl.ClassVars {
		a.analyzeHelperClassVar(classVar, helperType, helperName)
	}

	a.registerDeclaredHelper(helperType, decl)

	// Also register the helper type itself in the symbol table
	// so it can be referenced by name (e.g., TStringHelper.PI)
	a.symbols.Define(helperName, helperType, decl.Token.Pos)

	// Inline bodies are compiled where they are written: a body sees only the
	// overloads declared at or before its own declaration, so a call that needs
	// a later overload is reported as unresolved (HelpersFail/helper_overload_error).
	for i, method := range decl.Methods {
		a.analyzeHelperMethodBodyWithOverloads(method, helperType, helperOverloadsDeclaredUpTo(decl, helperType, i))
	}
}

// helperOverloadsDeclaredUpTo returns the helper's method overloads restricted to
// the declarations at index <= upTo, keyed by normalized name. MethodOverloads is
// appended in declaration order, so the first N entries for a name are the first N
// declarations of it.
func helperOverloadsDeclaredUpTo(decl *ast.HelperDecl, helperType *types.HelperType, upTo int) map[string][]*types.FunctionType {
	counts := make(map[string]int)
	for i, method := range decl.Methods {
		if i > upTo {
			break
		}
		if method == nil || method.Name == nil {
			continue
		}
		counts[ident.Normalize(method.Name.Value)]++
	}
	visible := make(map[string][]*types.FunctionType, len(counts))
	for name, overloads := range helperType.MethodOverloads {
		n := counts[name]
		if n == 0 {
			continue
		}
		if n > len(overloads) {
			n = len(overloads)
		}
		visible[name] = overloads[:n]
	}
	return visible
}

func (a *Analyzer) analyzeFunctionHelperDecl(decl *ast.FunctionDecl, paramTypes []types.Type, returnType types.Type) {
	if decl == nil {
		return
	}
	if len(paramTypes) == 0 {
		pos := decl.HelperPos
		if !pos.IsValid() {
			pos = decl.Pos()
		}
		a.addStructuredError(NewGenericError(pos, "Parameters expected"))
		return
	}

	targetType := paramTypes[0]
	helperName := "__" + decl.Name.Value + "FunctionHelper"
	if decl.HelperName != nil {
		helperName = "__" + decl.HelperName.Value + "FunctionHelper"
	}

	helperType := types.NewHelperType(helperName, targetType, false)
	helperType.Decl = decl

	methodName := decl.Name.Value
	if decl.HelperName != nil {
		methodName = decl.HelperName.Value
	}
	methodParams := append([]types.Type(nil), paramTypes[1:]...)
	var funcType *types.FunctionType
	if returnType == types.VOID {
		funcType = types.NewProcedureType(methodParams)
	} else {
		funcType = types.NewFunctionType(methodParams, returnType)
	}
	if len(decl.Parameters) == len(paramTypes) {
		a.setMemberParameterMetadata(funcType, decl.Parameters[1:], nil)
	}
	helperType.MethodDeclNames = map[string]string{ident.Normalize(methodName): methodName}
	helperType.Methods[ident.Normalize(methodName)] = funcType
	if decl.IsOverload {
		a.semanticInfo.SetOverloadDeclaration(funcType, helperType, decl)
	}

	a.registerHelper(ident.Normalize(targetType.String()), helperType)
}

func (a *Analyzer) getHelperType(name string) *types.HelperType {
	if sym, ok := a.symbols.Resolve(name); ok {
		if helperType, ok := sym.Type.(*types.HelperType); ok {
			return helperType
		}
	}
	for _, helper := range a.visibleHelpers(a.helperOrder) {
		if ident.Equal(helper.Name, name) {
			return helper
		}
	}
	return nil
}

func (a *Analyzer) analyzeHelperMethodImplementation(decl *ast.FunctionDecl, helperType *types.HelperType) {
	a.semanticInfo.SetResolvedType(decl.ClassName, helperType)
	if !a.helperMethodImplementationMatchesDeclaration(decl, helperType) {
		a.analyzeHelperMethod(decl, helperType, helperType.Name)
	}
	a.analyzeHelperMethodBody(decl, helperType)
}

func (a *Analyzer) helperMethodImplementationMatchesDeclaration(decl *ast.FunctionDecl, helperType *types.HelperType) bool {
	if decl == nil || helperType == nil {
		return false
	}
	overloads := helperType.MethodOverloads[ident.Normalize(decl.Name.Value)]
	if len(overloads) == 0 {
		return false
	}

	sig := a.memberImplementationSignature(decl, helperType)
	if sig == nil {
		return false
	}
	for _, overload := range overloads {
		if overload == nil {
			continue
		}
		pending := a.helperForwards[overload]
		if len(overloads) > 1 || pending != nil && pending.HasOverloadDirective {
			if !sameOverloadDeclaration(overload, sig, a.defaultConstants) {
				continue
			}
		} else if !SignaturesEqual(overload, sig) || !overload.ReturnType.Equals(sig.ReturnType) {
			continue
		}
		if pending == nil || !pending.IsForwarded {
			a.addOverloadDeclarationError(decl.HeaderEndPos, errMethodAlreadyExists(overload.Name).Error())
			return true
		}
		a.checkImplementationDefaults(decl, overload)
		pending.IsForwarded = false
		a.semanticInfo.SetOverloadDeclaration(overload, helperType, decl)
		return true
	}
	a.noMatchingImplementation(decl)
	return true
}

// isStaticHelperMethod reports whether a helper method is a static class method.
// An out-of-line implementation (`class function THelper.Hello ...`) does not
// repeat the `static` directive, so the declaration inside the helper body is
// the authority.
func (a *Analyzer) isStaticHelperMethod(decl *ast.FunctionDecl, helperType *types.HelperType) bool {
	if decl == nil {
		return false
	}
	if decl.IsStatic {
		return decl.IsClassMethod
	}
	if !decl.IsClassMethod || helperType == nil {
		return false
	}
	declared := a.helperMethodDeclarationFor(decl, helperType)
	return declared != nil && declared.IsStatic && declared.IsClassMethod
}

// helperMethodDeclarationFor finds the in-helper declaration an out-of-line
// implementation belongs to. Overloads share a name, so when several
// declarations carry it the parameter and return types decide; only then can
// directives that live on the declaration alone (`static`) be read off the
// right overload.
func (a *Analyzer) helperMethodDeclarationFor(decl *ast.FunctionDecl, helperType *types.HelperType) *ast.FunctionDecl {
	if decl == nil || decl.Name == nil || helperType == nil {
		return nil
	}
	helperDecl, ok := helperType.Decl.(*ast.HelperDecl)
	if !ok || helperDecl == nil {
		return nil
	}

	var named []*ast.FunctionDecl
	for _, method := range helperDecl.Methods {
		if method == nil || method.Name == nil {
			continue
		}
		if ident.Equal(method.Name.Value, decl.Name.Value) {
			named = append(named, method)
		}
	}
	switch len(named) {
	case 0:
		return nil
	case 1:
		return named[0]
	}

	for _, method := range named {
		if a.functionDeclSignaturesMatch(method, decl) {
			return method
		}
	}
	// No signature matched (an unresolvable type, say): fall back to the first
	// declaration of that name rather than silently changing its directives.
	return named[0]
}

// functionDeclSignaturesMatch reports whether two declarations of the same
// routine name declare the same parameter and return types.
func (a *Analyzer) functionDeclSignaturesMatch(left, right *ast.FunctionDecl) bool {
	if left == nil || right == nil || len(left.Parameters) != len(right.Parameters) {
		return false
	}
	for i := range left.Parameters {
		leftType, err := a.resolveTypeExpression(left.Parameters[i].Type)
		if err != nil || leftType == nil {
			return false
		}
		rightType, err := a.resolveTypeExpression(right.Parameters[i].Type)
		if err != nil || rightType == nil {
			return false
		}
		if !types.IsIdentical(leftType, rightType) {
			return false
		}
	}

	leftReturn := a.declaredReturnType(left)
	rightReturn := a.declaredReturnType(right)
	if leftReturn == nil || rightReturn == nil {
		return false
	}
	return types.IsIdentical(leftReturn, rightReturn)
}

// declaredReturnType resolves a declaration's return type, reporting VOID for a
// procedure and nil when the type cannot be resolved.
func (a *Analyzer) declaredReturnType(decl *ast.FunctionDecl) types.Type {
	if decl == nil || decl.ReturnType == nil {
		return types.VOID
	}
	resolved, err := a.resolveTypeExpression(decl.ReturnType)
	if err != nil {
		return nil
	}
	return resolved
}

func (a *Analyzer) analyzeHelperMethodBody(decl *ast.FunctionDecl, helperType *types.HelperType) {
	a.analyzeHelperMethodBodyWithOverloads(decl, helperType, nil)
}

// analyzeHelperMethodBodyWithOverloads analyzes a helper method body. visibleOverloads
// restricts which of the helper's method overloads are in scope; nil means all of them
// (an out-of-line implementation sees the whole helper).
func (a *Analyzer) analyzeHelperMethodBodyWithOverloads(decl *ast.FunctionDecl, helperType *types.HelperType, visibleOverloads map[string][]*types.FunctionType) {
	if decl == nil || decl.Body == nil || helperType == nil {
		return
	}
	if visibleOverloads == nil {
		visibleOverloads = helperType.MethodOverloads
	}

	oldSymbols := a.symbols
	a.symbols = newRoutineScope(oldSymbols)
	defer func() { a.symbols = oldSymbols }()

	// A static class method has no Self: it is invoked without an instance and
	// without a class reference. The `static` directive lives on the in-helper
	// declaration, not on the out-of-line implementation, so consult both.
	isStatic := a.isStaticHelperMethod(decl, helperType)
	if !isStatic {
		if selfType := helperBodySelfType(helperType.TargetType, decl); selfType != nil {
			a.symbols.defineInternal("Self", selfType, decl.Token.Pos)
		}
	}
	for name, varType := range helperType.ClassVars {
		a.symbols.Define(name, varType, token.Position{})
	}
	for name, typ := range helperType.ClassConstTypes {
		a.symbols.DefineConst(name, typ, helperType.ClassConsts[name], token.Position{})
	}
	a.defineHelperOverloadsInScope(helperType, visibleOverloads)
	a.defineHelperTargetMembersInScope(helperType, decl.IsClassMethod)

	for _, param := range decl.Parameters {
		if param.Type == nil {
			continue
		}
		paramType, err := a.resolveTypeExpression(param.Type)
		if err != nil || paramType == nil {
			continue
		}
		a.symbols.DefineParameter(param.Name.Value, paramType, param.Name.Token.Pos, param.IsConst)
	}

	returnType := a.helperMethodReturnType(decl)
	defer a.enterResultScope(returnType != types.VOID && !decl.IsConstructor)()
	if returnType != types.VOID {
		// Anchor Result where a class method anchors it (analyzeMethodDecl): at
		// the body's `end`, which is what DWScript's "Result is never used"
		// hint points at.
		resultPos := decl.Name.Token.Pos
		if decl.End().Line != 0 {
			resultPos = blockEndStart(decl.End())
		}
		a.symbols.defineInternal("Result", returnType, resultPos)
	}

	defer a.enterHelperMethodContext(decl, helperType, isStatic)()
	// Registered after the context restore so it runs *before* it (LIFO):
	// emitUnusedWarningsForCurrentScope bails out when currentFunction is nil.
	defer a.emitUnusedWarningsOnCompletion()

	a.checkPreconditions(decl.PreConditions, decl.Name.Value)
	a.analyzeRootBlock(decl.Body)
	a.checkPostconditions(decl.PostConditions, decl.Name.Value)
}

// defineHelperOverloadsInScope brings the helper's own methods into scope under their
// declared casing and overload directives. Signatures and declarations are in
// source order, so a later directive cannot affect an earlier inline body.
func (a *Analyzer) defineHelperOverloadsInScope(helperType *types.HelperType, visibleOverloads map[string][]*types.FunctionType) {
	declaredMethods := make(map[string][]*ast.FunctionDecl)
	if helperDecl, ok := helperType.Decl.(*ast.HelperDecl); ok && helperDecl != nil {
		for _, m := range helperDecl.Methods {
			if m != nil && m.Name != nil {
				key := ident.Normalize(m.Name.Value)
				declaredMethods[key] = append(declaredMethods[key], m)
			}
		}
	}
	for name, overloads := range visibleOverloads {
		methods := declaredMethods[ident.Normalize(name)]
		for i, methodType := range overloads {
			declName := name
			hasOverloadDirective := false
			if i < len(methods) {
				declName = methods[i].Name.Value
				hasOverloadDirective = methods[i].IsOverload
			}
			if err := a.symbols.DefineOverload(declName, methodType, hasOverloadDirective, false, token.Position{}); err != nil {
				a.symbols.DefineFunction(declName, methodType, token.Position{})
			}
		}
	}
}

// defineHelperTargetMembersInScope brings the members reachable through the implicit
// Self into scope: a class's or record's fields, and an interface's methods.
func (a *Analyzer) defineHelperTargetMembersInScope(helperType *types.HelperType, isClassMethod bool) {
	underlying := types.GetUnderlyingType(helperType.TargetType)

	if classType, ok := underlying.(*types.ClassType); ok && !isClassMethod {
		for fieldName, fieldType := range classType.Fields {
			a.symbols.Define(fieldName, fieldType, token.Position{})
		}
	}
	// Interface helpers can call the target interface's methods on the
	// implicit Self (e.g. SayIt(...) inside a helper for IMy).
	if ifaceType, ok := underlying.(*types.InterfaceType); ok && !isClassMethod {
		for cur := ifaceType; cur != nil; cur = cur.Parent {
			for methodName, methodType := range cur.Methods {
				if _, exists := a.symbols.Resolve(methodName); exists {
					continue
				}
				declared := cur.MethodDeclNames[methodName]
				if declared == "" {
					declared = methodName
				}
				a.symbols.DefineFunction(declared, methodType, token.Position{})
			}
		}
	}
	if recordType, ok := underlying.(*types.RecordType); ok {
		if !isClassMethod {
			for fieldName, fieldType := range recordType.Fields {
				a.symbols.Define(recordType.FieldNames[fieldName], fieldType, token.Position{})
			}
		}
		for name, typ := range recordType.ClassVars {
			a.symbols.Define(recordType.ClassVarNames[name], typ, token.Position{})
		}
		for _, info := range recordType.Constants {
			a.symbols.DefineConst(info.Name, info.Type, info.Value, token.Position{})
		}
		for name, typ := range recordType.ClassMethods {
			a.symbols.DefineFunction(recordType.ClassMethodNames[name], typ, token.Position{})
		}
	}
}

// helperMethodReturnType resolves a helper method's declared return type, falling back
// to VOID when it is absent or unresolvable.
func (a *Analyzer) helperMethodReturnType(decl *ast.FunctionDecl) types.Type {
	if decl.ReturnType == nil {
		return types.VOID
	}
	resolved, err := a.resolveTypeExpression(decl.ReturnType)
	if err != nil || resolved == nil {
		return types.VOID
	}
	return resolved
}

// enterHelperMethodContext installs the analyzer context a helper body is analyzed in
// and returns the function that restores it.
func (a *Analyzer) enterHelperMethodContext(decl *ast.FunctionDecl, helperType *types.HelperType, isStatic bool) func() {
	prevFunc := a.currentFunction
	prevSelf := a.currentSelfType
	prevHelper := a.currentHelperType
	prevClass := a.currentClass
	prevRecord := a.currentRecord
	prevInClassMethod := a.inClassMethod
	prevStaticHelper := a.inStaticHelperMethod

	a.currentFunction = decl
	a.currentSelfType = helperBodySelfType(helperType.TargetType, decl)
	if isStatic {
		a.currentSelfType = nil
	}
	a.currentHelperType = helperType
	a.inClassMethod = decl.IsClassMethod
	a.inStaticHelperMethod = isStatic
	switch target := types.GetUnderlyingType(helperType.TargetType).(type) {
	case *types.ClassType:
		a.currentClass = target
		a.currentRecord = nil
	case *types.RecordType:
		a.currentRecord = target
		a.currentClass = nil
	}

	return func() {
		a.currentFunction = prevFunc
		a.currentSelfType = prevSelf
		a.currentHelperType = prevHelper
		a.currentClass = prevClass
		a.currentRecord = prevRecord
		a.inClassMethod = prevInClassMethod
		a.inStaticHelperMethod = prevStaticHelper
	}
}

func (a *Analyzer) analyzeMemberParameter(param *ast.Parameter, typ, owner types.Type) ast.Expression {
	if param.DefaultValue != nil {
		defer a.enterMemberConstants(owner)()
	}
	return a.analyzeParameterDeclaration(param, typ)
}

// Member defaults can refer to constants visible at their declaration.
// Keep those names local to the header, even on an interrupted initializer.
func (a *Analyzer) enterMemberConstants(owner types.Type) func() {
	outer := a.symbols
	switch t := owner.(type) {
	case *types.ClassType:
		a.symbols = NewEnclosedSymbolTable(outer)
		a.bindClassConstants(t)
	case *types.RecordType:
		if len(t.Constants) != 0 {
			a.symbols = NewEnclosedSymbolTable(outer)
			for _, c := range t.Constants {
				a.symbols.DefineConst(c.Name, c.Type, c.Value, token.Position{})
			}
		}
	case *types.HelperType:
		if decl, ok := t.Decl.(*ast.HelperDecl); ok && len(decl.ClassConsts) != 0 {
			a.symbols = NewEnclosedSymbolTable(outer)
			for _, c := range decl.ClassConsts {
				key := ident.Normalize(c.Name.Value)
				if typ := t.ClassConstTypes[key]; typ != nil {
					value, known := t.ClassConsts[key]
					if !known {
						value = unfoldedMemberConstant{}
					}
					a.symbols.DefineConst(c.Name.Value, typ, value, c.Name.Pos())
				}
			}
		}
	}
	return func() { a.symbols = outer }
}

// Walk the static receiver's ancestors nearest first. A subclass of the
// declaring type may introduce another constant before the method is called.
func (a *Analyzer) bindClassConstants(class *types.ClassType) {
	for owner := class; owner != nil; owner = owner.Parent {
		for name, typ := range owner.ConstantTypes {
			if typ == nil || a.symbols.IsDeclaredInCurrentScope(name) {
				continue
			}
			if visibility, ok := owner.ConstantVisibility[name]; ok && !a.checkVisibility(owner, visibility, name, "constant") {
				continue
			}
			a.symbols.DefineConst(name, typ, owner.Constants[name], token.Position{})
		}
	}
}

// Bound signatures omit Self. The argument checker applies the receiver
// shift to diagnostic positions while reading metadata by declared parameter.
func (a *Analyzer) setMemberParameterMetadata(signature *types.FunctionType, params []*ast.Parameter, owner types.Type) {
	if owner != nil && slices.ContainsFunc(params, func(p *ast.Parameter) bool { return p.DefaultValue != nil }) {
		defer a.enterMemberConstants(owner)()
	}
	for i, param := range params {
		a.setParameterMetadata(signature, param, i)
	}
}

// analyzeHelperMethod analyzes a method in a helper.
// Note: In helper methods, 'Self' refers to the target type instance.
func (a *Analyzer) analyzeHelperMethod(method *ast.FunctionDecl, helperType *types.HelperType, helperName string) {
	if method == nil {
		return
	}

	methodName := method.Name.Value

	if method.IsStatic && !method.IsClassMethod {
		pos := method.StaticPos
		if pos.Line == 0 {
			pos = method.Token.Pos
		}
		a.addError("Syntax Error: Only non-virtual class methods can be marked as static [line: %d, column: %d]",
			pos.Line, pos.Column)
	}

	methodNameLower := ident.Normalize(methodName)
	if _, exists := helperType.Methods[methodNameLower]; exists && !method.IsOverload {
		a.addError("%s", errors.FormatNameAlreadyExists(methodName, method.Token.Pos.Line, method.Token.Pos.Column))
		return
	}

	// Create function type for the method
	var paramTypes []types.Type
	var params []*ast.Parameter
	for _, param := range method.Parameters {
		paramType, err := a.resolveTypeExpression(param.Type)
		if err != nil {
			a.addError("unknown type '%s' for parameter '%s' in helper method '%s.%s' at %s",
				getTypeExpressionName(param.Type), param.Name.Value, helperName, methodName, param.Token.Pos.String())
			continue
		}
		paramTypes = append(paramTypes, paramType)
		params = append(params, param)
	}

	var returnType types.Type
	if method.ReturnType != nil {
		rt, err := a.resolveType(getTypeExpressionName(method.ReturnType))
		if err != nil {
			a.addError("unknown return type '%s' for helper method '%s.%s' at %s",
				getTypeExpressionName(method.ReturnType), helperName, methodName, method.Token.Pos.String())
		} else {
			returnType = rt
		}
	}

	var funcType *types.FunctionType
	if returnType != nil {
		funcType = types.NewFunctionType(paramTypes, returnType)
	} else {
		funcType = types.NewProcedureType(paramTypes)
	}
	a.setMemberParameterMetadata(funcType, params, helperType)
	funcType.Name, funcType.IsClassMethod = methodName, method.IsClassMethod
	funcType.IsConstructor, funcType.IsDestructor = method.IsConstructor, method.IsDestructor
	a.semanticInfo.SetOverloadDeclaration(funcType, helperType, method)

	// Add method to helper
	if helperType.MethodDeclNames == nil {
		helperType.MethodDeclNames = make(map[string]string)
	}
	helperType.MethodDeclNames[methodNameLower] = methodName
	if helperType.ClassMethods == nil {
		helperType.ClassMethods = make(map[string]bool)
	}
	if method.IsClassMethod {
		helperType.ClassMethods[methodNameLower] = true
		if helperType.ClassMethodOverloads == nil {
			helperType.ClassMethodOverloads = make(map[string][]*types.FunctionType)
		}
		helperType.ClassMethodOverloads[methodNameLower] = append(helperType.ClassMethodOverloads[methodNameLower], funcType)
		if method.IsStatic {
			helperType.StaticMethods[funcType] = true
		}
	}
	helperType.Methods[methodNameLower] = funcType
	helperType.MethodOverloads[methodNameLower] = append(helperType.MethodOverloads[methodNameLower], funcType)

	// The signature pointer identifies the original declaration, even for
	// same-named helpers in different scopes. Report in declaration order
	// alongside the class and record forwards, never by iterating the map.
	if method.Body == nil && !method.IsEmpty && !method.IsExternal && !method.IsAbstract {
		if a.helperForwards == nil {
			a.helperForwards = make(map[*types.FunctionType]*types.MethodInfo)
		}
		info := &types.MethodInfo{Signature: funcType, IsForwarded: true, HasOverloadDirective: method.IsOverload}
		a.helperForwards[funcType] = info
		a.forwardMethodOrder = append(a.forwardMethodOrder, forwardMethod{
			prototype: method, ownerName: helperName, info: info, name: methodName, pos: method.Name.Pos(),
		})
	}
}

// analyzeHelperProperty analyzes a property in a helper.
func (a *Analyzer) analyzeHelperProperty(prop *ast.PropertyDecl, helperType *types.HelperType, helperName string) {
	if prop == nil {
		return
	}

	propName := prop.Name.Value

	// Check for duplicate properties. Properties is keyed by the normalized name.
	if _, exists := helperType.Properties[ident.Normalize(propName)]; exists {
		a.addError("%s", errors.FormatNameAlreadyExists(propName, prop.Name.Token.Pos.Line, prop.Name.Token.Pos.Column))
		return
	}

	// Resolve property type
	propType, err := a.resolveType(getTypeExpressionName(prop.Type))
	if err != nil {
		a.addError("unknown type '%s' for property '%s' in helper '%s' at %s",
			getTypeExpressionName(prop.Type), propName, helperName, prop.Token.Pos.String())
		return
	}

	// Create property info. The accessor shape is recorded here so semantic
	// analysis sees the same read/write kinds the evaluator derives from the same
	// AST (see convertHelperPropertyDecl); leaving them at PropAccessNone made every
	// helper property look inaccessible to any check that consults ReadKind.
	// Expression accessors on class targets share the class property scope.
	// Bind nested accesses at declaration time, before a caller can hide them.
	propInfo := &types.PropertyInfo{
		Name:              propName,
		Type:              propType,
		IsIndexed:         len(prop.IndexParams) > 0,
		IsReintroduce:     prop.IsReintroduce,
		ClassReader:       prop.IsClassProperty,
		ClassWriter:       prop.IsClassProperty,
		IsDeprecated:      prop.IsDeprecated,
		DeprecatedMessage: prop.DeprecatedMessage,
		IndexParamNames:   property.IndexNames(prop.IndexParams),
		IndexParamModes:   property.IndexModes(prop.IndexParams),
		IsDefault:         prop.IsDefault,
		IsClassProperty:   prop.IsClassProperty,
	}
	for _, param := range prop.IndexParams {
		typ, err := a.resolveTypeExpression(param.Type)
		if err != nil {
			a.addStructuredError(NewPropertyDeclarationError(param.Name.Pos(), err.Error()))
			return
		}
		propInfo.IndexParamTypes = append(propInfo.IndexParamTypes, typ)
		a.semanticInfo.SetResolvedType(param.Type, typ)
	}
	class, isClass := types.GetUnderlyingType(helperType.TargetType).(*types.ClassType)
	if prop.ReadSpec != nil {
		if identExpr, ok := prop.ReadSpec.(*ast.Identifier); ok {
			propInfo.ReadKind = types.PropAccessMethod
			propInfo.ReadSpec = identExpr.Value
			propInfo.ClassReader = helperType.ClassMethods[ident.Normalize(identExpr.Value)]
		} else if isClass {
			propInfo.ReadOwner = class.Name
			a.validateReadSpec(prop, class, propInfo, propInfo.IndexParamTypes)
		} else {
			propInfo.ReadKind = types.PropAccessExpression
			propInfo.ReadSpec = prop.ReadSpec.String()
			propInfo.ReadExpr = prop.ReadSpec
		}
	}
	switch {
	case prop.WriteSpec != nil:
		if identExpr, ok := prop.WriteSpec.(*ast.Identifier); ok {
			propInfo.WriteKind = types.PropAccessMethod
			propInfo.WriteSpec = identExpr.Value
			propInfo.ClassWriter = helperType.ClassMethods[ident.Normalize(identExpr.Value)]
		} else {
			propInfo.WriteKind = types.PropAccessExpression
			propInfo.WriteSpec = prop.WriteSpec.String()
		}
	case prop.WriteStmt != nil && isClass:
		a.validateWriteExprSpec(prop, class, propInfo)
	case prop.WriteStmt != nil:
		if _, null := prop.WriteStmt.(*ast.EmptyStatement); null {
			a.warnNullPropertyWriter(prop.WriteStmt)
		}
		propInfo.WriteExpr = prop.WriteStmt
		propInfo.WriteKind = types.PropAccessExpression
	}

	a.analyzePropertyDefault(prop, propInfo)
	propNameLower := ident.Normalize(propName)
	helperType.Properties[propNameLower] = propInfo
}

// analyzeHelperClassVar analyzes a class variable in a helper.
func (a *Analyzer) analyzeHelperClassVar(classVar *ast.FieldDecl, helperType *types.HelperType, helperName string) {
	if classVar == nil {
		return
	}

	varName := classVar.Name.Value

	// Check for duplicate class vars. ClassVars is keyed by the normalized name,
	// so the lookup has to normalize too or every duplicate slips through.
	if _, exists := helperType.ClassVars[ident.Normalize(varName)]; exists {
		a.addError("%s", errors.FormatNameAlreadyExists(varName, classVar.Name.Token.Pos.Line, classVar.Name.Token.Pos.Column))
		return
	}

	var varType types.Type

	if classVar.Type != nil {
		// Explicit type annotation
		typeName := getTypeExpressionName(classVar.Type)
		resolvedType, err := a.resolveType(typeName)
		if err != nil {
			a.addError("unknown type '%s' for class variable '%s' in helper '%s' at %s",
				typeName, varName, helperName, classVar.Token.Pos.String())
			return
		}
		varType = resolvedType
	} else if classVar.InitValue != nil {
		// Infer type from initializer
		inferredType := a.analyzeExpression(classVar.InitValue)
		if inferredType == nil {
			a.addError("cannot infer type for class variable '%s' in helper '%s' at %s",
				varName, helperName, classVar.Token.Pos.String())
			return
		}
		varType = inferredType
	} else {
		a.addError("class variable '%s' missing type annotation in helper '%s'",
			varName, helperName)
		return
	}

	// Validate initializer compatibility when both are present
	if classVar.InitValue != nil && classVar.Type != nil {
		initType := a.analyzeExpression(classVar.InitValue)
		if initType != nil && varType != nil && !types.IsAssignableFrom(varType, initType) {
			a.addError("cannot initialize class variable '%s' of type '%s' with value of type '%s' in helper '%s' at %s",
				varName, varType.String(), initType.String(), helperName, classVar.Token.Pos.String())
			return
		}
	}

	varNameLower := ident.Normalize(varName)
	helperType.ClassVars[varNameLower] = varType
}

// analyzeHelperClassConst analyzes a class constant in a helper.
func (a *Analyzer) analyzeHelperClassConst(classConst *ast.ConstDecl, helperType *types.HelperType, helperName string) {
	if classConst == nil {
		return
	}

	constName := classConst.Name.Value

	// Check for duplicate class consts. ClassConstTypes is keyed by the normalized
	// name, so the lookup has to normalize too.
	if _, exists := helperType.ClassConstTypes[ident.Normalize(constName)]; exists {
		a.addError("%s", errors.FormatNameAlreadyExists(constName, classConst.Name.Token.Pos.Line, classConst.Name.Token.Pos.Column))
		return
	}

	var constType types.Type
	if classConst.Type != nil {
		expectedType, err := a.resolveType(getTypeExpressionName(classConst.Type))
		if err != nil {
			a.addError("unknown type '%s' for constant '%s' in helper '%s' at %s",
				getTypeExpressionName(classConst.Type), constName, helperName, classConst.Token.Pos.String())
			return
		}

		constType = a.analyzeExpressionWithExpectedType(classConst.Value, expectedType)
		if constType == nil {
			a.addError("invalid constant value for '%s' in helper '%s' at %s",
				constName, helperName, classConst.Token.Pos.String())
			return
		}
		if !a.canAssign(constType, expectedType) {
			a.addError("constant '%s' type mismatch: cannot assign %s to %s in helper '%s' at %s",
				constName, constType.String(), expectedType.String(), helperName, classConst.Token.Pos.String())
			return
		}
		constType = expectedType
	} else {
		constType = a.analyzeExpression(classConst.Value)
		if constType == nil {
			a.addError("invalid constant value for '%s' in helper '%s' at %s",
				constName, helperName, classConst.Token.Pos.String())
			return
		}
	}

	// Fold in the declaring scope, before a unit exports its helper.
	key := ident.Normalize(constName)
	helperType.ClassConstTypes[key] = constType
	if value, err := a.evaluateConstant(classConst.Value); err == nil {
		helperType.ClassConsts[key] = value
	}
}

// registerDeclaredHelper indexes local and imported helpers under the same
// resolved and source target names, including named array types.
func (a *Analyzer) registerDeclaredHelper(helper *types.HelperType, decl *ast.HelperDecl) {
	target := ident.Normalize(helper.TargetType.String())
	a.registerHelper(target, helper)
	if name := ident.Normalize(getTypeExpressionName(decl.ForType)); name != "" && name != target {
		a.registerHelper(name, helper)
	}
	// A non-strict scalar alias also helps its underlying type. Keep a
	// single declaration and index it after intrinsics, before exact matches.
	if alias, ok := helper.TargetType.(*types.TypeAlias); ok && !helper.IsStrict {
		base := types.GetUnderlyingType(alias)
		switch base {
		case types.INTEGER, types.FLOAT, types.BOOLEAN, types.STRING, types.VARIANT:
			key := ident.Normalize(base.String())
			at := 0
			for _, h := range a.helpers[key] {
				if h.Decl != nil && ident.Equal(h.TargetType.String(), key) {
					break
				}
				at++
			}
			a.helpers[key] = slices.Insert(a.helpers[key], at, helper)
		}
	}
}

// registerHelper records helper under key and, the first time the helper is
// seen, appends it to a.helperOrder. Helper precedence must never depend on
// Go's randomized map iteration, so every lookup that has to walk all helpers
// (metaclassHelpersFor) walks helperOrder instead of a.helpers.
func (a *Analyzer) registerHelper(key string, helper *types.HelperType) {
	if helper == nil {
		return
	}
	if a.helpers[key] == nil {
		a.helpers[key] = make([]*types.HelperType, 0, 1)
	}
	a.helpers[key] = append(a.helpers[key], helper)
	a.helperOrder = append(a.helperOrder, helper)
}

// visibleHelpers respects the import set restored for a deferred body.
// Copy only when a later import actually needs to be hidden.
func (a *Analyzer) visibleHelpers(helpers []*types.HelperType) []*types.HelperType {
	if len(a.helperImports) == 0 {
		return helpers
	}
	hidden := func(helper *types.HelperType) bool {
		unit, imported := a.helperImports[helper]
		return imported && !a.typeRegistry.activeImports[unit]
	}
	if !slices.ContainsFunc(helpers, hidden) {
		return helpers
	}
	return slices.DeleteFunc(slices.Clone(helpers), hidden)
}

// getHelpersForType returns all helpers that extend the given type.
func (a *Analyzer) getHelpersForType(typ types.Type) []*types.HelperType {
	if typ == nil {
		return nil
	}

	// Naming a helper restricts lookup to that helper and its ancestors.
	if helperType, ok := typ.(*types.HelperType); ok {
		var chain []*types.HelperType
		for owner := helperType; owner != nil; owner = owner.ParentHelper {
			chain = append([]*types.HelperType{owner}, chain...)
		}
		return chain
	}

	// Metatype ownership is the represented record (or its source alias).
	_, recordMeta := types.GetUnderlyingType(typ).(*types.RecordMetaType)
	if meta, ok := types.GetUnderlyingType(typ).(*types.RecordMetaType); ok {
		typ = meta.SourceType
		if typ == nil {
			typ = meta.RecordType
		}
	}

	// Look up helpers by the type's string representation
	typeName := ident.Normalize(typ.String())
	helpers := a.helpers[typeName]

	// Aliases also see the underlying type's helpers (type TMyInteger =
	// Integer exposes Integer's intrinsics); alias-specific helpers keep
	// precedence, so the underlying helpers go first.
	if underlying := types.GetUnderlyingType(typ); underlying != nil && underlying != typ {
		underlyingName := ident.Normalize(underlying.String())
		if underlyingName != typeName {
			if underlyingHelpers := a.helpers[underlyingName]; underlyingHelpers != nil {
				helpers = append(append([]*types.HelperType(nil), underlyingHelpers...), helpers...)
			}
		}
	}

	// An ordinary helper on a base class is visible to derived instances.
	// This is target inheritance, independent of the parent-helper extension.
	if class, ok := types.GetUnderlyingType(typ).(*types.ClassType); ok {
		for parent := class.Parent; parent != nil; parent = parent.Parent {
			if inherited := a.helpers[ident.Normalize(parent.Name)]; len(inherited) != 0 {
				helpers = slices.Concat(inherited, helpers)
			}
		}
	}

	// A class-reference value also sees helpers declared for a metaclass type
	// it is assignable to. `helper for TClass` is `helper for class of TObject`,
	// so it covers every class reference; the helper is registered under the
	// alias name ("tclass"), which no `class of T` spelling ever matches.
	if metaclass, isMeta := types.GetUnderlyingType(typ).(*types.ClassOfType); isMeta && metaclass.ClassType != nil {
		if metaHelpers := a.metaclassHelpersFor(metaclass.ClassType, helpers); len(metaHelpers) > 0 {
			helpers = append(metaHelpers, helpers...)
		}
	}

	// For array types, also include generic array helpers
	if _, isArray := typ.(*types.ArrayType); isArray {
		arrayHelpers := a.helpers["array"]
		if arrayHelpers != nil {
			// Combine type-specific helpers with generic array helpers
			helpers = append(helpers, arrayHelpers...)
		}
	}

	// For enum types, also include generic enum helpers
	if _, isEnum := types.GetUnderlyingType(typ).(*types.EnumType); isEnum {
		enumHelpers := a.helpers["enum"]
		if enumHelpers != nil {
			// Combine type-specific helpers with generic enum helpers
			helpers = append(helpers, enumHelpers...)
		}
	}

	helpers = a.visibleHelpers(helpers)
	hidden := func(h *types.HelperType) bool {
		return h.IsStrict && !ident.Equal(h.TargetType.String(), typeName)
	}
	if slices.ContainsFunc(helpers, hidden) {
		helpers = slices.DeleteFunc(slices.Clone(helpers), hidden)
	}
	if recordMeta {
		return recordMetaHelperOrder(helpers, typ)
	}
	return helpers
}

// hasHelperMethod checks if any helper for the given type defines the specified method.
// Returns the method if found (helper type not used by callers).
// metaclassHelpersFor collects helpers whose target is a metaclass type that a
// `class of classType` value is assignable to (the target class is classType or
// one of its ancestors), skipping helpers already present in `have`.
//
// The result is ordered least-specific first: a helper for `class of TBase`
// precedes one for `class of TChild`, and helpers with the same target class
// keep their declaration order. Callers scan the helper list in reverse (see
// hasHelperMethod), so the most specific — and, among equals, the last
// declared — helper wins. Walking a.helperOrder rather than the a.helpers map
// is what makes that choice reproducible from run to run.
func (a *Analyzer) metaclassHelpersFor(classType *types.ClassType, have []*types.HelperType) []*types.HelperType {
	type candidate struct {
		helper   *types.HelperType
		distance int
	}

	seen := make(map[*types.HelperType]bool, len(have))
	for _, helper := range have {
		seen[helper] = true
	}

	var candidates []candidate
	for _, helper := range a.visibleHelpers(a.helperOrder) {
		if helper == nil || helper.TargetType == nil || seen[helper] {
			continue
		}
		target, ok := types.GetUnderlyingType(helper.TargetType).(*types.ClassOfType)
		if !ok || target.ClassType == nil {
			continue
		}
		distance := classAncestorDistance(target.ClassType, classType)
		if distance < 0 {
			continue
		}
		seen[helper] = true
		candidates = append(candidates, candidate{helper: helper, distance: distance})
	}

	// Stable, so helpers targeting the same class stay in declaration order.
	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].distance > candidates[j].distance
	})

	result := make([]*types.HelperType, 0, len(candidates))
	for _, c := range candidates {
		result = append(result, c.helper)
	}
	return result
}

// classAncestorDistance returns how many inheritance steps separate candidate
// from ancestor (0 when they are the same class), or -1 when ancestor is not
// candidate or one of its parents.
func classAncestorDistance(ancestor, candidate *types.ClassType) int {
	distance := 0
	for cur := candidate; cur != nil; cur = cur.Parent {
		if cur == ancestor {
			return distance
		}
		distance++
	}
	return -1
}

// hasAnyHelperMember reports whether any helper for typ contributes a member
// with this name (method, property, class var, or class const).
func (a *Analyzer) hasAnyHelperMember(typ types.Type, memberName string) bool {
	if a.hasHelperMethod(typ, memberName) != nil {
		return true
	}
	if a.hasHelperProperty(typ, memberName) != nil {
		return true
	}
	if _, classVar := a.hasHelperClassVar(typ, memberName); classVar != nil {
		return true
	}
	if _, classConst := a.hasHelperClassConst(typ, memberName); classConst != nil {
		return true
	}
	return false
}

// isHelperClassMethod reports whether the helper method that hasHelperMethod
// would select for typ was declared as a `class` method. Only class methods are
// reachable through a type name or a class reference; DWScript answers an
// instance method reached that way with "Class method or constructor expected".
func (a *Analyzer) isHelperClassMethod(typ types.Type, methodName string) bool {
	helpers := a.getHelpersForType(typ)
	for idx := len(helpers) - 1; idx >= 0; idx-- {
		helper := helpers[idx]
		if helper == nil {
			continue
		}
		if findMethodCaseInsensitive(helper.Methods, methodName) == nil {
			continue
		}
		for owner := helper; owner != nil; owner = owner.ParentHelper {
			if findMethodCaseInsensitive(owner.Methods, methodName) == nil {
				continue
			}
			return owner.ClassMethods[ident.Normalize(methodName)]
		}
		return false
	}
	return false
}

func (a *Analyzer) hasHelperMethod(typ types.Type, methodName string) *types.FunctionType {
	if _, meta := recordReceiverType(typ); meta && !a.isHelperClassMethod(typ, methodName) {
		return nil
	}
	helpers := a.getHelpersForType(typ)
	if helpers == nil {
		return nil
	}

	// Check helpers in reverse order (user-defined take precedence over built-ins)
	for idx := len(helpers) - 1; idx >= 0; idx-- {
		helper := helpers[idx]
		if method := findMethodCaseInsensitive(helper.Methods, methodName); method != nil {
			if _, meta := recordReceiverType(typ); meta {
				methods := helper.ClassMethodOverloads[ident.Normalize(methodName)]
				if len(methods) == 0 {
					continue
				}
				return methods[len(methods)-1]
			}
			// For array types, specialize the method signature if needed
			// (e.g., Pop() should return the array's element type, not VARIANT)
			if arrayType, isArray := typ.(*types.ArrayType); isArray {
				// Check if this is the Pop method that needs specialization
				if ident.Equal(methodName, "pop") && method.ReturnType == types.VARIANT {
					// Create a specialized version with the actual element type
					specialized := types.NewFunctionType(method.Parameters, arrayType.ElementType)
					specialized.ParamNames = method.ParamNames
					specialized.DefaultValues = method.DefaultValues
					specialized.VarParams = method.VarParams
					specialized.ConstParams = method.ConstParams
					specialized.LazyParams = method.LazyParams
					specialized.IsVariadic = method.IsVariadic
					specialized.VariadicType = method.VariadicType
					return specialized
				}
			}
			return method
		}
	}

	return nil
}

// parameterlessHelperMethod probes for the helper method a bare identifier on
// the implicit Self would invoke. Unlike resolveHelperMethodForCall it emits no
// overload diagnostics: a member without a parameterless overload leaves the
// identifier to the builtin and other fallbacks.
func (a *Analyzer) parameterlessHelperMethod(typ types.Type, member *ast.Identifier) *types.FunctionType {
	methodName := member.Value
	_, meta := recordReceiverType(typ)
	if meta && !a.isHelperClassMethod(typ, methodName) {
		return nil
	}
	helpers := a.getHelpersForType(typ)
	key := ident.Normalize(methodName)
	for idx := len(helpers) - 1; idx >= 0; idx-- {
		helper := helpers[idx]
		overloads := helper.MethodOverloads[key]
		if meta {
			overloads = helper.ClassMethodOverloads[key]
			if len(overloads) == 0 {
				continue
			}
		}
		if len(overloads) == 0 {
			method := findMethodCaseInsensitive(helper.Methods, methodName)
			if method == nil {
				continue
			}
			overloads = []*types.FunctionType{method}
		}
		for _, overload := range overloads {
			if len(overload.Parameters) == 0 {
				a.addIdentifierCaseHint(member, a.declaredHelperMethodName(typ, methodName))
				if _, decl := a.helperSignatureDeclaration(typ, methodName, overload); decl != nil {
					a.bindHelperOverload(member, helper, overload, decl.IsOverload)
				}
				return overload
			}
		}
		return nil
	}
	return nil
}

// resolveHelperMethodForCall distinguishes an absent member from a found
// member whose overload set cannot accept the call. The latter owns its error.
func (a *Analyzer) resolveHelperMethodForCall(typ types.Type, member *ast.Identifier, args []ast.Expression) (*types.FunctionType, bool) {
	methodName := member.Value
	key := ident.Normalize(methodName)
	if helper := a.helperCallOwner(typ, methodName); helper != nil {
		if record, meta := recordReceiverType(typ); meta && !a.isHelperCallClassMethod(typ, methodName) {
			// A found instance member emits a receiver error, then the
			// compiler keeps reading with the expected instance type.
			a.addStructuredError(NewClassMethodOrConstructorExpectedError(member.Pos()))
			typ = record
		}
		overloads := helper.MethodOverloads[key]
		if len(overloads) == 0 {
			if method := findMethodCaseInsensitive(helper.Methods, methodName); method != nil {
				a.addIdentifierCaseHint(member, a.declaredHelperCallName(typ, methodName))
				a.annotateHelperCall(helper, member, method)
				return method, true
			}
			return nil, false
		}
		declared := a.declaredHelperCallName(typ, methodName)
		a.addIdentifierCaseHint(member, declared)
		_, declaration := a.helperSignatureDeclaration(typ, methodName, overloads[len(overloads)-1])
		marked := declaration != nil && declaration.IsOverload
		return a.selectBoundHelperOverload(helper, member, overloads, marked, args, typ, false), true
	}
	return nil, false
}

// hasHelperProperty checks if any helper for the given type defines the specified property.
// Returns the property if found (helper type not used by callers).
func (a *Analyzer) hasHelperProperty(typ types.Type, propName string) *types.PropertyInfo {
	helpers := a.getHelpersForType(typ)
	if helpers == nil {
		return nil
	}

	// Check helpers in reverse order (user-defined take precedence over built-ins)
	for idx := len(helpers) - 1; idx >= 0; idx-- {
		helper := helpers[idx]
		if prop := findPropertyCaseInsensitive(helper.Properties, propName); prop != nil {
			if _, meta := recordReceiverType(typ); meta && !prop.IsClassProperty {
				if (prop.ReadSpec != "" && !helper.ClassMethods[ident.Normalize(prop.ReadSpec)]) ||
					(prop.WriteSpec != "" && !helper.ClassMethods[ident.Normalize(prop.WriteSpec)]) {
					return nil
				}
			}
			return prop
		}
	}

	return nil
}

// hasHelperClassVar checks if any helper for the given type defines the specified class variable.
// Returns the helper type and variable type if found.
func (a *Analyzer) hasHelperClassVar(typ types.Type, varName string) (*types.HelperType, types.Type) {
	helpers := a.getHelpersForType(typ)
	if helpers == nil {
		return nil, nil
	}

	varNameLower := ident.Normalize(varName)
	for idx := len(helpers) - 1; idx >= 0; idx-- {
		helper := helpers[idx]
		if varType, ok := helper.ClassVars[varNameLower]; ok {
			return helper, varType
		}
	}

	return nil, nil
}

// hasHelperClassConst checks if any helper for the given type defines the specified class constant.
// Returns the owner and the type of the constant.
func (a *Analyzer) hasHelperClassConst(typ types.Type, constName string) (*types.HelperType, types.Type) {
	helpers := a.getHelpersForType(typ)
	if helpers == nil {
		return nil, nil
	}

	// Check helpers in reverse order (user-defined take precedence over built-ins)
	constNameLower := ident.Normalize(constName)
	for idx := len(helpers) - 1; idx >= 0; idx-- {
		helper := helpers[idx]
		if constType, ok := helper.ClassConstTypes[constNameLower]; ok {
			return helper, constType
		}
		// Synthesized enum helpers carry ordinal values of the receiver type.
		if _, ok := helper.ClassConsts[constNameLower]; ok {
			return helper, typ
		}
	}

	return nil, nil
}

// ============================================================================
// Built-in Array Helpers
// ============================================================================

// initArrayHelpers registers built-in helper properties and methods for arrays.
func (a *Analyzer) initArrayHelpers() {
	a.registerHelper("array", types.NewBuiltinHelper("array"))
}

func (a *Analyzer) initIntrinsicHelpers() {
	for _, target := range []string{"Integer", "Float", "Boolean", "String", "array of String", "array of Float"} {
		key := ident.Normalize(target)
		a.registerHelper(key, types.NewBuiltinHelper(target))
	}
}

func (a *Analyzer) initEnumHelpers() {
	a.registerHelper("enum", types.NewBuiltinHelper("enum"))
}
