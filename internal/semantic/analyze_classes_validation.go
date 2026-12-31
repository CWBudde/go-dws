package semantic

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// validateMethodSignature validates that an out-of-line method implementation
// signature matches the forward declaration.
func (a *Analyzer) validateMethodSignature(implDecl *ast.FunctionDecl, declaredType *types.FunctionType, className string, owner types.Type) error {
	// Resolve parameter types from implementation
	implParamTypes := make([]types.Type, 0, len(implDecl.Parameters))
	for _, param := range implDecl.Parameters {
		if param.Type == nil {
			// DWScript allows omitting parameter types in implementation if they match declaration
			// We'll accept this and rely on the declared types
			continue
		}
		paramType, err := a.resolveType(getTypeExpressionName(param.Type))
		if err != nil {
			return fmt.Errorf("unknown parameter type '%s' in method '%s.%s'",
				getTypeExpressionName(param.Type), className, implDecl.Name.Value)
		}
		a.analyzeMemberParameter(param, paramType, owner)
		implParamTypes = append(implParamTypes, paramType)
	}

	// If implementation specifies parameter types, validate count matches
	if len(implParamTypes) > 0 && len(implParamTypes) != len(declaredType.Parameters) {
		return fmt.Errorf("method '%s.%s' implementation has %d %s, but declaration has %d %s",
			className, implDecl.Name.Value, len(implParamTypes), pluralizeParam(len(implParamTypes)),
			len(declaredType.Parameters), pluralizeParam(len(declaredType.Parameters)))
	}

	// Validate parameter types match (if implementation specifies them)
	for i, implType := range implParamTypes {
		if i >= len(declaredType.Parameters) {
			break
		}
		declType := declaredType.Parameters[i]
		if !implType.Equals(declType) {
			return fmt.Errorf("method '%s.%s' parameter %d has type %s in implementation, but %s in declaration",
				className, implDecl.Name.Value, i+1, implType.String(), declType.String())
		}
	}

	// Resolve return type from implementation (if specified)
	var implReturnType types.Type
	if implDecl.ReturnType != nil {
		var err error
		implReturnType, err = a.resolveType(getTypeExpressionName(implDecl.ReturnType))
		if err != nil {
			return fmt.Errorf("unknown return type '%s' in method '%s.%s'",
				getTypeExpressionName(implDecl.ReturnType), className, implDecl.Name.Value)
		}

		// Validate return type matches
		if !implReturnType.Equals(declaredType.ReturnType) {
			return fmt.Errorf("method '%s.%s' has return type %s in implementation, but %s in declaration",
				className, implDecl.Name.Value, implReturnType.String(), declaredType.ReturnType.String())
		}
	}

	return nil
}

// validateVirtualOverride validates virtual/override method declarations.
func (a *Analyzer) validateVirtualOverride(method *ast.FunctionDecl, classType *types.ClassType, methodType *types.FunctionType) {
	methodName := method.Name.Value

	if method.IsOverride {
		parent := a.overrideTarget(method.Name.Value, methodType, classType.Parent, method.IsOverload)
		switch {
		case parent == nil:
			a.addMethodDirectiveError(method, `No method "%s" found in class: "override" not applicable`)
		case !parent.IsVirtual && !parent.IsOverride && !parent.IsAbstract:
			a.addMethodDirectiveError(method, `Inherited method "%s" isn't virtual. "override" not applicable`)
		default:
			if message := overrideMismatch(method, methodType, parent); message != "" {
				a.addStructuredError(NewInheritanceError(method.OverridePos, message))
				return
			}
			a.checkOverrideOverloadHint(method, classType)
			return
		}
	}
	if method.IsFinal {
		a.addStructuredError(NewInheritanceError(method.FinalPos, `Cannot mark "final" without overriding`))
	}

	if method.IsReintroduce && method.ClassName == nil {
		if !canReintroduceMethod(classType.Parent, method) {
			a.addMethodDirectiveError(method, `Method "%s" isn't overlapping a virtual method`)
		}
	} else if a.overlapsVirtualMethod(method, classType, methodType) {
		pos := method.Name.Pos()
		a.addWarning(`Method "%s" overlaps a virtual method [line: %d, column: %d]`, methodName, pos.Line, pos.Column)
	}
}

// ReadMethodDecl selects the inherited name before checking its signature.
// Explicit overloads instead require an exact match in the inherited set.
func (a *Analyzer) overrideTarget(name string, sig *types.FunctionType, parent *types.ClassType, overloaded bool) *types.MethodInfo {
	if overloaded {
		if sig.IsConstructor {
			return a.findMatchingConstructorInParent(name, sig, parent)
		}
		return a.findMatchingOverloadInParent(name, sig, parent)
	}
	for ; parent != nil; parent = parent.Parent {
		var first *types.MethodInfo
		for _, group := range [][]*types.MethodInfo{parent.GetMethodOverloads(name), parent.GetConstructorOverloads(name)} {
			for _, candidate := range group {
				if candidate.IsSynthesized {
					continue
				}
				if first == nil {
					first = candidate
				}
				if candidate.IsConstructor == sig.IsConstructor && a.parametersMatch(sig, candidate.Signature) {
					return candidate
				}
			}
		}
		if first != nil {
			return first
		}
	}
	return nil
}

func overrideTypeMatches(actual, inherited types.Type) bool {
	actual, inherited = types.GetUnderlyingType(actual), types.GetUnderlyingType(inherited)
	if actual == nil || inherited == nil {
		return actual == inherited
	}
	if actual.Equals(inherited) {
		return true
	}
	child, childClass := actual.(*types.ClassType)
	parent, parentClass := inherited.(*types.ClassType)
	return childClass && parentClass && types.IsSubclassOf(child, parent)
}

// Only the first mismatch is reported, at the override directive.
func overrideMismatch(method *ast.FunctionDecl, sig *types.FunctionType, parent *types.MethodInfo) string {
	inherited := parent.Signature
	switch {
	case parent.DeclarationKind != token.ILLEGAL && parent.DeclarationKind != method.Token.Type:
		return fmt.Sprintf("Cannot override a %s with a %s", ident.Normalize(parent.DeclarationKind.String()), ident.Normalize(method.Token.Type.String()))
	case method.IsClassMethod != parent.IsClassMethod:
		return `"override" not applicable between class and instance methods`
	case !method.IsConstructor && !overrideTypeMatches(sig.ReturnType, inherited.ReturnType):
		return "Result type doesn't match the inherited method"
	}
	const wrongParams = "Parameter list doesn't match the inherited method"
	if len(sig.Parameters) != len(inherited.Parameters) {
		return wrongParams
	}
	// Inherited contracts and property accessors bind arguments by
	// position in go-dws, so an override may rename parameters.
	for i, param := range sig.Parameters {
		if !overrideTypeMatches(param, inherited.Parameters[i]) {
			return wrongParams
		}
	}
	if parent.IsFinal {
		return fmt.Sprintf(`Method "%s" marked as final. "override" not applicable`, method.Name.Value)
	}
	return ""
}

func (a *Analyzer) checkOverrideOverloadHint(method *ast.FunctionDecl, classType *types.ClassType) {
	methodName := method.Name.Value
	isConstructor := method.IsConstructor
	// Check if there are other overloads of this method/constructor in the
	// effective overload set. The PARENT's set is counted directly (not via
	// the hierarchy lookup, whose constructor-hiding rule would exclude it):
	// an override of a member of an overloaded parent set needs the
	// directive even before its sibling declarations have been analyzed.
	var currentOverloads []*types.MethodInfo
	if isConstructor {
		currentOverloads = append(currentOverloads, classType.GetConstructorOverloads(methodName)...)
	} else {
		currentOverloads = append(currentOverloads, classType.GetMethodOverloads(methodName)...)
	}
	for _, overload := range a.getMethodOverloadsInHierarchy(methodName, classType.Parent) {
		if overload.IsSynthesized || overload.IsConstructor != isConstructor {
			continue
		}
		duplicate := false
		for _, own := range currentOverloads {
			if a.parametersMatch(own.Signature, overload.Signature) {
				duplicate = true
				break
			}
		}
		if !duplicate {
			currentOverloads = append(currentOverloads, overload)
		}
	}

	if len(currentOverloads) > 1 && !method.IsOverload {
		a.addHintAt(method.Token.Pos, "Overloaded method \"%s\" should be marked with the \"overload\" directive [line: %d, column: %d]",
			methodName, method.Token.Pos.Line, method.Token.Pos.Column)
	}
}

// A rejected directive leaves the prototype available for implementation.
func (a *Analyzer) addMethodDirectiveError(method *ast.FunctionDecl, format string) {
	a.addStructuredError(NewInheritanceError(method.Name.Pos(), fmt.Sprintf(format, method.Name.Value)))
}

// ReadMethodDecl checks the nearest inherited name before overload matching.
// A nonvirtual declaration hides a virtual method further up the hierarchy.
func canReintroduceMethod(parent *types.ClassType, method *ast.FunctionDecl) bool {
	for ; parent != nil; parent = parent.Parent {
		// The property compatibility extension keeps a reintroduced
		// descriptor and its accessor available to inherited reads.
		if !method.IsConstructor {
			for _, prop := range parent.Properties {
				if prop.IsReintroduce && (ident.Equal(prop.Name, method.Name.Value) ||
					(prop.ReadKind == types.PropAccessMethod && ident.Equal(prop.ReadSpec, method.Name.Value))) {
					return true
				}
			}
		}
		methods := parent.GetMethodOverloads(method.Name.Value)
		if method.IsConstructor {
			methods = parent.GetConstructorOverloads(method.Name.Value)
		}
		for _, inherited := range methods {
			if !inherited.IsSynthesized {
				return inherited.IsVirtual || inherited.IsOverride || inherited.IsAbstract
			}
		}
	}
	return false
}

// overlapsVirtualMethod reports a declaration that hides an inherited virtual method.
func (a *Analyzer) overlapsVirtualMethod(method *ast.FunctionDecl, class *types.ClassType, signature *types.FunctionType) bool {
	name := ident.Normalize(method.Name.Value)
	if class.Parent == nil || method.ClassName != nil || method.IsOverride || method.IsReintroduce {
		return false
	}
	var inherited *types.MethodInfo
	switch {
	case method.IsConstructor && method.IsOverload:
		// ReadMethodDecl checks the inherited name before matching signatures.
		// An overload can hide a virtual constructor with different parameters.
		inherited = firstDeclaredConstructor(class.Parent, name)
		if inherited != nil && inherited.HasOverloadDirective {
			return false
		}
	case class.OverrideMethods[name] || class.ReintroduceMethods[name]:
		return false
	case method.IsConstructor:
		inherited = a.findMatchingConstructorInParent(name, signature, class.Parent)
	default:
		inherited = a.findMatchingOverloadInParent(name, signature, class.Parent)
	}
	return inherited != nil && (inherited.IsVirtual || inherited.IsOverride)
}

// firstDeclaredConstructor skips implicit constructors introduced for calls.
func firstDeclaredConstructor(class *types.ClassType, name string) *types.MethodInfo {
	for ; class != nil; class = class.Parent {
		for _, ctor := range class.GetConstructorOverloads(name) {
			if !ctor.IsSynthesized {
				return ctor
			}
		}
	}
	return nil
}

// FindStructMember returns the resolved declaration even on a visibility
// error. It counts as a reference in the dictionary in either case.
func (a *Analyzer) checkClassFieldReference(owner *types.ClassType, member *ast.Identifier) bool {
	if owner == nil {
		return true
	}
	a.recordClassFieldUsage(owner, member.Value)
	if vis, ok := owner.FieldVisibility[ident.Normalize(member.Value)]; ok &&
		!a.checkVisibility(owner, vis, member.Value, "field") {
		a.addStructuredError(NewVisibilityScopeError(member.Pos(), member.Value))
		return false
	}
	return true
}

// checkClassMethodReference handles name lookup. Ranked overload calls
// record only the selected declaration after filtering on visibility.
func (a *Analyzer) checkClassMethodReference(owner *types.ClassType, member *ast.Identifier) bool {
	if owner == nil {
		return true
	}
	a.recordClassMethodUsage(owner, member.Value)
	if vis, ok := owner.MethodVisibility[ident.Normalize(member.Value)]; ok &&
		!a.checkVisibility(owner, vis, member.Value, "method") {
		a.addStructuredError(NewVisibilityScopeError(member.Pos(), member.Value))
		return false
	}
	return true
}

// checkVisibility follows TMembersSymbolTable.VisibilityFromScope. A class
// can see private members of another class in the same named unit. Free
// routines and classes declared in a script have no such privilege.
func (a *Analyzer) checkVisibility(memberClass *types.ClassType, visibility int, _, _ string) bool {
	if visibility == int(ast.VisibilityPublic) {
		return true
	}
	if a.currentClass == nil {
		return false
	}
	if a.currentClass == memberClass || (a.unitClasses[a.currentClass] && a.unitClasses[memberClass]) {
		return true
	}
	return visibility == int(ast.VisibilityProtected) && a.isDescendantOf(a.currentClass, memberClass)
}

// validateAbstractClass records the final obligation on the checked class.
// Dynamic construction needs the status of the actual class at runtime.
func (a *Analyzer) validateAbstractClass(classType *types.ClassType) {
	for methodName, isAbstract := range classType.AbstractMethods {
		if isAbstract {
			classType.VirtualMethods[methodName] = true
		}
	}
	// A later part can supply the missing override. An immediate tail is
	// still counted until analyzeClassDecl returns, a deferred tail is not.
	if a.pendingClassMemberDecls[ident.Normalize(classType.Name)] <= 1 && !a.classAncestorsPending(classType) {
		classType.IsAbstract = classType.IsAbstract || a.hasUnimplementedAbstractMethods(classType)
	}
}
