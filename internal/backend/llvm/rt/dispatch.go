package rt

import "fmt"

// ClassRef identifies a class, independently of the static class-of type.
type ClassRef ID

// ClassOf returns the dynamic class of a live instance.
func (r *Runtime) ClassOf(o *Object) ClassRef {
	if !r.liveObject(o, false) {
		return 0
	}
	return ClassRef(o.Type)
}

// Is tests class ancestry and interface membership. For a direct test, only
// interfaces explicitly declared by the class or a superclass qualify.
func (r *Runtime) Is(v any, target ID, direct bool) bool {
	var class ID
	switch x := v.(type) {
	case *Object:
		if x != nil {
			class = x.Type
		}
	case ClassRef:
		class = ID(x)
	}
	if !r.kind(class, Class) {
		return false
	}
	for id := class; id != 0; id = r.Types[id].Parent {
		if !direct && id == target {
			return true
		}
		for _, impl := range r.Types[id].Interfaces {
			if impl.Type == target && (!direct || !impl.Indirect) {
				return true
			}
		}
	}
	return false
}

// Cast checks a conversion without creating a new owner or changing identity.
// Class references convert to class-of types, instances to classes or interfaces.
func (r *Runtime) Cast(v any, target ID, fromInterface bool) any {
	if v == nil {
		return nil
	}
	if !r.valid(target) {
		r.Fail("Invalid cast target")
		return nil
	}
	d := &r.Types[target]
	if d.Kind == ClassRefKind {
		return r.castClassRef(v, d)
	}
	if d.Kind != Class && d.Kind != Interface {
		r.Fail("Invalid cast target")
		return nil
	}
	source := "Variant"
	if o, ok := v.(*Object); ok {
		if o == nil {
			return nil
		}
		if r.Is(o, target, false) {
			return o
		}
		if r.kind(o.Type, Class) {
			source = r.Types[o.Type].Name
		}
	}
	if d.Kind == Interface {
		if fromInterface {
			r.Fail(fmt.Sprintf(`Cannot cast interface of "%s" to interface "%s"`, source, d.Name))
		} else {
			r.Fail(fmt.Sprintf(`Class "%s" does not implement interface "%s"`, source, d.Name))
		}
		return nil
	}
	// A failed instance cast raises an ordinary Exception, unlike interface
	// conversion faults, which are positioned script errors.
	format := `Cannot cast instance of type "%s" to class "%s"`
	if fromInterface {
		format = `Cannot cast interface of "%s" to class "%s"`
	}
	r.Raise(&Exception{Class: "Exception", Message: fmt.Sprintf(format, source, d.Name), Position: r.At})
	return nil
}

func (r *Runtime) castClassRef(v any, target *Type) any {
	source := "Variant"
	if ref, ok := v.(ClassRef); ok {
		if ref == 0 {
			return nil
		}
		if r.Is(ref, target.Elem, false) {
			return ref
		}
		if r.kind(ID(ref), Class) {
			source = r.Types[ref].Name
		}
	}
	r.Fail(fmt.Sprintf(`Cannot cast "%s" to class "%s"`, source, target.Name))
	return nil
}

// Resolve looks up a virtual or interface method, starting at the dynamic
// class. The compiler selected the exact overload. Slots alone can collide
// across declarations, including unrelated interfaces.
func (r *Runtime) Resolve(v any, signature, slot ID, fromInterface bool) ID {
	if !r.routine(signature) || len(r.Functions[signature].Params) == 0 {
		r.Fail("Invalid method signature")
		return 0
	}
	receiver := r.Functions[signature].Params[0]
	class := r.dispatchClass(v, receiver, fromInterface)
	if class == 0 {
		return 0
	}
	for id := class; id != 0; id = r.Types[id].Parent {
		for _, binding := range r.Types[id].Methods {
			if binding.Signature == signature && binding.Slot == slot {
				return binding.Target
			}
		}
	}
	r.Fail("Trying to call an abstract method")
	return 0
}

func (r *Runtime) dispatchClass(v any, receiver ID, fromInterface bool) ID {
	if r.kind(receiver, ClassRefKind) {
		ref, ok := v.(ClassRef)
		switch {
		case !ok && v != nil:
			r.Fail("Invalid method receiver")
		case ref == 0:
			r.Fail("ClassType is nil")
		case !r.kind(ID(ref), Class):
			r.Fail("Invalid class type")
		default:
			return ID(ref)
		}
		return 0
	}
	o, ok := v.(*Object)
	if !ok && v != nil {
		r.Fail("Invalid method receiver")
		return 0
	}
	if !r.liveObject(o, fromInterface) {
		return 0
	}
	return o.Type
}
