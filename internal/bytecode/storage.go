package bytecode

import (
	"fmt"
	"unicode/utf8"

	"github.com/cwbudde/go-dws/internal/backend/compiled/rt"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/ir"
)

// A handle transports a compiled address or aggregate through a typed
// register. Scalar registers keep the evaluator's concrete runtime values.
type handle struct{ payload any }

func (h *handle) Type() string   { return "REFERENCE" }
func (h *handle) String() string { return "<reference>" }

// Keep the declared Variant boundary even when its payload is scalar.
// A fresh Variant differs from an explicitly boxed script nil.
func typed(t ir.Type, v runtime.Value) runtime.Value {
	if t != ir.Variant {
		return v
	}
	if _, empty := v.(*runtime.NilValue); empty {
		return runtime.BoxVariant(nil)
	}
	return runtime.BoxVariant(v)
}

func wrap(v any) runtime.Value {
	switch x := v.(type) {
	case rt.Null:
		return &runtime.NullValue{}
	case rt.Text:
		return &runtime.StringValue{Value: x.String()}
	case nil, int64, float64, bool:
		return literal(x)
	default:
		return &handle{payload: x}
	}
}

func raw(v runtime.Value) any {
	switch x := v.(type) {
	case *runtime.IntegerValue:
		return x.Value
	case *runtime.FloatValue:
		return x.Value
	case *runtime.BooleanValue:
		return x.Value
	case *runtime.StringValue:
		return rt.TextOf(x.Value)
	case *runtime.NullValue:
		return rt.Null{}
	case *runtime.VariantValue:
		return raw(x.Value)
	case *handle:
		return x.payload
	default:
		return nil
	}
}

func (m *machine) address(v runtime.Value) *rt.Cell {
	c, ok := raw(v).(*rt.Cell)
	if !ok {
		m.err = fmt.Errorf("bytecode: expected an address, got %T", v)
	}
	return c
}

func (m *machine) storage(f *frame, in *operation) runtime.Value {
	dst := uint32(f.fn.slots[in.dst])
	switch in.op {
	case ir.OpGlobal:
		return wrap(&m.store.Globals[in.index])
	case ir.OpAlloc:
		return wrap(m.store.NewCell(m.store.Types[dst].Elem))
	case ir.OpArray:
		n := m.store.Types[dst].Len
		if len(in.args) != 0 {
			n = m.store.IntegerValue(raw(f.slots[in.args[0]]))
		}
		return wrap(m.store.NewArray(dst, n))
	}
	base := f.slots[in.args[0]]
	switch in.op {
	case ir.OpLoad:
		return wrap(m.store.Load(m.address(base)))
	case ir.OpStore:
		m.store.Store(m.address(base), raw(f.slots[in.args[1]]))
	case ir.OpIndex, ir.OpField:
		return m.project(f, in, raw(base))
	case ir.OpLen:
		return literal(length(base))
	case ir.OpRetain:
		m.store.Retain(raw(base))
	case ir.OpRelease:
		m.store.Release(raw(base))
	default:
		m.err = fmt.Errorf("bytecode: unknown opcode %d", in.op)
	}
	return nil
}

func (m *machine) construct(f *frame, in *operation) runtime.Value {
	t := uint32(f.fn.slots[in.dst])
	if in.op == ir.OpClassRef {
		if len(in.args) == 0 {
			return wrap(rt.ClassRef(m.store.Types[t].Elem))
		}
		o, ok := raw(f.slots[in.args[0]]).(*rt.Object)
		if !ok {
			m.store.Fail("Object not instantiated")
			return nil
		}
		return wrap(m.store.ClassOf(o))
	}
	if m.store.TypeKind(t) != rt.Class {
		return wrap(m.store.Initial(t))
	}
	if len(in.args) != 0 {
		ref, ok := raw(f.slots[in.args[0]]).(rt.ClassRef)
		if !ok {
			m.store.Fail("ClassType is nil")
			return nil
		}
		t = uint32(ref)
	}
	return wrap(m.store.NewObject(t))
}

func (m *machine) project(f *frame, in *operation, base any) runtime.Value {
	t := uint32(f.fn.slots[in.args[0]])
	if m.store.TypeKind(t) == rt.Address {
		t = m.store.Types[t].Elem
	}
	if in.op == ir.OpField {
		return wrap(m.store.Field(base, t, in.index))
	}
	key := raw(f.slots[in.args[1]])
	if m.store.TypeKind(t) == rt.MapKind {
		return wrap(m.store.MapIndex(base, key, m.store.Types[t].Elem))
	}
	return wrap(m.store.Index(base, m.store.IntegerValue(key)))
}

func length(v runtime.Value) int64 {
	if text, ok := v.(*runtime.StringValue); ok {
		return int64(utf8.RuneCountInString(text.Value))
	}
	switch x := raw(v).(type) {
	case *rt.Array:
		if x != nil {
			return int64(len(x.Cells))
		}
	case *rt.Map:
		return x.Len()
	}
	return 0
}
