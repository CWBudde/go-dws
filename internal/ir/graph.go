package ir

import "slices"

// CFG records edges and dominance for one function, including exception edges.
// Rebuild it after changing the function's control flow.
type CFG struct {
	entry      map[*Block]int
	blocks     []*Block
	pred, succ [][]int
	dom        []interval
}

// BuildCFG analyzes a verified function. Block order need not follow execution
// order. A builtin yields an empty graph.
func BuildCFG(f *Function) *CFG {
	// Each block has two nodes. Phis are available at entry (2*i), and
	// instructions run in the body (2*i+1). Unwinding bypasses the body.
	n := len(f.Blocks)
	g := &CFG{
		entry: make(map[*Block]int, n), blocks: f.Blocks,
		pred: make([][]int, 2*n), succ: make([][]int, 2*n),
	}
	for i, b := range f.Blocks {
		g.entry[b] = 2 * i
	}
	for i, b := range f.Blocks {
		entry, body := 2*i, 2*i+1
		g.edge(entry, body)
		if b.Region != nil {
			g.edge(entry, g.entry[b.Region.Handler])
		}
		for j, dst := range b.Term.Targets {
			if j == 0 || dst != b.Term.Targets[0] {
				g.edge(body, g.entry[dst])
			}
		}
	}
	g.dom = dominators(g.pred, g.succ)
	return g
}

func (g *CFG) edge(from, to int) {
	g.succ[from] = append(g.succ[from], to)
	g.pred[to] = append(g.pred[to], from)
}

// Predecessors returns the distinct normal or exceptional predecessors of b
// in function order.
func (g *CFG) Predecessors(b *Block) []*Block {
	var blocks []*Block
	if i, ok := g.entry[b]; ok {
		for _, p := range g.pred[i] {
			blocks = append(blocks, g.blocks[p/2])
		}
	}
	return blocks
}

// Successors returns distinct normal targets in terminator order, followed by
// the exceptional target if b is protected.
func (g *CFG) Successors(b *Block) []*Block {
	var blocks []*Block
	if i, ok := g.entry[b]; ok {
		for _, s := range g.succ[i+1] {
			blocks = append(blocks, g.blocks[s/2])
		}
		for _, s := range g.succ[i][1:] {
			blocks = append(blocks, g.blocks[s/2])
		}
	}
	return blocks
}

// Dominates reports whether every path to b passes through a, including a == b.
// This compares block entries. Instructions in a protected block may be skipped
// on the path to its handler even if the block's entry dominates the handler.
func (g *CFG) Dominates(a, b *Block) bool {
	i, hasA := g.entry[a]
	j, hasB := g.entry[b]
	return hasA && hasB && g.dom[i].contains(g.dom[j])
}

// ImmediateDominator returns the closest strict dominator of the block's
// entry, or nil for the function entry and blocks outside the graph.
func (g *CFG) ImmediateDominator(b *Block) *Block {
	i, ok := g.entry[b]
	if !ok || i == 0 {
		return nil
	}
	// Either the entry or the body node of the parent dominates this entry.
	return g.blocks[g.dom[i].parent/2]
}

type interval struct {
	start, end, parent int
}

func (a interval) contains(b interval) bool {
	return b.start < b.end && a.start <= b.start && b.end <= a.end
}

// dominators computes immediate dominators by the Cooper-Harvey-Kennedy
// algorithm. Reverse postorder guarantees a known predecessor on the first
// pass. Iterate to convergence for loops and irreducible control flow.
func dominators(pred, succ [][]int) []interval {
	if len(succ) == 0 {
		return nil
	}
	order := reversePostorder(succ)
	rank := make([]int, len(succ))
	idom := make([]int, len(succ))
	for node := range idom {
		idom[node] = -1
	}
	for i, node := range order {
		rank[node] = i
	}
	idom[0] = 0
	for changed := true; changed; {
		changed = false
		for _, node := range order[1:] {
			parent := -1
			for _, p := range pred[node] {
				if idom[p] == -1 {
					continue
				}
				if parent == -1 {
					parent = p
				} else {
					parent = intersect(idom, rank, parent, p)
				}
			}
			if idom[node] != parent {
				idom[node] = parent
				changed = true
			}
		}
	}
	return subtreeIntervals(idom, order)
}

func intersect(idom, rank []int, a, b int) int {
	for a != b {
		if rank[a] > rank[b] {
			a = idom[a]
		} else {
			b = idom[b]
		}
	}
	return a
}

// reversePostorder visits only reachable nodes. Use an explicit DFS stack so
// large linear routines don't exhaust the call stack.
func reversePostorder(succ [][]int) []int {
	order := make([]int, 0, len(succ))
	seen := make([]bool, len(succ))
	seen[0] = true
	type frame struct{ node, next int }
	stack := []frame{{node: 0}}
	for len(stack) != 0 {
		top := &stack[len(stack)-1]
		if top.next == len(succ[top.node]) {
			order = append(order, top.node)
			stack = stack[:len(stack)-1]
			continue
		}
		dst := succ[top.node][top.next]
		top.next++
		if !seen[dst] {
			seen[dst] = true
			stack = append(stack, frame{node: dst})
		}
	}
	slices.Reverse(order)
	return order
}

// Each dominator precedes its children in reverse postorder. Sum subtree
// sizes bottom up, then carve out each child's interval from its parent's.
// This gives constant-time dominance queries and empty intervals for dead code.
func subtreeIntervals(idom, order []int) []interval {
	size := make([]int, len(idom))
	for _, node := range slices.Backward(order[1:]) {
		size[node]++
		size[idom[node]] += size[node]
	}
	dom := make([]interval, len(idom))
	dom[0].end = len(order)
	next := make([]int, len(idom))
	next[0] = 1
	for _, node := range order[1:] {
		p := idom[node]
		start := next[p]
		dom[node] = interval{start: start, end: start + size[node], parent: p}
		next[node] = start + 1
		next[p] += size[node]
	}
	return dom
}
