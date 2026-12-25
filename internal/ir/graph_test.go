package ir

import (
	"slices"
	"testing"
)

func TestCFG_Loop(t *testing.T) {
	m := loopModule()
	f := m.Functions[0]
	entry, latch, header, exit := f.Blocks[0], f.Blocks[1], f.Blocks[2], f.Blocks[3]
	handler := &Block{
		Instrs: []*Instr{{Op: OpException, Result: &Value{Type: Exception}}},
		Term:   &Term{Kind: Return, Value: header.Phis[0].Result},
	}
	header.Region = &Region{Kind: Catch, Handler: handler}
	f.Blocks = append(f.Blocks, handler)
	f.Regions = []*Region{header.Region}
	if err := Verify(m); err != nil {
		t.Fatal(err)
	}
	g := BuildCFG(f)
	for _, pair := range [][2]*Block{
		{entry, nil}, {nil, nil}, {latch, header}, {handler, header}, {header, entry}, {exit, header},
	} {
		if got := g.ImmediateDominator(pair[0]); got != pair[1] {
			t.Errorf("immediate dominator of %p = %p, want %p", pair[0], got, pair[1])
		}
	}
	if !slices.Equal(g.Successors(header), []*Block{latch, exit, handler}) ||
		!slices.Equal(g.Predecessors(header), []*Block{entry, latch}) ||
		!slices.Equal(g.Predecessors(handler), []*Block{header}) {
		t.Fatal("incorrect CFG edges")
	}
	if !g.Dominates(header, handler) || !g.Dominates(entry, exit) || !g.Dominates(latch, latch) ||
		g.Dominates(latch, exit) || g.Dominates(latch, header) || g.Dominates(nil, header) {
		t.Fatal("incorrect dominance")
	}
}

func TestCFG_CoincidentBranchTargets(t *testing.T) {
	cond := &Value{Type: Bool}
	entry, join := &Block{}, &Block{}
	entry.Term = &Term{Kind: Branch, Value: cond, Targets: []*Block{join, join}}
	join.Phis = []*Phi{{Result: &Value{Type: Bool}, Inputs: []Input{{From: entry, Value: cond}}}}
	join.Term = &Term{Kind: Return, Value: join.Phis[0].Result}
	f := &Function{Params: []*Value{cond}, Blocks: []*Block{entry, join}, Return: Bool}
	if err := Verify(&Module{Functions: []*Function{f}}); err != nil {
		t.Fatal(err)
	}
	g := BuildCFG(f)
	if !slices.Equal(g.Predecessors(join), []*Block{entry}) || !slices.Equal(g.Successors(entry), []*Block{join}) {
		t.Fatal("expected a single edge")
	}
}

func TestCFG_Builtin(t *testing.T) {
	g := BuildCFG(&Function{Builtin: true, Return: Void})
	b := &Block{}
	if len(g.Predecessors(b)) != 0 || len(g.Successors(b)) != 0 || g.Dominates(b, b) {
		t.Fatal("expected empty graph")
	}
}

func TestCFG_Irreducible(t *testing.T) {
	// Two independent entries into the same loop. Neither entry dominates
	// the shared tail, even though a DFS first visits it from the left.
	cond := &Value{Type: Bool}
	entry, left, right, tail := &Block{}, &Block{}, &Block{}, &Block{}
	entry.Term = &Term{Kind: Branch, Targets: []*Block{left, right}, Value: cond}
	left.Term = &Term{Kind: Jump, Targets: []*Block{tail}}
	right.Term = &Term{Kind: Jump, Targets: []*Block{tail}}
	tail.Term = &Term{Kind: Branch, Targets: []*Block{right, left}, Value: cond}
	f := &Function{Blocks: []*Block{entry, left, right, tail}, Params: []*Value{cond}, Return: Void}
	m := &Module{Functions: []*Function{f}}
	if err := Verify(m); err != nil {
		t.Fatal(err)
	}
	g := BuildCFG(f)
	for i, a := range f.Blocks {
		for j, b := range f.Blocks {
			if g.Dominates(a, b) != (a == entry || a == b) {
				t.Errorf("incorrect dominance of block %d over block %d", i, j)
			}
		}
	}
	left.Instrs = []*Instr{{Op: OpNot, Args: []*Value{cond}, Result: &Value{Type: Bool}}}
	tail.Term.Value = left.Instrs[0].Result
	requireInvalidGraph(t, m, "dominate")
}
