package wasm

import (
	"fmt"

	bin "github.com/cwbudde/go-dws/internal/backend/wasm/wasmbin"
	"github.com/cwbudde/go-dws/internal/ir"
)

func (b *body) instruction(in *ir.Instr) error {
	if err := b.operation(in); err != nil {
		return err
	}
	if in.Result != nil {
		b.set(in.Result)
	}
	return nil
}

func (b *body) operation(in *ir.Instr) error {
	switch in.Op {
	case ir.OpConst:
		return b.constant(in)
	case ir.OpGlobal:
		b.indexed(bin.GlobalGet, b.globals[in.Global])
	case ir.OpAlloc:
		b.alloc(b.def(in.Result.Type).Elem)
	case ir.OpLoad, ir.OpStore:
		return b.access(in)
	case ir.OpCall, ir.OpVirtualCall, ir.OpInterfaceCall, ir.OpInvoke:
		b.hostCall(nil, "", fmt.Sprintf("$position(%d,%d)", in.Pos.Line, in.Pos.Column))
		return b.call(in)
	default:
		check := func(helper string) {
			t := b.typ(in.Args[1].Type)
			b.hostCall([]bin.Type{t}, t, fmt.Sprintf("%s(v0,%d,%d)", helper, in.Pos.Line, in.Pos.Column))
		}
		if !arithmetic(&b.code, in, b.get, check) {
			return b.intrinsic(in)
		}
	}
	return nil
}

func (b *body) constant(in *ir.Instr) error {
	switch v := in.Literal.(type) {
	case bool:
		if v {
			b.code.Op(bin.I32Const, 1)
		} else {
			b.code.Op(bin.I32Const, 0)
		}
	case int64:
		b.code.Op(bin.I64Const)
		b.code.S(v)
	case float64:
		b.code.Op(bin.F64Const)
		b.code.F(v)
	case nil:
		if in.Result.Type == ir.Variant {
			return b.intrinsic(in)
		}
		b.code.Op(bin.RefNull, bin.Extern[0])
	default:
		return b.intrinsic(in)
	}
	return nil
}

func (b *body) call(in *ir.Instr) error {
	switch in.Op {
	case ir.OpCall:
		if in.Callee.Builtin {
			return b.intrinsic(in)
		}
		b.args(in.Args)
		b.direct(in.Callee)
	case ir.OpInvoke:
		return b.intrinsic(in)
	default:
		// Host methods do not have a compiled function reference. Preserve
		// the host calling convention for slots that may dispatch to one.
		for _, d := range b.source.Dispatch {
			if d.Signature == in.Callee && d.Slot == in.Index && d.Target.Builtin {
				return b.intrinsic(in)
			}
		}
		// Resolve only the destination on the host. A call_ref back edge keeps
		// JS bridge frames off the stack during virtual and interface recursion.
		sig := b.binary.Signature(b.types(in.Args), b.typ(in.Callee.Return))
		b.args(in.Args)
		b.get(in.Args[0])
		lookup := b.host.ResolveMethod(b.name, in, "v0")
		b.hostCall([]bin.Type{bin.Extern}, bin.Ref(sig), "$native.get("+lookup+")")
		b.indexed(bin.CallRef, sig)
	}
	return nil
}
