package runtime

import (
	"sync"
)

// RefCountManager manages references held by script bindings and their contents.
//
// This interface allows the evaluator to manage object lifecycles without
// importing the interpreter package. Destructor invocation uses a callback
// pattern to avoid circular imports.
type RefCountManager interface {
	// IncrementRef retains the managed contents of a binding.
	// Returns the same value for chaining.
	IncrementRef(val Value) Value

	// DecrementRef decrements the reference count and invokes the destructor
	// callback when the count reaches 0. Returns nil.
	DecrementRef(val Value) Value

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
type DestructorCallback func(obj *ObjectInstance)

// defaultRefCountManager implements RefCountManager with callback-based destructors.
type defaultRefCountManager struct {
	fields             fieldOwners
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
	if m.fields.protected != nil {
		markReachable(m.fields.protected, val)
	}
	return m.retain(val)
}

// retain only updates ownership. The caller decides whether the new
// reference can escape a destructor and affect cycle reachability.
func (m *defaultRefCountManager) retain(val Value) Value {
	storage := managedValue(val)
	switch v := storage.(type) {
	case *captureSet:
		if v.owners.retain(m) {
			m.fields.track(v)
			for _, dep := range v.deps {
				m.retain(dep)
			}
		}
		return val
	case *captureCell:
		v.retain()
		return val
	case *AssociativeArrayValue:
		v.retainContents(m)
		return val
	case *ArrayValue:
		v.retainContents(m)
		return val
	case *RecordValue:
		v.retainContents(m)
		return val
	case *ObjectInstance, *InterfaceInstance:
	default:
		return val
	}

	m.refMu.Lock()
	defer m.refMu.Unlock()

	switch v := storage.(type) {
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
	switch v := managedValue(val).(type) {
	case *captureSet:
		if v.owners.release() {
			m.releaseCaptures(v)
		}
	case *captureCell:
		v.release(m)
	case *ObjectInstance:
		m.ReleaseObject(v)
	case *InterfaceInstance:
		m.ReleaseInterface(v)
	case *AssociativeArrayValue:
		v.releaseContents(m)
	case *ArrayValue:
		v.releaseContents(m)
	case *RecordValue:
		v.releaseContents(m)
	}

	return nil
}

// ReleaseObject drops one reference and claims the final destructor call.
func (m *defaultRefCountManager) ReleaseObject(obj *ObjectInstance) {
	if obj == nil || obj.Destroyed {
		return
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
		m.invokeDestructor(obj)
	}
}

// Detach before releasing the first dependency. A capture can lead
// back to the same closure or run a destructor that publishes a new owner.
func (m *defaultRefCountManager) releaseCaptures(set *captureSet) {
	m.fields.untrackClosure(set)
	set.owners = aggregateOwners{}
	releaseSnapshot(set.deps, m)
}

func (m *defaultRefCountManager) invokeDestructor(obj *ObjectInstance) {
	m.mu.RLock()
	callback := m.destructorCallback
	m.mu.RUnlock()
	if callback != nil {
		callback(obj)
	}
}

// ReleaseInterface decrements ref count for an interface's underlying object.
func (m *defaultRefCountManager) ReleaseInterface(intf *InterfaceInstance) {
	if intf != nil {
		m.ReleaseObject(intf.Object)
	}
}

// WrapInInterface creates an InterfaceInstance and increments the object's ref count.
func (m *defaultRefCountManager) WrapInInterface(iface InterfaceInfo, obj *ObjectInstance) *InterfaceInstance {
	intf := &InterfaceInstance{Interface: iface, Object: obj}
	m.IncrementRef(intf)
	return intf
}

// SetDestructorCallback registers the destructor callback.
func (m *defaultRefCountManager) SetDestructorCallback(callback DestructorCallback) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.destructorCallback = callback
}
