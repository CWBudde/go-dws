package structure

import (
	"maps"
	"slices"

	"github.com/cwbudde/go-dws/internal/ir"
)

// A join belongs to the nearest common dominator of its incoming edges.
// Joins leaving a loop must instead follow that loop. Each list follows
// forward topological order, so a transfer can only leave an enclosing
// scope, never enter one from the side.
type placement struct {
	inside, after  []*ir.Block
	header, inline bool
}

type layout map[*ir.Block]*placement

func arrange(f *ir.Function, cfg *ir.CFG) layout {
	order, incoming, latches := forwardOrder(f, cfg)
	if len(order) != len(f.Blocks) {
		return nil // a cycle remains even after removing every natural back edge
	}
	parent := enclosingLoops(order, cfg, latches)
	// Compute dominator subtree sizes bottom up. A branch arm owning
	// more than half its parent's subtree becomes a continuation below
	// the if. Every arm still nested in an if then halves the remaining
	// size, including a long series of early returns or case tests.
	size := make(map[*ir.Block]int, len(order))
	for _, b := range slices.Backward(order) {
		size[b]++
		size[cfg.ImmediateDominator(b)] += size[b]
	}
	plan := make(layout, len(order))
	for _, b := range order {
		plan[b] = &placement{header: len(latches[b]) > 0}
	}
	for _, b := range order[1:] {
		owner := cfg.ImmediateDominator(b)
		// Move exits out past any loops the edge leaves, including a break
		// from a nested loop directly to a join in an enclosing routine.
		for owner != parent[b] && parent[owner] != parent[b] {
			owner = parent[owner]
		}
		p := plan[owner]
		switch {
		case p.header && parent[b] != owner:
			p.after = append(p.after, b)
		case incoming[b] == 1 && (owner.Region == nil || owner.Region.Handler == b) &&
			(owner.Term.Kind != ir.Branch || size[b] <= size[owner]/2):
			plan[b].inline = true
		default:
			p.inside = append(p.inside, b)
		}
	}
	return plan
}

// forwardOrder is Kahn's algorithm on the graph minus edges to dominators.
// Include protected-to-handler edges. They participate in loop nesting and
// join placement just like normal edges.
func forwardOrder(f *ir.Function, cfg *ir.CFG) ([]*ir.Block, map[*ir.Block]int, map[*ir.Block][]*ir.Block) {
	incoming := make(map[*ir.Block]int)
	latches := make(map[*ir.Block][]*ir.Block)
	for _, b := range f.Blocks {
		for _, to := range cfg.Successors(b) {
			if cfg.Dominates(to, b) {
				latches[to] = append(latches[to], b)
			} else {
				incoming[to]++
			}
		}
	}
	pending := maps.Clone(incoming)
	order := []*ir.Block{f.Blocks[0]}
	for i := 0; i < len(order); i++ {
		b := order[i]
		for _, to := range cfg.Successors(b) {
			if !cfg.Dominates(to, b) {
				pending[to]--
				if pending[to] == 0 {
					order = append(order, to)
				}
			}
		}
	}
	return order, incoming, latches
}

// enclosingLoops maps a block (including a loop header) to the innermost
// loop strictly containing it. Walk backwards from latches, innermost loops
// first. A completed inner loop has only one entry, so skip directly to
// its header instead of traversing its body for each enclosing loop.
func enclosingLoops(order []*ir.Block, cfg *ir.CFG, latches map[*ir.Block][]*ir.Block) map[*ir.Block]*ir.Block {
	parent := make(map[*ir.Block]*ir.Block)
	root := make(map[*ir.Block]*ir.Block)
	for _, head := range slices.Backward(order) {
		todo := latches[head]
		for len(todo) > 0 {
			last := len(todo) - 1
			b := todo[last]
			todo = todo[:last]
			for root[b] != nil {
				if next := root[root[b]]; next != nil {
					root[b] = next
				}
				b = root[b]
			}
			if b == head {
				continue
			}
			parent[b], root[b] = head, head
			todo = append(todo, cfg.Predecessors(b)...)
		}
	}
	return parent
}
