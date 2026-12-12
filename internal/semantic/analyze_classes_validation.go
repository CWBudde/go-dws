package semantic

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// validateMethodSignature validates that an out-of-line method implementation
// signature matches the forward declaration.
func (a *Analyzer) validateMethodSignature(implDecl *ast.FunctionDecl, declaredType *types.FunctionType, className string) error {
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
	isConstructor := method.IsConstructor

	// If method is marked override, validate parent has virtual method with matching signature
	if method.IsOverride {
		if classType.Parent == nil {
			a.addError("method '%s' marked as override, but class has no parent", methodName)
			return
		}

		// Find matching overload in parent class hierarchy
		var parentOverload *types.MethodInfo
		if isConstructor {
			parentOverload = a.findMatchingConstructorInParent(methodName, methodType, classType.Parent)
		} else {
			parentOverload = a.findMatchingOverloadInParent(methodName, methodType, classType.Parent)
		}

		if parentOverload == nil {
			// Check if method/constructor with this name exists at all
			var hasParentMember bool
			if isConstructor {
				hasParentMember = a.hasConstructorWithName(methodName, classType.Parent)
			} else {
				hasParentMember = a.hasMethodWithName(methodName, classType.Parent)
			}

			if hasParentMember {
				// Method/constructor name exists but signature doesn't match any parent overload
				a.addError("method '%s' marked as override, but no matching signature exists in parent class", methodName)
			} else {
				// Method/constructor name doesn't exist at all in parent
				a.addStructuredError(NewInheritanceError(method.Name.Pos(),
					fmt.Sprintf(`No method "%s" found in class: "override" not applicable`, methodName)))
			}
			return
		}

		// Check that parent method/constructor is virtual, override, or abstract
		// Abstract methods are implicitly virtual and can be overridden
		if !parentOverload.IsVirtual && !parentOverload.IsOverride && !parentOverload.IsAbstract {
			a.addMethodDirectiveError(method, `Inherited method "%s" isn't virtual. "override" not applicable`)
			return
		}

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

	if method.IsReintroduce && method.ClassName == nil {
		if !canReintroduceMethod(classType.Parent, method) {
			a.addMethodDirectiveError(method, `Method "%s" isn't overlapping a virtual method`)
		}
	} else if a.overlapsVirtualMethod(method, classType, methodType) {
		pos := method.Name.Pos()
		a.addWarning(`Method "%s" overlaps a virtual method [line: %d, column: %d]`, methodName, pos.Line, pos.Column)
	}
}

// A rejected directive leaves the prototype available for implementation.
func (a *Analyzer) addMethodDirectiveError(method *ast.FunctionDecl, format string) {
	a.addStructuredError(NewInheritanceError(method.Name.Pos(), fmt.Sprintf(format, method.Name.Value)))
	a.recoverableRoutineErrors++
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
	case class.OverrideMethods[name] || class.VirtualMethods[name] || class.ReintroduceMethods[name]:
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

// validateAbstractClass validates abstract class rules:
// 1. Abstract methods can only exist in abstract classes
// 2. Concrete classes must implement all inherited abstract methods
// 3. Abstract methods are implicitly virtual
func (a *Analyzer) validateAbstractClass(classType *types.ClassType) {
	// Rule 1: Classes with abstract methods are implicitly abstract
	// If a class has abstract methods, mark it as abstract automatically
	hasAbstractMethods := false
	for _, isAbstract := range classType.AbstractMethods {
		if isAbstract {
			hasAbstractMethods = true
			break
		}
	}
	if hasAbstractMethods {
		classType.IsAbstract = true
	}

	// Abstract methods are implicitly virtual
	for methodName, isAbstract := range classType.AbstractMethods {
		if isAbstract {
			classType.VirtualMethods[methodName] = true
		}
	}

	// Rule 2: Concrete classes must implement all inherited abstract methods
	// NOTE: We don't report this error during class declaration anymore.
	// Instead, we report it during instantiation (see analyzeNewExpression).
	// This matches DWScript behavior where the error is reported when trying to
	// create an instance, not when declaring the class.
	// The check is still performed in analyzeNewExpression via getUnimplementedAbstractMethods.
}
