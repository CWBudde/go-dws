package structure_test

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/structure"
)

// Each ordinary block calls probe(block number, x, y). The probe records its arguments,
// then supplies a scripted branch bit or raises an exception. Compare the
// effects and final transfer on the SSA graph and on the emitted statements.
func TestBuild_PathEquivalence(t *testing.T) {
	tests := []struct {
		name      string
		edges     [][]int
		protected bool
	}{
		{"diamond", [][]int{{1, 2}, {3}, {3}, {}}, false},
		{"critical edge", [][]int{{1, 2}, {2}, {}}, false},
		{"swap on self edge", [][]int{{1}, {1, 2}, {}}, false},
		{"multiple exits", [][]int{{1}, {2, 3}, {1, 4}, {5}, {5}, {}}, false},
		{"nested loops", [][]int{{1}, {2, 5}, {3, 4}, {2, 1}, {1, 5}, {}}, false},
		{"irreducible", [][]int{{1, 2}, {2, 3}, {1, 3}, {}}, false},
		{"protected loop", [][]int{{1}, {1, 2}, {3, 4}, {}, {}}, true},
		{"protected irreducible", [][]int{{1}, {2, 3}, {3, 4}, {2, 4}, {5, 6}, {}, {}}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := probeGraph(tc.edges)
			if tc.protected {
				protectGraph(m)
			}
			checkPaths(t, m)
		})
	}
}

func TestBuild_ShuffledGraphs(t *testing.T) {
	for trial := range 40 {
		t.Run(fmt.Sprint(trial), func(t *testing.T) {
			rng := rand.New(rand.NewPCG(15, uint64(trial)))
			// A spine keeps every block reachable. Other edges can close
			// loops, skip blocks or duplicate the first branch target.
			edges := make([][]int, 4+rng.IntN(7))
			for i := range len(edges) - 1 {
				edges[i] = []int{i + 1}
				if rng.IntN(4) != 0 {
					edges[i] = append(edges[i], 1+rng.IntN(len(edges)-1))
				}
			}
			m := probeGraph(edges)
			if trial%2 != 0 {
				addRetry(m.Functions[0], rng)
			}
			blocks := m.Functions[0].Blocks[1:]
			rng.Shuffle(len(blocks), func(i, j int) { blocks[i], blocks[j] = blocks[j], blocks[i] })
			checkPaths(t, m)
		})
	}
}

func probeGraph(edges [][]int) *ir.Module {
	m := new(ir.Module)
	f := m.AddFunction("path", ir.Int)
	x, y := f.AddParam("x", ir.Int), f.AddParam("y", ir.Int)
	probe := m.AddFunction("probe", ir.Bool)
	probe.Builtin = true
	for _, name := range []string{"block", "x", "y"} {
		probe.AddParam(name, ir.Int)
	}
	for i := range edges {
		b := f.AddBlock(fmt.Sprint(i))
		if i != 0 {
			build := ir.NewBuilder(b)
			build.Phi(ir.Int)
			build.Phi(ir.Int)
		}
	}
	for i, targets := range edges {
		b := f.Blocks[i]
		build := ir.NewBuilder(b)
		if i != 0 {
			x, y = b.Phis[0].Result, b.Phis[1].Result
		}
		id := build.Const(ir.Int, int64(i+1))
		cond := build.Call(probe, id, x, y)
		switch len(targets) {
		case 0:
			build.Return(x)
		case 1:
			build.Jump(f.Blocks[targets[0]])
		case 2:
			build.Branch(cond, f.Blocks[targets[0]], f.Blocks[targets[1]])
		}
		for _, dst := range slices.Compact(slices.Clone(b.Term.Targets)) {
			// Pass the predecessor's identity, except on self edges
			// where x,y must swap in parallel.
			incoming := id
			if dst == b {
				incoming = y
			}
			dst.Phis[0].AddInput(b, incoming)
			dst.Phis[1].AddInput(b, x)
		}
	}
	return m
}

// A catch can supply a backedge even when the ordinary graph is acyclic.
// Include the last block and a random selection of earlier blocks.
func addRetry(f *ir.Function, rng *rand.Rand) {
	blocks := f.Blocks
	handler := f.AddBlock("retry")
	region := f.AddRegion(ir.Catch, handler, nil)
	for i, b := range blocks {
		if i == len(blocks)-1 || rng.IntN(2) == 0 {
			b.Region = region
		}
	}
	retry := blocks[1]
	build := ir.NewBuilder(handler)
	build.Emit(ir.OpException, ir.Exception)
	build.Jump(retry)
	retry.Phis[0].AddInput(handler, f.Params[1])
	retry.Phis[1].AddInput(handler, f.Params[0])
}

// Block 1 dominates the protected subgraph. Its phis must be visible to
// cleanup even when the very first probe in that block raises. The two
// terminal blocks are an explicit throw and the unprotected normal exit.
func protectGraph(m *ir.Module) {
	f, probe := m.Functions[0], m.Functions[1]
	n := len(f.Blocks)
	raise, exit := f.Blocks[n-2], f.Blocks[n-1]
	raise.Term = &ir.Term{Kind: ir.Throw, Value: f.AddParam("failure", ir.Exception)}
	outer := f.AddRegion(ir.Catch, f.AddBlock("catch"), nil)
	inner := f.AddRegion(ir.Finally, f.AddBlock("cleanup"), outer)
	inner.Handler.Region = outer
	for _, b := range f.Blocks[1 : n-1] {
		b.Region = inner
	}
	x, y := f.Blocks[1].Phis[0].Result, f.Blocks[1].Phis[1].Result
	cleanup := ir.NewBuilder(inner.Handler)
	saved := cleanup.Emit(ir.OpException, ir.Exception)
	cleanup.Call(probe, cleanup.Const(ir.Int, int64(n+1)), x, y)
	cleanup.Throw(saved)

	handler := ir.NewBuilder(outer.Handler)
	caught := handler.Emit(ir.OpException, ir.Exception)
	again := f.AddBlock("rethrow")
	ir.NewBuilder(again).Throw(caught)
	handler.Branch(handler.Call(probe, handler.Const(ir.Int, int64(n+2)), x, y), again, exit)
	exit.Phis[0].AddInput(outer.Handler, x)
	exit.Phis[1].AddInput(outer.Handler, y)
}

type pathRun struct {
	values               map[*ir.Value]int
	trace                [][3]int
	bits, raiseAt, steps int
}

type transfer struct {
	kind  string
	value int
}

func checkPaths(t *testing.T, m *ir.Module) {
	t.Helper()
	tree, err := structure.Build(m)
	if err != nil {
		t.Fatal(err)
	}
	f := m.Functions[0]
	throws := 0
	if len(f.Regions) != 0 {
		throws = 8
	}
	// Enumerate six probe decisions, then take false branches up to
	// a 16-call prefix. Raise at most once per run (zero means never).
	for bits := range 64 {
		for at := 0; at <= throws; at++ {
			start := func() *pathRun {
				r := &pathRun{values: make(map[*ir.Value]int), bits: bits, raiseAt: at}
				for i, v := range f.Params {
					r.values[v] = 100 + i
				}
				return r
			}
			ssa, structured := start(), start()
			want := ssa.graph(f.Blocks[0])
			got := structured.seq(tree.Functions[0].Body)
			if got != want || !slices.Equal(ssa.trace, structured.trace) {
				t.Fatalf("bits %06b, raise at %d\nSSA %v %v\nstructured %v %v\n%s", bits, at, ssa.trace, want, structured.trace, got, ir.Dump(m))
			}
		}
	}
}

func (r *pathRun) exec(in *ir.Instr) transfer {
	switch in.Op {
	case ir.OpConst:
		r.values[in.Result] = int(in.Literal.(int64))
	case ir.OpCall:
		if len(r.trace) == 16 {
			return transfer{"prefix", 0}
		}
		args := in.Args
		r.trace = append(r.trace, [3]int{r.values[args[0]], r.values[args[1]], r.values[args[2]]})
		if len(r.trace) == r.raiseAt {
			return transfer{"throw", -r.raiseAt}
		}
		r.values[in.Result] = r.bits & 1
		r.bits >>= 1
	default:
		panic("unexpected probe instruction")
	}
	return transfer{}
}

func (r *pathRun) graph(b *ir.Block) transfer {
	var from *ir.Block
	for {
		// Read all operands before writing any destinations.
		incoming := make([]int, len(b.Phis))
		for i, phi := range b.Phis {
			for _, in := range phi.Inputs {
				if in.From == from {
					incoming[i] = r.values[in.Value]
				}
			}
		}
		for i, phi := range b.Phis {
			r.values[phi.Result] = incoming[i]
		}
		next, out := r.block(b)
		if out.kind == "throw" && b.Region != nil {
			next = b.Region.Handler
			r.values[next.Instrs[0].Result] = out.value
		} else if out.kind != "" {
			return out
		}
		from, b = b, next
	}
}

func (r *pathRun) block(b *ir.Block) (*ir.Block, transfer) {
	for _, in := range b.Instrs {
		if in.Op != ir.OpException {
			if out := r.exec(in); out.kind != "" {
				return nil, out
			}
		}
	}
	term := b.Term
	switch term.Kind {
	case ir.Throw:
		return nil, transfer{"throw", r.values[term.Value]}
	case ir.Return:
		return nil, transfer{"return", r.values[term.Value]}
	case ir.Branch:
		if r.values[term.Value] == 0 {
			return term.Targets[1], transfer{}
		}
	}
	return term.Targets[0], transfer{}
}

func (r *pathRun) seq(body structure.Seq) transfer {
	// Also guard against broken output that spins without calling probe.
	r.steps++
	if r.steps > 2048 {
		return transfer{"stalled", 0}
	}
	for _, stmt := range body {
		if out := r.statement(stmt); out.kind != "" {
			return out
		}
	}
	return transfer{}
}

func (r *pathRun) statement(stmt structure.Stmt) transfer {
	switch s := stmt.(type) {
	case *structure.Exec:
		return r.exec(s.Instr)
	case *structure.Copy:
		r.values[s.Dst] = r.values[s.Src]
	case *structure.If:
		if r.values[s.Cond] != 0 {
			return r.seq(s.Then)
		}
		return r.seq(s.Else)
	case *structure.Try:
		out := r.seq(s.Body)
		if out.kind != "throw" {
			return out
		}
		r.values[s.Exception] = out.value
		return r.seq(s.Handler)
	case *structure.Throw:
		return transfer{"throw", r.values[s.Value]}
	case *structure.Return:
		return transfer{"return", r.values[s.Value]}
	default:
		return r.control(stmt)
	}
	return transfer{}
}

func (r *pathRun) control(stmt structure.Stmt) transfer {
	switch s := stmt.(type) {
	case *structure.Scope:
		if out := r.seq(s.Body); out != (transfer{"break", int(s.Label)}) {
			return out
		}
	case *structure.Loop:
		for {
			out := r.seq(s.Body)
			if out == (transfer{"break", int(s.Label)}) {
				break
			}
			if out.kind != "" && out != (transfer{"continue", int(s.Label)}) {
				return out
			}
		}
	case *structure.Break:
		return transfer{"break", int(s.Label)}
	case *structure.Continue:
		return transfer{"continue", int(s.Label)}
	case *structure.Dispatch:
		for pc := 0; ; {
			out := r.seq(s.Cases[pc])
			if out.kind != "next" {
				return out
			}
			pc = out.value
		}
	case *structure.Next:
		return transfer{"next", s.Case}
	default:
		panic("unknown structured statement")
	}
	return transfer{}
}
