package llvm

import (
	"fmt"
	"strconv"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/compiled/rt"
	"github.com/cwbudde/go-dws/internal/ir"
	ll "github.com/llir/llvm/ir"
	"github.com/llir/llvm/ir/enum"
	"github.com/llir/llvm/ir/types"
	"github.com/llir/llvm/ir/value"
)

// One reusable word buffer per activation is large enough for the largest
// outgoing call or reference phi group. Never allocate in the loop body.
const maxArguments = 1024

type body struct {
	*emitter
	fn      *ir.Function
	out     *ll.Func
	block   *ll.Block
	handler *ll.Block
	unwind  *ll.Block
	scratch value.Value
	blocks  map[*ir.Block]*ll.Block
	exits   map[*ir.Block]*ll.Block
	phis    map[*ir.Phi]*ll.InstPhi
	values  map[*ir.Value]value.Value
	slots   map[*ir.Value]rt.ID
}

func (e *emitter) function(f *ir.Function) error {
	b := body{emitter: e, fn: f, out: e.funcs[f], blocks: make(map[*ir.Block]*ll.Block), exits: make(map[*ir.Block]*ll.Block),
		phis: make(map[*ir.Phi]*ll.InstPhi), values: make(map[*ir.Value]value.Value), slots: make(map[*ir.Value]rt.ID)}
	if err := b.prologue(); err != nil {
		return err
	}
	// A predecessor may follow its successor in declaration order. Visit
	// reachable blocks from entry, then wire phi inputs once all final exit
	// blocks are known. A throwing instruction can split a block many times.
	graph := ir.BuildCFG(f)
	todo := []*ir.Block{f.Blocks[0]}
	for i := 0; i < len(todo); i++ {
		block := todo[i]
		if b.exits[block] != nil {
			continue
		}
		if err := b.emitBlock(block); err != nil {
			return err
		}
		todo = append(todo, graph.Successors(block)...)
	}
	for p, phi := range b.phis {
		for _, in := range p.Inputs {
			phi.Incs = append(phi.Incs, ll.NewIncoming(b.values[in.Value], b.exits[in.From]))
		}
	}
	return nil
}

func (b *body) reserve(v *ir.Value) {
	if v != nil && b.layout.TypeKind(rt.ID(v.Type)).Reference() {
		b.slots[v] = rt.ID(len(b.slots) + 1)
	}
}

func (b *body) prologue() error {
	entry := b.out.NewBlock("enter")
	bad := b.out.NewBlock("overflow")
	b.unwind = b.out.NewBlock("unwind")
	for i, v := range b.fn.Params {
		b.values[v] = b.out.Params[i+1]
	}
	need := 0
	for i, block := range b.fn.Blocks {
		b.blocks[block] = b.out.NewBlock("b" + strconv.Itoa(i))
		start := len(b.slots)
		for _, p := range block.Phis {
			b.reserve(p.Result)
		}
		need = max(need, len(b.slots)-start)
		for _, in := range block.Instrs {
			b.reserve(in.Result)
			need = max(need, len(in.Args))
		}
	}
	if need > maxArguments || len(b.slots) > rt.MaxElements {
		return fmt.Errorf("%w: oversized native frame (%d arguments, %d references)", backend.ErrUnsupported, need, len(b.slots))
	}
	// The buffer also marks our position on the native thread stack.
	area := entry.NewAlloca(types.I64)
	area.NElems = index(max(1, need))
	b.scratch = area
	ok := entry.NewCall(b.api["DWSEnter"], id(b.ids[b.fn]), index(len(b.slots)), area)
	entry.NewCondBr(entry.NewICmp(enum.IPredNE, ok, index(0)), b.blocks[b.fn.Blocks[0]], bad)
	// Enter failed before a frame existed. Only the unwind exit calls Leave.
	bad.NewRet(unpack(bad, word(0), b.fn.Return))
	b.unwind.NewCall(b.api["DWSLeave"], word(0), b.out.Params[0])
	b.unwind.NewRet(unpack(b.unwind, word(0), b.fn.Return))
	return nil
}

func (b *body) emitBlock(block *ir.Block) error {
	b.block = b.blocks[block]
	b.handler = b.unwind
	if block.Region != nil {
		b.handler = b.blocks[block.Region.Handler]
	}
	b.phiGroup(block)
	for _, in := range block.Instrs {
		v, err := b.instruction(in)
		if err != nil {
			return err
		}
		if in.Result != nil {
			b.values[in.Result] = v
		}
	}
	b.exits[block] = b.block
	term := block.Term
	switch term.Kind {
	case ir.Jump:
		b.block.NewBr(b.blocks[term.Targets[0]])
	case ir.Branch:
		a, c := b.blocks[term.Targets[0]], b.blocks[term.Targets[1]]
		if a == c {
			b.block.NewBr(a)
		} else {
			b.block.NewCondBr(b.values[term.Value], a, c)
		}
	case ir.Throw:
		b.call("DWSRaise", b.values[term.Value])
		b.block.NewBr(b.handler)
	case ir.Return:
		ret := b.call("DWSLeave", pack(b.block, b.values[term.Value]), b.out.Params[0])
		b.block.NewRet(unpack(b.block, ret, b.fn.Return))
	}
	return nil
}

// Native LLVM phis already have parallel-copy semantics. The corresponding
// Go roots must also be rebound together, before this iteration writes any
// slot that supplied an input on a back edge.
func (b *body) phiGroup(block *ir.Block) {
	var refs []*ir.Value
	for _, p := range block.Phis {
		phi := &ll.InstPhi{Typ: nativeType(p.Result.Type)}
		b.block.Insts = append(b.block.Insts, phi)
		b.phis[p] = phi
		b.values[p.Result] = phi
		if b.slots[p.Result] != 0 {
			refs = append(refs, p.Result)
		}
	}
	if len(refs) == 0 {
		return
	}
	b.buffer(refs)
	b.call("DWSMove", id(b.slots[refs[0]]), b.scratch, index(len(refs)))
	for i, v := range refs {
		b.values[v] = b.block.NewLoad(types.I64, b.slot(i))
	}
}

func (b *body) slot(i int) value.Value {
	if i == 0 {
		return b.scratch
	}
	return b.block.NewGetElementPtr(types.I64, b.scratch, word(int64(i)))
}

func (b *body) buffer(args []*ir.Value) {
	for i, v := range args {
		b.block.NewStore(pack(b.block, b.values[v]), b.slot(i))
	}
}

func (b *body) call(name string, args ...value.Value) *ll.InstCall {
	return b.block.NewCall(b.api[name], args...)
}

// Tests for a pending script exception branch to the innermost handler.
// Nothing unwinds across Go or C frames. A handler begins with DWSTake.
func (b *body) check() {
	pending := b.call("DWSPending")
	next := b.out.NewBlock("")
	b.block.NewCondBr(b.block.NewICmp(enum.IPredNE, pending, index(0)), b.handler, next)
	b.block = next
}

func (b *body) site(in *ir.Instr) {
	b.call("DWSSite", index(in.Pos.Line), index(in.Pos.Column))
}
