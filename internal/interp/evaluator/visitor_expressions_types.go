package evaluator

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// This file contains visitor methods for type operation expression AST nodes.
// These include 'is' type checking, 'as' type casting, and 'implements' interface checking.

// VisitIsExpression evaluates an 'is' type checking expression.
//
// The 'is' operator has two modes:
// 1. Type checking: `obj is TMyClass` or `obj is IMyInterface`
//   - Returns true if obj is an instance of the class (or derived class)
//   - Returns true if obj's class implements the interface
//   - Returns false for nil objects
//
// 2. Boolean value comparison: `boolExpr is True` or `boolExpr is False`
//   - This variant uses Right expression instead of TargetType
//   - Compares two values as booleans using variant-to-bool coercion
func (e *Evaluator) VisitIsExpression(node *ast.IsExpression, ctx *ExecutionContext) Value {
	// Check if this is a boolean value comparison (expr.Right is set)
	// or a type check (expr.TargetType is set)
	rightExpression := node.Right
	targetName := ""
	if info := e.SemanticInfo(); info != nil {
		var resolved types.Type
		if node.TargetType != nil {
			resolved = info.GetResolvedType(node.TargetType)
		} else if node.Right != nil {
			resolved = info.GetResolvedType(node.Right)
		}
		if resolved != nil {
			switch target := types.GetUnderlyingType(resolved).(type) {
			case *types.ClassOfType:
				targetName = target.ClassType.Name
			case *types.InterfaceType:
				targetName = target.Name
			}
		}
	}
	if rightExpression != nil && targetName == "" {
		// Boolean value comparison: left is right
		// This is essentially checking if left == right for boolean values
		left := e.Eval(node.Left, ctx)
		if isError(left) {
			return left
		}

		right := e.Eval(rightExpression, ctx)
		if isError(right) {
			return right
		}

		// Convert both to boolean values using VariantToBool
		leftBool := VariantToBool(left)
		rightBool := VariantToBool(right)

		return &runtime.BooleanValue{Value: leftBool == rightBool}
	}

	// Type checking mode
	// Evaluate the left expression (the object to check)
	left := e.Eval(node.Left, ctx)
	if isError(left) {
		return left
	}

	// Handle nil - nil is not an instance of any type
	if left == nil || runtime.KindOf(left) == runtime.KindNil {
		return &runtime.BooleanValue{Value: false}
	}

	// Like AS, IS checks the declared target class without evaluating its RHS.
	if targetName == "" {
		if annotation, ok := node.TargetType.(*ast.TypeAnnotation); ok {
			targetName = annotation.Name
		} else {
			return e.newError(node, "cannot determine target type")
		}
	}

	// Migrated from adapter.CheckType() to direct ClassMetadata usage
	result := e.checkType(left, targetName)
	return &runtime.BooleanValue{Value: result}
}

// VisitAsExpression evaluates an 'as' type casting expression.
// Runtime type casting with interface wrapping/unwrapping.
//
// The 'as' operator performs type casting with the following behaviors:
// 1. nil -> any type: returns nil (nil can be cast to any class or interface)
// 2. interface -> class: extracts underlying object (validates class hierarchy)
// 3. interface -> interface: creates new interface wrapper (validates implementation)
// 4. object -> class: validates class hierarchy (returns same object if valid)
// 5. object -> interface: creates interface wrapper (validates implementation)
//
// If the cast is invalid, returns an error that should be raised as an exception.
func (e *Evaluator) VisitAsExpression(node *ast.AsExpression, ctx *ExecutionContext) Value {
	// Evaluate the left expression (the object to cast)
	left := e.Eval(node.Left, ctx)
	if isError(left) {
		return left
	}
	if ctx.Exception() != nil {
		return &runtime.NilValue{}
	}

	// Compilation chooses a caster from the declared result type and discards
	// the RHS expression. A metaclass variable/factory must never execute here.
	targetTypeName := ""
	if info := e.SemanticInfo(); info != nil {
		if resolved := info.GetResolvedType(node); resolved != nil {
			switch target := types.GetUnderlyingType(resolved).(type) {
			case *types.ClassOfType:
				targetTypeName = target.ClassType.Name
				if _, alias := resolved.(*types.TypeAlias); alias {
					targetTypeName = resolved.String()
				}
			case *types.ClassType:
				targetTypeName = target.Name
			case *types.InterfaceType:
				targetTypeName = target.Name
			default:
				targetTypeName = target.String()
			}
		}
	}
	if targetTypeName == "" {
		if annotation, ok := node.TargetType.(*ast.TypeAnnotation); ok {
			targetTypeName = annotation.Name
		} else {
			return e.newError(node, "cannot determine target type")
		}
	}

	// Use evaluator's castType helper which handles:
	// - nil casting
	// - interface-to-class casting (unwrapping)
	// - interface-to-interface casting (re-wrapping)
	// - object-to-class casting (hierarchy validation)
	// - object-to-interface casting (wrapping)
	result, err := e.castType(left, targetTypeName, node, ctx)
	if err != nil {
		e.raiseTypeCastException(err.Error(), node, ctx)
		return nil
	}

	return result
}

// VisitImplementsExpression evaluates an 'implements' interface checking expression.
// Interface implementation verification.
//
// The 'implements' operator checks if a class/object implements an interface:
// - obj implements IInterface -> Boolean (object instance)
// - TClass implements IInterface -> Boolean (class type reference)
// - ClassVar implements IInterface -> Boolean (metaclass variable)
//
// Returns true if the class implements the interface, false otherwise.
// Unlike 'is' which checks class hierarchy too, 'implements' only checks interfaces.
func (e *Evaluator) VisitImplementsExpression(node *ast.ImplementsExpression, ctx *ExecutionContext) Value {
	// Evaluate the left expression (the object or class to check)
	left := e.Eval(node.Left, ctx)
	if isError(left) || ctx.Exception() != nil {
		return left
	}

	// A nil receiver skips evaluation of the interface operand.
	if left == nil || runtime.KindOf(left) == runtime.KindNil {
		return &runtime.BooleanValue{Value: false}
	}
	targetInterfaceName := ""
	if node.Right != nil {
		value := e.Eval(node.Right, ctx)
		if isError(value) || ctx.Exception() != nil {
			return value
		}
		iface, ok := types.GetUnderlyingType(e.resolvedSemanticType(node.Right)).(*types.InterfaceType)
		if !ok {
			return e.newError(node, "cannot determine target interface type")
		}
		targetInterfaceName = iface.Name
	} else {
		annotation, ok := node.TargetType.(*ast.TypeAnnotation)
		if !ok {
			return e.newError(node, "cannot determine target interface type")
		}
		targetInterfaceName = annotation.Name
		if target, err := e.resolveTypeName(targetInterfaceName, ctx); err == nil {
			if iface, ok := types.GetUnderlyingType(target).(*types.InterfaceType); ok {
				targetInterfaceName = iface.Name
			}
		}
	}
	result, err := e.checkImplements(left, targetInterfaceName)
	if err != nil {
		return e.newError(node, "%s", err.Error())
	}

	return &runtime.BooleanValue{Value: result}
}

// checkType checks if a value is an instance of a specific type.
// Migrated from adapter.CheckType() to use ClassMetadata directly.
//
// This implements the 'is' operator type checking with:
// - Class hierarchy traversal (obj is TMyClass checks class and parent classes)
// - Interface implementation checking (obj is IMyInterface checks if class implements it)
func (e *Evaluator) checkType(obj Value, typeName string) bool {
	// Handle nil - nil is not an instance of any type
	if obj == nil || runtime.KindOf(obj) == runtime.KindNil {
		return false
	}

	// Get the class metadata from the object
	// For ObjectInstance, we access Class.Metadata
	// For InterfaceInstance, we access Object.Class.Metadata
	classMeta := e.getClassMetadataFromValue(obj)
	if classMeta == nil {
		return false
	}

	// Check if the object's class matches (case-insensitive)
	if ident.Equal(classMeta.Name, typeName) {
		return true
	}

	// Check parent class hierarchy
	current := classMeta.Parent
	for current != nil {
		if ident.Equal(current.Name, typeName) {
			return true
		}
		current = current.Parent
	}

	// Check if the target is an interface and if the object's class implements it
	if e.typeSystem.HasInterface(typeName) {
		return e.classImplementsInterface(classMeta, typeName)
	}

	return false
}

// getClassMetadataFromValue extracts ClassMetadata from a value.
func (e *Evaluator) getClassMetadataFromValue(obj Value) *runtime.ClassMetadata {
	// Inline metadata extraction (was e.adapter.GetClassMetadataFromValue)
	// Try ObjectValue interface first (most common case)
	if objVal, ok := obj.(ObjectValue); ok {
		// Use ClassName to get the class name, then lookup via TypeSystem
		className := objVal.ClassName()
		if classInfo := e.typeSystem.LookupClass(className); classInfo != nil {
			// ClassInfo in TypeSystem should have GetMetadata() method
			if metadataProvider, ok := classInfo.(interface{ GetMetadata() *runtime.ClassMetadata }); ok {
				return metadataProvider.GetMetadata()
			}
		}
	}
	return nil
}

// classImplementsInterface checks if a class implements an interface.
func (e *Evaluator) classImplementsInterface(classMeta *runtime.ClassMetadata, interfaceName string) bool {
	if classMeta == nil {
		return false
	}

	// Resolve target interface info for inheritance checks (may be nil if not registered yet)
	var targetInterface runtime.IInterfaceInfo
	if ifaceAny := e.typeSystem.LookupInterface(interfaceName); ifaceAny != nil {
		targetInterface = ifaceAny
	}

	// Check if this class explicitly declares the interface
	for _, ifaceName := range classMeta.Interfaces {
		if ident.Equal(ifaceName, interfaceName) {
			return true
		}

		// Check interface inheritance: implemented interface can satisfy parent interfaces
		if targetInterface != nil && e.interfaceInheritsFrom(ifaceName, targetInterface) {
			return true
		}
	}

	// Check parent class (interfaces are inherited)
	if classMeta.Parent != nil {
		return e.classImplementsInterface(classMeta.Parent, interfaceName)
	}

	return false
}

// interfaceInheritsFrom checks if the interface identified by sourceName inherits from targetIface.
func (e *Evaluator) interfaceInheritsFrom(sourceName string, targetIface runtime.IInterfaceInfo) bool {
	if targetIface == nil || e.typeSystem == nil {
		return false
	}

	ifaceAny := e.typeSystem.LookupInterface(sourceName)
	if ifaceAny == nil {
		return false
	}
	// All registered interfaces support the built-in root, including declarations
	// without an explicit parent. The implements operator uses a separate,
	// explicit-declaration check and does not gain this implicit relationship.
	if ident.Equal(targetIface.GetName(), "IInterface") {
		return true
	}

	var ifaceInfo runtime.IInterfaceInfo = ifaceAny

	for current := ifaceInfo; current != nil; current = current.GetParent() {
		if current == targetIface || ident.Equal(current.GetName(), targetIface.GetName()) {
			return true
		}
	}

	return false
}

// checkImplements checks if a value implements an interface.
//
// This implements the 'implements' operator which checks EXPLICIT interface implementations:
// - Does NOT check interface inheritance (differs from 'is' operator)
// - Returns (bool, error) where error is only for unknown interfaces
func (e *Evaluator) checkImplements(obj Value, interfaceName string) (bool, error) {
	// 1. Handle nil - nil implements no interfaces
	if obj == nil || runtime.KindOf(obj) == runtime.KindNil {
		return false, nil
	}

	// 2. Extract ClassMetadata - handle ObjectValue, ClassValue, ClassInfoValue
	var classMeta *runtime.ClassMetadata

	// Try ObjectValue first (most common case)
	classMeta = e.getClassMetadataFromValue(obj)
	// Class aliases are represented by type metadata instead of class values.
	if alias, ok := obj.(*runtime.TypeMetaValue); ok {
		if classType, ok := types.GetUnderlyingType(alias.TypeInfo).(*types.ClassType); ok {
			if classInfo := e.typeSystem.LookupClass(classType.Name); classInfo != nil {
				classMeta = classInfo.GetMetadata()
			}
		}
	}

	// If that didn't work, check if it's a ClassValue or ClassInfoValue
	// These types are in internal/interp, so we check by interface
	if classMeta == nil {
		// Try to extract class name using GetClassName() method
		// Both ClassValue and ClassInfoValue implement this interface
		if classNameGetter, ok := obj.(interface{ GetClassName() string }); ok {
			className := classNameGetter.GetClassName()
			if className != "" {
				// Look up the class in TypeSystem to get metadata
				if classInfo := e.typeSystem.LookupClass(className); classInfo != nil {
					if metadataProvider, ok := classInfo.(interface{ GetMetadata() *runtime.ClassMetadata }); ok {
						classMeta = metadataProvider.GetMetadata()
					}
				}
			}
		}
	}

	if classMeta == nil {
		// Guard against nil metadata (e.g., uninitialized metaclass variables)
		// Return false, not error - this matches adapter behavior
		return false, nil
	}

	// 3. Check if interface exists in TypeSystem
	if !e.typeSystem.HasInterface(interfaceName) {
		return false, fmt.Errorf("interface '%s' not found", interfaceName)
	}

	// 4. Check implementation using metadata traversal
	return e.classImplementsInterfaceExplicitly(classMeta, interfaceName), nil
}

// classImplementsInterfaceExplicitly checks if a class explicitly implements an interface.
//
// This is separate from classImplementsInterface() because:
// - classImplementsInterface() (for 'is' operator) - WILL check interface inheritance when implemented
// - classImplementsInterfaceExplicitly() (for 'implements' operator) - will NOT check interface inheritance
func (e *Evaluator) classImplementsInterfaceExplicitly(classMeta *runtime.ClassMetadata, interfaceName string) bool {
	if classMeta == nil {
		return false
	}

	// Check if this class explicitly declares the interface
	for _, ifaceName := range classMeta.Interfaces {
		if ident.Equal(ifaceName, interfaceName) {
			return true
		}
		// Note: Does NOT check interface inheritance (explicit declarations only)
		// This differs from classImplementsInterface() used by 'is' operator
	}

	// Recursively check parent class
	if classMeta.Parent != nil {
		return e.classImplementsInterfaceExplicitly(classMeta.Parent, interfaceName)
	}

	return false
}

// castType performs type casting for the 'as' operator.
//
// Handles:
// 1. Variant → primitive types (using existing cast helpers)
// 2. nil → any type (returns nil)
// 3. interface → class (extract + validate)
// 4. interface → interface (rewrap + validate)
// 5. object → class (validate hierarchy)
// 6. object → interface (wrap + validate)
//
// Returns (Value, error) - does NOT raise exceptions.
func (e *Evaluator) castType(obj Value, typeName string, node ast.Node, ctx *ExecutionContext) (Value, error) {
	// Runtime registries use declaration names, so resolve aliases before lookup.
	if !e.typeSystem.HasClass(typeName) && !e.typeSystem.HasInterface(typeName) {
		if resolved, err := e.resolveTypeName(typeName, ctx); err == nil && resolved != nil {
			switch target := types.GetUnderlyingType(resolved).(type) {
			case *types.ClassType:
				typeName = target.Name
			case *types.InterfaceType:
				typeName = target.Name
			}
		}
	}
	targetLower := ident.Normalize(typeName)

	// Handle variant-specific casting to primitive types
	if variantVal, ok := obj.(VariantAccessor); ok {
		switch targetLower {
		case "integer":
			result := e.castToInteger(variantVal.GetVariantValue())
			if isError(result) {
				return nil, fmt.Errorf("%s", result.String())
			}
			return result, nil
		case "float":
			result := e.castToFloat(variantVal.GetVariantValue())
			if isError(result) {
				return nil, fmt.Errorf("%s", result.String())
			}
			return result, nil
		case "string":
			result := e.castToString(variantVal.GetVariantValue())
			return result, nil
		case "boolean":
			result := e.castToBoolean(variantVal.GetVariantValue())
			if isError(result) {
				return nil, fmt.Errorf("%s", result.String())
			}
			return result, nil
		case "variant":
			return obj, nil
		}

		// For class/interface targets, unwrap and continue
		obj = variantVal.GetVariantValue()
		if obj == nil {
			obj = &runtime.NilValue{}
		}
	}

	// A static class cast (e.g. `TTest(nil)`) only narrows the compile-time view of
	// the value; `as` reinterprets the runtime instance, so unwrap the static view
	// first and continue with the underlying reference.
	if typeCastVal, ok := obj.(TypeCastAccessor); ok {
		obj = typeCastVal.GetWrappedValue()
		if obj == nil {
			obj = &runtime.NilValue{}
		}
	}

	// Handle nil - nil can be cast to any type
	if _, isNil := obj.(*runtime.NilValue); isNil {
		if e.typeSystem.HasInterface(typeName) {
			return e.createInterfaceWrapper(typeName, nil, ctx)
		}
		return &runtime.NilValue{}, nil
	}

	// Handle metaclass ('class of X') casting: casting one class reference to another
	// metaclass type (e.g. `ClassType as TBaseTemplateClass`). The runtime class is
	// unchanged; only the static type view changes, so the reference is returned as-is
	// once the referenced classes are validated to be hierarchy-related.
	if classMetaVal, ok := obj.(ClassMetaValue); ok {
		targetClassName := typeName
		if resolved, rerr := e.resolveTypeName(typeName, ctx); rerr == nil && resolved != nil {
			if classOf, ok := types.GetUnderlyingType(resolved).(*types.ClassOfType); ok && classOf.ClassType != nil {
				targetClassName = classOf.ClassType.Name
			}
		}
		if e.typeSystem.HasClass(targetClassName) {
			sourceMeta, serr := e.lookupClassMetadataByName(classMetaVal.GetClassName())
			targetMeta, terr := e.lookupClassMetadataByName(targetClassName)
			if serr == nil && terr == nil {
				if e.isClassHierarchyCompatible(sourceMeta, targetMeta) || e.isClassHierarchyCompatible(targetMeta, sourceMeta) {
					return obj, nil
				}
				return nil, fmt.Errorf("Cannot cast \"%s\" to class \"%s\"", sourceMeta.Name, typeName)
			}
		}
	}

	// Handle interface-to-object/interface casting
	if ifaceVal, ok := obj.(InterfaceInstanceValue); ok {
		underlyingObjVal := ifaceVal.GetUnderlyingObjectValue()

		// Check if target is a class via TypeSystem
		if e.typeSystem.HasClass(typeName) {
			// Interface-to-class casting: extract the underlying object
			if underlyingObjVal == nil {
				return nil, fmt.Errorf("cannot cast nil interface to class '%s'", typeName)
			}

			// Get the underlying object's class metadata
			underlyingClassMeta := e.getClassMetadataFromValue(underlyingObjVal)
			if underlyingClassMeta == nil {
				return nil, fmt.Errorf("cannot extract class metadata from interface underlying object")
			}

			// Check if the underlying object's class is compatible with the target class
			targetClassMeta, err := e.lookupClassMetadataByName(typeName)
			if err != nil {
				return nil, err
			}
			if !e.isClassHierarchyCompatible(underlyingClassMeta, targetClassMeta) {
				return nil, fmt.Errorf("cannot cast interface of \"%s\" to class \"%s\"", underlyingClassMeta.Name, typeName)
			}

			// Cast is valid - return the underlying object
			return underlyingObjVal, nil
		}

		// Check if target is an interface
		if e.typeSystem.HasInterface(typeName) {
			// Interface-to-interface casting
			if underlyingObjVal == nil {
				// DWScript: nil interface cast to interface yields nil interface wrapper
				nilWrapper, err := e.createInterfaceWrapper(typeName, nil, ctx)
				if err != nil {
					return nil, err
				}
				return nilWrapper, nil
			}

			// Check if the underlying object's class implements the target interface
			underlyingClassMeta := e.getClassMetadataFromValue(underlyingObjVal)
			if underlyingClassMeta == nil {
				return nil, fmt.Errorf("cannot extract class metadata from interface underlying object")
			}

			if !e.classImplementsInterface(underlyingClassMeta, typeName) {
				return nil, fmt.Errorf("cannot cast interface of \"%s\" to interface \"%s\"", underlyingClassMeta.Name, typeName)
			}

			// Create and return new interface instance
			wrapper, err := e.createInterfaceWrapper(typeName, underlyingObjVal, ctx)
			if err != nil {
				return nil, err
			}
			return wrapper, nil
		}

		return nil, fmt.Errorf("type '%s' not found (neither class nor interface)", typeName)
	}

	// Handle object casting - inline type assertion (was e.adapter.GetObjectInstanceFromValue)
	if _, ok := obj.(ObjectValue); !ok {
		return nil, fmt.Errorf("'as' operator requires object instance, got %s", obj.Type())
	}

	// Try class-to-class casting first via TypeSystem
	if e.typeSystem.HasClass(typeName) {
		// Get the object's class metadata
		objClassMeta := e.getClassMetadataFromValue(obj)
		if objClassMeta == nil {
			return nil, fmt.Errorf("cannot extract class metadata from object")
		}

		// Validate that the object's actual runtime type is compatible with the target
		targetClassMeta, err := e.lookupClassMetadataByName(typeName)
		if err != nil {
			return nil, err
		}
		if !e.isClassHierarchyCompatible(objClassMeta, targetClassMeta) {
			return nil, fmt.Errorf("Cannot cast instance of type \"%s\" to class \"%s\"", objClassMeta.Name, typeName)
		}

		// Cast is valid - return the same object
		return obj, nil
	}

	// Try interface casting
	if e.typeSystem.HasInterface(typeName) {
		// Get the object's class metadata
		objClassMeta := e.getClassMetadataFromValue(obj)
		if objClassMeta == nil {
			return nil, fmt.Errorf("cannot extract class metadata from object")
		}

		// Validate that the object's class implements the interface
		if !e.classImplementsInterface(objClassMeta, typeName) {
			return nil, fmt.Errorf("class \"%s\" does not implement interface \"%s\"", objClassMeta.Name, typeName)
		}

		// Create and return the interface instance
		wrapper, err := e.createInterfaceWrapper(typeName, obj, ctx)
		if err != nil {
			return nil, err
		}
		return wrapper, nil
	}

	return nil, fmt.Errorf("type '%s' not found (neither class nor interface)", typeName)
}

// isClassHierarchyCompatible checks if a class is compatible with a target class.
// Returns true if sourceClass is the same as or a descendant of targetClass.
func (e *Evaluator) isClassHierarchyCompatible(sourceClass, targetClass interface{}) bool {
	// Extract ClassMetadata if we have a generic interface
	var sourceMeta *runtime.ClassMetadata
	var targetMeta *runtime.ClassMetadata

	if sm, ok := sourceClass.(*runtime.ClassMetadata); ok {
		sourceMeta = sm
	} else {
		return false
	}

	if tm, ok := targetClass.(*runtime.ClassMetadata); ok {
		targetMeta = tm
	} else {
		return false
	}

	// Check if source class is the same as or descended from target class
	current := sourceMeta
	for current != nil {
		if ident.Equal(current.Name, targetMeta.Name) {
			return true
		}
		current = current.Parent
	}

	return false
}

func (e *Evaluator) lookupClassMetadataByName(className string) (*runtime.ClassMetadata, error) {
	classInfo := e.typeSystem.LookupClass(className)
	if classInfo == nil {
		return nil, fmt.Errorf("class '%s' not found", className)
	}

	if meta := classInfo.GetMetadata(); meta != nil {
		return meta, nil
	}

	return nil, fmt.Errorf("could not extract class metadata for '%s'", className)
}

// createInterfaceWrapper creates an InterfaceInstance wrapper for the given interface name and object.
// Returns the InterfaceInstance wrapper or error if interface not found.
func (e *Evaluator) createInterfaceWrapper(interfaceName string, obj Value, ctx *ExecutionContext) (Value, error) {
	// Look up the interface via TypeSystem
	ifaceInfoAny := e.typeSystem.LookupInterface(interfaceName)
	if ifaceInfoAny == nil {
		return nil, fmt.Errorf("interface '%s' not found", interfaceName)
	}

	ifaceInfo := ifaceInfoAny

	// Handle nil object case
	if obj == nil {
		return runtime.NewInterfaceInstance(ifaceInfo, nil), nil
	}

	// Extract ObjectInstance from the object
	objInstance, ok := obj.(*runtime.ObjectInstance)
	if !ok {
		return nil, fmt.Errorf("cannot create interface wrapper for non-object type: %s", obj.Type())
	}

	view := &runtime.InterfaceInstance{Interface: ifaceInfo, Object: objInstance}
	ctx.HoldTemporary(view)
	return view, nil
}
