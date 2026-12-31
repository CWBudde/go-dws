package semantic

import (
	"strconv"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// ============================================================================
// Class Expression Analysis Functions
// ============================================================================

// metaExprClassType unwraps a type that denotes a class to its ClassType: a
// metaclass reference (`class of X`), a plain class type, or an alias chain to
// either. Returns nil for anything that is not a class reference.
func metaExprClassType(t types.Type) *types.ClassType {
	switch tt := t.(type) {
	case *types.ClassOfType:
		return tt.ClassType
	case *types.ClassType:
		return tt
	case *types.TypeAlias:
		return metaExprClassType(tt.AliasedType)
	}
	return nil
}

// isClassNameExpr reports whether expr is a bare identifier that names a class
// type (and therefore denotes a valid metaclass value).
func (a *Analyzer) isClassNameExpr(expr ast.Expression) bool {
	id, ok := expr.(*ast.Identifier)
	if !ok {
		return false
	}
	return a.getClassType(id.Value) != nil
}

// classTypeFromNewOperand resolves a bare identifier after `new` that is not a
// registered class name to the class it constructs: a class-reference variable
// (whose declared type is a metaclass) or a type alias to a class. Returns nil
// if the name is neither.
func (a *Analyzer) classTypeFromNewOperand(name *ast.Identifier) *types.ClassType {
	if sym, ok := a.symbols.Resolve(name.Value); ok {
		if ct := metaExprClassType(sym.Type); ct != nil {
			a.recordSymbolUsage(name.Value, name.Token.Pos)
			return ct
		}
	}
	if resolved, err := a.resolveType(name.Value); err == nil {
		return metaExprClassType(resolved)
	}
	return nil
}

// analyzeNewExpression analyzes object creation (new TClass(args) or TClass.Create(args))
// with constructor overload resolution and visibility checking.
func (a *Analyzer) analyzeNewExpression(expr *ast.NewExpression) types.Type {
	if expr.MissingTypeArgs {
		a.addCompilerStop(NewGenericError(expr.ClassName.Token.Pos, "Generic parameters list expected"))
	}
	if expr.InvalidTypeArgs {
		return types.VARIANT
	}
	if expr.Truncated {
		return a.analyzeTruncatedCall(expr.Arguments)
	}
	var classType *types.ClassType
	var className string

	switch {
	case expr.ClassName != nil:
		className = expr.ClassName.Value

		// If we're inside a class with nested types, prefer the nested type name
		if a.currentNestedTypes != nil {
			if qualified, ok := a.currentNestedTypes[ident.Normalize(className)]; ok {
				className = qualified
			}
		} else if a.currentClass != nil {
			if aliases, ok := a.nestedTypeAliases[ident.Normalize(a.currentClass.Name)]; ok {
				if qualified, ok := aliases[ident.Normalize(className)]; ok {
					className = qualified
				}
			}
		}

		// `new ByteBuffer` instantiates the built-in buffer type, which is not a
		// class and therefore has no entry in the class registry.
		if a.isByteBufferTypeName(className) {
			for _, arg := range expr.Arguments {
				a.analyzeExpression(arg)
			}
			// ByteBuffer has no constructor overload taking arguments, so
			// `new ByteBuffer(x)` is rejected here rather than silently
			// dropping x (which the evaluator would never evaluate).
			if len(expr.Arguments) > 0 {
				a.addError("'ByteBuffer' has no constructor that accepts %d arguments at %s",
					len(expr.Arguments), expr.Token.Pos.String())
			}
			return types.BYTE_BUFFER
		}

		// Look up class in registry
		classType = a.getClassType(className)
		if classType == nil {
			// Check if it's a record type with static method call (e.g., TRecord.Create())
			if recordType := a.getRecordType(className); recordType != nil {
				return a.analyzeRecordStaticMethodCallFromNew(expr, recordType)
			}
			// The parser folds every Name.Create(...) into NewExpression, even
			// when Name is a non-class type with a helper class function Create.
			// Only the dotted spelling can be a helper call: `new Name(...)`
			// remains a request to construct a class.
			if expr.ConstructorPos.Line > 0 {
				if target, err := a.resolveType(className); err == nil && target != nil &&
					a.hasHelperMethod(target, "Create") != nil && a.isHelperClassMethod(target, "Create") {
					call := helperCreateMethodCall(expr)
					result := a.analyzeMethodCallExpression(call)
					if binding, ok := a.semanticInfo.GetOverload(call); ok {
						a.semanticInfo.SetOverload(expr, binding)
					}
					return result
				}
			}
			// A class-reference variable (`var c: TClass; new c`) or an alias to a
			// class (`type TAlias = TMyClass; new TAlias`): the name resolves to a
			// metaclass value / class type rather than a registered class name.
			classType = a.classTypeFromNewOperand(expr.ClassName)
			if classType == nil {
				if sym, found := a.symbols.Resolve(className); found && !sym.lookupOnly && ident.Equal(expr.Token.Literal, "new") {
					a.addCompilerStop(NewGenericError(expr.ClassName.Token.Pos, "Class reference expected"))
				} else {
					a.addStructuredError(NewUnknownNameError(expr.ClassName.Token.Pos, className))
				}
				return nil
			}
		}

	case expr.Operand != nil:
		// Parenthesized operand form: new (Type)(args) / new (classRefExpr)(args).
		// The constructed class is whatever the operand expression denotes — a
		// parenthesized type/alias, a class-reference variable, or a call
		// returning a metaclass.
		t := a.analyzeExpression(expr.Operand)
		if t == nil {
			return nil // the operand analysis already reported an error
		}
		classType = metaExprClassType(t)
		if classType == nil {
			a.addCompilerStop(NewGenericError(expr.OperandPos, "Class reference expected"))
			return nil
		}
		className = classType.Name

	default:
		return nil
	}

	// The warning is anchored at the class name, not at the expression's first
	// token: for `new TOther` upstream points at TOther, not at `new`. For the
	// `TClass.Create(...)` sugar the two positions coincide.
	deprecationPos := expr.Token.Pos
	if expr.ClassName != nil {
		deprecationPos = expr.ClassName.Token.Pos
	}
	a.warnDeprecatedClassUsage(classType, deprecationPos)

	// Case-mismatch hints for the class name and (for the "TClass.Create(...)"
	// sugar) the constructor name against their declarations.
	if expr.ClassName != nil {
		if classType.Name != expr.ClassName.Value && ident.Equal(classType.Name, expr.ClassName.Value) {
			a.addIdentifierCaseHint(expr.ClassName, classType.Name)
		}
		if !ident.Equal(expr.Token.Literal, "new") {
			// The parser folds "TClass.Create(args)" into a NewExpression only
			// when the member is spelled exactly "Create"; recover its position
			// from the class name token (same line, right after the dot).
			if declared := a.declaredMethodName(classType, "Create"); declared != "" && declared != "Create" {
				pos := expr.ClassName.Token.Pos
				pos.Column += len(expr.ClassName.Value) + 1
				a.addCaseMismatchHint("Create", declared, pos)
			}
		}
	}

	if classType.IsStatic {
		if expr.ConstructorPos.IsValid() {
			a.rejectStaticConstructor(classType, "Create", expr.ConstructorPos)
		} else {
			a.reportStaticClassError(NewStaticClassInstantiationError(expr.Pos(), classType.Name))
		}
		return classType
	}

	receiver := expr.Operand
	if expr.ClassName != nil {
		receiver = expr.ClassName
	}
	if a.checkConstructorReceiver(classType, receiver, expr.Token.Pos) {
		return nil
	}

	// Get all constructor overloads. The hierarchy lookup also returns same-named
	// class methods (a constructor name can be shared with overloaded class
	// methods); "new" only ever invokes actual constructors, so filter those out.
	constructorName := "Create"
	if !expr.ConstructorPos.IsValid() {
		constructorName = a.getDefaultConstructorName(classType)
	}
	allOverloads := a.getMethodOverloadsInHierarchy(constructorName, classType)
	constructorOverloads := make([]*types.MethodInfo, 0, len(allOverloads))
	for _, overload := range allOverloads {
		if overload.IsConstructor {
			constructorOverloads = append(constructorOverloads, overload)
		}
	}
	// The "TClass.Create(args)" sugar can also resolve to a same-named class
	// method; the literal "new" syntax only ever invokes constructors.
	if !ident.Equal(expr.Token.Literal, "new") {
		constructorOverloads = allOverloads
	}

	if len(constructorOverloads) == 0 {
		if classType.IsExternal && a.filterScript && expr.ConstructorPos.IsValid() {
			a.addCompilerStop(NewAccessibleMemberError(expr.ConstructorPos, "Create", "class of "+classType.Name))
			return nil
		}
		if classType.IsExternal && !a.filterScript && ident.Equal(expr.Token.Literal, "new") {
			a.addCompilerStop(NewGenericError(newExpressionNamePos(expr), `Class "`+classType.Name+`" has no default constructor`))
			return nil
		}
		// No explicit constructor - use implicit default constructor (no arguments allowed)
		if len(expr.Arguments) > 0 {
			a.addError("class '%s' has no constructor, cannot pass arguments at %s",
				className, expr.Token.Pos.String())
		}
		return classType
	}

	var selectedConstructor *types.MethodInfo
	marked := false
	for _, ctor := range constructorOverloads {
		marked = marked || ctor.HasOverloadDirective
	}
	if marked {
		selectedConstructor = a.selectMemberCallOverload(constructorOverloads, expr.Arguments, constructorName, newExpressionNamePos(expr))
	} else {
		matching := make([]*types.MethodInfo, 0, len(constructorOverloads))
		for _, ctor := range constructorOverloads {
			if len(expr.Arguments) >= requiredParamCount(ctor.Signature) &&
				len(expr.Arguments) <= len(ctor.Signature.Parameters) {
				matching = append(matching, ctor)
			}
		}
		switch len(matching) {
		case 0:
			// An unmarked signature still checks its supplied arguments before
			// reporting a short or excessive call.
			if len(constructorOverloads) == 1 {
				selectedConstructor = constructorOverloads[0]
			} else {
				minWanted, maxWanted := constructorArityBounds(constructorOverloads)
				a.addArgumentCountError(newExpressionNamePos(expr), len(expr.Arguments), minWanted, maxWanted)
			}
		case 1:
			selectedConstructor = matching[0]
		default:
			selectedConstructor = a.selectMemberCallOverload(matching, expr.Arguments, constructorName, newExpressionNamePos(expr))
		}
	}
	if selectedConstructor == nil {
		return classType
	}
	a.bindMemberOverload(expr, classType, selectedConstructor, len(constructorOverloads))
	selectedSignature := selectedConstructor.Signature

	// Visibility belongs to the original declaration, even when the
	// inherited signature returns an instance of the child.
	if ownerClass := selectedConstructor.DeclaringClass; ownerClass != nil {
		visibility := selectedConstructor.Visibility
		if !a.checkVisibility(ownerClass, visibility, constructorName, "constructor") {
			visibilityStr := ast.Visibility(visibility).String()
			a.addError("cannot access %s constructor '%s' of class '%s' at %s",
				visibilityStr, constructorName, ownerClass.Name, expr.Token.Pos.String())
			return classType
		}
	}

	a.analyzeClassCallArguments(selectedSignature, expr.Arguments, newExpressionNamePos(expr))

	// "TClass.Create(args)" resolved to a same-named class method, not a
	// constructor: the expression's type is the method's return type.
	if selectedConstructor != nil && !selectedConstructor.IsConstructor {
		return selectedSignature.ReturnType
	}

	return classType
}

// helperCreateMethodCall restores the dotted call shape for a non-class type
// whose helper defines Create. Its member token keeps diagnostics at Create.
func helperCreateMethodCall(expr *ast.NewExpression) *ast.MethodCallExpression {
	methodToken := expr.ClassName.Token
	methodToken.Pos = expr.ConstructorPos
	methodToken.Literal = "Create"
	return &ast.MethodCallExpression{
		BaseNode:  expr.BaseNode,
		Object:    expr.ClassName,
		Method:    &ast.Identifier{BaseNode: ast.BaseNode{Token: methodToken}, Value: "Create"},
		Arguments: expr.Arguments,
	}
}

// warnConstructorOnInstance mirrors CreateMethodExpr for an object receiver.
// Calling another constructor on an existing instance is valid constructor chaining.
func (a *Analyzer) warnConstructorOnInstance(pos token.Position) {
	if a.currentFunction != nil && a.currentFunction.IsConstructor {
		return
	}
	a.addWarning("Constructor invoked on instance outside of constructor [line: %d, column: %d]", pos.Line, pos.Column)
}

func constructorCallPosition(expr *ast.CallExpression) token.Position {
	if expr == nil {
		return token.Position{}
	}
	if memberAccess, ok := expr.Function.(*ast.MemberAccessExpression); ok && memberAccess.Member != nil {
		return memberAccess.Member.Token.Pos
	}
	return expr.Pos()
}

// analyzeMemberAccessExpression analyzes member access on classes, records, interfaces, and helpers.
func (a *Analyzer) analyzeMemberAccessExpression(expr *ast.MemberAccessExpression) types.Type {
	return a.analyzeMemberAccessWithExpectedType(expr, nil)
}

//nolint:gocyclo // Existing multi-kind member resolver; helper value policy is delegated.
func (a *Analyzer) analyzeMemberAccessWithExpectedType(expr *ast.MemberAccessExpression, expected types.Type) types.Type {
	if name, unit := a.unitReceiver(expr.Object); unit != nil {
		if class := unit.exportedClass(expr.Member.Value); class != nil {
			a.semanticInfo.SetResolvedType(expr.Member, class)
			a.warnDeprecatedClassUsage(class, expr.Member.Pos())
			return types.NewClassOfType(class)
		}
		if identity, found := unit.resolveIdentity(expr.Member.Value, true); found && identity.lookupOnly {
			if meta := types.NewRecordMetaType(identity.Type); meta != nil {
				a.addIdentifierCaseHint(expr.Member, identity.Name)
				a.warnDeprecatedSymbolUsage(identity, expr.Member.Token.Pos)
				return meta
			}
		}
		sym := a.resolveUnitMember(name, unit, expr.Member)
		if result := a.bareRoutineOverload(expr, expr.Member, sym, expected); result != nil {
			return result
		}
		if sym.unitBody != nil {
			a.semanticInfo.SetUnitRoutine(expr.Member, sym.unitBody)
		}
		if sym.EnumElement != nil {
			a.semanticInfo.SetEnumElementBinding(expr, *sym.EnumElement)
			a.warnDeprecatedSymbolUsage(sym, expr.Member.Token.Pos)
		}
		return sym.Type
	}
	if identExpr, ok := expr.Object.(*ast.Identifier); ok && !a.hasLexicalValueReceiver(expr.Object) {
		switch ident.Normalize(identExpr.Value) {
		case "system", "internal":
			if a.stopUnitQualifiedSpecialName(expr.Object, expr.Member) {
				return nil
			}
			if sym, err := a.ResolveQualifiedSymbol(identExpr.Value, expr.Member.Value); err == nil && sym != nil {
				return sym.Type
			}
			a.addCompilerStop(NewUnknownNameError(expr.Member.Token.Pos, identExpr.Value+"."+expr.Member.Value))
			return nil
		case "json":
			// Bare JSON namespace access (JSON.NewObject / JSON.NewArray invoked
			// without parentheses), unless shadowed by a user symbol.
			if a.isJSONNamespace(expr.Object) {
				a.semanticInfo.SetJSONNamespace(expr.Object)
				return jsonNamespaceMemberType(expr.Member.Value)
			}
		case "default":
			if a.isDefaultNamespace(expr.Object) {
				return a.analyzeDefaultNamespaceMember(expr, expected, false)
			}
		}
	}

	objectType := a.analyzeProbedReceiver(expr.Object)
	if helper, ok := objectType.(*types.HelperType); ok {
		if expected != nil && types.IsPointerType(expected) {
			signatures, name := a.explicitHelperSignatures(helper, expr.Member.Value)
			for _, signature := range signatures {
				pointer := types.FunctionPointerFromFunctionType(signature.typ)
				pointer.Name = name
				if a.canAssign(pointer, expected) {
					a.annotateMemberPointerType(expr, pointer)
					a.semanticInfo.SetType(expr.Member, &ast.TypeAnnotation{Token: expr.Member.Token, Name: "__helper_member:" + signature.owner.Name + ":" + strconv.Itoa(signature.index)})
					return pointer
				}
			}
		}
		if result, handled := a.analyzeExplicitHelperCall(helper, expr.Member, nil); handled {
			return result
		}
	}
	if objectType == nil {
		return nil
	}
	// An implicit (parenless) call in the receiver position is invoked before
	// the member is looked up.
	objectType = a.applyImplicitCallType(expr.Object, objectType)
	// The same holds for a parameterless function/method pointer *value*, which
	// applyImplicitCallType deliberately leaves alone: `p.ClassName` reads the
	// member of what `p` returns (func_ptr_symbol_field).
	if implicitType := implicitValueContextType(objectType); implicitType != nil {
		objectType = implicitType
	}
	memberName := ident.Normalize(expr.Member.Value)

	// Resolve type aliases to get the underlying type
	objectTypeResolved := types.GetUnderlyingType(objectType)

	// JSONVariant is dynamically browsable: any member access yields another
	// JSONVariant (v.foo, v.foo.bar, ...). Method calls are handled at the call
	// site (analyzeJSONMethodCall).
	if types.IsJSONVariant(objectTypeResolved) {
		return types.JSON_VARIANT
	}

	// ByteBuffer members are intrinsics; a parameterless member access such as
	// b.Length or b.ToJSON resolves from the intrinsic table.
	if types.IsByteBuffer(objectTypeResolved) {
		return byteBufferMemberType(memberName)
	}

	// Handle record type (static methods or instance fields/methods)
	if recordType, _ := recordReceiverType(objectTypeResolved); recordType != nil {
		return a.analyzeRecordFieldAccessWithExpectedType(expr.Object, expr.Member, expr, expected)
	}

	// Handle interface type method access
	if ifaceType, ok := objectTypeResolved.(*types.InterfaceType); ok {
		allMethods := types.GetAllInterfaceMethods(ifaceType)
		if methodType, hasMethod := allMethods[memberName]; hasMethod {
			a.addIdentifierCaseHint(expr.Member, a.declaredInterfaceMethodName(ifaceType, memberName))
			// Compatible references were handled by the pointer-context reader.
			a.addMemberCallCountError(methodType, 0, expr.Member.Pos())
			return methodType.ReturnType
		}

		// Interface properties resolve to their declared type.
		if propInfo := ifaceType.GetProperty(memberName); propInfo != nil {
			a.checkInterfacePropertyAccess(propInfo, expr.Member, false, false)
			return propInfo.Type
		}

		// Interface helpers can add both instance methods and helper class members.
		if helperMethod := a.hasHelperMethod(objectType, memberName); helperMethod != nil {
			a.addIdentifierCaseHint(expr.Member, a.declaredHelperMethodName(objectType, memberName))
			return a.analyzeBareHelperMethod(expr, objectType, helperMethod, expected)
		}
		if helperProp := a.hasHelperProperty(objectType, memberName); helperProp != nil {
			a.addIdentifierCaseHint(expr.Member, helperProp.Name)
			return helperProp.Type
		}
		if _, helperClassVar := a.hasHelperClassVar(objectType, memberName); helperClassVar != nil {
			return helperClassVar
		}
		if _, helperConst := a.hasHelperClassConst(objectType, memberName); helperConst != nil {
			return helperConst
		}

		a.addCompilerStop(NewAccessibleMemberError(expr.Member.Token.Pos, expr.Member.Value, objectType.String()))
		return nil
	}

	isMetaclass := false
	// Handle metaclass type (class of T) - convert to base ClassType for constructor/class member access
	if metaclassType, ok := objectTypeResolved.(*types.ClassOfType); ok {
		isMetaclass = true
		baseClass := metaclassType.ClassType
		if baseClass != nil {
			objectTypeResolved = baseClass
		}
	}
	// If not a class type, check for helpers (String, Integer, Enum types, etc.)
	classType, ok := objectTypeResolved.(*types.ClassType)
	if !ok {
		if assoc, isAssoc := types.GetUnderlyingType(objectTypeResolved).(*types.AssociativeArrayType); isAssoc {
			if result := a.analyzeAssociativeArrayMemberAccess(expr, assoc); result != nil {
				return result
			}
		}
		if arrayType, isArray := objectTypeResolved.(*types.ArrayType); isArray {
			if result := a.analyzeArrayMemberAccess(expr, arrayType); result != nil {
				return result
			}
		}

		if enumType, isEnum := objectTypeResolved.(*types.EnumType); isEnum {
			if sym := a.enumElements[enumType][ident.Normalize(expr.Member.Value)]; sym != nil {
				a.semanticInfo.SetEnumElementBinding(expr, *sym.EnumElement)
				a.warnDeprecatedSymbolUsage(sym, expr.Member.Token.Pos)
				a.addIdentifierCaseHint(expr.Member, sym.Name)
				return enumType
			}
		}

		// Handle .Value property on enum types
		if _, isEnum := objectTypeResolved.(*types.EnumType); isEnum {
			if memberName == "value" {
				return types.INTEGER
			}
		}

		// A bare type name is not an instance: only class-side helper members are
		// reachable through it (HelpersFail/integer_helper).
		if a.isTypeMetaValueExpression(expr.Object) &&
			a.hasHelperMethod(objectType, memberName) != nil &&
			!a.isHelperClassMethod(objectType, memberName) {
			a.addStructuredError(NewClassMethodOrConstructorExpectedError(expr.Member.Token.Pos))
			return nil
		}

		// Check helpers (prefer properties before methods for property-style access)
		helperProp := a.hasHelperProperty(objectType, memberName)
		if helperProp != nil {
			a.addIdentifierCaseHint(expr.Member, helperProp.Name)
			if enumType, isEnum := objectTypeResolved.(*types.EnumType); isEnum {
				a.maybeAddUnnamedEnumElementHint(expr.Object, expr.Member.Token.Pos, enumType, memberName)
			}
			return helperProp.Type
		}

		helperMethod := a.hasHelperMethod(objectType, memberName)
		if helperMethod != nil {
			a.addIdentifierCaseHint(expr.Member, a.declaredHelperMethodName(objectType, memberName))
			// Record the receiver's static type so runtime helper dispatch
			// honors alias-specific (strict) helpers over the underlying
			// type's helpers.
			if a.semanticInfo != nil && expr.Member != nil {
				a.semanticInfo.SetHelperReceiver(expr.Member, objectType)
			}
			return a.analyzeBareHelperMethod(expr, objectType, helperMethod, expected)
		}

		_, helperClassVar := a.hasHelperClassVar(objectType, memberName)
		if helperClassVar != nil {
			return helperClassVar
		}

		if _, helperConst := a.hasHelperClassConst(objectType, memberName); helperConst != nil {
			return helperConst
		}

		if enumType, isEnum := objectTypeResolved.(*types.EnumType); isEnum {
			pos := expr.Member.Token.Pos
			if a.enumTypeReceiver(expr.Object) != nil {
				// ReadEnumerationSymbolName recovers with a typed zero so a
				// missing element does not hide later diagnostics.
				a.addStructuredError(NewUnknownNameError(pos, enumType.Name+"."+expr.Member.Value))
				return enumType
			}
			a.addCompilerStop(NewAccessibleMemberError(pos, expr.Member.Value, objectType.String()))
			return nil
		}

		if _, isSet := objectTypeResolved.(*types.SetType); isSet {
			// A set's Include and Exclude are calls, not readable members:
			// upstream reads the name and stops at the missing argument list
			// (SetOfFail/bracket_left_missing).
			if ident.Equal(memberName, "include") || ident.Equal(memberName, "exclude") {
				pos := expr.End()
				a.addError("Syntax Error: \"(\" expected [line: %d, column: %d]", pos.Line, pos.Column)
				return types.VOID
			}
			a.addCompilerStop(NewAccessibleMemberError(expr.Member.Token.Pos, expr.Member.Value,
				a.setTypeDiagnosticName(objectType)))
			return nil
		}

		if objectTypeResolved == types.VARIANT && (a.filterScript || a.jsExternalVariantRead(expr.Object)) {
			return types.VARIANT
		}
		a.addCompilerStop(NewAccessibleMemberError(expr.Member.Token.Pos, expr.Member.Value, objectType.String()))
		return nil
	}

	// A forward declaration has no inherited TObject members yet.
	if isMetaclass && classType.ForwardPos.IsValid() {
		a.addCompilerStop(NewAccessibleMemberError(expr.Member.Pos(), expr.Member.Value, objectType.String()))
		return nil
	}

	// Helpers can override built-in TObject members and can also provide class
	// members when accessed through a metaclass value (TType.HelperMember).
	helperLookupType := objectType
	if isMetaclass && !a.hasAnyHelperMember(objectType, memberName) {
		// A `class of T` value sees helpers declared for the metaclass type
		// itself (`helper for TClass`) first; otherwise fall back to helpers
		// declared for the class it references (TType.HelperClassMember).
		helperLookupType = objectTypeResolved
	}
	if helperMethod := a.hasHelperMethod(helperLookupType, memberName); helperMethod != nil {
		// A helper method reached through a class reference must be a class
		// method, exactly like a class's own methods (HelpersFail/helper_error4).
		if isMetaclass && !a.isHelperClassMethod(helperLookupType, memberName) {
			a.addStructuredError(NewClassMethodOrConstructorExpectedError(expr.Member.Token.Pos))
			return nil
		}
		a.addIdentifierCaseHint(expr.Member, a.declaredHelperMethodName(helperLookupType, memberName))
		// Record the receiver's static class so runtime helper dispatch binds
		// helpers by the declared type (strict helper semantics).
		if a.semanticInfo != nil && expr.Member != nil {
			a.semanticInfo.SetHelperReceiver(expr.Member, helperLookupType)
		}
		return a.analyzeBareHelperMethod(expr, helperLookupType, helperMethod, expected)
	}
	if prop, helper := a.classPropertyMember(helperLookupType, memberName); helper != nil {
		if !prop.IsIndexed && helper.Decl != nil {
			return a.resolvePropertyRead(propertyRequest{root: expr, read: expr, class: classType, prop: prop, helper: helper, metaclass: isMetaclass, mode: ast.PropertyReadExplicit})
		}
		return prop.Type
	}
	if _, helperClassVar := a.hasHelperClassVar(helperLookupType, memberName); helperClassVar != nil {
		return helperClassVar
	}
	if _, helperConst := a.hasHelperClassConst(helperLookupType, memberName); helperConst != nil {
		return helperConst
	}

	// Handle built-in properties on all objects (inherited from TObject).
	// A user-declared method with the same name hides the builtin; when every
	// user overload needs at least one argument, the parameterless access
	// still resolves to the builtin (see fixture classname_hide_with_default:
	// the user's defaulted overload wins).
	if memberName == "classname" {
		userOverloads := a.getMethodOverloadsInHierarchy(memberName, classType)
		for _, overload := range userOverloads {
			// TObject's own ClassName is synthesized; only a user declaration
			// can hide the builtin.
			if overload.IsSynthesized || (isMetaclass && !overload.IsClassMethod) {
				continue
			}
			if requiredParamCount(overload.Signature) == 0 {
				a.bindMemberOverload(expr, classType, overload, len(userOverloads))
				if declared := a.declaredMethodName(classType, memberName); declared != "" && expr.Member.Value != declared {
					a.addIdentifierCaseHint(expr.Member, declared)
				}
				return overload.Signature.ReturnType
			}
		}
		declared := a.declaredMethodName(classType, memberName)
		if declared == "" {
			declared = "ClassName"
		}
		a.addIdentifierCaseHint(expr.Member, declared)
		return types.STRING
	}
	if memberName == "classtype" {
		return types.NewClassOfType(classType)
	}
	if memberName == "classparent" {
		// ClassParent yields a metaclass reference to the parent class. Statically we
		// only know the receiver's declared class, so type the result as a metaclass of
		// that parent (or the class itself for a root class), which stays assignable to
		// a `class of` variable used to walk the hierarchy at runtime.
		if classType.Parent != nil {
			return types.NewClassOfType(classType.Parent)
		}
		return types.NewClassOfType(classType)
	}

	// Look up field (including inherited fields)
	fieldType, found := classType.GetField(memberName)
	if found {
		if isMetaclass {
			a.addStructuredError(NewClassMethodOrConstructorExpectedError(expr.Member.Token.Pos))
			return nil
		}
		fieldOwner := a.getFieldOwner(classType, memberName)
		if fieldOwner != nil {
			visibility, hasVisibility := fieldOwner.FieldVisibility[memberName]
			if hasVisibility && !a.checkVisibility(fieldOwner, visibility, memberName, "field") {
				a.addStructuredError(NewVisibilityScopeError(expr.Member.Token.Pos, expr.Member.Value))
				return nil
			}
			a.recordClassFieldUsage(fieldOwner, memberName)
		}
		return fieldType
	}

	// Look up class variable (including inherited class vars)
	classVarType, foundClassVar := classType.GetClassVar(memberName)
	if foundClassVar {
		classVarOwner := a.getClassVarOwner(classType, memberName)
		if classVarOwner != nil {
			visibility, hasVisibility := classVarOwner.ClassVarVisibility[memberName]
			if hasVisibility && !a.checkVisibility(classVarOwner, visibility, memberName, "class variable") {
				if isMetaclass {
					a.addStructuredError(NewAccessibleMemberError(expr.Member.Pos(), expr.Member.Value, "class of "+classType.Name))
				} else {
					a.addStructuredError(NewVisibilityScopeError(expr.Member.Token.Pos, expr.Member.Value))
				}
				return nil
			}
		}
		return classVarType
	}

	// Look up property (including inherited properties)
	if propInfo := a.visibleClassProperty(classType, memberName); propInfo != nil {
		if propInfo.IsIndexed && !a.inIndexBase {
			return a.resolvePropertyRead(propertyRequest{
				root: expr, read: expr, class: classType, prop: propInfo, mode: ast.PropertyReadExplicit,
				metaclass: isMetaclass, afterName: expr.Member.NextTokenPos,
			})
		}
		if !a.checkPropertyVisibility(classType, propInfo, expr.Member) && types.IsPointerType(propInfo.Type) {
			return nil
		}
		a.addIdentifierCaseHint(expr.Member, propInfo.Name)
		a.warnDeprecatedPropertyUsage(propInfo, expr.Member.Token.Pos)
		if a.rejectUnusedProperty(expr, propInfo, expr.Member.Token.Pos) {
			return propInfo.Type
		}
		if propInfo.ReadKind == types.PropAccessNone {
			if pos, ok := writeContinuation(statementTarget(a.currentStatement), expr); ok && !propInfo.IsIndexed {
				// A failed reader declaration is distinct from a write-only property.
				if propInfo.WriteKind == types.PropAccessNone {
					return nil
				}
				a.addPunctuationStop(pos, "Constant expression expected")
			}
			a.addStructuredError(NewWriteOnlyPropertyError(expr.Member.Token.Pos, expr.Member.Value))
			return nil
		}
		if isMetaclass && !propInfo.ClassReader {
			switch propInfo.ReadKind {
			case types.PropAccessField:
				// ReadPropertyWriteExpr has reached the next dot or bracket
				// when it reads a receiver. ReadPropertyReadExpr uses the name.
				// Both retain the field type so the assignment can continue.
				pos := expr.Member.Token.Pos
				if continuation, ok := writeContinuation(statementTarget(a.currentStatement), expr); ok {
					pos = continuation
				}
				a.addStructuredError(NewObjectReferenceNeededError(pos))
				return propInfo.Type
			case types.PropAccessExpression, types.PropAccessBuiltin:
				a.addStructuredError(NewObjectReferenceNeededError(expr.Member.Token.Pos))
				return nil
			case types.PropAccessMethod:
				if propInfo.ReadSpec != "" && (classType.ClassMethodFlags == nil || !classType.ClassMethodFlags[ident.Normalize(propInfo.ReadSpec)]) {
					a.addStructuredError(NewPropertyReadShouldBeStaticMethodError(expr.Member.Token.Pos))
					a.addStructuredError(NewClassMethodOrConstructorExpectedError(expr.Member.Token.Pos))
					return nil
				}
				a.addStructuredError(NewClassMethodOrConstructorExpectedError(expr.Member.Token.Pos))
				return nil
			}
			a.addStructuredError(NewObjectReferenceNeededError(expr.Member.Token.Pos))
			return nil
		}
		a.bindScalarProperty(expr, classType, propInfo, nil)
		return propInfo.Type
	}

	// Look up constructor (constructors are stored separately)
	var constructorOverloads []*types.MethodInfo
	if classType.HasConstructor(memberName) {
		for _, method := range a.getMethodOverloadsInHierarchy(memberName, classType) {
			if method.IsConstructor {
				constructorOverloads = append(constructorOverloads, method)
			}
		}
	}
	if len(constructorOverloads) == 0 {
		if ctorType, found := classType.GetConstructor(memberName); found {
			constructorOverloads = []*types.MethodInfo{{Signature: ctorType}}
		}
	}
	if len(constructorOverloads) > 0 {
		declaredCtor := a.declaredMethodName(classType, memberName)
		if declaredCtor == "" && memberName == "create" {
			declaredCtor = "Create" // built-in TObject constructor
		}
		if declaredCtor != "" && expr.Member.Value != declaredCtor {
			a.addIdentifierCaseHint(expr.Member, declaredCtor)
		}
		// Omitted parentheses also invoke constructors with all arguments defaulted.
		acceptsNoArguments := false
		for _, ctor := range constructorOverloads {
			if requiredParamCount(ctor.Signature) == 0 {
				a.bindMemberOverload(expr, classType, ctor, len(constructorOverloads))
				acceptsNoArguments = true
				break
			}
		}
		if acceptsNoArguments {
			if !isMetaclass {
				a.warnConstructorOnInstance(expr.Member.Pos())
			}
			a.recordClassMethodUsage(classType, memberName)
			if classType.IsStatic {
				a.rejectStaticConstructor(classType, memberName, expr.Member.Pos())
				return classType
			}
			a.checkConstructorReceiver(classType, expr.Object, expr.Member.Token.Pos)
			return classType
		}
		// A bare read still calls the constructor. An unmarked constructor
		// hiding an inherited default must reject the missing arguments here.
		if !types.IsPointerType(expected) {
			if len(constructorOverloads) == 1 && !constructorOverloads[0].HasOverloadDirective {
				a.addMoreArgumentsExpected(expr.Member.Pos())
			} else {
				a.addStructuredError(NewNoOverloadMatchError(expr.Member.Pos(), declaredCtor))
			}
			return classType
		}
		if len(constructorOverloads) == 1 {
			return methodPointerFromFunctionType(constructorOverloads[0].Signature)
		}
		return types.NewMethodPointerType([]types.Type{}, classType)
	}

	// A browser constructor can be invoked with new, but a named .Create
	// member is visible on an external only if it was explicitly declared.
	if isMetaclass && ident.Equal(memberName, "create") && (!a.filterScript || !classType.IsExternal) {
		a.checkConstructorReceiver(classType, expr.Object, expr.Member.Token.Pos)
		return classType
	}

	// A rejected static-class variable remains in scope for recovery, but
	// cannot expose inherited instance methods such as TObject.Destroy.
	methodType, found := classType.GetMethod(memberName)
	if found && (!classType.IsStatic || isMetaclass || a.isClassMethodInHierarchy(classType, memberName)) {
		a.addIdentifierCaseHint(expr.Member, a.declaredMethodName(classType, memberName))
		a.warnDeprecatedMethodUsage(classType, memberName, expr.Member.Token.Pos)
		// A method accessed through a metaclass value must be a class method. Resolve the
		// class-method flag across the hierarchy so inherited class methods (absent from
		// this class's own ClassMethodFlags map) are accepted.
		if isMetaclass && !a.isClassMethodInHierarchy(classType, memberName) {
			a.addStructuredError(NewClassMethodOrConstructorExpectedError(expr.Member.Token.Pos))
			return nil
		}
		if memberName == "free" && expr.Member.Value != "Free" {
			a.addIdentifierCaseHint(expr.Member, "Free")
		}
		methodOwner := a.getMethodOwner(classType, memberName)
		if methodOwner != nil {
			visibility, hasVisibility := methodOwner.MethodVisibility[ident.Normalize(memberName)]
			if hasVisibility && !a.checkVisibility(methodOwner, visibility, memberName, "method") {
				a.addStructuredError(NewVisibilityScopeError(expr.Member.Token.Pos, expr.Member.Value))
				return nil
			}
			a.recordClassMethodUsage(methodOwner, memberName)
		}
		// Preserve the selected member kind independently of its result.
		// A nearer method can hide a property of the same name.
		a.semanticInfo.SetMethodMember(expr.Member)
		if method := a.bareClassOverload(expr.Member, classType, expected, isMetaclass); method != nil {
			if isMetaclass {
				a.checkAbstractClassCall(expr.Object, expr.Member, method)
			}
			return method.Signature.ReturnType
		}
		// Parameterless methods are auto-invoked when accessed without parentheses
		if len(methodType.Parameters) == 0 {
			if isMetaclass && methodOwner != nil {
				if methods := methodOwner.GetMethodOverloads(memberName); len(methods) > 0 {
					a.checkAbstractClassCall(expr.Object, expr.Member, methods[0])
				}
			}
			if methodType.ReturnType == nil {
				return types.VOID
			}
			return methodType.ReturnType
		}
		// Methods with parameters return method pointer for deferred invocation
		return methodPointerFromFunctionType(methodType)
	}

	// Check helpers for methods
	helperMethod := a.hasHelperMethod(objectType, memberName)
	if helperMethod != nil {
		a.addIdentifierCaseHint(expr.Member, a.declaredHelperMethodName(objectType, memberName))
		return a.analyzeBareHelperMethod(expr, objectType, helperMethod, expected)
	}

	// Check helpers for properties
	helperProp := a.hasHelperProperty(objectType, memberName)
	if helperProp != nil {
		if enumType, isEnum := objectTypeResolved.(*types.EnumType); isEnum {
			a.maybeAddUnnamedEnumElementHint(expr.Object, expr.Member.Token.Pos, enumType, memberName)
		}
		return helperProp.Type
	}

	// Check for class constants (including inherited constants)
	if constType := a.findClassConstantWithVisibility(classType, memberName); constType != nil {
		return constType
	}

	a.addCompilerStop(NewAccessibleMemberError(expr.Member.Token.Pos, expr.Member.Value, objectType.String()))
	return nil
}

// analyzeMethodReferenceInPointerContext resolves a member access `obj.Method`
// (or `TClass.ClassMethod`) as a bound method pointer when the surrounding
// context expects a function/method pointer. Unlike the default member-access
// path it does NOT auto-invoke a parameterless method — it yields a method
// pointer for deferred invocation (p := a.StaticProc; e := b.Event). It returns
// (nil, false) when the object is not a class or interface, the member is not a method, or
// the reference is invalid (an instance method reached through a metaclass, or a
// member that is not visible from the current scope); the caller then falls back
// to normal member analysis, which reports the appropriate diagnostic (and lets
// fields/properties of pointer type return their declared type). The result
// procedure/function distinction is normalised so a procedure method is a
// procedure pointer, not a function-returning-void.
func (a *Analyzer) analyzeMethodReferenceInPointerContext(expr *ast.MemberAccessExpression, expected types.Type) (types.Type, bool) {
	if pointer := a.unitOverloadReference(expr, expected); pointer != nil {
		return pointer, true
	}
	objectType := a.analyzeExpression(expr.Object)
	if objectType == nil {
		return nil, false
	}
	if iface, ok := types.GetUnderlyingType(objectType).(*types.InterfaceType); ok {
		return a.analyzeInterfaceMethodReference(expr, iface)
	}
	// Helper members retain the ordinary member reader's precedence over
	// class methods and TObject intrinsics in reference contexts too.
	lookupType := objectType
	if meta, ok := types.GetUnderlyingType(objectType).(*types.ClassOfType); ok && !a.hasAnyHelperMember(objectType, expr.Member.Value) {
		lookupType = meta.ClassType
	}
	if signature := a.hasHelperMethod(lookupType, expr.Member.Value); signature != nil {
		if _, declaration := a.helperSignatureDeclaration(lookupType, expr.Member.Value, signature); declaration != nil {
			return nil, false
		}
	}
	isMetaclass := false
	if metaclass, ok := objectType.(*types.ClassOfType); ok && metaclass.ClassType != nil {
		objectType = metaclass.ClassType
		isMetaclass = true
	}
	classType, ok := objectType.(*types.ClassType)
	if !ok {
		return nil, false
	}
	memberName := ident.Normalize(expr.Member.Value)
	methodType, found := classType.GetMethod(memberName)

	// TObject's intrinsic class members (ClassName, ClassType) are not ordinary
	// class methods, yet they may be captured as parameterless pointers. Handle
	// them before the class-method rule rejects the metaclass receiver.
	if !found || !a.isClassMethodInHierarchy(classType, memberName) {
		if ptrType, ok := a.intrinsicMemberPointerType(classType, memberName, expected); ok {
			a.annotateMemberPointerType(expr, ptrType)
			return ptrType, true
		}
	}

	if !found {
		return nil, false
	}

	// A method reached through a metaclass value must be a class method; an
	// instance method is not a valid class-side pointer (TClass.InstanceMethod).
	// Fall back so the normal path emits the "class method expected" diagnostic.
	if isMetaclass && !a.isClassMethodInHierarchy(classType, memberName) {
		return nil, false
	}

	// Respect member visibility: a private/protected method cannot be captured as
	// a pointer from outside its declaring scope. Fall back so the normal path
	// emits the visibility diagnostic.
	if methodOwner := a.getMethodOwner(classType, memberName); methodOwner != nil {
		if visibility, hasVisibility := methodOwner.MethodVisibility[memberName]; hasVisibility &&
			!a.checkVisibility(methodOwner, visibility, memberName, "method") {
			return nil, false
		}
	}

	classMethod := a.isClassMethodInHierarchy(classType, memberName)
	if selected := a.methodReferenceOverload(expr.Member, classType, expected, isMetaclass); selected != nil {
		methodType, classMethod = selected.Signature, selected.IsClassMethod
	}
	ptrType := methodPointerFromFunctionType(methodType)
	if name := a.declaredMethodName(classType, memberName); name != "" {
		ptrType.Name = name
	}
	ptrType.IsClassMethod = classMethod
	a.semanticInfo.SetMethodMember(expr.Member)
	a.annotateMemberPointerType(expr, ptrType)
	return ptrType, true
}

func (a *Analyzer) analyzeInterfaceMethodReference(expr *ast.MemberAccessExpression, iface *types.InterfaceType) (types.Type, bool) {
	method := types.GetAllInterfaceMethods(iface)[ident.Normalize(expr.Member.Value)]
	if method == nil {
		return nil, false
	}
	a.addIdentifierCaseHint(expr.Member, a.declaredInterfaceMethodName(iface, expr.Member.Value))
	pointer := methodPointerFromFunctionType(method)
	if name := a.declaredInterfaceMethodName(iface, expr.Member.Value); name != "" {
		pointer.Name = name
	}
	a.annotateMemberPointerType(expr, pointer)
	return pointer, true
}

// annotateMemberPointerType records that a member access denotes a pointer
// rather than an auto-invoked call. The evaluator reads this annotation
// (memberWantsMethodPointer) to decide between binding and invoking.
func (a *Analyzer) annotateMemberPointerType(expr *ast.MemberAccessExpression, ptrType types.Type) {
	if a.semanticInfo == nil || ptrType == nil {
		return
	}
	a.semanticInfo.SetType(expr, &ast.TypeAnnotation{Token: expr.Token, Name: ptrType.String()})
	a.semanticInfo.SetResolvedType(expr, ptrType)
	a.semanticInfo.SetType(expr.Member, &ast.TypeAnnotation{Token: expr.Member.Token, Name: ptrType.String()})
	a.semanticInfo.SetResolvedType(expr.Member, ptrType)
}

// methodPointerFromFunctionType builds a method pointer type from a method
// signature, mapping a VOID (or nil) return type to a procedure pointer.
func methodPointerFromFunctionType(ft *types.FunctionType) *types.MethodPointerType {
	return &types.MethodPointerType{FunctionPointerType: *types.FunctionPointerFromFunctionType(ft), OfObject: true}
}

// analyzeRecordStaticMethodCallFromNew handles record static method calls that use NewExpression syntax.
// This occurs when the parser encounters TRecord.Create(...) which generates a NewExpression.
func (a *Analyzer) analyzeRecordStaticMethodCallFromNew(expr *ast.NewExpression, recordType *types.RecordType) types.Type {
	methodName := "Create"
	lowerMethodName := ident.Normalize(methodName)

	overloads := recordType.GetClassMethodOverloads(lowerMethodName)
	if len(overloads) == 0 {
		a.addError("record type '%s' has no class method '%s' at %s",
			recordType.Name, methodName, expr.Token.Pos.String())
		return nil
	}

	argTypes := make([]types.Type, len(expr.Arguments))
	for i, arg := range expr.Arguments {
		argType := a.analyzeOverloadArgument(arg)
		if argType == nil {
			return nil
		}
		argTypes[i] = argType
	}
	candidates := make([]*Symbol, len(overloads))
	for i, overload := range overloads {
		candidates[i] = &Symbol{
			Type: overload.Signature,
		}
	}

	selected, err := resolveCallOverload(candidates, expr.Arguments, argTypes)
	if err != nil {
		a.addStructuredError(NewNoOverloadMatchError(expr.Token.Pos, methodName))
		return nil
	}

	for i, candidate := range candidates {
		if candidate == selected {
			a.bindMemberOverload(expr, recordType, overloads[i], len(overloads))
			break
		}
	}
	funcType, ok := selected.Type.(*types.FunctionType)
	if !ok {
		a.addError("internal error: expected function type for selected record method, but got %T", selected.Type)
		return nil
	}
	for i, arg := range expr.Arguments {
		if i >= len(funcType.Parameters) {
			break
		}

		paramType := funcType.Parameters[i]
		a.analyzeCallArgument(i, arg, paramType, i < len(funcType.StrictParams) && funcType.StrictParams[i])
	}

	return funcType.ReturnType
}

// getDefaultConstructorName returns the name of the default constructor for a class.
// It checks the class hierarchy for a constructor marked as 'default'.
// Falls back to "Create" if no default constructor is found.
func (a *Analyzer) getDefaultConstructorName(class *types.ClassType) string {
	// Check current class and parents for default constructor
	for current := class; current != nil; current = current.Parent {
		if current.DefaultConstructor != "" {
			return current.DefaultConstructor
		}
		for _, ctor := range current.GetConstructorOverloads("Create") {
			if ctor.DeclaringClass == current {
				return "Create"
			}
		}
	}
	// No default constructor found, use "Create" as fallback
	return "Create"
}

func (a *Analyzer) maybeAddUnnamedEnumElementHint(expr ast.Expression, pos token.Position, enumType *types.EnumType, memberName string) {
	if expr == nil || enumType == nil {
		return
	}
	if memberName != "name" && memberName != "qualifiedname" {
		return
	}

	value, err := a.evaluateConstant(expr)
	if err != nil {
		return
	}

	ordinal, ok := value.(int64)
	if !ok {
		return
	}
	if enumType.GetEnumName(ordinal) != "" {
		return
	}

	a.addHintAt(pos, "Enumeration element is unnamed or out of range [line: %d, column: %d]", pos.Line, pos.Column)
}

// newExpressionNamePos returns the token an argument-count diagnostic on a
// construction expression is anchored at: the explicit constructor name,
// class name, or operand expression for parenthesized `new (Type)(...)` forms.
func newExpressionNamePos(expr *ast.NewExpression) token.Position {
	switch {
	case expr.ConstructorPos.Line > 0:
		return expr.ConstructorPos
	case expr.ClassName != nil:
		return expr.ClassName.Token.Pos
	case expr.Operand != nil:
		return expr.Operand.Pos()
	default:
		return expr.Token.Pos
	}
}

// constructorArityBounds returns the smallest number of arguments any of the
// constructors requires and the largest number any of them accepts.
func constructorArityBounds(constructors []*types.MethodInfo) (int, int) {
	minWanted, maxWanted := -1, 0
	for _, ctor := range constructors {
		if ctor == nil || ctor.Signature == nil {
			continue
		}
		required := requiredParamCount(ctor.Signature)
		if minWanted < 0 || required < minWanted {
			minWanted = required
		}
		if declared := len(ctor.Signature.Parameters); declared > maxWanted {
			maxWanted = declared
		}
	}
	if minWanted < 0 {
		minWanted = 0
	}
	return minWanted, maxWanted
}
