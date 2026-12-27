package interp

import (
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// ============================================================================
// Interface Runtime Metadata
// ============================================================================

type InterfaceInfo = runtime.MutableInterfaceInfo

var NewInterfaceInfo = runtime.NewMutableInterfaceInfo

// ============================================================================
// Interface Instance
// ============================================================================

// InterfaceInstance represents a runtime instance of an interface.
type InterfaceInstance = runtime.InterfaceInstance

// NewInterfaceInstance creates a new interface instance wrapping an object.
var NewInterfaceInstance = runtime.NewInterfaceInstance

// ImplementsInterface checks if the object's class implements all methods of the interface.
func ImplementsInterface(ii *InterfaceInstance, iface *InterfaceInfo) bool {
	if ii.Object == nil {
		return false // nil doesn't implement any interface
	}
	concreteClass, ok := ii.Object.Class.(*ClassInfo)
	if !ok {
		return false
	}
	return classImplementsInterface(concreteClass, iface)
}

// ============================================================================
// Helper Functions
// ============================================================================

// classImplementsInterface checks if a class (or its parents) explicitly declares the interface.
func classImplementsInterface(class *ClassInfo, iface *InterfaceInfo) bool {
	// Defensive check: nil class doesn't implement any interface
	if class == nil {
		return false
	}

	// Check if this class explicitly declares the interface
	for _, implementedIface := range class.Interfaces {
		// Direct match: class declares this exact interface
		if implementedIface == iface {
			return true
		}

		// Check if the declared interface inherits from the target interface
		// (interface inheritance compatibility check)
		if interfaceInheritsFrom(implementedIface, iface) {
			return true
		}
	}

	// Check parent class (interfaces are inherited)
	if class.Parent != nil {
		return classImplementsInterface(class.Parent, iface)
	}

	return false
}

// isClassCompatible checks if objClass is the same as or inherits from targetClass.
// This is used for type checking in 'as' operator and other casting operations.
func isClassCompatible(objClass, targetClass *ClassInfo) bool {
	current := objClass
	for current != nil {
		if ident.Equal(current.Name, targetClass.Name) {
			return true
		}
		current = current.Parent
	}
	return false
}

// interfaceInheritsFrom checks if sourceIface inherits from targetIface.
// Returns true if sourceIface is a descendant of targetIface in the interface hierarchy.
func interfaceInheritsFrom(sourceIface *InterfaceInfo, targetIface *InterfaceInfo) bool {
	if sourceIface == nil {
		return false
	}

	// Walk up the interface hierarchy
	current := sourceIface.Parent
	for current != nil {
		if current == targetIface {
			return true
		}
		current = current.Parent
	}

	return false
}

// interfaceIsCompatible checks if one interface is compatible with another.
// An interface is compatible if it implements all methods of the target interface.
func interfaceIsCompatible(source *InterfaceInfo, target *InterfaceInfo) bool {
	targetMethods := target.AllMethods()

	// Check that the source interface has each required method
	for methodName := range targetMethods {
		if !source.HasMethod(methodName) {
			return false
		}
	}

	return true
}

// runDestructorForRefCount runs last-release cleanup on the shared execution context.
func (i *Interpreter) runDestructorForRefCount(obj *ObjectInstance) {
	defer i.suspendOutputException()()
	i.evaluatorInstance.RunAutomaticDestructor(obj, i.ctx)
}

// ============================================================================
// Built-in Interface Registration
// ============================================================================

// registerBuiltinInterfaces registers the IInterface base interface.
func (i *Interpreter) registerBuiltinInterfaces() {
	iinterface := NewInterfaceInfo("IInterface")
	i.typeSystem.RegisterInterface("IInterface", iinterface)
}
