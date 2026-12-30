package llvm

import (
	"fmt"
	"math"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/compiled/rt"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/llir/llvm/ir/enum"
	"github.com/llir/llvm/ir/value"
)

func (b *body) instruction(in *ir.Instr) (value.Value, error) {
	if in.Op >= ir.OpAdd && in.Op <= ir.OpConvert {
		return b.scalar(in), nil
	}
	if uint64(in.Index) > math.MaxUint32 {
		return nil, fmt.Errorf("%w: native slot index %d", backend.ErrUnsupported, in.Index)
	}
	dst := id(b.slots[in.Result])
	switch in.Op {
	case ir.OpConst:
		return b.constant(in), nil
	case ir.OpGlobal:
		return b.call("DWSGlobal", dst, id(b.globals[in.Global])), nil
	case ir.OpAlloc:
		return b.call("DWSAlloc", dst, id(b.layout.Types[in.Result.Type].Elem)), nil
	case ir.OpException:
		return b.call("DWSTake", dst), nil
	case ir.OpRetain:
		return b.call("DWSRetain", b.values[in.Args[0]]), nil
	case ir.OpLen:
		return b.call("DWSLength", b.values[in.Args[0]]), nil
	}
	b.site(in)
	out, err := b.effect(in, dst)
	if err != nil {
		return nil, err
	}
	b.check()
	if in.Result == nil {
		return nil, nil
	}
	return unpack(b.block, out, in.Result.Type), nil
}

// These operations may invoke user code, fail a checked conversion or
// raise a script exception. Their common continuation tests the unwind bit.
func (b *body) effect(in *ir.Instr, dst value.Value) (value.Value, error) {
	switch in.Op {
	case ir.OpCall, ir.OpVirtualCall, ir.OpInterfaceCall, ir.OpClosure, ir.OpInvoke:
		return b.invoke(in, dst), nil
	case ir.OpNew, ir.OpArray, ir.OpClassRef:
		return b.construct(in, dst), nil
	case ir.OpLoad:
		return b.call("DWSLoad", dst, b.values[in.Args[0]], typeID(in.Result.Type)), nil
	case ir.OpStore:
		v := in.Args[1]
		return b.call("DWSStore", b.values[in.Args[0]], typeID(v.Type), pack(b.block, b.values[v])), nil
	case ir.OpRelease:
		return b.call("DWSRelease", b.values[in.Args[0]]), nil
	case ir.OpField, ir.OpIndex:
		return b.project(in, dst), nil
	}
	return nil, fmt.Errorf("%w: LLVM instruction %s", backend.ErrUnsupported, in.Op)
}

func (b *body) construct(in *ir.Instr, dst value.Value) value.Value {
	t := in.Result.Type
	d := &b.layout.Types[t]
	switch d.Kind {
	case rt.ClassRefKind:
		if len(in.Args) == 0 {
			return b.call("DWSClassRef", dst, id(d.Elem))
		}
		return b.call("DWSClassOf", dst, b.values[in.Args[0]])
	case rt.Class:
		if len(in.Args) == 0 {
			return b.call("DWSObject", dst, typeID(t))
		}
		return b.call("DWSConstruct", dst, b.values[in.Args[0]])
	case rt.ArrayKind:
		var size value.Value = word(d.Len)
		if len(in.Args) > 0 {
			size = b.values[in.Args[0]]
		}
		return b.call("DWSArray", dst, typeID(t), size)
	default:
		return b.call("DWSDefault", dst, typeID(t))
	}
}

func (b *body) project(in *ir.Instr, dst value.Value) value.Value {
	source := in.Args[0]
	base, t := b.values[source], rt.ID(source.Type)
	if b.layout.Types[t].Kind == rt.Address {
		t = b.layout.Types[t].Elem
	}
	if in.Op == ir.OpField {
		return b.call("DWSField", dst, base, id(t), index(in.Index))
	}
	key := b.values[in.Args[1]]
	if b.layout.Types[t].Kind == rt.MapKind {
		return b.call("DWSMapIndex", dst, base, id(t), pack(b.block, key))
	}
	return b.call("DWSIndex", dst, base, key)
}

func (b *body) invoke(in *ir.Instr, dst value.Value) value.Value {
	target := id(b.ids[in.Callee])
	switch in.Op {
	case ir.OpClosure:
		b.indirect[in.Callee] = true
		b.buffer(in.Args)
		return b.call("DWSBind", dst, target, b.scratch, index(len(in.Args)))
	case ir.OpInvoke:
		b.buffer(in.Args[1:])
		fn := in.Args[0]
		return b.call("DWSInvoke", dst, b.values[fn], typeID(fn.Type), b.scratch, index(len(in.Args)-1))
	case ir.OpCall:
		if in.Callee.Builtin {
			b.buffer(in.Args)
			return b.call("DWSBuiltin", dst, target, b.scratch, index(len(in.Args)))
		}
		args := []value.Value{dst}
		for _, v := range in.Args {
			args = append(args, b.values[v])
		}
		return pack(b.block, b.block.NewCall(b.funcs[in.Callee], args...))
	default:
		viaInterface := 0
		if in.Op == ir.OpInterfaceCall {
			viaInterface = 1
		}
		actual := b.call("DWSResolve", b.values[in.Args[0]], target, index(in.Index), index(viaInterface))
		next := b.out.NewBlock("")
		b.block.NewCondBr(b.block.NewICmp(enum.IPredEQ, actual, index(0)), b.handler, next)
		b.block = next
		b.buffer(in.Args)
		return b.block.NewCall(b.dispatch, actual, b.scratch, dst)
	}
}
