package rt

import (
	"cmp"
	"slices"
)

func (l *Layout) bindListOrder(f *Function, t, elem ID) Builtin {
	switch f.Name {
	case "array.reverse":
		if len(f.Params) == 1 && (f.Return == t || l.TypeKind(f.Return) == Void) {
			return func(_ *Runtime, args []any) any {
				slices.Reverse(listCells(args[0]))
				if f.Return == t {
					return args[0]
				}
				return nil
			}
		}
	case "array.move":
		if l.signature(f, Void, ArrayKind, Integer, Integer) {
			return listMove
		}
	case "array.swap":
		if f.Return == t && l.listIntParams(f, 2, 2) {
			return listSwap
		}
	case "array.sort":
		return l.bindListSort(f, t, elem)
	}
	return nil
}

func listMove(r *Runtime, args []any) any {
	cells := listCells(args[0])
	i := r.arrayOffset(as[int64](args[1]), 0, len(cells), r.At)
	if i < 0 {
		return nil
	}
	j := r.arrayOffset(as[int64](args[2]), 0, len(cells), r.At)
	if j < 0 || i == j {
		return nil
	}
	saved := cells[i]
	if i < j {
		copy(cells[i:j], cells[i+1:j+1])
	} else {
		copy(cells[j+1:i+1], cells[j:i])
	}
	cells[j] = saved
	return nil
}

func listSwap(r *Runtime, args []any) any {
	cells := listCells(args[0])
	i := r.arrayOffset(as[int64](args[1]), 0, len(cells), r.At)
	if i < 0 {
		return nil
	}
	j := r.arrayOffset(as[int64](args[2]), 0, len(cells), r.At)
	if j < 0 {
		return nil
	}
	cells[i], cells[j] = cells[j], cells[i]
	return args[0]
}

func (l *Layout) bindListSort(f *Function, t, elem ID) Builtin {
	if len(f.Params) == 1 && f.Return == t {
		switch l.TypeKind(elem) {
		case Integer, Float, Boolean, String:
			return func(_ *Runtime, args []any) any {
				slices.SortStableFunc(listCells(args[0]), listCompareCells)
				return args[0]
			}
		}
	}
	if len(f.Params) != 2 || !l.kind(f.Params[1], FunctionKind) {
		return nil
	}
	callback := &l.Types[f.Params[1]]
	if !l.kind(callback.Return, Integer) || !slices.Equal(callback.Params, []ID{elem, elem}) {
		return nil
	}
	if f.Return != t && l.TypeKind(f.Return) != Void {
		return nil
	}
	return func(r *Runtime, args []any) any {
		if args[1] == nil {
			r.Fail("Function pointer is nil")
			return nil
		}
		a := as[*Array](args[0])
		if a != nil {
			r.sortListBy(a, args[1])
		}
		if r.Failed() || f.Return != t {
			return nil
		}
		return args[0]
	}
}

func listCompareCells(x, y Cell) int {
	switch a := x.Value.(type) {
	case Text:
		return cmp.Compare(a, as[Text](y.Value))
	case int64:
		return cmp.Compare(a, as[int64](y.Value))
	case float64:
		return cmp.Compare(a, as[float64](y.Value))
	default:
		return cmp.Compare(setOrdinal(a), setOrdinal(y.Value))
	}
}

// Sort indices, leaving the owning cells in place throughout callbacks.
// An exception must leave no duplicated owners or partially moved values.
// A comparator may resize via an alias; validate before the next access.
func (r *Runtime) sortListBy(a *Array, callback any) {
	order := make([]int, len(a.Cells))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(i, j int) int {
		if r.Failed() {
			return 0
		}
		args := []any{Clone(a.Cells[i].Value), Clone(a.Cells[j].Value)}
		result := r.Invoke(callback, args)
		if r.Failed() {
			return 0
		}
		if len(a.Cells) != len(order) {
			r.Fail("Array length changed during sort")
			return 0
		}
		n, ok := result.(int64)
		if !ok {
			r.Fail("Array.Sort expects an Integer comparison result")
			return 0
		}
		return cmp.Compare(n, 0)
	})
	if r.Failed() {
		return
	}
	old := slices.Clone(a.Cells)
	for i, j := range order {
		a.Cells[i] = old[j]
	}
}

func (l *Layout) bindListMath(f *Function) Builtin {
	switch f.Name {
	case "array.offset", "array.multiply":
		if !l.signature(f, ArrayKind, ArrayKind, Float) {
			return nil
		}
	case "array.multiplyadd":
		if !l.signature(f, ArrayKind, ArrayKind, Float, Float) {
			return nil
		}
	case "array.reciprocal":
		if !l.signature(f, ArrayKind, ArrayKind) {
			return nil
		}
	default:
		return nil
	}
	return func(_ *Runtime, args []any) any {
		cells := listCells(args[0])
		for i := range cells {
			x := as[float64](cells[i].Value)
			switch f.Name {
			case "array.offset":
				x += as[float64](args[1])
			case "array.multiply":
				x *= as[float64](args[1])
			case "array.multiplyadd":
				x = x*as[float64](args[1]) + as[float64](args[2])
			case "array.reciprocal":
				x = 1 / x
			}
			cells[i].Value = x
		}
		return args[0]
	}
}
