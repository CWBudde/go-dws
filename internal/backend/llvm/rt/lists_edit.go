package rt

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Add flattens compatible lists, except when the argument itself has the
// element type (for instance, a matrix row). Decide this from the signature,
// since the runtime value of a nil row carries no type information.
func (l *Layout) bindListAppend(f *Function, result ID, concat bool) Builtin {
	elem := l.Types[result].Elem
	params := f.Params
	if !concat {
		params = params[1:]
	}
	flatten := make([]bool, len(params))
	for i, t := range params {
		if l.listItem(elem, t) {
			continue
		}
		if !l.kind(t, ArrayKind) || !l.listItem(elem, l.Types[t].Elem) {
			return nil
		}
		flatten[i] = true
	}
	return func(r *Runtime, args []any) any {
		var a *Array
		if concat {
			a = r.NewArray(result, 0)
		} else {
			a = as[*Array](args[0])
			args = args[1:]
		}
		if a == nil {
			r.Fail("Expected a dynamic array")
			return nil
		}
		start := len(a.Cells)
		if !r.listAppend(a, args, flatten) {
			return nil
		}
		if concat {
			return a
		}
		if l.kind(f.Return, Integer) {
			return int64(start)
		}
		return nil
	}
}

func (l *Layout) listItem(elem, t ID) bool {
	if elem == t {
		return true
	}
	if !l.kind(elem, Variant) {
		return false
	}
	switch l.TypeKind(t) {
	case Integer, Float, Boolean, String:
		return true
	}
	return false
}

func (r *Runtime) listReserve(a *Array, n int) bool {
	if int64(n) > MaxElements/r.Width(a.Elem) {
		r.Fail("Array length too large")
		return false
	}
	if n > len(a.Cells) {
		if !a.prepareWrite(r) {
			return false
		}
		a.Cells = slices.Grow(a.Cells, n-len(a.Cells))
	}
	return true
}

func (r *Runtime) listAppend(a *Array, args []any, flatten []bool) bool {
	// Preflight the complete call so an excessive length cannot leave a
	// partially updated array. Each self-append sees all preceding groups.
	n := len(a.Cells)
	for i, arg := range args {
		switch {
		case !flatten[i]:
			n++
		case arg == a:
			n += n
		default:
			n += len(listCells(arg))
		}
		if n > MaxElements {
			r.Fail("Array length too large")
			return false
		}
	}
	if !r.listReserve(a, n) {
		return false
	}
	for i, arg := range args {
		if !flatten[i] {
			a.Cells = append(a.Cells, r.listCell(a, arg))
			continue
		}
		for _, c := range listCells(arg) {
			a.Cells = append(a.Cells, r.listCell(a, c.Value))
		}
	}
	return true
}

func (r *Runtime) listCell(a *Array, value any) Cell {
	v := Clone(value)
	if a.refs > 0 {
		r.Retain(v)
	} else {
		borrowElement(v, nil)
	}
	return Cell{Value: v}
}

func (l *Layout) bindListInsert(f *Function, elem ID) Builtin {
	convert := l.kind(elem, Float) && l.signature(f, Void, ArrayKind, Integer, Variant)
	if !convert && (!l.signature(f, Void, ArrayKind, Integer, l.TypeKind(elem)) || f.Params[2] != elem) {
		return nil
	}
	return func(r *Runtime, args []any) any {
		a := as[*Array](args[0])
		if a == nil {
			r.Fail("Expected a dynamic array")
			return nil
		}
		i := r.arrayOffset(as[int64](args[1]), 0, len(a.Cells)+1, r.At)
		if i < 0 {
			return nil
		}
		value := args[2]
		if convert {
			value = r.listFloatValue(value)
		}
		if r.Failed() || !r.listReserve(a, len(a.Cells)+1) {
			return nil
		}
		a.Cells = slices.Insert(a.Cells, i, r.listCell(a, value))
		return nil
	}
}

// Array.Insert accepts both decimal separators, but the complete string
// must be a number. The cast happens after bounds checking, before growth.
func (r *Runtime) listFloatValue(value any) float64 {
	v, ok := scalar(value).(Text)
	if !ok {
		return r.NumberValue(value)
	}
	s := strings.Replace(strings.TrimSpace(v.String()), ",", ".", 1)
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || strings.ContainsAny(s, "_xX") {
		r.Raise(r.NewException(TextOf("Exception"), TextOf(fmt.Sprintf("%q is not a valid floating point value", v))))
		return 0
	}
	return n
}

func listDeleteCall(r *Runtime, args []any) any {
	i := as[int64](args[1])
	n := int64(len(listCells(args[0])))
	if i < 0 || i >= n {
		r.Fail(fmt.Sprintf("Array.Delete index %d out of bounds (0..%d)", i, n-1))
		return nil
	}
	count := int64(1)
	if len(args) == 3 {
		count = as[int64](args[2])
	}
	if count < 0 {
		r.Fail(fmt.Sprintf("Array.Delete count must be non-negative, got %d", count))
		return nil
	}
	r.listDelete(as[*Array](args[0]), int(i), int(min(count, n-i)))
	return nil
}

func (r *Runtime) listDelete(a *Array, i, count int) {
	if count == 0 {
		return
	}
	// Snapshot every outgoing owner before the first destructor can reenter,
	// then publish the shortened array so a callback sees the new indices.
	var old releaseList
	if a.refs > 0 {
		for _, c := range a.Cells[i : i+count] {
			borrowElement(c.Value, &old)
		}
	}
	a.Cells = slices.Delete(a.Cells, i, i+count)
	old.drop(r)
}
