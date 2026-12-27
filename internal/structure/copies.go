package structure

import "github.com/cwbudde/go-dws/internal/ir"

type edge struct{ from, to *ir.Block }

// planCopies groups simultaneous assignments by incoming edge. Visit edges
// in terminator order so temporary allocation never depends on map iteration
// or the order of a phi's inputs. Verified handlers have no phis.
func planCopies(fn *Function) map[edge]Seq {
	groups := make(map[edge][]*Copy)
	for _, to := range fn.Source.Blocks {
		for _, phi := range to.Phis {
			for _, in := range phi.Inputs {
				if phi.Result != in.Value {
					e := edge{in.From, to}
					groups[e] = append(groups[e], &Copy{Dst: phi.Result, Src: in.Value})
				}
			}
		}
	}

	plan := make(map[edge]Seq, len(groups))
	temps := make(map[ir.Type]*ir.Value)
	for _, from := range fn.Source.Blocks {
		for _, to := range from.Term.Targets {
			e := edge{from, to}
			if moves := groups[e]; len(moves) != 0 {
				plan[e] = scheduleCopies(fn, temps, moves)
				delete(groups, e) // both arms of a branch can target the same block
			}
		}
	}
	return plan
}

// scheduleCopies processes each move once. Each destination has a single
// writer, but its old value can be read by several moves.
func scheduleCopies(fn *Function, temps map[ir.Type]*ir.Value, moves []*Copy) Seq {
	pending := make(map[*ir.Value]*Copy, len(moves))
	reads := make(map[*ir.Value]int, len(moves))
	for _, move := range moves {
		pending[move.Dst] = move
		reads[move.Src]++
	}

	// Overwrite only values with no remaining reads. Consuming the last
	// use of a source can make its writer ready, so follow that chain.
	out := make(Seq, 0, len(moves))
	for _, move := range moves {
		for dst := move.Dst; reads[dst] == 0 && pending[dst] != nil; {
			next := pending[dst]
			delete(pending, dst)
			out = append(out, next)
			reads[next.Src]--
			dst = next.Src
		}
	}

	// What remains is disjoint cycles. Save the first destination and
	// restore its value into the last. Each cycle finishes before the next
	// starts, so all cycles of the same type can share one temporary.
	for _, move := range moves {
		start := move.Dst
		if pending[start] == nil {
			continue
		}
		tmp := temps[start.Type]
		if tmp == nil {
			tmp = &ir.Value{Type: start.Type}
			temps[start.Type] = tmp
			fn.Locals = append(fn.Locals, tmp)
		}
		out = append(out, &Copy{Dst: tmp, Src: start})
		for next := move; next != nil; next = pending[next.Src] {
			delete(pending, next.Dst)
			if next.Src == start {
				next.Src = tmp
			}
			out = append(out, next)
		}
	}
	return out
}
