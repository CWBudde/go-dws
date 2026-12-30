package rt

// Object is shared by every class and interface view of a single instance.
// Ancestor fields precede fields declared on the dynamic class.
type Object struct {
	Fields                []Cell
	refs                  uint64
	Type                  ID
	destroying, destroyed bool
}

// NewObject creates an unretained instance. Each field immediately owns its
// initial value, including any nested dynamic arrays.
func (r *Runtime) NewObject(t ID) *Object {
	if t == 0 {
		r.Fail("ClassType is nil")
		return nil
	}
	if !r.kind(t, Class) {
		r.Fail("Invalid class type")
		return nil
	}

	count := 0
	for id := t; id != 0; id = r.Types[id].Parent {
		count += len(r.Types[id].Fields)
	}
	o := &Object{Type: t, Fields: make([]Cell, count)}
	for id := t; id != 0; id = r.Types[id].Parent {
		fields := r.Types[id].Fields
		count -= len(fields)
		for i, field := range fields {
			value := r.Initial(field.Type)
			if r.Failed() {
				r.Drop(o.Fields)
				return nil
			}
			r.Retain(value)
			o.Fields[count+i].Value = value
		}
	}
	return o
}

// ObjectField returns the owning cell at a declaration-local field index.
func (r *Runtime) ObjectField(o *Object, declaring, index ID) *Cell {
	if !r.liveObject(o, false) {
		return nil
	}
	offset := len(o.Fields)
	for id := o.Type; id != 0; id = r.Types[id].Parent {
		n := len(r.Types[id].Fields)
		offset -= n
		if id == declaring {
			if offset >= 0 && uint64(index) < uint64(n) {
				return &o.Fields[offset+int(index)]
			}
			break
		}
	}
	r.Fail("Invalid object field")
	return nil
}

func (r *Runtime) liveObject(o *Object, fromInterface bool) bool {
	switch {
	case o == nil && fromInterface:
		r.Fail("Interface is nil")
	case o == nil:
		r.Fail("Object not instantiated")
	case o.destroyed:
		r.Fail("Object already destroyed")
	case !r.kind(o.Type, Class):
		r.Fail("Invalid class type")
	default:
		return true
	}
	return false
}

func (o *Object) retain(*Runtime) {
	if o != nil && !o.destroyed {
		o.refs++
	}
}

func (o *Object) release(r *Runtime) {
	if o == nil || o.destroyed || o.refs == 0 {
		return
	}
	o.refs--
	if o.refs == 0 {
		r.Free(o)
	}
}

// Free runs the nearest destructor, whether invoked explicitly or by the
// last release. Self remains usable during the call, including calls to
// inherited methods. A repeated Free from within the destructor is inert.
func (r *Runtime) Free(o *Object) {
	if o == nil || o.destroying || !r.liveObject(o, false) {
		return
	}
	o.destroying = true
	for id := o.Type; id != 0; id = r.Types[id].Parent {
		if destroy := r.Types[id].Destructor; destroy != 0 {
			r.Call(destroy, []any{o})
			break
		}
	}
	o.destroying = false
	o.destroyed = true
	o.refs = 0

	// Script exceptions live in Runtime, so this cleanup runs even when the
	// destructor raised. A field may itself release a reference to Self.
	r.Drop(o.Fields)
	o.Fields = nil
}
