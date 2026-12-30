package bytecode

import (
	"github.com/cwbudde/go-dws/internal/backend/compiled/rt"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/ir"
)

func (f *frame) arguments(slots []uint32) []runtime.Value {
	args := make([]runtime.Value, len(slots))
	for i, s := range slots {
		args[i] = f.slots[s]
	}
	return args
}

func (f *frame) operands(slots []uint32) []any {
	args := make([]any, len(slots))
	for i, s := range slots {
		args[i] = raw(f.slots[s])
	}
	return args
}

func (m *machine) call(f *frame, in *operation) runtime.Value {
	switch in.op {
	case ir.OpClosure:
		return wrap(m.store.BindClosure(in.callee, f.operands(in.args)))
	case ir.OpInvoke:
		return wrap(m.store.Invoke(raw(f.slots[in.args[0]]), f.operands(in.args[1:])))
	case ir.OpVirtualCall, ir.OpInterfaceCall:
		receiver := raw(f.slots[in.args[0]])
		id := m.store.Resolve(receiver, in.callee, in.index, in.op == ir.OpInterfaceCall)
		if id == 0 {
			return nil
		}
		return m.run(id, f.arguments(in.args))
	}
	decl := &m.prog.routines[in.callee]
	if decl.intrinsic != nil {
		return wrap(decl.intrinsic(m.store, f.operands(in.args)))
	}
	args := f.arguments(in.args)
	if decl.builtin != nil {
		return m.builtin(in.callee, args)
	}
	return m.run(in.callee, args)
}

// Captures, projected addresses and receivers keep the same storage identity
// across compiled callbacks, even when the defining frame has returned.
func (m *machine) callback(id rt.ID, values []any) any {
	if m.err != nil {
		return nil
	}
	args := make([]runtime.Value, len(values))
	for i, v := range values {
		args[i] = typed(ir.Type(m.prog.layout.Functions[id].Params[i]), wrap(v))
	}
	return raw(m.run(id, args))
}
