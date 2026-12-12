package runtime

import (
	"sync"
)

// RefCountManager manages object and interface reference counting.
//
// This interface allows the evaluator to manage object lifecycles without
// importing the interpreter package. Destructor invocation uses a callback
// pattern to avoid circular imports.
type RefCountManager interface {
	// IncrementRef increments the reference count for an object or interface.
	// Returns the same value for chaining.
	IncrementRef(val Value) Value

	// DecrementRef decrements the reference count and invokes the destructor
	// callback when the count reaches 0. Returns nil.
	DecrementRef(val Value) Value

	// TransferObjectResult moves a Result binding to an unbound expression.
	TransferObjectResult(obj *ObjectInstance)

	// ReleaseObject decrements the reference count if the object is not nil.
	ReleaseObject(obj *ObjectInstance)

	// ReleaseInterface decrements the reference count on the interface's underlying object.
	ReleaseInterface(intf *InterfaceInstance)

	// WrapInInterface creates an InterfaceInstance and increments ref count.
	// Returns a new InterfaceInstance wrapping the object.
	WrapInInterface(iface InterfaceInfo, obj *ObjectInstance) *InterfaceInstance

	// SetDestructorCallback registers the callback invoked when RefCount reaches 0.
	SetDestructorCallback(callback DestructorCallback)
}

// DestructorCallback is invoked when an object's reference count reaches 0.
// The implementation should look up and execute the "Destroy" method if it exists.
type DestructorCallback func(obj *ObjectInstance) error

// defaultRefCountManager implements RefCountManager with callback-based destructors.
type defaultRefCountManager struct {
	destructorCallback DestructorCallback
	mu                 sync.RWMutex // Protects callback
	// refMu guards RefCount mutations made through this manager's methods.
	// Code that mutates ObjectInstance.RefCount directly (single-threaded
	// interpreter paths) is not covered by this lock.
	refMu sync.Mutex
}

// NewRefCountManager creates a default reference count manager.
func NewRefCountManager() RefCountManager {
	return &defaultRefCountManager{}
}

// IncrementRef increments the reference count for an object or interface.
func (m *defaultRefCountManager) IncrementRef(val Value) Value {
	if val == nil {
		return val
	}

	m.refMu.Lock()
	defer m.refMu.Unlock()

	switch v := val.(type) {
	case *ObjectInstance:
		if v != nil {
			v.RefCount++
			v.destructorClaimed = false
		}
	case *InterfaceInstance:
		if v != nil && v.Object != nil {
			v.Object.RefCount++
			v.Object.destructorClaimed = false
		}
	}

	return val
}

// DecrementRef decrements the reference count and calls destructor if it reaches 0.
func (m *defaultRefCountManager) DecrementRef(val Value) Value {
	if val == nil {
		return nil
	}

	var obj *ObjectInstance
	switch v := val.(type) {
	case *ObjectInstance:
		obj = v
	case *InterfaceInstance:
		obj = v.Object
	}

	if obj == nil || obj.Destroyed {
		return nil
	}

	m.refMu.Lock()
	obj.RefCount--
	if obj.RefCount < 0 {
		obj.RefCount = 0
	}
	// Claim the drop to zero exactly once, so concurrent last-releases
	// cannot both invoke the destructor callback.
	reachedZero := obj.RefCount <= 0 && !obj.destructorClaimed
	if reachedZero {
		obj.destructorClaimed = true
	}
	m.refMu.Unlock()

	// Invoke destructor when ref count reaches 0. The callback runs outside
	// refMu so a destructor body that releases other references cannot deadlock.
	if reachedZero {
		m.mu.RLock()
		callback := m.destructorCallback
		m.mu.RUnlock()

		if callback != nil {
			// Ignore error for now - destructor errors are logged by interpreter
			_ = callback(obj)
		}
	}

	return nil
}

// TransferObjectResult leaves the returned object in the same state as a
// constructor expression. The caller can bind it or discard it. In particular,
// zero bindings here must not trigger destruction before the caller uses it.
func (m *defaultRefCountManager) TransferObjectResult(obj *ObjectInstance) {
	m.refMu.Lock()
	defer m.refMu.Unlock()
	if obj != nil && obj.RefCount > 0 {
		obj.RefCount--
	}
}

// ReleaseObject decrements ref count for an object (convenience method).
func (m *defaultRefCountManager) ReleaseObject(obj *ObjectInstance) {
	if obj != nil {
		m.DecrementRef(obj)
	}
}

// ReleaseInterface decrements ref count for an interface's underlying object.
func (m *defaultRefCountManager) ReleaseInterface(intf *InterfaceInstance) {
	if intf != nil {
		m.DecrementRef(intf)
	}
}

// WrapInInterface creates an InterfaceInstance and increments the object's ref count.
func (m *defaultRefCountManager) WrapInInterface(iface InterfaceInfo, obj *ObjectInstance) *InterfaceInstance {
	intf := &InterfaceInstance{
		Interface: iface,
		Object:    obj,
	}
	if obj != nil {
		m.refMu.Lock()
		obj.RefCount++
		obj.destructorClaimed = false
		m.refMu.Unlock()
	}
	return intf
}

// SetDestructorCallback registers the destructor callback.
func (m *defaultRefCountManager) SetDestructorCallback(callback DestructorCallback) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.destructorCallback = callback
}
