package bytecode

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/cwbudde/go-dws/internal/backend/compiled/rt"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/ir"
)

// DWC 2.0 is a linked register program, independent of Go memory layout.
// See docs/decisions/bytecode-vm.md for the wire contract.
const (
	artifactMagic    = "DWC\x00"
	artifactHeader   = artifactMagic + "\x02\x00\x00\x00"
	maxArtifactBytes = 32 << 20
)

const (
	flagBuiltin byte = 1 << iota
	flagAbstract
	flagRecord
)

// MarshalBinary serializes the immutable declarations and executable slots.
// No host pointers, source files, mutable globals or run state are encoded.
func (p *Program) MarshalBinary() ([]byte, error) {
	if p == nil || len(p.routines) < 2 {
		return nil, errors.New("bytecode: no program to encode")
	}
	w := encoder{data: []byte(artifactHeader)}
	w.number(len(p.routines) - 1)
	w.number(len(p.layout.Types) - int(ir.FirstUser))
	for i := int(ir.FirstUser); i < len(p.layout.Types); i++ {
		w.typedef(&p.layout.Types[i])
	}
	w.ids(p.layout.Globals)
	for i := 1; i < len(p.routines); i++ {
		w.function(&p.routines[i], &p.layout.Functions[i])
	}
	if w.err != nil {
		return nil, w.err
	}
	return w.data, nil
}

type encoder struct {
	err  error
	data []byte
}

func (w *encoder) room(n int) bool {
	if w.err != nil {
		return false
	}
	if n > maxArtifactBytes-len(w.data) {
		w.err = fmt.Errorf("bytecode: artifact exceeds %d bytes", maxArtifactBytes)
		return false
	}
	return true
}

func (w *encoder) u8(x byte) {
	if w.room(1) {
		w.data = append(w.data, x)
	}
}
func (w *encoder) u32(x uint32) {
	if w.room(4) {
		w.data = binary.LittleEndian.AppendUint32(w.data, x)
	}
}
func (w *encoder) u64(x uint64) {
	if w.room(8) {
		w.data = binary.LittleEndian.AppendUint64(w.data, x)
	}
}
func (w *encoder) number(x int) {
	if uint64(x) > math.MaxInt32 {
		w.err = fmt.Errorf("bytecode: integer %d out of range", x)
		return
	}
	w.u32(uint32(x))
}
func (w *encoder) boolean(v bool) {
	if v {
		w.u8(1)
	} else {
		w.u8(0)
	}
}
func (w *encoder) text(s string) {
	w.number(len(s))
	if w.room(len(s)) {
		w.data = append(w.data, s...)
	}
}
func (w *encoder) ids(ids []uint32) {
	w.number(len(ids))
	for _, id := range ids {
		w.u32(id)
	}
}

// Encode the SSA type IDs explicitly. Primitive IDs are fixed and implicit.
var storageKind = [...]ir.TypeKind{
	rt.Address: ir.AddressType, rt.ArrayKind: ir.ArrayType, rt.RecordKind: ir.RecordType, rt.Class: ir.ClassType,
	rt.Interface: ir.InterfaceType, rt.Enum: ir.EnumType, rt.SetKind: ir.SetType, rt.MapKind: ir.MapType,
	rt.FunctionKind: ir.FunctionType, rt.ClassRefKind: ir.ClassRefType,
}

func (w *encoder) typedef(d *rt.Type) {
	w.u8(byte(storageKind[d.Kind]))
	w.text(d.Name)
	w.u32(d.Elem)
	w.u32(d.Key)
	w.u32(d.Parent)
	w.u32(d.Return)
	w.u32(d.Destructor)
	w.u64(uint64(d.Low))
	w.u64(uint64(d.Len))
	w.ids(d.Params)
	w.number(len(d.Fields))
	for _, f := range d.Fields {
		w.text(f.Name)
		w.u32(f.Type)
	}
	w.number(len(d.Members))
	for _, v := range d.Members {
		w.text(v.Name)
		w.u64(uint64(v.Ordinal))
	}
	w.number(len(d.Interfaces))
	for _, x := range d.Interfaces {
		w.u32(x.Type)
		w.boolean(x.Indirect)
	}
	w.number(len(d.Methods))
	for _, m := range d.Methods {
		w.u32(m.Signature)
		w.u32(m.Slot)
		w.u32(m.Target)
	}
}

func (w *encoder) function(f *routine, decl *rt.Function) {
	var flags byte
	if decl.Builtin {
		flags |= flagBuiltin
	}
	if decl.Abstract {
		flags |= flagAbstract
	}
	if f.record {
		flags |= flagRecord
	}
	w.u8(flags)
	w.text(f.name)
	w.text(f.unit)
	w.u32(decl.Return)
	w.number(len(decl.Params))
	w.number(len(f.slots) - 1)
	for _, t := range f.slots[1:] {
		w.u32(uint32(t))
	}
	w.number(len(f.blocks))
	w.number(len(f.regions) - 1)
	for _, r := range f.regions[1:] {
		w.u8(byte(r.kind))
		w.u32(r.handler)
		w.u32(r.parent)
	}
	// Declare destinations before encoding branch arguments, including back edges.
	for i := range f.blocks {
		b := &f.blocks[i]
		w.u32(b.region)
		w.u32(b.firstPhi)
		w.u32(b.phiCount)
	}
	for i := range f.blocks {
		w.block(&f.blocks[i])
	}
}

func (w *encoder) block(b *block) {
	w.number(len(b.code))
	for i := range b.code {
		op := &b.code[i]
		w.u8(byte(op.op))
		w.u32(op.dst)
		w.number(op.line)
		w.number(op.column)
		w.u32(op.callee)
		w.u32(op.index)
		w.ids(op.args)
		if op.op == ir.OpConst {
			w.literal(op.constant)
		}
	}
	w.u8(byte(b.kind))
	w.u32(b.result)
	w.number(b.raiseLine)
	w.number(b.raiseColumn)
	w.number(len(b.edges))
	for _, e := range b.edges {
		w.u32(e.target)
		w.number(len(e.moves))
		for _, mv := range e.moves {
			w.u32(mv.src)
		}
	}
}

func (w *encoder) literal(value runtime.Value) {
	switch v := value.(type) {
	case *runtime.NilValue:
		w.u8(0)
	case *runtime.BooleanValue:
		w.u8(1)
		w.boolean(v.Value)
	case *runtime.IntegerValue:
		w.u8(2)
		w.u64(uint64(v.Value))
	case *runtime.FloatValue:
		w.u8(3)
		w.u64(math.Float64bits(v.Value))
	case *runtime.StringValue:
		w.u8(4)
		w.text(v.Value)
	default:
		w.err = fmt.Errorf("bytecode: invalid constant %T", value)
	}
}
