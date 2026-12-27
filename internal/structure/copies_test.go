package structure

import (
	"slices"
	"testing"

	"github.com/cwbudde/go-dws/internal/ir"
)

// copyLoop has two backedges. Each index selects the old phi result to
// read on that edge. An omitted index list means every value is unchanged.
func copyLoop(t *testing.T, types []ir.Type, self, back []int) *ir.Function {
	t.Helper()
	m := new(ir.Module)
	f := m.AddFunction("loop", ir.Void)
	cond := f.AddParam("cond", ir.Bool)
	entry, head, latch := f.AddBlock("entry"), f.AddBlock("head"), f.AddBlock("latch")
	ir.NewBuilder(entry).Jump(head)
	b := ir.NewBuilder(head)
	for _, typ := range types {
		b.Phi(typ, ir.Input{From: entry, Value: f.AddParam("", typ)})
	}
	for i, phi := range head.Phis {
		left, right := i, i
		if self != nil {
			left = self[i]
		}
		if back != nil {
			right = back[i]
		}
		phi.AddInput(head, head.Phis[left].Result)
		phi.AddInput(latch, head.Phis[right].Result)
	}
	b.Branch(cond, head, latch)
	ir.NewBuilder(latch).Branch(cond, head, head)
	if err := ir.Verify(m); err != nil {
		t.Fatal(err)
	}
	return f
}

func copyRegisters(t *testing.T, fn *Function, nPhis int) (map[*ir.Value]int, map[*ir.Value]*ir.Value) {
	t.Helper()
	registers := slices.Concat(fn.Source.Params, fn.Locals)
	index := make(map[*ir.Value]int, len(registers))
	state := make(map[*ir.Value]*ir.Value, len(registers))
	for i, v := range registers {
		if _, ok := index[v]; ok {
			t.Fatal("duplicate register")
		}
		index[v] = i
		if i < len(fn.Source.Params)+nPhis {
			state[v] = v
		}
	}
	return index, state
}

// checkCopies gives each input its own symbol, executes the sequential
// copies and compares all results with the simultaneous assignments. Return
// the register pairs so tests can also compare schedules across builds.
func checkCopies(t *testing.T, fn *Function, e edge, seq Seq) [][2]int {
	t.Helper()
	index, state := copyRegisters(t, fn, len(e.to.Phis))
	var pairs [][2]int
	for i, stmt := range seq {
		c, ok := stmt.(*Copy)
		if !ok || c.Src == c.Dst || c.Src.Type != c.Dst.Type || state[c.Src] == nil {
			t.Fatalf("%s copy %d: invalid or uninitialized copy %+v", e.from.Name, i, stmt)
		}
		dst, ok := index[c.Dst]
		if !ok || dst < len(fn.Source.Params) {
			t.Fatalf("%s copy %d: destination is not a local", e.from.Name, i)
		}
		state[c.Dst] = state[c.Src]
		pairs = append(pairs, [2]int{dst, index[c.Src]})
	}
	for i, phi := range e.to.Phis {
		for _, input := range phi.Inputs {
			if input.From == e.from && state[phi.Result] != input.Value {
				t.Fatalf("%s phi %d: got register %d, want %d", e.from.Name, i, index[state[phi.Result]], index[input.Value])
			}
		}
	}
	return pairs
}

func copyFunction(f *ir.Function) *Function {
	fn := &Function{Source: f}
	for _, phi := range f.Blocks[1].Phis {
		fn.Locals = append(fn.Locals, phi.Result)
	}
	return fn
}

func TestPlanCopies_AllAssignments(t *testing.T) {
	// All 5^5 source vectors cover permutations, fanout, trees feeding
	// cycles, disjoint cycles and identities, including the all-no-op case.
	types := []ir.Type{ir.Int, ir.Int, ir.Int, ir.Int, ir.Int}
	for code := range 5 * 5 * 5 * 5 * 5 {
		sources := make([]int, len(types))
		for i := range sources {
			sources[i] = code % len(types)
			code /= len(types)
		}
		f := copyLoop(t, types, sources, nil)
		fn := copyFunction(f)
		plan := planCopies(fn)
		head := f.Blocks[1]
		e := edge{head, head}
		checkCopies(t, fn, e, plan[e])
		if len(plan[edge{f.Blocks[2], head}]) != 0 {
			t.Fatal("emitted identity copies")
		}
	}
}

func TestPlanCopies_ShuffledInputs(t *testing.T) {
	types := []ir.Type{ir.Int, ir.Int, ir.String, ir.String, ir.Int, ir.Int, ir.Int}
	f := copyLoop(t, types, []int{1, 0, 3, 2, 5, 4, 4}, []int{1, 1, 3, 2, 6, 4, 5})
	head := f.Blocks[1]
	first := copyFunction(f)
	want := planCopies(first)
	if len(first.Locals) != len(types)+2 {
		t.Fatalf("want one temporary per cyclic type, got %d", len(first.Locals)-len(types))
	}
	for i, phi := range head.Phis {
		j := (i + 2) % len(phi.Inputs)
		phi.Inputs[0], phi.Inputs[j] = phi.Inputs[j], phi.Inputs[0]
	}
	second := copyFunction(f)
	got := planCopies(second)
	if len(got) != 3 || len(second.Locals) != len(first.Locals) {
		t.Fatalf("got %d edges and %d locals", len(got), len(second.Locals))
	}
	for _, from := range f.Blocks {
		e := edge{from, head}
		a := checkCopies(t, first, e, want[e])
		b := checkCopies(t, second, e, got[e])
		if !slices.Equal(a, b) {
			t.Fatalf("input order changed %s copies: %v vs %v", from.Name, a, b)
		}
	}
}

func TestPlanCopies_LongChain(t *testing.T) {
	// Only the last destination is initially free to overwrite.
	const n = 20000
	types, sources := make([]ir.Type, n), make([]int, n)
	for i := range n {
		types[i], sources[i] = ir.Int, max(0, i-1)
	}
	f := copyLoop(t, types, nil, sources)
	fn := copyFunction(f)
	e := edge{f.Blocks[2], f.Blocks[1]}
	seq := planCopies(fn)[e]
	if len(seq) != n-1 || len(fn.Locals) != n {
		t.Fatalf("got %d copies, %d locals", len(seq), len(fn.Locals))
	}
	checkCopies(t, fn, e, seq)
}
