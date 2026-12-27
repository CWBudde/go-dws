package rt

// Concat bounds the size of generated strings in UTF-16 code units.
func (r *Runtime) Concat(a, b Text) Text {
	if a.Len() > maxStringUnits-b.Len() {
		r.Fail("Invalid string length")
		return ""
	}
	return a + b
}

// Same compares values whose representation crosses the runtime boundary.
// Sets have value semantics. Bound methods include the receiver identity.
func (r *Runtime) Same(t ID, a, b any) bool {
	switch r.TypeKind(t) {
	case ArrayKind:
		// Empty dynamic arrays carry storage so they can be resized via aliases.
		// DWScript observes them as nil, including after Clear.
		x := as[*Array](a)
		y := as[*Array](b)
		return x == y || ((x == nil || !x.Static && len(x.Cells) == 0) && (y == nil || !y.Static && len(y.Cells) == 0))
	case SetKind:
		x := as[*Set](a)
		y := as[*Set](b)
		return x.Equal(y)
	case FunctionKind:
		x := as[*Closure](a)
		y := as[*Closure](b)
		return sameClosure(x, y)
	case Variant:
		return r.Equal(a, b)
	default:
		return a == b
	}
}

// An inline value stored in a Variant is a snapshot, not an inline slot
// in the enclosing record. The wrapper keeps generic storage from copying
// fields into a previous payload of a different type.
type inlineVariant struct{ value any }

func (v inlineVariant) retain(r *Runtime)  { r.Retain(v.value) }
func (v inlineVariant) release(r *Runtime) { r.Release(v.value) }

func boxInline(v any) any {
	if _, ok := inlineCells(v); ok {
		return inlineVariant{Clone(v)}
	}
	return v
}

func unboxInline(v any) any {
	if box, ok := v.(inlineVariant); ok {
		return box.value
	}
	return v
}

// Convert implements conversions needing storage or dynamic type checks.
// Pure scalar widening and boolean conversions compile directly to LLVM.
func (r *Runtime) Convert(from, to ID, v any) any {
	src := r.TypeKind(from)
	switch r.TypeKind(to) {
	case Variant:
		if src == Interface {
			obj := as[*Object](v)
			return interfaceView{obj}
		}
		return boxInline(v)
	case Integer, Enum:
		return r.IntegerValue(v)
	case Float:
		return r.NumberValue(v)
	case Boolean:
		return booleanValue(v)
	case String:
		return r.StringValue(v)
	case Class, Interface, ClassRefKind:
		if box, ok := v.(interfaceView); ok {
			v, src = box.object, Interface
		}
		if e, ok := v.(*Exception); ok && r.ExceptionIs(e, to) {
			return e
		}
		return r.Cast(v, to, src == Interface)
	default:
		return r.convertAggregate(to, unboxInline(v))
	}
}

func (r *Runtime) convertAggregate(to ID, v any) any {
	if aggregateMatches(to, &r.Types[to], v) {
		return v
	}
	r.Fail("Invalid Variant conversion")
	return nil
}

func aggregateMatches(id ID, d *Type, v any) bool {
	switch x := v.(type) {
	case *Exception, nil:
		return d.Kind == ExceptionKind
	case *Record:
		return d.Kind == RecordKind && x.typ == id
	case *Array:
		return d.Kind == ArrayKind && arrayMatches(d, x)
	case *Set:
		return d.Kind == SetKind
	case *Map:
		return d.Kind == MapKind && x.key == d.Key && x.elem == d.Elem
	default:
		return false
	}
}

func arrayMatches(d *Type, a *Array) bool {
	if a.Elem != d.Elem {
		return false
	}
	if !a.Static {
		return d.Len < 0
	}
	return a.Low == d.Low && int64(len(a.Cells)) == d.Len
}
