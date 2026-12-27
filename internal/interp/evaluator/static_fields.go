package evaluator

import "github.com/cwbudde/go-dws/internal/interp/runtime"

// storeStaticField publishes the replacement before releasing the old value.
// A destructor can inspect or reassign this same class or record variable.
func (e *Evaluator) storeStaticField(fields map[string]Value, key string, value Value) {
	old := fields[key]
	if iface, ok := old.(*runtime.InterfaceInstance); ok {
		if view, ok := runtime.InterfaceView(iface.Interface, value); ok {
			value = view
		}
	}
	value = runtime.CopyValue(value)
	if e.engineState == nil || e.engineState.RefCountManager == nil {
		fields[key] = value
		return
	}
	mgr := e.engineState.RefCountManager
	mgr.IncrementRef(value)
	fields[key] = value
	mgr.DecrementRef(old)
}

// Bind a live alias so that nested calls and destructor writes are visible
// immediately and do not get overwritten when the method returns.
func (e *Evaluator) staticFieldReference(fields map[string]Value, key string) *runtime.ReferenceValue {
	return runtime.NewStorageReference(key, func() (Value, error) {
		return fields[key], nil
	}, func(value Value) error {
		e.storeStaticField(fields, key, value)
		return nil
	})
}
