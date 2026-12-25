package runtime

import "github.com/cwbudde/go-dws/internal/types"

// A method pointer owns its captured Self. Helper methods embed the same
// runtime pointer and expose the same receiver.
type boundMethod interface {
	GetSelfObject() Value
}

// A class cast changes dispatch without changing object identity.
type classView interface {
	GetWrappedValue() Value
}

// managedValue selects the storage owned by a wrapper without changing
// what is passed to the callee. A method can be bound to a cast receiver.
func managedValue(value Value) Value {
	for {
		switch v := value.(type) {
		case *VariantValue:
			if v == nil {
				return nil
			}
			value = v.Value
		case *FunctionPointerValue:
			if v == nil {
				return nil
			}
			if v.captures != nil {
				return v.captures
			}
			value = v.SelfObject
		case boundMethod:
			value = v.GetSelfObject()
		case classView:
			value = v.GetWrappedValue()
		default:
			return value
		}
	}
}

// CallbackView supplies a declared signature for nil and unchecked lambdas.
// Copies keep the same activation and captures. An assignment cannot change
// the signature of a callback held by another variable.
func CallbackView(signature *types.FunctionPointerType, value Value) (Value, bool) {
	if signature != nil {
		switch v := value.(type) {
		case *NilValue:
			return &FunctionPointerValue{PointerType: signature}, true
		case *FunctionPointerValue:
			if v != nil && v.PointerType == nil {
				view := *v
				view.PointerType = signature
				return &view, true
			}
		}
	}
	return value, false
}

// StorageView preserves the representation of an existing typed slot
// without acquiring ownership. The store retains the incoming payload.
func StorageView(old, value Value) Value {
	switch current := old.(type) {
	case *FunctionPointerValue:
		if current != nil {
			view, _ := CallbackView(current.PointerType, value)
			return view
		}
	case *VariantValue:
		return BoxVariant(value)
	case *InterfaceInstance:
		if current != nil {
			if view, ok := InterfaceView(current.Interface, value); ok {
				return view
			}
		}
	}
	return value
}

// HoldsObjectReference reports whether a variable directly owns an object
// or interface, including one stored in a Variant. Reentrant variable
// replacement must release this reference before publishing the new one.
func HoldsObjectReference(value Value) bool {
	if v, ok := value.(*VariantValue); ok && v != nil {
		value = v.Value
	}
	switch value.(type) {
	case *InterfaceInstance, *ObjectInstance:
		return true
	}
	return false
}

// HasManagedStorage reports whether a binding must retain the value through
// the reference count manager. Aliases borrow the caller's slot.
func HasManagedStorage(value Value) bool {
	switch managedValue(value).(type) {
	case *ObjectInstance, *InterfaceInstance, *ArrayValue, *RecordValue, *AssociativeArrayValue, *captureSet, *captureCell:
		return true
	}
	return false
}

// Copies of a record or static array get fresh storage. Dynamic array
// aliases share storage. In either case storage owns its contents once,
// from the first binding through the last. Changes to live elements take
// ownership immediately. As with ordinary field writes, the evaluator
// serializes mutations on the owning execution context.
type aggregateOwners struct {
	manager RefCountManager
	count   int
}

func (o *aggregateOwners) retain(mgr RefCountManager) bool {
	o.count++
	if o.count != 1 {
		return false
	}
	o.manager = mgr
	return true
}

func (o *aggregateOwners) release() bool {
	if o.count == 0 {
		return false
	}
	o.count--
	if o.count > 0 {
		return false
	}
	o.manager = nil
	return true
}

func (o aggregateOwners) retainElement(value Value) {
	if o.manager != nil {
		o.manager.IncrementRef(value)
	}
}

func (o aggregateOwners) releaseElement(value Value) {
	if o.manager != nil {
		o.manager.DecrementRef(value)
	}
}

// OwnsElements reports whether removing an element transfers a reference.
func (a *ArrayValue) OwnsElements() bool { return a.owners.manager != nil }

// RetainElement gives a live array ownership of an incoming value.
func (a *ArrayValue) RetainElement(value Value) { a.owners.retainElement(value) }

// ReleaseElement drops ownership of a detached value after a mutation.
func (a *ArrayValue) ReleaseElement(value Value) { a.owners.releaseElement(value) }

func (a *ArrayValue) retainContents(mgr RefCountManager) {
	if a != nil && a.owners.retain(mgr) {
		for _, el := range a.Elements {
			mgr.IncrementRef(el)
		}
	}
}

func (a *ArrayValue) releaseContents(mgr RefCountManager) {
	if a != nil && a.owners.release() {
		var owned []Value
		for _, element := range a.Elements {
			if HasManagedStorage(element) {
				owned = append(owned, element)
			}
		}
		releaseSnapshot(owned, mgr)
	}
}

func (r *RecordValue) retainContents(mgr RefCountManager) {
	if r != nil && r.owners.retain(mgr) {
		for _, field := range r.Fields {
			mgr.IncrementRef(field)
		}
	}
}

func (r *RecordValue) releaseContents(mgr RefCountManager) {
	if r != nil && r.owners.release() {
		var owned []Value
		for _, key := range r.OrderedFieldKeys() {
			if value := r.Fields[key]; HasManagedStorage(value) {
				owned = append(owned, value)
			}
		}
		releaseSnapshot(owned, mgr)
	}
}

// A destructor can clear the same backing array or change a sibling field.
// Iterate a snapshot of the managed slots, preserving reverse release order.
func releaseSnapshot(values []Value, mgr RefCountManager) {
	for i := len(values) - 1; i >= 0; i-- {
		mgr.DecrementRef(values[i])
	}
}

func (a *AssociativeArrayValue) retainContents(mgr RefCountManager) {
	if a == nil || !a.owners.retain(mgr) {
		return
	}
	for i, hash := range a.hashes {
		if hash != 0 {
			mgr.IncrementRef(a.keys[i])
			mgr.IncrementRef(a.values[i])
		}
	}
}

// At last release DWScript drops all keys before all values, in bucket order.
// Taking the entries first also isolates callbacks from the iteration.
func (a *AssociativeArrayValue) releaseContents(mgr RefCountManager) {
	if a == nil || !a.owners.release() {
		return
	}
	keys, values := a.TakeEntries()
	for _, key := range keys {
		mgr.DecrementRef(key)
	}
	for _, value := range values {
		mgr.DecrementRef(value)
	}
}
