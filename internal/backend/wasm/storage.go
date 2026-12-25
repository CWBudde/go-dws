package wasm

import (
	bin "github.com/cwbudde/go-dws/internal/backend/wasm/wasmbin"
	"github.com/cwbudde/go-dws/internal/ir"
)

func (e *emitter) def(t ir.Type) ir.TypeDef {
	if t < ir.FirstUser {
		return ir.TypeDef{}
	}
	return e.source.Types[t-ir.FirstUser]
}

// Keep local and global cells as mutable, typed WasmGC structs. A var
// parameter may also alias a projected field or a host-owned slot. Select
// that ABI per element type, never per call site, so a phi, a recursive call
// and a callback all preserve the very same lvalue without copy-in/out.
func (e *emitter) storage() {
	e.shared = make(map[ir.Type]bool)
	e.callbacks = make(map[*ir.Function]bool)
	for _, m := range e.source.Dispatch {
		e.callbacks[m.Target] = true
	}
	for i, d := range e.source.Types {
		if d.Destructor != nil {
			e.callbacks[d.Destructor] = true
		}
		t := ir.FirstUser + ir.Type(i)
		if e.host.Inline(t) {
			e.shared[t] = true
		}
	}
	for _, fn := range e.source.Functions {
		for _, block := range fn.Blocks {
			for _, in := range block.Instrs {
				e.observe(in)
			}
		}
	}
	for _, fn := range e.source.Functions {
		if e.callbacks[fn] || fn.Builtin {
			for _, p := range fn.Params {
				e.shareAddress(p.Type)
			}
			e.shareAddress(fn.Return)
		}
	}
	for _, g := range e.source.Globals {
		e.globals[g] = e.binary.Global(e.address(g.Type))
	}
}

func (e *emitter) observe(in *ir.Instr) {
	switch in.Op {
	case ir.OpClosure:
		e.callbacks[in.Callee] = true
	case ir.OpField, ir.OpIndex, ir.OpInvoke, ir.OpVirtualCall, ir.OpInterfaceCall:
		if in.Result != nil {
			e.shareAddress(in.Result.Type)
		}
		for _, v := range in.Args {
			e.shareAddress(v.Type)
		}
	}
}

func (e *emitter) shareAddress(t ir.Type) {
	if d := e.def(t); d.Kind == ir.AddressType {
		e.shared[d.Elem] = true
	}
}

func (e *emitter) typ(t ir.Type) bin.Type {
	switch t {
	case ir.Void:
		return ""
	case ir.Int:
		return bin.I64
	case ir.Bool:
		return bin.I32
	case ir.Float:
		return bin.F64
	}
	d := e.def(t)
	switch d.Kind {
	case ir.EnumType:
		return bin.I64
	case ir.AddressType:
		return e.address(d.Elem)
	default:
		return bin.Extern
	}
}

func (e *emitter) types(values []*ir.Value) []bin.Type {
	types := make([]bin.Type, len(values))
	for i, v := range values {
		types[i] = e.typ(v.Type)
	}
	return types
}

func (e *emitter) address(t ir.Type) bin.Type {
	if e.shared[t] {
		return bin.Extern
	}
	return bin.Ref(e.cell(t))
}

func (e *emitter) cell(t ir.Type) uint32 {
	field := e.typ(t)
	if i, ok := e.cells[field]; ok {
		return i
	}
	id := e.binary.Struct(field)
	e.cells[field] = id
	return id
}

func (b *body) alloc(t ir.Type) {
	if b.shared[t] {
		b.hostCall(nil, bin.Extern, "("+b.host.Initial(t, true)+")")
		return
	}
	switch t {
	case ir.Bool:
		b.code.Op(bin.I32Const, 0)
	case ir.Int:
		b.code.Op(bin.I64Const, 0)
	case ir.Float:
		b.code.Op(bin.F64Const)
		b.code.F(0)
	default:
		b.hostCall(nil, b.typ(t), b.host.Initial(t, false))
	}
	b.code.Op(bin.GC, bin.StructNew)
	b.code.U(b.cell(t))
}

func (b *body) access(in *ir.Instr) error {
	t := b.def(in.Args[0].Type).Elem
	if b.shared[t] {
		return b.intrinsic(in)
	}
	b.args(in.Args)
	op := byte(bin.StructGet)
	if in.Op == ir.OpStore {
		op = bin.StructSet
	}
	b.code.Op(bin.GC, op)
	b.code.U(b.cell(t))
	b.code.U(0)
	return nil
}
