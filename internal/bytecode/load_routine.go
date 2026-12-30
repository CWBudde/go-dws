package bytecode

import (
	"math"

	"github.com/cwbudde/go-dws/internal/ir"
)

type routineDecoder struct {
	*decoder
	module  *ir.Module
	fn      *ir.Function
	slots   []ir.Value
	defined int
}

func (r *routineDecoder) function() {
	f := r.fn
	flags := r.u8()
	if flags & ^(flagBuiltin|flagAbstract|flagRecord) != 0 {
		r.fail("invalid routine flags %#x", flags)
		return
	}
	f.Builtin, f.Abstract, f.RecordMethod = flags&flagBuiltin != 0, flags&flagAbstract != 0, flags&flagRecord != 0
	f.Name, f.Unit, f.Return = r.label(), r.label(), ir.Type(r.u32())
	params := r.number()
	r.slots = make([]ir.Value, r.limited("register", 4, maxFrameSlots-1))
	if params > maxOperands || params > len(r.slots) {
		r.fail("more parameters than registers")
		return
	}
	for i := range r.slots {
		r.slots[i].Type = ir.Type(r.u32())
		if i < params {
			f.Params = append(f.Params, &r.slots[i])
		}
	}
	r.defined = params
	r.structure()
	for _, b := range f.Blocks {
		if r.err != nil {
			return
		}
		r.block(b)
	}
	if r.defined != len(r.slots) {
		r.fail("register table has %d unused entries", len(r.slots)-r.defined)
	}
}

func (r *routineDecoder) target() *ir.Block {
	n := r.number()
	if n >= len(r.fn.Blocks) {
		r.fail("block %d out of range", n)
		return nil
	}
	return r.fn.Blocks[n]
}

func (r *routineDecoder) structure() {
	f := r.fn
	f.Blocks = make([]*ir.Block, r.limited("block", 33, maxBlocks))
	for i := range f.Blocks {
		f.Blocks[i] = &ir.Block{}
	}
	f.Regions = make([]*ir.Region, r.limited("handler", 9, len(f.Blocks)))
	for i := range f.Regions {
		f.Regions[i] = &ir.Region{}
	}
	for _, region := range f.Regions {
		region.Kind = ir.RegionKind(r.u8())
		region.Handler = r.target()
		region.Parent = ref(r.decoder, f.Regions, r.u32(), "parent region")
	}
	for _, b := range f.Blocks {
		b.Region = ref(r.decoder, f.Regions, r.u32(), "region")
		first, n := r.number(), r.count("phi", 4)
		if n == 0 && first != 0 || n > 0 && (first == 0 || first-1 > len(r.slots)-n) {
			r.fail("invalid phi range")
			return
		}
		for i := range n {
			b.Phis = append(b.Phis, &ir.Phi{Result: &r.slots[first-1+i]})
		}
	}
}

func (r *routineDecoder) slot() *ir.Value {
	id := r.number()
	if id == 0 {
		return nil
	}
	if id > len(r.slots) {
		r.fail("register %d out of range", id)
		return nil
	}
	return &r.slots[id-1]
}

func (r *routineDecoder) define(v *ir.Value) {
	if r.defined >= len(r.slots) || v != &r.slots[r.defined] {
		r.fail("noncanonical definition of register %d", r.defined+1)
		return
	}
	r.defined++
}

func (r *routineDecoder) block(b *ir.Block) {
	for _, phi := range b.Phis {
		r.define(phi.Result)
	}
	b.Instrs = make([]*ir.Instr, r.count("instruction", 25))
	for i := range b.Instrs {
		b.Instrs[i] = r.instruction()
		if r.err != nil {
			return
		}
	}
	b.Term = &ir.Term{Kind: ir.TermKind(r.u8()), Value: r.slot(), RaisePos: r.pos()}
	if b.Term.Kind != ir.Throw && b.Term.RaisePos.IsValid() {
		r.fail("raise site on non-throw block")
		return
	}
	n := r.limited("successor", 8, 2)
	for range n {
		r.edge(b)
	}
}

func (r *routineDecoder) edge(b *ir.Block) {
	dst := r.target()
	n := r.count("edge argument", 4)
	if dst == nil || n != len(dst.Phis) {
		r.fail("edge arguments do not match target phis")
		return
	}
	for _, phi := range dst.Phis {
		v := r.slot()
		// A conditional can name one successor twice. SSA has only one
		// input for that predecessor, so both transfers must agree.
		if last := len(phi.Inputs) - 1; last >= 0 && phi.Inputs[last].From == b {
			if phi.Inputs[last].Value != v {
				r.fail("conflicting duplicate edge")
			}
		} else {
			phi.AddInput(b, v)
		}
	}
	b.Term.Targets = append(b.Term.Targets, dst)
}

func (r *routineDecoder) instruction() *ir.Instr {
	in := &ir.Instr{Op: ir.Op(r.u8()), Result: r.slot(), Pos: r.pos()}
	if in.Result != nil {
		r.define(in.Result)
	}
	in.Callee = ref(r.decoder, r.module.Functions, r.u32(), "callee")
	index := r.number()
	if in.Op == ir.OpGlobal {
		if index >= len(r.module.Globals) {
			r.fail("global %d out of range", index)
			return nil
		}
		in.Global = r.module.Globals[index]
	} else {
		in.Index = index
	}
	in.Args = make([]*ir.Value, r.limited("operand", 4, maxOperands))
	for i := range in.Args {
		in.Args[i] = r.slot()
	}
	if in.Op == ir.OpConst {
		in.Literal = r.literal()
	}
	return in
}

func (r *routineDecoder) literal() any {
	switch tag := r.u8(); tag {
	case 0:
		return nil
	case 1:
		return r.boolean()
	case 2:
		return int64(r.u64())
	case 3:
		return math.Float64frombits(r.u64())
	case 4:
		return r.text()
	default:
		r.fail("invalid literal tag %d", tag)
		return nil
	}
}
