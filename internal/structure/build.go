package structure

import (
	"slices"

	"github.com/cwbudde/go-dws/internal/ir"
)

// Build verifies the whole graph before producing a structured module.
// Neither SSA definitions nor the control-flow graph are modified.
func Build(m *ir.Module) (*Module, error) {
	if err := ir.Verify(m); err != nil {
		return nil, err
	}
	out := &Module{Source: m}
	for _, f := range m.Functions {
		fn := &Function{Source: f}
		if !f.Builtin && !f.Abstract {
			buildFunction(fn)
		}
		out.Functions = append(out.Functions, fn)
	}
	return out, nil
}

type builder struct {
	cfg     *ir.CFG
	layout  layout
	index   map[*ir.Block]int
	copies  map[edge]Seq
	used    map[Label]bool
	pending []job
}

// A job appends a block's dominated subgraph or closes a scope. The next
// block on fallthrough is known before visiting either arm of a branch.
// Use an explicit stack for long chains of empty blocks and nested joins.
type job struct {
	block  *ir.Block
	out    *Seq
	follow *ir.Block
	close  *Scope
}

func buildFunction(fn *Function) {
	f := fn.Source
	s := builder{cfg: ir.BuildCFG(f), index: make(map[*ir.Block]int), used: make(map[Label]bool)}
	for i, b := range f.Blocks {
		s.index[b] = i
		for _, p := range b.Phis {
			fn.Locals = append(fn.Locals, p.Result)
		}
		for _, in := range b.Instrs {
			if in.Result != nil {
				fn.Locals = append(fn.Locals, in.Result)
			}
		}
	}
	s.copies = planCopies(fn)
	s.layout = arrange(f, s.cfg)
	if s.layout == nil {
		d := &Dispatch{Cases: make([]Seq, len(f.Blocks))}
		for i, b := range f.Blocks {
			s.emit(b, &d.Cases[i], nil)
		}
		fn.Body = Seq{d}
		return
	}
	s.schedule(f.Blocks[0], &fn.Body, nil)
	for len(s.pending) > 0 {
		i := len(s.pending) - 1
		j := s.pending[i]
		s.pending = s.pending[:i]
		if j.close != nil {
			if !s.used[j.close.Label] {
				// All incoming edges to this join already fall through.
				*j.out = join((*j.out)[:len(*j.out)-1], j.close.Body)
			}
			continue
		}
		s.place(j.block, j.out, j.follow)
	}
}

func (s *builder) schedule(b *ir.Block, out *Seq, follow *ir.Block) {
	s.pending = append(s.pending, job{block: b, out: out, follow: follow})
}

// Forward labels are even. A loop with an exit uses the first exit's
// label for both break and continue. Infinite loops get their own label.
func (s *builder) label(b *ir.Block) Label { return Label(2 * s.index[b]) }

func (s *builder) loopLabel(b *ir.Block) Label {
	if exits := s.layout[b].after; len(exits) > 0 {
		return s.label(exits[0])
	}
	return s.label(b) + 1
}

func (s *builder) place(b *ir.Block, out *Seq, follow *ir.Block) {
	p := s.layout[b]
	if p.header {
		if len(p.after) > 0 {
			out, follow = s.scopes(p.after[1:], out, follow)
			s.schedule(p.after[0], out, follow)
		}
		loop := &Loop{Label: s.loopLabel(b)}
		*out = append(*out, loop)
		// Falling off the loop body repeats it. An exit needs an explicit break.
		out, follow = &loop.Body, nil
	}
	out, follow = s.scopes(p.inside, out, follow)
	s.emit(b, out, follow)
}

// The last forward destination encloses all earlier ones. Breaks can
// therefore jump over an arbitrary number of intermediate joins.
func (s *builder) scopes(joins []*ir.Block, out *Seq, follow *ir.Block) (*Seq, *ir.Block) {
	for _, b := range slices.Backward(joins) {
		s.schedule(b, out, follow)
		scope := &Scope{Label: s.label(b)}
		*out = append(*out, scope)
		s.pending = append(s.pending, job{out: out, close: scope})
		out, follow = &scope.Body, b
	}
	return out, follow
}

// emit never inlines a normal successor into a protected block. Handler
// bodies run under their own protection, so a rethrow cannot re-enter
// the same handler.
func (s *builder) emit(b *ir.Block, out *Seq, follow *ir.Block) {
	if r := b.Region; r != nil {
		t := &Try{Kind: r.Kind, Exception: r.Handler.Instrs[0].Result}
		s.transfer(b, r.Handler, &t.Handler, follow)
		*out = append(*out, t)
		out = &t.Body
	}
	for _, in := range b.Instrs {
		if in.Op != ir.OpException {
			*out = append(*out, &Exec{Instr: in})
		}
	}
	t := b.Term
	switch t.Kind {
	case ir.Return:
		*out = append(*out, &Return{Value: t.Value})
	case ir.Throw:
		*out = append(*out, &Throw{Value: t.Value})
	case ir.Branch:
		if t.Targets[0] != t.Targets[1] {
			branch := &If{Cond: t.Value}
			*out = append(*out, branch)
			s.transfer(b, t.Targets[0], &branch.Then, follow)
			s.transfer(b, t.Targets[1], &branch.Else, follow)
			return
		}
		fallthrough
	case ir.Jump:
		s.transfer(b, t.Targets[0], out, follow)
	}
}

// Coalesce adjacent portions of one region when they transfer to the
// same handler. A binding uniquely identifies its region, but the jump
// can differ if a lexical scope ends between the two portions.
func join(before, after Seq) Seq {
	if len(before) == 0 {
		return after
	}
	if len(after) == 0 {
		return before
	}
	prev, ok := before[len(before)-1].(*Try)
	next, another := after[0].(*Try)
	if ok && another && prev.Exception == next.Exception && sameHandlerJump(prev.Handler, next.Handler) {
		prev.Body = append(prev.Body, next.Body...)
		after = after[1:]
	}
	return append(before, after...)
}

func sameHandlerJump(a, b Seq) bool {
	if len(a) != 1 || len(b) != 1 {
		return false
	}
	switch x := a[0].(type) {
	case *Break:
		y, ok := b[0].(*Break)
		return ok && x.Label == y.Label
	case *Continue:
		y, ok := b[0].(*Continue)
		return ok && x.Label == y.Label
	}
	return false
}

func (s *builder) transfer(from, to *ir.Block, out *Seq, follow *ir.Block) {
	*out = append(*out, s.copies[edge{from, to}]...)
	switch {
	case s.layout == nil:
		*out = append(*out, &Next{Case: s.index[to]})
	case s.cfg.Dominates(to, from):
		*out = append(*out, &Continue{Label: s.loopLabel(to)})
	case to == follow:
		// No explicit transfer needed.
	case s.layout[to].inline:
		s.schedule(to, out, follow)
	default:
		label := s.label(to)
		s.used[label] = true
		*out = append(*out, &Break{Label: label})
	}
}
