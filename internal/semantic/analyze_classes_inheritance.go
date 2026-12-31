package semantic

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// ============================================================================
// Class Inheritance Analysis
// ============================================================================

// inheritParentConstructors copies accessible parent constructors to a child class.
// In DWScript, child classes inherit parent constructors if the child doesn't declare any.
// Only public and protected constructors are inherited (private constructors are not).
func (a *Analyzer) inheritParentConstructors(childClass *types.ClassType, parentClass *types.ClassType) {
	// Iterate through all parent constructor overloads
	for ctorName, overloads := range parentClass.ConstructorOverloads {
		for _, parentCtor := range overloads {
			// Private constructors are not inherited
			visibility := ast.Visibility(parentCtor.Visibility)
			if visibility == ast.VisibilityPrivate {
				continue
			}

			// Only the result changes when an inherited constructor is
			// read through the child. Keep its original declaring class,
			// checked parameter metadata and link to an out-of-line body.
			signature := *parentCtor.Signature
			signature.ReturnType = childClass
			a.semanticInfo.LinkOverloadDeclaration(&signature, parentCtor.Signature)
			view := *parentCtor
			view.Signature = &signature
			view.IsVirtual = parentCtor.IsVirtual || parentCtor.IsOverride
			view.IsOverride, view.IsForwarded = false, false
			childClass.AddConstructorOverload(ctorName, &view)
		}
	}

	// If no constructors were inherited (all were private), generate implicit default
	if len(childClass.Constructors) == 0 && len(childClass.ConstructorOverloads) == 0 {
		a.synthesizeDefaultConstructor(childClass)
	}
}

// A root without an accessible constructor can still allocate a plain
// instance. Overloaded names never receive a fabricated local declaration.
func (a *Analyzer) synthesizeDefaultConstructor(classType *types.ClassType) {
	sig := types.NewFunctionType(nil, classType)
	sig.Name, sig.IsConstructor = "Create", true
	classType.AddConstructorOverload(sig.Name, &types.MethodInfo{
		Signature: sig, IsSynthesized: true, Visibility: int(ast.VisibilityPublic),
	})
}

// checkMethodOverriding checks if overridden methods have compatible signatures.
func (a *Analyzer) checkMethodOverriding(class, parent *types.ClassType) {
	// Check MethodOverloads instead of Methods to access overload directive information
	for methodName, childOverloads := range class.MethodOverloads {
		// Check each overload in the child class
		for _, childMethod := range childOverloads {
			// Case 1: Method marked as 'override' - signature validation is handled
			// by validateVirtualOverride() which searches ALL parent overloads using
			// findMatchingOverloadInParent(). Skip here to avoid redundant checking.
			if childMethod.IsOverride {
				continue
			}

			// Case 2: Method has 'overload' directive (without 'override') - it's adding
			// to the overload set, not replacing/overriding the parent.
			// No signature compatibility check needed.
			if childMethod.HasOverloadDirective {
				continue
			}

			// A new parameter list hides inherited methods. Keep the existing
			// return-type check when the parameters are identical.
			parentMethodType, found := parent.GetMethod(methodName)
			if !found {
				// New method in child class - OK
				continue
			}

			childMethodType := childMethod.Signature
			if a.parametersMatch(childMethodType, parentMethodType) && !childMethodType.Equals(parentMethodType) {
				a.addError("method '%s' signature mismatch in class '%s': expected %s, got %s",
					methodName, class.Name, parentMethodType.String(), childMethodType.String())
			}
		}
	}
}
