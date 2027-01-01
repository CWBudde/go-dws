package semantic

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/errors"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// ============================================================================
// Class Declaration Analysis
// ============================================================================

// isForwardDeclaration checks if a class declaration is a forward declaration (has no body).
func (a *Analyzer) isForwardDeclaration(decl *ast.ClassDecl) bool {
	return decl.IsForward
}

// A repeated forward updates the eventual completion diagnostic without
// changing the original declaration's identity or spelling.
func (a *Analyzer) trackForwardClass(class *types.ClassType, decl *ast.ClassDecl) {
	if class.ForwardPos.IsValid() {
		a.addStructuredError(NewGenericError(decl.CompletionPos,
			fmt.Sprintf(`There is already a forward declaration of the "%s" class`, class.Name)))
	} else {
		class.IsPartial = decl.IsPartial
		// TClassSymbol.Initialize checks the enclosing class's methods but
		// does not initialize nested types as program-level forwards.
		if decl.EnclosingClass == nil {
			a.forwardTypes = append(a.forwardTypes, class)
		}
	}
	class.ForwardPos = decl.CompletionPos
}

// Keep the original type available after a class name collision.
func (a *Analyzer) rejectClassNameCollision(decl *ast.ClassDecl, name string) bool {
	desc, ok := a.typeRegistry.ResolveDescriptor(name)
	if !ok {
		return false
	}
	if !desc.builtin {
		if _, isClass := desc.Type.(*types.ClassType); isClass {
			return false
		}
		// ReadClassDecl recovers with an anonymous class. A forward
		// still needs its own completion check at the semicolon.
		a.addStructuredError(NewGenericError(decl.Token.Pos, fmt.Sprintf(`Name "%s" already exists`, desc.Name)))
		if decl.IsForward {
			a.trackForwardClass(&types.ClassType{IsForward: true}, decl)
		}
		return true
	}

	// Track rejected system type forwards separately so a later
	// declaration can still complete them.
	a.addStructuredError(NewGenericError(decl.Name.Pos(), fmt.Sprintf(`Name "%s" is reserved`, name)))
	for _, typ := range a.forwardTypes {
		if class, ok := typ.(*types.ClassType); ok && ident.Equal(class.Name, name) {
			if decl.IsForward {
				a.trackForwardClass(class, decl)
			} else {
				class.ForwardPos = token.Position{}
			}
			return true
		}
	}
	if decl.IsForward {
		a.trackForwardClass(&types.ClassType{Name: name, IsForward: true}, decl)
	}
	return true
}

// handleExistingClass handles conflicts when a class is redeclared.
// It returns flags indicating if it's resolving a forward declaration, merging a partial class, or if analysis should stop.
func (a *Analyzer) handleExistingClass(
	existingClass *types.ClassType,
	decl *ast.ClassDecl,
	className string,
	isForwardDecl bool,
) (bool, bool, bool) {
	if existingClass == nil {
		return false, false, false
	}

	resolvingForwardDecl := false
	mergingPartialClass := false
	partialPos := decl.PartialHintPos
	if !partialPos.IsValid() {
		partialPos = decl.Token.Pos
	}

	// Handle different redeclaration scenarios.
	switch {
	case existingClass.IsPartial && (decl.IsPartial || !isForwardDecl):
		if decl.IsPartial {
			a.checkPartialClassModifiers(existingClass, decl)
		} else {
			a.addHintAt(partialPos, `Previous declaration of class was "partial" [line: %d, column: %d]`,
				partialPos.Line, partialPos.Column)
		}
		mergingPartialClass = true
		a.validatePartialClassParent(existingClass, decl)
	case !existingClass.IsPartial && decl.IsPartial:
		a.addError("%s", errors.FormatTypeAlreadyDefined(className, "Class", decl.Token.Pos.Line, decl.Token.Pos.Column))
		if !isForwardDecl {
			a.addStructuredError(NewGenericError(partialPos, `Previous declaration of class was not "partial"`))
		}
		return false, false, true
	case existingClass.IsForward && !isForwardDecl:
		if !a.validateForwardDeclParent(existingClass, decl, className) {
			return false, false, true
		}
		resolvingForwardDecl = true
	case existingClass.IsForward && isForwardDecl:
		a.trackForwardClass(existingClass, decl)
		return false, false, true
	default:
		a.addStructuredError(NewGenericError(partialPos, fmt.Sprintf(`Class "%s" already defined`, existingClass.Name)))
		return false, false, true
	}

	return resolvingForwardDecl, mergingPartialClass, false
}

// Keep the original parent for recovery and continue checking the members.
func (a *Analyzer) validatePartialClassParent(existing *types.ClassType, decl *ast.ClassDecl) {
	if decl.Parent == nil || existing.Parent == nil {
		return
	}
	name := decl.Parent.Value
	if ident.Equal(name, existing.Name) {
		a.addStructuredError(NewInheritanceError(decl.Parent.Pos(),
			fmt.Sprintf(`Class "%s" isn't defined completely`, existing.Name)))
		name = "TObject"
	}
	if !ident.Equal(name, existing.Parent.Name) {
		a.addStructuredError(NewInheritanceError(decl.AncestryEndPos,
			"Class ancestor does not match with previous declaration"))
	}
}

// declaredParent follows ReadClass: an unknown ancestor is an ordinary
// error. Keep TObject's members visible while checking the rest of the class.
func (a *Analyzer) declaredParent(name *ast.Identifier) *types.ClassType {
	if class := a.ancestorClass(name); class != nil {
		return class
	}
	return a.declaredClass(name.Value, name.Pos())
}

// boundAncestor returns the type that a unit template's declaration gave to an
// ancestor name. Its specialization can meet another type of the same name.
func (a *Analyzer) boundAncestor(name *ast.Identifier) types.Type {
	if a.semanticInfo == nil {
		return nil
	}
	return types.GetUnderlyingType(a.semanticInfo.GetResolvedType(name))
}

func (a *Analyzer) ancestorClass(name *ast.Identifier) *types.ClassType {
	if class, ok := a.boundAncestor(name).(*types.ClassType); ok {
		return class
	}
	return a.getClassType(name.Value)
}

// declaredClass follows ReadClassName for both ancestors and metaclass targets.
// Keep TObject visible after diagnosing an invalid class reference.
func (a *Analyzer) declaredClass(name string, pos token.Position) *types.ClassType {
	if class := a.getClassType(name); class != nil {
		return class
	}
	if typ, err := a.resolveType(name); err == nil && typ != nil {
		a.addStructuredError(NewInheritanceError(pos, fmt.Sprintf(`"%s" is not a class`, semanticTypeNameForDiagnostic(types.GetUnderlyingType(typ)))))
	} else {
		a.addStructuredError(NewUnknownNameError(pos, name))
	}
	return a.getClassType("TObject")
}

// validateForwardDeclParent ensures a forward declaration and its implementation have matching parents.
func (a *Analyzer) validateForwardDeclParent(
	existingClass *types.ClassType,
	decl *ast.ClassDecl,
	className string,
) bool {
	// A forward without a parent leaves resolution to initializeClassType.
	if existingClass.Parent == nil {
		return true
	}
	if decl.Parent == nil {
		a.addError("class '%s' forward declared with parent '%s', but implementation has no parent at %s",
			className, existingClass.Parent.Name, decl.Token.Pos.String())
		return false
	}
	fullImplParent := a.declaredParent(decl.Parent)
	if fullImplParent == nil {
		return false
	}
	if existingClass.Parent != fullImplParent {
		a.addError("class '%s' forward declared with parent '%s', but implementation specifies different parent '%s' at %s",
			className, existingClass.Parent.Name, fullImplParent.Name, decl.Token.Pos.String())
		return false
	}
	return true
}

// createForwardDeclaration creates a minimal class type for a forward declaration.
func (a *Analyzer) createForwardDeclaration(decl *ast.ClassDecl, className string) {
	var parentClass *types.ClassType
	if decl.Parent != nil {
		parentClass = a.declaredParent(decl.Parent)
		if parentClass == nil {
			return
		}
		a.warnDeprecatedClassUsage(parentClass, decl.Parent.Token.Pos)
	}

	classType := types.NewClassType(className, parentClass)
	classType.IsForward = true
	a.trackForwardClass(classType, decl)
	classType.IsAbstract = decl.IsAbstract
	classType.IsSealed = decl.IsSealed
	classType.IsExternal = decl.IsExternal
	classType.ExternalName = decl.ExternalName
	classType.IsDeprecated = decl.IsDeprecated
	classType.DeprecatedMessage = decl.DeprecatedMessage

	a.registerTypeWithPos(className, classType, decl.Token.Pos)
}

func (a *Analyzer) completePredeclaredForwardDeclaration(decl *ast.ClassDecl, classType *types.ClassType) bool {
	if classType == nil {
		return false
	}

	if decl.Parent != nil {
		parentClass := a.declaredParent(decl.Parent)
		if parentClass == nil {
			return false
		}
		a.warnDeprecatedClassUsage(parentClass, decl.Parent.Token.Pos)
		classType.Parent = parentClass
	}

	classType.IsForward = true
	a.trackForwardClass(classType, decl)
	classType.IsAbstract = decl.IsAbstract
	classType.IsSealed = decl.IsSealed
	classType.IsExternal = decl.IsExternal
	classType.ExternalName = decl.ExternalName
	classType.IsDeprecated = decl.IsDeprecated
	classType.DeprecatedMessage = decl.DeprecatedMessage
	return true
}

// initializeClassType initializes or reuses a class type, resolving its parent.
// Returns the class type and its parent. Returns nil classType on error.
func (a *Analyzer) initializeClassType(
	existingClass *types.ClassType,
	decl *ast.ClassDecl,
	className string,
	resolvingForwardDecl bool,
	mergingPartialClass bool,
) (*types.ClassType, *types.ClassType) {
	var parentClass *types.ClassType
	var classType *types.ClassType

	if resolvingForwardDecl || mergingPartialClass {
		// Reuse existing class type.
		classType = existingClass
		parentClass = classType.Parent

		// Inheriting from a deprecated class is a use of it. The warning belongs
		// here rather than in resolveParentClass: two-phase construction links
		// the parent while predeclaring the shell, so a top-level class always
		// arrives with classType.Parent already set and never reaches that path.
		if decl.Parent != nil {
			a.warnDeprecatedClassUsage(a.ancestorClass(decl.Parent), decl.Parent.Token.Pos)
		}

		// Update parent if specified in a partial declaration.
		if decl.Parent != nil && parentClass == nil {
			parentClass = a.declaredParent(decl.Parent)
			if parentClass == nil {
				return nil, nil
			}
			classType.Parent = parentClass
		}
		if decl.Parent == nil && parentClass == nil && len(decl.Interfaces) > 0 {
			parentIdent := decl.Interfaces[0]
			if candidateParent := a.ancestorClass(parentIdent); candidateParent != nil {
				decl.Parent = parentIdent
				decl.Interfaces = decl.Interfaces[1:]
				parentClass = candidateParent
				classType.Parent = candidateParent
			}
		}

		// Handle implicit TObject parent.
		if parentClass == nil && !ident.Equal(className, "TObject") && !decl.IsExternal && !classType.IsExternal {
			parentClass = a.getClassType("TObject")
			if parentClass == nil {
				a.addError("implicit parent class 'TObject' not found at %s", decl.Token.Pos.String())
				return nil, nil
			}
			classType.Parent = parentClass
		}
	} else {
		// Create a new class.
		parentClass = a.resolveParentClass(decl, className)
		if parentClass == nil && decl.Parent != nil {
			return nil, nil
		}
		classType = types.NewClassType(className, parentClass)
	}

	if decl.Parent != nil && parentClass != nil {
		a.semanticInfo.SetResolvedType(decl.Parent, parentClass)
	}
	return classType, parentClass
}

// resolveParentClass finds the parent class for a new class declaration.
// Returns nil if no parent, which is valid for TObject or external classes.
func (a *Analyzer) resolveParentClass(decl *ast.ClassDecl, className string) *types.ClassType {
	if decl.Parent != nil {
		parentClass := a.declaredParent(decl.Parent)
		if parentClass == nil {
			return nil
		}
		a.warnDeprecatedClassUsage(parentClass, decl.Parent.Token.Pos)
		return parentClass
	}

	if len(decl.Interfaces) > 0 {
		parentIdent := decl.Interfaces[0]
		if parentClass := a.ancestorClass(parentIdent); parentClass != nil {
			decl.Parent = parentIdent
			decl.Interfaces = decl.Interfaces[1:]
			a.warnDeprecatedClassUsage(parentClass, parentIdent.Token.Pos)
			return parentClass
		}
	}

	// Implicitly inherit from TObject if no explicit parent.
	if !ident.Equal(className, "TObject") && !decl.IsExternal {
		parentClass := a.getClassType("TObject")
		if parentClass == nil {
			a.addError("implicit parent class 'TObject' not found at %s", decl.Token.Pos.String())
			return nil
		}
		return parentClass
	}

	return nil
}

// setupNestedTypes builds a map of nested type aliases and analyzes nested declarations.
func (a *Analyzer) setupNestedTypes(decl *ast.ClassDecl, className string, conflicts map[*ast.Identifier]bool) {
	nestedAliases := make(map[string]string)
	a.nestedTypeAliases[ident.Normalize(className)] = nestedAliases

	// Make all valid sibling names available before analyzing any body.
	for _, nested := range decl.NestedTypes {
		if !conflicts[nestedTypeMember(nested).id] {
			a.collectNestedAliases(nestedAliases, nested, className)
		}
	}
	for _, nested := range decl.NestedTypes {
		if !conflicts[nestedTypeMember(nested).id] {
			a.analyzeStatement(nested)
		}
	}

	a.currentNestedTypes = nestedAliases
}

// updateClassFlags merges class modifiers across declarations.
func (a *Analyzer) updateClassFlags(classType *types.ClassType, decl *ast.ClassDecl) {
	classType.IsForward = false
	classType.ForwardPos = token.Position{}

	if decl.IsPartial {
		classType.IsPartial = true
	}

	classType.IsAbstract = decl.IsAbstract || classType.IsAbstract
	classType.IsSealed = decl.IsSealed || classType.IsSealed
	classType.IsExternal = decl.IsExternal || classType.IsExternal
	classType.IsStatic = decl.IsStaticClass || classType.IsStatic || (classType.Parent != nil && classType.Parent.IsStatic)
	if decl.ExternalName != "" {
		classType.ExternalName = decl.ExternalName
	}
}

// hasExternalRoot follows ExternalRoot after inheritance cycles have been rejected.
func hasExternalRoot(class *types.ClassType) bool {
	for ; class != nil; class = class.Parent {
		if class.IsExternal {
			return true
		}
	}
	return false
}

// A script subclass of an external class loses overload support and
// passes that restriction down to all descendants (TClassSymbol.InheritFrom).
func allowsMethodOverloads(class *types.ClassType) bool {
	for class != nil && class.IsExternal {
		class = class.Parent
	}
	return !hasExternalRoot(class)
}

// validateClassInheritance checks for valid inheritance rules (e.g., external, circular).
func (a *Analyzer) validateClassInheritance(
	classType *types.ClassType,
	parentClass *types.ClassType,
	decl *ast.ClassDecl,
) bool {
	if classType.IsStatic && parentClass != nil && !parentClass.IsStatic && !ident.Equal(parentClass.Name, "TObject") {
		pos := decl.Token.Pos
		if decl.Parent != nil {
			pos = decl.Parent.Token.Pos
			pos.Column += len(decl.Parent.Value)
		}
		a.addStructuredError(NewStaticClassInheritanceError(pos, parentClass.Name))
		return false
	}

	// Reject the edge that closes the cycle. Keeping it would report the
	// same cycle on every descendant and leave parent walks unsafe.
	if parentClass != nil && a.hasCircularInheritance(classType) {
		classType.Parent = nil
		pos := decl.Token.Pos
		if decl.Parent != nil {
			pos = decl.Parent.Pos()
		}
		a.addStructuredError(NewInheritanceError(pos, fmt.Sprintf(`Class "%s" isn't defined completely`, parentClass.Name)))
		return false
	}

	if classType.IsExternal && parentClass != nil && !hasExternalRoot(parentClass) {
		pos := decl.AncestryEndPos
		if !pos.IsValid() {
			pos = decl.PartialHintPos
		}
		a.addStructuredError(NewInheritanceError(pos, "External classes must inherit from an external class or Object"))
	}

	// Keep support for parents completed later in this program. If no
	// declaration remains, diagnose the use as well as the missing body.
	if decl.Parent != nil && parentClass != nil && parentClass.ForwardPos.IsValid() &&
		a.pendingClassMemberDecls[ident.Normalize(parentClass.Name)] == 0 {
		a.addStructuredError(NewInheritanceError(decl.Parent.Pos(),
			fmt.Sprintf(`Class "%s" isn't defined completely`, parentClass.Name)))
	}

	// A sealed ancestor is an ordinary error. Keep checking the class body.
	if decl.Parent != nil && parentClass != nil && parentClass.IsSealed {
		a.addStructuredError(NewInheritanceError(decl.Parent.Pos(),
			fmt.Sprintf(`Class "%s" is sealed, inheriting is not allowed`, parentClass.Name)))
	}

	return true
}

// classFullName returns the fully qualified name of a class, including its enclosing class.
func classFullName(decl *ast.ClassDecl) string {
	if decl == nil || decl.Name == nil {
		return ""
	}
	if decl.EnclosingClass != nil && decl.EnclosingClass.Value != "" {
		return decl.EnclosingClass.Value + "." + decl.Name.Value
	}
	return decl.Name.Value
}

// collectNestedAliases recursively builds the alias map from nested type statements.
func (a *Analyzer) collectNestedAliases(aliases map[string]string, stmt ast.Statement, outer string) {
	switch n := stmt.(type) {
	case *ast.BlockStatement:
		for _, inner := range n.Statements {
			a.collectNestedAliases(aliases, inner, outer)
		}
	case *ast.ClassDecl:
		enclosing := outer
		if n.EnclosingClass != nil && n.EnclosingClass.Value != "" {
			enclosing = n.EnclosingClass.Value
		}
		aliases[ident.Normalize(n.Name.Value)] = enclosing + "." + n.Name.Value
	}
}

// analyzeClassMemberInitializer gives an initializer the class members that
// have already been declared, without leaking those names into the outer scope.
func (a *Analyzer) analyzeClassMemberInitializer(expr ast.Expression, classType *types.ClassType) types.Type {
	outer, wasClassMethod := a.symbols, a.inClassMethod
	a.symbols = NewEnclosedSymbolTable(outer)
	a.inClassMethod = true
	defer func() { a.symbols, a.inClassMethod = outer, wasClassMethod }()
	for name, typ := range classType.ConstantTypes {
		if typ != nil {
			a.symbols.Define(name, typ, token.Position{})
		}
	}
	for name, typ := range classType.ClassVars {
		if typ != nil {
			a.symbols.Define(classType.DeclaredClassVarName(name), typ, token.Position{})
		}
	}
	for name, typ := range classType.Methods {
		if typ != nil && classType.ClassMethodFlags[ident.Normalize(name)] {
			a.symbols.DefineFunction(a.declaredMethodName(classType, name), typ, token.Position{})
		}
	}
	return a.analyzeExpression(expr)
}

// analyzeClassDecl analyzes a class declaration.
func (a *Analyzer) analyzeClassDecl(decl *ast.ClassDecl) {
	// Phase 4 bookkeeping: this declaration no longer contributes members, on
	// every exit path including the early diagnostic returns.
	defer a.markClassDeclAnalyzed(decl)
	defer func() {
		if decl != nil && decl.Name != nil {
			a.recordDeclaredType(decl, classFullName(decl))
		}
	}()

	a.checkClassVisibilitySections(decl)

	className := classFullName(decl)
	if a.rejectClassNameCollision(decl, className) {
		return
	}
	if classType := a.getClassType(className); classType != nil {
		a.symbols.registerTypeEntry(className, classType, decl.Token.Pos)
	}
	isForwardDecl := a.isForwardDeclaration(decl)

	// Handle existing class declarations (forward/partial).
	existingClass := a.getClassType(className)
	// ReadTypeDecl checks the new name after its members, once per type.
	if decl.CompletionPos.IsValid() && (existingClass == nil || a.isPredeclaredClassType(className)) {
		defer a.checkSpecialName(className, decl.CompletionPos)
	}
	resolvingForwardDecl := false
	mergingPartialClass := false
	if existingClass != nil && a.isPredeclaredClassType(className) {
		a.clearPredeclaredClassType(className)
		if isForwardDecl {
			a.completePredeclaredForwardDeclaration(decl, existingClass)
			return
		}
		resolvingForwardDecl = true
	} else {
		var shouldReturn bool
		resolvingForwardDecl, mergingPartialClass, shouldReturn = a.handleExistingClass(
			existingClass, decl, className, isForwardDecl,
		)
		if shouldReturn {
			return
		}
	}

	// Create a forward declaration if applicable.
	if isForwardDecl {
		a.createForwardDeclaration(decl, className)
		return
	}

	// Initialize or reuse the class type.
	classType, parentClass := a.initializeClassType(
		existingClass, decl, className, resolvingForwardDecl, mergingPartialClass,
	)
	if classType == nil {
		return
	}

	if a.inUnitDecl {
		if a.unitClasses == nil {
			a.unitClasses = make(map[*types.ClassType]bool)
		}
		a.unitClasses[classType] = true
	}
	a.updateClassFlags(classType, decl)
	classType.SpecializationPos = decl.SpecializationPos
	classType.IsDeprecated = decl.IsDeprecated
	classType.DeprecatedMessage = decl.DeprecatedMessage
	if !a.validateClassInheritance(classType, parentClass, decl) {
		return
	}
	// ReadClass checks each ancestry name before reading the body. These
	// ordinary errors must survive a later header or member compiler stop.
	seenInterfaces := make(map[*types.InterfaceType]bool)
	for _, ifaceIdent := range decl.Interfaces {
		iface := a.resolveAncestryInterface(ifaceIdent, decl)
		if iface == nil {
			continue
		}
		if seenInterfaces[iface] {
			a.addStructuredError(NewGenericError(ifaceIdent.Pos(), `Interface "`+iface.Name+`" already implemented`))
		}
		seenInterfaces[iface] = true
	}
	if decl.AncestryTruncated {
		// A stopped header has no body or implementation checks.
		return
	}

	members := classMembersInOrder(decl)
	for _, member := range members {
		if !member.isType() {
			a.analyzeAttributes(member.id)
		}
	}
	conflicts := a.checkClassMemberCollisions(members, classType)
	a.setupNestedTypes(decl, className, conflicts)
	defer func() { a.currentNestedTypes = nil }()

	outerWarnings := a.memberTypeWarnings
	a.memberTypeWarnings = []memberTypeWarning{}
	defer func() { a.memberTypeWarnings = outerWarnings }()

	// Analyze constants in two passes to allow forward references.
	constantNames := make(map[string]bool)
	type constInfo struct {
		decl     *ast.ConstDecl
		explType types.Type
	}
	constList := make([]*constInfo, 0, len(decl.Constants))

	// First pass: Register constant names and resolve explicit types.
	for _, constant := range decl.Constants {
		if conflicts[constant.Name] {
			continue
		}
		constantName := constant.Name.Value
		if _, exists := classType.Constants[constantName]; exists || constantNames[constantName] {
			a.addError("%s", errors.FormatNameAlreadyExists(constantName, constant.Token.Pos.Line, constant.Token.Pos.Column))
			continue
		}
		constantNames[constantName] = true

		info := &constInfo{decl: constant}
		if constant.Type != nil {
			typeName := getTypeExpressionName(constant.Type)
			var err error
			info.explType, err = a.resolveType(typeName)
			if err != nil {
				a.addError("unknown type '%s' for constant '%s' at %s", typeName, constantName, constant.Token.Pos.String())
				continue
			}
			a.warnDeprecatedResolvedType(constant.Type, info.explType)
		}
		// Register constant with a placeholder type.
		classType.Constants[constantName] = nil
		if info.explType != nil {
			classType.ConstantTypes[constantName] = info.explType
		}
		classType.ConstantVisibility[constantName] = int(constant.Visibility)
		constList = append(constList, info)
	}

	// Register the class if it's new.
	if !mergingPartialClass && !resolvingForwardDecl {
		a.registerTypeWithPos(className, classType, decl.Token.Pos)
	}

	// Set the current class context for member analysis.
	previousClass := a.currentClass
	a.currentClass = classType
	defer func() { a.currentClass = previousClass }()
	if !decl.IsPartial && a.currentFunction == nil && a.symbolDictionaryDiagnosticsEnabled() {
		a.pendingPrivateTypes = append(a.pendingPrivateTypes, classType)
	}

	// Second pass: Analyze constant values.
	for _, info := range constList {
		constant := info.decl
		constantName := constant.Name.Value
		constType := info.explType

		if constType == nil && constant.Value != nil {
			constType = a.analyzeExpression(constant.Value)
			// An inferred empty literal has zero storage in a named class.
			// Explicitly typed dynamic arrays have their own storage.
			if literal, ok := constant.Value.(*ast.ArrayLiteralExpression); ok && len(literal.Elements) == 0 && !a.errorsSince(0) {
				a.addStructuredError(NewGenericError(literal.End(), "Constant Instruction - has no effect"))
			}
			if constType == nil {
				a.addError("unable to determine type for constant '%s' at %s", constantName, constant.Token.Pos.String())
				continue
			}
			classType.ConstantTypes[constantName] = constType
		} else if constType == nil {
			a.addError("constant '%s' must have a value or type annotation at %s", constantName, constant.Token.Pos.String())
			continue
		}
	}
	a.foldClassConstants(decl, classType)

	// A local class can be declared while the enclosing method queue is
	// draining. Give it its own queue so its earlier fields exist at lookup.
	if !a.deferClassMethodBodies {
		outer := a.deferredMethodBodies
		a.deferredMethodBodies = nil
		defer func() { a.deferredMethodBodies = outer }()
	}

	// Method bodies are deferred, so register their signatures before class
	// variable initializers. An initializer may take a later method's address.
	for _, method := range decl.Methods {
		before := len(a.forwardMethodOrder)
		a.analyzeMethodDecl(method, classType)
		if conflicts[method.Name] && len(a.forwardMethodOrder) > before {
			a.forwardMethodOrder[before].reported = true
		}
	}
	if decl.Constructor != nil {
		a.analyzeMethodDecl(decl.Constructor, classType)
	}

	// Analyze fields (instance and class variables).
	classVarNames := make(map[string]bool)
	for _, field := range decl.Fields {
		originalFieldName := field.Name.Value
		if !classType.IsExternal {
			a.checkSpecialName(originalFieldName, field.Name.Pos())
		}
		normalizedFieldName := ident.Normalize(originalFieldName)

		if conflicts[field.Name] {
			continue
		}
		if field.IsClassVar {
			// Check for duplicate class variable names (case-insensitive)
			// When merging partial classes, check if already exists in ClassType
			_, existsInClass := classType.ClassVars[normalizedFieldName]
			if existsInClass {
				a.addError("%s", errors.FormatNameAlreadyExists(originalFieldName, field.Token.Pos.Line, field.Token.Pos.Column))
				continue
			}
			if classVarNames[normalizedFieldName] {
				a.addError("%s", errors.FormatNameAlreadyExists(originalFieldName, field.Token.Pos.Line, field.Token.Pos.Column))
				continue
			}
			classVarNames[normalizedFieldName] = true

			var fieldType types.Type
			if field.Type != nil {
				typeName := getTypeExpressionName(field.Type)
				resolvedType, err := a.resolveTypeExpression(field.Type)
				if err != nil {
					a.addError("unknown type '%s' for class var '%s' at %s", typeName, originalFieldName, field.Token.Pos.String())
					continue
				}
				fieldType = resolvedType
			} else if field.InitValue != nil {
				mark := len(a.errors)
				initType := a.analyzeClassMemberInitializer(field.InitValue, classType)
				if initType == nil {
					if !a.errorsSince(mark) {
						a.addError("cannot infer type for class var '%s' at %s", originalFieldName, field.Token.Pos.String())
					}
					continue
				}
				fieldType = initType
			} else {
				a.addError("class var '%s' missing type annotation", originalFieldName)
				continue
			}

			if field.InitValue != nil && field.Type != nil {
				initType := a.analyzeClassMemberInitializer(field.InitValue, classType)
				if initType != nil && fieldType != nil && !types.IsAssignableFrom(fieldType, initType) {
					a.addError("type mismatch for class var '%s' at %s", originalFieldName, field.Token.Pos.String())
				}
			}

			classType.ClassVars[normalizedFieldName] = fieldType
			classType.ClassVarVisibility[normalizedFieldName] = int(field.Visibility)
			if classType.ClassVarDeclNames == nil {
				classType.ClassVarDeclNames = make(map[string]string)
			}
			if _, exists := classType.ClassVarDeclNames[normalizedFieldName]; !exists {
				classType.ClassVarDeclNames[normalizedFieldName] = originalFieldName
			}
		} else {
			// Handle instance fields.

			var fieldType types.Type
			if field.Type != nil {
				typeName := getTypeExpressionName(field.Type)
				resolvedType, err := a.resolveTypeExpression(field.Type)
				if err != nil {
					// Keep the declaration for accessor diagnostics even when
					// the field has no usable type.
					classType.SetFieldDeclPosition(originalFieldName, field.Pos())
					if name := fieldTypeName(field.Type); name != nil {
						a.addStructuredError(NewUnknownNameError(name.Pos(), name.Name))
					} else {
						a.addError("unknown type '%s' for field '%s' at %s", typeName, originalFieldName, field.Token.Pos.String())
					}
					continue
				}
				fieldType = resolvedType
			} else if field.InitValue != nil {
				mark := len(a.errors)
				initType := a.analyzeExpression(field.InitValue)
				if initType == nil {
					if !a.errorsSince(mark) {
						a.addError("cannot infer type for field '%s' at %s", originalFieldName, field.Token.Pos.String())
					}
					continue
				}
				a.checkInferredFieldType(field, initType)
				fieldType = initType
			} else {
				a.addError("field '%s' missing type annotation", originalFieldName)
				continue
			}

			a.validateFieldInitializer(field, originalFieldName, fieldType)
			classType.Fields[originalFieldName] = fieldType
			classType.FieldVisibility[normalizedFieldName] = int(field.Visibility)
			classType.SetFieldDeclPosition(originalFieldName, field.Pos())
			if field.ReadOnly {
				if classType.ReadOnlyFields == nil {
					classType.ReadOnlyFields = make(map[string]bool)
				}
				classType.ReadOnlyFields[normalizedFieldName] = true
			}
		}
	}

	// Handle constructor inheritance and implicit constructors.
	if len(classType.Constructors) == 0 && len(classType.ConstructorOverloads) == 0 {
		if parentClass != nil && len(parentClass.Constructors) > 0 {
			a.inheritParentConstructors(classType, parentClass)
		} else if !classType.IsExternal {
			a.synthesizeDefaultConstructor(classType)
		}
	}

	// Analyze properties, operators, and validate class structure.
	for _, property := range decl.Properties {
		if !conflicts[property.Name] && (property.Type != nil || property.IsPromotion) {
			a.analyzePropertyDecl(property, classType)
		}
	}
	a.memberTypeWarnings = nil
	a.registerClassOperators(classType, decl)
	a.deferClassTailValidation(decl, classType, parentClass)

	if !a.deferClassMethodBodies {
		a.runDeferredMethodBodies()
	}
}

// analyzeMethodImplementation analyzes an out-of-line method implementation.
func (a *Analyzer) analyzeMethodImplementation(decl *ast.FunctionDecl) {
	if scope, ok := a.unitMethodScopes[decl.Body]; ok {
		defer a.enterUnitMethodScope(scope, decl)()
	}
	typeName := decl.ClassName.Value

	// Check if it's a class method.
	if classType := a.getClassType(typeName); classType != nil {
		// ReadProcDecl stops at the nested routine keyword before binding
		// the qualified implementation or analyzing its body.
		if a.currentFunction != nil || a.inLambda {
			a.addCompilerStop(NewGenericError(decl.Token.Pos, "Unexpected method implementation"))
		}
		// ReadProcDecl only recognizes a method owner declared in this unit.
		// An imported class starts an ordinary routine header that ends at the dot.
		if a.isImportedMethodOwner(typeName, classType) {
			pos := identifierLookaheadPos(decl.ClassName)
			a.addWarning(`";" expected [line: %d, column: %d]`, pos.Line, pos.Column)
			a.addPunctuationStop(pos, "BEGIN expected")
		}
		a.analyzeClassMethodImplementation(decl, classType, typeName)
		return
	}

	// Check if it's a record method.
	if recordType := a.getRecordType(typeName); recordType != nil {
		a.analyzeRecordMethodImplementation(decl, recordType, typeName)
		return
	}

	if helperType := a.getHelperType(typeName); helperType != nil {
		a.checkRoutineSemicolon(decl, len(helperType.MethodOverloads[ident.Normalize(decl.Name.Value)]) > 0)
		a.analyzeHelperMethodImplementation(decl, helperType)
		return
	}

	a.addError("unknown type '%s' at %s", typeName, decl.Token.Pos.String())
}

func (a *Analyzer) isImportedMethodOwner(name string, class *types.ClassType) bool {
	owner, ok := a.typeRegistry.ResolveDescriptor(name)
	if !ok || owner.importedFrom == "" {
		return false
	}
	// A partial class can share its imported descriptor with a local
	// declaration in the interface or implementation section.
	if class.IsPartial {
		for scope := a.symbols; scope != nil; scope = scope.outer {
			if local, found := scope.declarations.find(name); found && local.Type == class {
				return false
			}
		}
	}
	return true
}

// Class constant expressions may use earlier constants from the same class.
// Keep their scope local to the declaration and retain the data for headers.
func (a *Analyzer) foldClassConstants(decl *ast.ClassDecl, owner *types.ClassType) {
	if len(decl.Constants) == 0 {
		return
	}
	outer := a.symbols
	a.symbols = NewEnclosedSymbolTable(outer)
	defer func() { a.symbols = outer }()
	a.bindClassConstants(owner.Parent)
	for _, c := range decl.Constants {
		name := c.Name.Value
		if typ := owner.ConstantTypes[name]; typ != nil {
			value := a.memberConstantValue(c.Value)
			owner.Constants[name] = value
			a.symbols.DefineConst(name, typ, value, c.Name.Pos())
		}
	}
}

// analyzeClassMethodImplementation handles out-of-line class method implementations.
func (a *Analyzer) analyzeClassMethodImplementation(decl *ast.FunctionDecl, classType *types.ClassType, className string) {
	methodName := decl.Name.Value
	// Set up the class context for analysis.
	previousClass := a.currentClass
	a.currentClass = classType
	prevNested := a.currentNestedTypes
	if aliases, ok := a.nestedTypeAliases[ident.Normalize(decl.ClassName.Value)]; ok {
		a.currentNestedTypes = aliases
	} else if aliases, ok := a.nestedTypeAliases[ident.Normalize(classType.Name)]; ok {
		a.currentNestedTypes = aliases
	}
	defer func() {
		a.currentClass = previousClass
		a.currentNestedTypes = prevNested
	}()

	if decl.MissingHeaderSemicolon && (len(classType.GetMethodOverloads(methodName)) != 0 || len(classType.GetConstructorOverloads(methodName)) != 0) {
		a.checkRoutineSemicolon(decl, true)
	}

	// Resolve overloaded implementations after building their full signature,
	// including class membership and parameter modes, even on an arity mismatch.
	if (!decl.IsConstructor && isOverloadedMethodSet(classType.GetMethodOverloads(methodName))) || (decl.IsConstructor && isOverloadedMethodSet(classType.GetConstructorOverloads(methodName))) {
		a.analyzeMethodDecl(decl, classType)
		return
	}
	decl = a.checkMethodHeader(decl, classType)
	if a.bindAbbreviatedMethod(decl, classType) {
		return
	}
	var declaredMethod *types.FunctionType
	var methodExists bool

	// Find the declared method, handling overloads.
	if decl.IsConstructor {
		overloads := classType.GetConstructorOverloads(methodName)
		if len(overloads) > 0 {
			declaredMethod, methodExists = a.findMatchingOverloadForImplementation(decl, overloads)
		}
	} else {
		overloads := classType.GetMethodOverloads(methodName)
		if len(overloads) > 0 {
			declaredMethod, methodExists = a.findMatchingOverloadForImplementation(decl, overloads)
		} else {
			declaredMethod, methodExists = classType.Methods[methodName]
		}
	}

	if !methodExists {
		if len(classType.GetMethodOverloads(methodName)) != 0 || len(classType.GetConstructorOverloads(methodName)) != 0 {
			// A mismatched implementation must not introduce a new overload.
			a.addError("method '%s' not declared in class '%s' at %s", methodName, className, decl.Token.Pos.String())
			return
		}
		// ReadMethodImpl recovers an undeclared method as a new member and
		// still checks the body in its owner's scope.
		a.addStructuredError(NewGenericError(decl.Name.Pos(),
			fmt.Sprintf(`"%s" is not a method of class "%s"`, methodName, classType.Name)))
		a.checkRoutineSemicolon(decl, false)
		a.analyzeMethodDecl(decl, classType)
		return
	}

	// Validate method signature.
	isOverloaded := len(classType.GetMethodOverloads(methodName)) > 1 || len(classType.GetConstructorOverloads(methodName)) > 1
	if !isOverloaded {
		if err := a.validateMethodSignature(decl, declaredMethod, className, classType); err != nil {
			a.addError("%s at %s", err.Error(), decl.Token.Pos.String())
			return
		}
	}

	// analyzeMethodDecl clears IsForwarded on the matching overload only.
	a.analyzeMethodDecl(decl, classType)
}

// analyzeRecordMethodImplementation handles out-of-line record method implementations.
func (a *Analyzer) analyzeRecordMethodImplementation(decl *ast.FunctionDecl, recordType *types.RecordType, recordName string) {
	methodName := decl.Name.Value
	lowerMethodName := ident.Normalize(methodName)

	overloads := recordType.GetMethodOverloads(lowerMethodName)
	declaredMethod := recordType.Methods[lowerMethodName]
	if decl.IsClassMethod {
		overloads = recordType.GetClassMethodOverloads(lowerMethodName)
		declaredMethod = recordType.ClassMethods[lowerMethodName]
	}
	if isOverloadedMethodSet(overloads) {
		if signature := a.memberImplementationSignature(decl, recordType); signature != nil {
			a.bindRecordOverload(decl, recordType, signature, overloads)
			a.analyzeRecordMethodBody(decl, recordType)
			return
		}
	}
	if len(overloads) != 0 {
		declaredMethod, _ = a.findMatchingOverloadForImplementation(decl, overloads)
	}
	if declaredMethod == nil {
		a.addStructuredError(NewGenericError(decl.Name.Pos(),
			fmt.Sprintf(`"%s" is not a method of class "%s"`, methodName, recordType.Name)))
		a.checkRoutineSemicolon(decl, false)
		a.analyzeRecordMethodBody(decl, recordType)
		return
	}

	a.checkRoutineSemicolon(decl, true)
	// Arity alone can select a fallback. Only a validated signature supplies a body.
	if err := a.validateMethodSignature(decl, declaredMethod, recordName, recordType); err != nil {
		a.addError("%s at %s", err.Error(), decl.Token.Pos.String())
		return
	}
	a.checkImplementationDefaults(decl, declaredMethod)
	for _, method := range overloads {
		if method.Signature == declaredMethod {
			method.IsForwarded = false
			a.semanticInfo.SetOverloadDeclaration(declaredMethod, recordType, decl)
			break
		}
	}

	// Analyze the method body with the correct record scope.
	a.analyzeRecordMethodBody(decl, recordType)
}

// Record methods and expression accessors share the same member scope.
// Bind parameters after the members so local names take precedence.
func (a *Analyzer) enterRecordMemberScope(recordType *types.RecordType, classMethod bool, pos token.Position) func() {
	previousRecord := a.currentRecord
	a.currentRecord = recordType

	oldSymbols := a.symbols
	a.symbols = newRoutineScope(oldSymbols)

	// Record class methods have no Self; only class-side members are in scope.
	previousClassMethod := a.inClassMethod
	a.inClassMethod = classMethod
	if !classMethod {
		a.symbols.defineInternal("Self", recordType, pos)
		a.symbols.defineRecordFields(recordType)
	}
	a.bindRecordProperties(recordType, classMethod)
	for _, constInfo := range recordType.Constants {
		a.symbols.DefineConst(constInfo.Name, constInfo.Type, constInfo.Value, token.Position{})
	}
	for varName, varType := range recordType.ClassVars {
		a.symbols.Define(recordType.ClassVarNames[varName], varType, token.Position{})
	}
	for methodName, methodType := range recordType.Methods {
		if classMethod {
			continue
		}
		a.symbols.DefineFunction(recordType.MethodNames[methodName], methodType, token.Position{})
	}
	for methodName, methodType := range recordType.ClassMethods {
		a.symbols.DefineFunction(recordType.ClassMethodNames[methodName], methodType, token.Position{})
	}

	// Remember synthesized fields and properties before parameters and
	// locals replace them. An outer variable is a distinct storage slot.
	a.symbols.symbols.Range(func(_ string, sym *Symbol) bool {
		if types.IsPointerType(sym.Type) {
			sym.methodScopeMember = true
		}
		return true
	})

	return func() {
		a.currentRecord = previousRecord
		a.symbols = oldSymbols
		a.inClassMethod = previousClassMethod
	}
}

func (a *Analyzer) bindRecordProperties(recordType *types.RecordType, classMethod bool) {
	for _, propInfo := range recordType.Properties {
		if classMethod && !recordPropertyIsStatic(recordType, propInfo) {
			continue
		}
		a.symbols.Define(propInfo.Name, propInfo.Type, token.Position{})
		if sym, ok := a.symbols.Resolve(propInfo.Name); ok {
			if propInfo.IsIndexed {
				sym.methodScopeMember = true
			} else if !classMethod && !recordPropertyIsStatic(recordType, propInfo) {
				sym.recordProperty = propInfo
			}
		}
	}
}

// analyzeRecordMethodBody analyzes the body of a record method.
func (a *Analyzer) analyzeRecordMethodBody(decl *ast.FunctionDecl, recordType *types.RecordType) {
	defer a.enterResultScope(decl.ReturnType != nil && !decl.IsConstructor)()
	defer a.enterRecordMemberScope(recordType, decl.IsClassMethod, decl.Token.Pos)()
	defer a.emitUnusedWarningsOnCompletion()

	// Bind parameters to scope.
	for _, param := range decl.Parameters {
		paramTypeName := getTypeExpressionName(param.Type)
		paramType, err := a.resolveTypeExpression(param.Type)
		if err != nil {
			if !isRefusedTypeExpression(param.Type) {
				a.addError("unknown parameter type '%s' at %s", paramTypeName, param.Token.Pos.String())
			}
			continue
		}
		a.symbols.defineDeclaredParameter(param, paramType, false)
	}

	// Bind 'Result' variable for functions. Constructors return Self implicitly
	// but do not expose a Result variable.
	if decl.ReturnType != nil && !decl.IsConstructor {
		returnType, err := a.resolveTypeExpression(decl.ReturnType)
		if err != nil {
			a.addError("unknown return type at %s", decl.Token.Pos.String())
		} else {
			resultPos := decl.Name.Token.Pos
			if decl.End().Line != 0 {
				resultPos = blockEndStart(decl.End())
			}
			a.symbols.defineInternal("Result", returnType, resultPos)
			// Inside a unit, an empty implementation body deliberately leaves
			// Result at its default; do not hint "Result is never used" for it.
			if a.inUnitDecl && decl.Body != nil && len(decl.Body.Statements) == 0 {
				a.recordSymbolUsage("Result", resultPos)
			}
			a.symbols.defineInternal(decl.Name.Value, returnType, decl.Name.Token.Pos).methodResultAlias = true
		}
	}

	previousFunc := a.currentFunction
	a.currentFunction = decl
	defer func() { a.currentFunction = previousFunc }()
	defer a.emitUnusedWarningsOnCompletion()

	a.checkPreconditions(decl.PreConditions, decl.Name.Value)
	if decl.Body != nil {
		a.analyzeRootBlock(decl.Body)
	}
	a.checkPostconditions(decl.PostConditions, decl.Name.Value)
}

// findMatchingOverloadForImplementation finds the declared overload matching an implementation's signature.
func (a *Analyzer) findMatchingOverloadForImplementation(implDecl *ast.FunctionDecl, overloads []*types.MethodInfo) (*types.FunctionType, bool) {
	implParamCount := len(implDecl.Parameters)

	// Filter overloads by parameter count.
	matchingCount := make([]*types.MethodInfo, 0)
	for _, overload := range overloads {
		if len(overload.Signature.Parameters) == implParamCount {
			matchingCount = append(matchingCount, overload)
		}
	}

	if len(matchingCount) == 0 {
		return nil, false
	}
	if len(matchingCount) == 1 {
		return matchingCount[0].Signature, true
	}

	// If count is ambiguous, match by parameter types.
	for _, overload := range matchingCount {
		matches := true
		for i, param := range implDecl.Parameters {
			if param.Type == nil {
				continue // Allow omitting types in implementation.
			}
			paramType, err := a.resolveType(getTypeExpressionName(param.Type))
			if err != nil || !paramType.Equals(overload.Signature.Parameters[i]) {
				matches = false
				break
			}
		}
		if matches {
			return overload.Signature, true
		}
	}

	// Return first match by count if types don't resolve ambiguity; validation will catch it.
	return matchingCount[0].Signature, true
}

// ambiguousMethodOverload compares declarations in the same member scope.
// The result type cannot distinguish two overloads. A qualified definition
// instead binds the matching forward, even if it repeats the directive.
func (a *Analyzer) ambiguousMethodOverload(method *ast.FunctionDecl, signature *types.FunctionType, existing []*types.MethodInfo) bool {
	if !method.IsOverload || method.ClassName != nil {
		return false
	}
	for _, prev := range existing {
		if prev.IsSynthesized {
			continue
		}
		// IsValidOverloadOf rejects two local declarations that would
		// accept the same call after omitting trailing defaults.
		if prev.HasOverloadDirective && (types.SignaturesEqual(prev.Signature, signature) ||
			method.IsConstructor && isAmbiguous(prev.Signature, signature)) {
			a.addStructuredError(NewGenericError(method.Token.Pos, errOverloadAmbiguous(method.Name.Value).Error()))
			return true
		}
	}
	return false
}

// registerDefaultConstructor checks only defaults declared by this class.
// getDefaultConstructorName walks the parent chain for inherited defaults.
func (a *Analyzer) registerDefaultConstructor(owner *types.ClassType, method *ast.FunctionDecl) {
	switch {
	case !method.IsConstructor:
		a.addStructuredError(NewGenericError(method.DefaultPos, "Only a constructor can be marked as default"))
	case owner.DefaultConstructor != "":
		a.addStructuredError(NewGenericError(method.DefaultPos,
			fmt.Sprintf(`Class "%s" already has "%s" as default constructor`, owner.Name, owner.DefaultConstructor)))
	default:
		owner.DefaultConstructor = method.Name.Value
	}
}

// analyzeMethodDecl analyzes a method declaration within a class.
func (a *Analyzer) analyzeMethodDecl(method *ast.FunctionDecl, classType *types.ClassType) {
	if classType.IsStatic && method.ClassName == nil && !method.IsClassMethod {
		a.addStructuredError(NewStaticClassNoInstancesError(method.Name.Pos(), classType.Name))
	}
	if method.IsOverload && method.ClassName == nil && !allowsMethodOverloads(classType) {
		a.addOverloadDeclarationError(method.Token.Pos, "Overload not allowed")
	}
	a.checkPrivateVirtualMethod(method)
	a.addCallConventionHint(method)
	if method.IsStatic && !method.IsClassMethod {
		pos := method.StaticPos
		if pos.Line == 0 {
			pos = method.Token.Pos
		}
		a.addError("Syntax Error: Only non-virtual class methods can be marked as static [line: %d, column: %d]",
			pos.Line, pos.Column)
	}

	// Process parameters and build metadata.
	paramTypes := make([]types.Type, 0, len(method.Parameters))
	paramNames := make([]string, 0, len(method.Parameters))
	paramTypeNames := make([]string, 0, len(method.Parameters))
	defaultValues := make([]interface{}, 0, len(method.Parameters))
	lazyParams := make([]bool, 0, len(method.Parameters))
	varParams := make([]bool, 0, len(method.Parameters))
	constParams := make([]bool, 0, len(method.Parameters))
	strictParams := make([]bool, 0, len(method.Parameters))

	for _, param := range method.Parameters {
		if param.Type == nil {
			a.addError("parameter '%s' missing type in method '%s'", param.Name.Value, method.Name.Value)
			return
		}
		paramTypeName := getTypeExpressionName(param.Type)
		if aliases, ok := a.nestedTypeAliases[ident.Normalize(classType.Name)]; ok && a.currentNestedTypes == nil {
			if qualified, ok := aliases[ident.Normalize(paramTypeName)]; ok {
				paramTypeName = qualified
			}
		}
		var paramType types.Type
		var err error
		if paramTypeName == getTypeExpressionName(param.Type) {
			paramType, err = a.resolveTypeExpression(param.Type)
		} else {
			paramType, err = a.resolveType(paramTypeName)
			if err == nil {
				a.warnDeprecatedResolvedType(param.Type, paramType)
			}
		}
		if err != nil {
			if !isRefusedTypeExpression(param.Type) {
				a.addError("unknown parameter type '%s' in method '%s'", paramTypeName, method.Name.Value)
			}
			return
		}
		paramTypes = append(paramTypes, paramType)
		paramNames = append(paramNames, param.Name.Value)
		paramTypeNames = append(paramTypeNames, semanticDeclaredTypeName(param.Type, paramType))
		defaultValues = append(defaultValues, a.analyzeMemberParameter(param, paramType, classType))
		lazyParams = append(lazyParams, param.IsLazy)
		varParams = append(varParams, param.ByRef)
		constParams = append(constParams, param.IsConst)
		strictParams = append(strictParams, isStrictTypeAnnotation(param.Type))
	}

	// Auto-detect constructors and validate signatures.
	wasExplicitConstructor := method.IsConstructor
	if !method.IsConstructor && ident.Equal(method.Name.Value, "Create") && method.ReturnType != nil {
		if returnTypeName := getTypeExpressionName(method.ReturnType); ident.Equal(returnTypeName, classType.Name) {
			method.IsConstructor = true
		}
	}
	if method.IsConstructor && method.ReturnType != nil {
		if wasExplicitConstructor {
			a.addError("constructor '%s' cannot have an explicit return type at %s", method.Name.Value, method.Token.Pos.String())
			return
		}
		returnTypeName := getTypeExpressionName(method.ReturnType)
		if !ident.Equal(returnTypeName, classType.Name) {
			a.addError("constructor '%s' must return '%s', not '%s' at %s",
				method.Name.Value, classType.Name, returnTypeName, method.Token.Pos.String())
			return
		}
	}

	// Determine return type. Constructors implicitly return the class type.
	var returnType types.Type
	if method.ReturnType != nil {
		var err error
		returnType, err = a.resolveTypeExpression(method.ReturnType)
		if err != nil {
			a.addError("unknown return type '%s' in method '%s'", getTypeExpressionName(method.ReturnType), method.Name.Value)
			return
		}
	} else if method.IsConstructor {
		returnType = classType
	} else {
		returnType = types.VOID
	}

	// An abbreviated implementation inherits the declared result type.
	// Retain the same Result scope after a missing explicit result annotation.
	if method.ClassName != nil && method.ReturnType == nil && !method.IsConstructor {
		methods := classType.GetMethodOverloads(method.Name.Value)
		if len(methods) == 1 && methods[0].IsForwarded && !methods[0].HasOverloadDirective {
			returnType = methods[0].Signature.ReturnType
		}
	}

	// Create the function type, handling variadic parameters.
	var funcType *types.FunctionType
	if len(paramTypes) > 0 {
		lastParamType := paramTypes[len(paramTypes)-1]
		if arrayType, ok := lastParamType.(*types.ArrayType); ok && arrayType.IsDynamic() {
			variadicType := arrayType.ElementType
			funcType = types.NewVariadicFunctionTypeWithMetadata(
				paramTypes, paramNames, defaultValues, lazyParams, varParams, constParams, variadicType, returnType)
		} else {
			funcType = types.NewFunctionTypeWithMetadata(
				paramTypes, paramNames, defaultValues, lazyParams, varParams, constParams, returnType)
		}
	} else {
		funcType = types.NewFunctionTypeWithMetadata(
			paramTypes, paramNames, defaultValues, lazyParams, varParams, constParams, returnType)
	}
	funcType.Name = method.Name.Value
	funcType.IsClassMethod = method.IsClassMethod
	funcType.IsConstructor = method.IsConstructor
	funcType.IsDestructor = method.IsDestructor
	funcType.ParamTypeNames = paramTypeNames
	funcType.StrictParams = strictParams

	if method.IsExternal && !classType.IsExternal && method.ClassName == nil {
		a.addStructuredError(NewGenericError(method.ExternalPos,
			fmt.Sprintf(`"%s.%s" is not external`, classType.Name, method.Name.Value)))
	}

	// Create method info and check for duplicate/ambiguous overloads.
	methodInfo := &types.MethodInfo{
		Signature:         funcType,
		DeclarationKind:   method.Token.Type,
		DeprecatedMessage: method.DeprecatedMessage,
		IsDeprecated:      method.IsDeprecated,
		IsVirtual:         method.IsVirtual,
		IsOverride:        method.IsOverride,
		IsFinal:           method.IsFinal && method.IsOverride,
		IsAbstract:        method.IsAbstract,
		IsReintroduce:     method.IsReintroduce,
		// An "empty;" method is a complete (no-op) definition, not a forward
		// declaration, so a later out-of-line body is a duplicate, not an
		// implementation of a forward.
		IsForwarded:          method.Body == nil && !method.IsEmpty,
		IsClassMethod:        method.IsClassMethod,
		IsStatic:             method.IsStatic,
		IsConstructor:        method.IsConstructor,
		HasOverloadDirective: method.IsOverload,
		Visibility:           int(method.Visibility),
	}

	existingOverloads := classType.GetMethodOverloads(method.Name.Value)
	if method.IsConstructor {
		existingOverloads = classType.GetConstructorOverloads(method.Name.Value)
	}

	if a.ambiguousMethodOverload(method, funcType, existingOverloads) {
		// ReadMethodDecl still registers this declaration. Do not bind a
		// conflicting prototype as an implementation of its predecessor.
		existingOverloads = nil
	}

	recoveringMethod := false
	implicitOverload := !method.IsConstructor && method.ClassName == nil && !method.IsOverload && len(existingOverloads) > 0
	localOverloadHint := implicitOverload && (!method.IsOverride || !isOverloadedMethodSet(existingOverloads))
	if implicitOverload {
		// A second local declaration starts an implicit overload set. Only a
		// qualified implementation can supply a body for a previous prototype.
		if localOverloadHint {
			pos := method.Name.Pos()
			a.addHintAt(pos, `Overloaded method "%s" should be marked with the "overload" directive [line: %d, column: %d]`, method.Name.Value, pos.Line, pos.Column)
		}
		methodInfo.HasOverloadDirective = true
		existingOverloads = nil
	} else if method.ClassName != nil && isOverloadedMethodSet(existingOverloads) {
		target, matched := a.selectMethodImplementation(method, funcType, existingOverloads)
		if matched {
			existingOverloads = []*types.MethodInfo{target}
		} else {
			// Check the body without installing its mismatched signature.
			recoveringMethod = true
			existingOverloads = nil
		}
	}

	isImplementationOfForward := false
	for _, existing := range existingOverloads {
		if a.methodSignaturesMatch(funcType, existing.Signature) {
			// This is an implementation for a forward declaration.
			if existing.IsForwarded && (method.Body != nil || method.ClassName != nil) {
				// A qualified implementation binds its declared prototype even
				// when recovery retained only the header before a body stop.
				existing.IsForwarded = false
				// A static implementation normally omits the declaration directive.
				methodInfo.IsAbstract = existing.IsAbstract
				methodInfo.IsStatic = methodInfo.IsStatic || existing.IsStatic
				methodInfo.IsOverride = methodInfo.IsOverride || existing.IsOverride
				// Even after a rejected addition, calls use the declared defaults.
				if method.ClassName != nil && !existing.HasOverloadDirective {
					a.checkImplementationDefaults(method, existing.Signature)
				}
				funcType.DefaultValues = existing.Signature.DefaultValues
				// Likewise a `type` (strict) modifier on the declaration binds
				// callers even when the implementation spells the plain type.
				mergeStrictParams(funcType, existing.Signature)
				a.semanticInfo.SetOverloadDeclaration(existing.Signature, classType, method)
				existing.Signature = funcType
				isImplementationOfForward = true
				break
			}
			// A callable inherited or implicit constructor is not a local
			// prototype. Check the body without registering a second overload.
			_, local := classType.MethodDeclPositions[ident.Normalize(method.Name.Value)]
			if method.IsConstructor && method.ClassName != nil && (existing.IsSynthesized || !local) {
				a.addStructuredError(NewGenericError(method.Name.Pos(),
					fmt.Sprintf(`"%s" is not a method of class "%s"`, method.Name.Value, classType.Name)))
				recoveringMethod = true
				break
			}
			pos := method.HeaderEndPos
			if pos.Line == 0 {
				pos = method.Token.Pos
			}
			a.addError(`There is already a method with name "%s" at %s`, method.Name.Value, pos.String())
			return
		}
		if a.parametersMatch(funcType, existing.Signature) && !funcType.ReturnType.Equals(existing.Signature.ReturnType) {
			a.addError("ambiguous overload for '%s' at %s", method.Name.Value, method.Token.Pos.String())
			return
		}
	}

	if !recoveringMethod {
		a.semanticInfo.SetOverloadDeclaration(funcType, classType, method)
	}

	// Add new overload if it's not an implementation of a forward declaration.
	if !isImplementationOfForward && !recoveringMethod {
		a.trackPrivateMethod(classType, methodInfo, method)
		if method.IsConstructor {
			classType.AddConstructorOverload(method.Name.Value, methodInfo)
		} else {
			classType.AddMethodOverload(method.Name.Value, methodInfo)
		}
		if method.IsDefault {
			a.registerDefaultConstructor(classType, method)
		}
		// Store metadata for new declarations.
		methodKey := ident.Normalize(method.Name.Value)
		classType.ClassMethodFlags[methodKey] = method.IsClassMethod
		classType.VirtualMethods[methodKey] = method.IsVirtual
		classType.OverrideMethods[methodKey] = method.IsOverride
		classType.ReintroduceMethods[methodKey] = method.IsReintroduce
		classType.AbstractMethods[methodKey] = method.IsAbstract
	}

	// A body-less method of an external class is implemented by the host, not
	// by the script, so it is not a forward declaration awaiting an
	// implementation.
	if !isImplementationOfForward && !recoveringMethod && method.Body == nil && !method.IsEmpty && !classType.IsExternal && !method.IsExternal {
		a.forwardMethodOrder = append(a.forwardMethodOrder, forwardMethod{
			class: classType, ownerName: classType.Name, info: methodInfo, name: method.Name.Value, pos: method.Name.Token.Pos,
			prototype: method,
		})
	}
	methodKey := ident.Normalize(method.Name.Value)
	if _, exists := classType.MethodVisibility[methodKey]; !exists {
		classType.MethodVisibility[methodKey] = int(method.Visibility)
	}
	// Only the declaration supplies a dictionary entry. An undeclared
	// out-of-line body can be checked without inventing a private method.
	if !recoveringMethod && method.ClassName == nil {
		classType.SetMethodDeclPosition(method.Name.Value, method.Name.Token.Pos)
	}

	// Phase 4 of class construction: ancestor-dependent validation waits until
	// every ancestor's members are registered. See class_construction.go.
	// A recovered out-of-line method has no declaration to validate.
	if method.ClassName == nil || isImplementationOfForward {
		if localOverloadHint && method.IsOverride {
			// The name-position hint already covered this local conflict.
			checked := *method
			checked.IsOverload = true
			a.deferOverrideValidation(&checked, classType, funcType)
		} else {
			a.deferOverrideValidation(method, classType, funcType)
		}
	}

	a.queueClassMethodBody(method, classType, methodInfo, wasExplicitConstructor)
}

func (a *Analyzer) queueClassMethodBody(method *ast.FunctionDecl, classType *types.ClassType, methodInfo *types.MethodInfo, wasExplicitConstructor bool) {
	// ReadMethodDecl and ReadMethodImpl reject even empty bodies on
	// abstract methods. Continue checking the body for independent errors.
	if methodInfo.IsAbstract && (method.Body != nil || method.IsEmpty || method.ClassName != nil) {
		a.addStructuredError(NewGenericError(method.Name.Pos(),
			fmt.Sprintf(`"%s.%s" is declared "abstract", no implementation allowed`, classType.Name, method.Name.Value)))
	}

	// ReadProcBody rejects REQUIRE on an override but still checks each
	// condition. Match the actual overload, including out-of-line bodies.
	if method.PreConditions != nil && methodInfo.IsOverride {
		a.addStructuredError(NewInheritanceError(method.PreConditions.Pos(),
			"Preconditions must be defined in the root method only"))
	}

	// Phase 3 of class construction: the signature is registered above, in source
	// order; the body is checked only once every class member signature exists.
	// See class_construction.go.
	a.deferMethodBody(deferredMethodBody{
		method:                 method,
		classType:              classType,
		outerSymbols:           a.symbols,
		nestedTypes:            a.currentNestedTypes,
		paramTypes:             methodInfo.Signature.Parameters,
		returnType:             methodInfo.Signature.ReturnType,
		inUnitDecl:             a.inUnitDecl,
		methodInfo:             methodInfo,
		wasExplicitConstructor: wasExplicitConstructor,
	})
}

// checkMethodBody analyzes one inline class method body in a freshly built
// method scope. It is called either immediately from deferMethodBody or later,
// when the deferred-body queue is drained.
func (a *Analyzer) checkMethodBody(deferred deferredMethodBody) {
	defer deferred.enterFieldScope()()
	method := deferred.method
	classType := deferred.classType
	paramTypes := deferred.paramTypes
	returnType := deferred.returnType
	wasExplicitConstructor := deferred.wasExplicitConstructor
	defer a.enterResultScope(returnType != nil && returnType != types.VOID && (!method.IsConstructor || !wasExplicitConstructor))()

	previousClass := a.currentClass
	a.currentClass = classType
	defer func() { a.currentClass = previousClass }()
	previousNestedTypes := a.currentNestedTypes
	a.currentNestedTypes = deferred.nestedTypes
	defer func() { a.currentNestedTypes = previousNestedTypes }()
	previousInUnitDecl := a.inUnitDecl
	a.inUnitDecl = deferred.inUnitDecl
	defer func() { a.inUnitDecl = previousInUnitDecl }()

	// Analyze method body in a new scope.
	oldSymbols := a.symbols
	a.symbols = newRoutineScope(deferred.outerSymbols)
	a.symbols.classMethodOwner = classType
	a.symbols.classMethodStatic = deferred.methodInfo.IsStatic
	defer func() { a.symbols = oldSymbols }()
	defer a.emitUnusedWarningsOnCompletion()

	a.defineMethodScopeMembers(method, classType)
	// Mark these exact synthetic bindings before parameters/locals replace them.
	a.symbols.symbols.Range(func(_ string, sym *Symbol) bool {
		sym.methodScopeMember = true
		return true
	})

	// Add parameters and 'Result' variable to scope.
	for i, param := range method.Parameters {
		paramType := paramTypes[i]
		a.symbols.defineDeclaredParameter(param, paramType, false)
	}
	if returnType != types.VOID && (!method.IsConstructor || !wasExplicitConstructor) {
		resultPos := method.Name.Token.Pos
		if method.End().Line != 0 {
			resultPos = blockEndStart(method.End())
		}
		a.symbols.defineInternal("Result", returnType, resultPos)
		// Inside a unit, an empty implementation body deliberately leaves
		// Result at its default; do not hint "Result is never used" for it.
		if a.inUnitDecl && method.Body != nil && len(method.Body.Statements) == 0 {
			a.recordSymbolUsage("Result", resultPos)
		}
		a.symbols.defineInternal(method.Name.Value, returnType, method.Name.Token.Pos).methodResultAlias = true
	}

	// Set context for body analysis.
	previousFunc, previousMethod := a.currentFunction, a.currentClassMethod
	a.currentFunction, a.currentClassMethod = method, deferred.methodInfo
	defer func() { a.currentFunction, a.currentClassMethod = previousFunc, previousMethod }()
	previousInClassMethod := a.inClassMethod
	a.inClassMethod = method.IsClassMethod
	defer func() { a.inClassMethod = previousInClassMethod }()
	defer a.emitUnusedWarningsOnCompletion()

	a.checkPreconditions(method.PreConditions, method.Name.Value)
	if method.Body != nil {
		a.analyzeRootBlock(method.Body)
	}
	a.checkPostconditions(method.PostConditions, method.Name.Value)
}

// defineMethodScopeMembers populates the current method scope with the members
// a method body may name without qualification.
func (a *Analyzer) defineMethodScopeMembers(method *ast.FunctionDecl, classType *types.ClassType) {
	if method.IsClassMethod {
		// Static methods only access class variables. ClassVars is keyed by the
		// normalized name, so bind the declared casing to avoid bogus
		// case-mismatch hints in the method body.
		for classVarName, classVarType := range classType.ClassVars {
			a.symbols.Define(classType.DeclaredClassVarName(classVarName), classVarType, token.Position{})
		}
		if classType.Parent != nil {
			a.addParentClassVarsToScope(classType.Parent)
		}
		return
	}

	// Instance methods have 'Self' and access to all members.
	a.symbols.defineInternal("Self", classType, method.Token.Pos)
	for fieldName, fieldType := range classType.Fields {
		a.symbols.DefineClassField(fieldName, fieldType, classType)
	}
	for classVarName, classVarType := range classType.ClassVars {
		a.symbols.Define(classType.DeclaredClassVarName(classVarName), classVarType, token.Position{})
	}
	if classType.Parent != nil {
		a.addParentFieldsToScope(classType.Parent)
		a.addParentClassVarsToScope(classType.Parent)
	}
}

// Suppress unused import error for fmt
var _ = fmt.Sprint

// fieldTypeName locates the named type in a field or array element declaration.
func fieldTypeName(expr ast.TypeExpression) *ast.TypeAnnotation {
	switch node := expr.(type) {
	case *ast.ArrayTypeNode:
		return fieldTypeName(node.ElementType)
	case *ast.TypeAnnotation:
		if node.InlineType != nil {
			return fieldTypeName(node.InlineType)
		}
		if len(node.TypeArgs) == 0 {
			return node
		}
	}
	return nil
}
