package rt

var objectCalls = objectLibrary()

func (l *Layout) bindObject(f *Function) Builtin {
	if f.Name != "object.assign" {
		return objectCalls.bind(l, f)
	}
	if len(f.Params) != 2 || l.TypeKind(f.Params[0]) != Address || l.TypeKind(f.Return) != Void || l.Types[f.Params[0]].Elem != f.Params[1] {
		return nil
	}
	switch l.TypeKind(f.Params[1]) {
	case Class, Interface, Variant, FunctionKind, MapKind, RecordKind, ArrayKind:
		return func(r *Runtime, args []any) any {
			dst := as[*Cell](args[0])
			r.Assign(dst, args[1])
			return nil
		}
	}
	return nil
}

func objectLibrary() serviceTable {
	s := make(serviceTable)
	s.add("object.check", func(r *Runtime, args []any) any {
		o := as[*Object](args[0])
		if o != nil || !as[bool](args[1]) {
			r.liveObject(o, false)
		}
		return nil
	}, Void, Class, Boolean)
	for _, k := range []Kind{Class, Interface, ClassRefKind} {
		s.add("object.classname", className(k), String, k)
		s.add("object.is", classTest(false), Boolean, k, Integer)
		s.add("object.is", classTest(false), Boolean, k, ClassRefKind)
		s.add("object.implements", classTest(true), Boolean, k, Integer)
		s.add("object.inheritsfrom", classTest(false), Boolean, k, ClassRefKind)
		for _, other := range []Kind{Class, Interface, ClassRefKind} {
			if (k == ClassRefKind) == (other == ClassRefKind) {
				s.add("object.equal", func(_ *Runtime, a []any) any { return a[0] == a[1] }, Boolean, k, other)
			}
		}
	}
	s.add("object.classparent", classParent, ClassRefKind, ClassRefKind)
	for _, k := range []Kind{Class, Interface} {
		s.add("object.free", func(r *Runtime, a []any) any {
			o := as[*Object](a[0])
			r.Free(o)
			return nil
		}, Void, k)
	}
	return s
}

func classTest(direct bool) Builtin {
	return func(r *Runtime, a []any) any {
		var target ID
		switch x := a[1].(type) {
		case ClassRef:
			target = ID(x)
		case int64:
			if x <= 0 || x >= int64(len(r.Types)) {
				return false
			}
			target = ID(x)
		default:
			return false
		}
		return r.Is(a[0], target, direct)
	}
}

func className(k Kind) Builtin {
	return func(r *Runtime, a []any) any {
		if k == ClassRefKind {
			ref := as[ClassRef](a[0])
			if !r.kind(ID(ref), Class) {
				r.Fail("ClassType is nil")
				return nil
			}
			return TextOf(r.Types[ref].Name)
		}
		obj := as[*Object](a[0])
		if !r.liveObject(obj, k == Interface) {
			return nil
		}
		return TextOf(r.Types[obj.Type].Name)
	}
}

func classParent(r *Runtime, a []any) any {
	ref := as[ClassRef](a[0])
	if !r.kind(ID(ref), Class) {
		r.Fail("ClassType is nil")
		return nil
	}
	if parent := r.Types[ref].Parent; parent != 0 {
		return ClassRef(parent)
	}
	return nil
}
