package rt

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

func (l *Layout) dynamicList(t, elem ID) bool {
	return l.kind(t, ArrayKind) && l.Types[t].Len == -1 && l.Types[t].Elem == elem
}

func (l *Layout) bindList(f *Function) Builtin {
	if f.Name == "array.index" && l.signature(f, Integer, Variant) {
		return listVariantIndex
	}
	if len(f.Params) == 0 || !l.kind(f.Params[0], ArrayKind) {
		return nil
	}
	t := f.Params[0]
	typ := &l.Types[t]
	switch f.Name {
	case "array.indexof", "array.contains", "array.remove", "array.peek", "array.pop":
		return l.bindListSearch(f, typ)
	case "array.reverse", "array.sort", "array.move", "array.swap":
		return l.bindListOrder(f, t, typ.Elem)
	case "array.upcast", "array.copy", "array.concat":
		return l.bindListConversion(f, t, typ.Elem)
	default:
		if typ.Len < 0 {
			return l.bindListDynamic(f, t, typ.Elem)
		}
	}
	return nil
}

func (l *Layout) bindListConversion(f *Function, t, elem ID) Builtin {
	switch f.Name {
	case "array.upcast":
		if len(f.Params) == 1 && l.listUpcast(t, f.Return) {
			return func(_ *Runtime, args []any) any { return args[0] }
		}
	case "array.concat":
		if len(f.Params) == 2 && l.kind(f.Return, ArrayKind) && l.Types[f.Return].Len < 0 {
			return l.bindListAppend(f, f.Return, true)
		}
	case "array.copy":
		if l.dynamicList(f.Return, elem) && l.listIntParams(f, 0, 2) {
			return func(r *Runtime, args []any) any {
				return r.listCopy(f.Return, listCells(args[0]), args[1:])
			}
		}
	}
	return nil
}

func (l *Layout) listIntParams(f *Function, minimum, maximum int) bool {
	if len(f.Params)-1 < minimum || len(f.Params)-1 > maximum {
		return false
	}
	for _, t := range f.Params[1:] {
		if !l.kind(t, Integer) {
			return false
		}
	}
	return true
}

func listCells(value any) []Cell {
	if a, ok := value.(*Array); ok && a != nil {
		return a.Cells
	}
	return nil
}

func listVariantIndex(r *Runtime, args []any) any {
	if s, ok := scalar(args[0]).(Text); ok {
		n, err := strconv.ParseInt(strings.TrimSpace(s.String()), 10, 64)
		if err != nil {
			r.Raise(r.NewException(TextOf("Exception"), TextOf("Could not cast variant from String to Integer")))
			return nil
		}
		return n
	}
	return r.IntegerValue(args[0])
}

func (l *Layout) listUpcast(from, to ID) bool {
	if !l.kind(to, ArrayKind) || l.Types[from].Len >= 0 || l.Types[to].Len >= 0 {
		return false
	}
	base := l.Types[to].Elem
	if !l.kind(base, Class) {
		return false
	}
	for t := l.Types[from].Elem; l.kind(t, Class); t = l.Types[t].Parent {
		if t == base {
			return true
		}
	}
	return false
}

func (r *Runtime) listCopy(result ID, cells []Cell, args []any) *Array {
	start := 0
	if len(args) != 0 {
		start = r.arrayOffset(as[int64](args[0]), 0, len(cells), r.At)
		if start < 0 {
			return nil
		}
	}
	n := len(cells) - start
	if len(args) == 2 {
		count := as[int64](args[1])
		if count < 0 {
			r.Fail(fmt.Sprintf("Positive count expected (got %d)", count))
			return nil
		}
		n = int(min(count, int64(n)))
	}
	a := r.NewArray(result, 0)
	if a != nil {
		a.Cells = cloneCells(cells[start : start+n])
		for i := range a.Cells {
			borrowElement(a.Cells[i].Value, nil)
		}
	}
	return a
}

func (l *Layout) bindListSearch(f *Function, d *Type) Builtin {
	switch f.Name {
	case "array.peek", "array.pop":
		if f.Return == d.Elem && len(f.Params) == 1 && (d.Len < 0 || f.Name == "array.peek") {
			return func(r *Runtime, args []any) any {
				cells := listCells(args[0])
				if len(cells) == 0 {
					r.Fail("Upper bound exceeded! Index 0")
					return nil
				}
				last := len(cells) - 1
				v := cells[last].Value
				if f.Name == "array.peek" {
					return Clone(v)
				}
				// Pop transfers one owner to the caller. A temporary such as
				// a.Copy only borrows its elements, including inline children.
				a := as[*Array](args[0])
				cells[last] = Cell{}
				a.Cells = cells[:last]
				if a.refs == 0 {
					r.Retain(v)
				}
				return v
			}
		}
	case "array.contains":
		if len(f.Params) == 2 && f.Params[1] == d.Elem && l.kind(f.Return, Boolean) {
			return func(r *Runtime, args []any) any {
				return r.listSearch(listCells(args[0]), args[1], 0, d.Elem) >= 0
			}
		}
	case "array.indexof", "array.remove":
		return l.bindListIndex(f, d)
	}
	return nil
}

func (l *Layout) bindListIndex(f *Function, d *Type) Builtin {
	if f.Name == "array.remove" && d.Len >= 0 {
		return nil
	}
	if !l.kind(f.Return, Integer) || len(f.Params) < 2 || len(f.Params) > 3 || f.Params[1] != d.Elem {
		return nil
	}
	if len(f.Params) == 3 && !l.kind(f.Params[2], Integer) {
		return nil
	}
	return func(r *Runtime, args []any) any {
		start := d.Low
		if len(args) == 3 {
			start = max(start, as[int64](args[2]))
		}
		i := r.listSearch(listCells(args[0]), args[1], uint64(start)-uint64(d.Low), d.Elem)
		if i < 0 {
			return int64(-1)
		}
		if f.Name == "array.remove" {
			r.listDelete(as[*Array](args[0]), i, 1)
		}
		return d.Low + int64(i)
	}
}

func (r *Runtime) listSearch(cells []Cell, x any, start uint64, elem ID) int {
	equal := r.sameElement
	if r.kind(elem, Variant) {
		equal = r.variantEqual
	}
	for i := start; i < uint64(len(cells)); i++ {
		if equal(cells[i].Value, x) {
			return int(i)
		}
	}
	return -1
}

func (l *Layout) bindListDynamic(f *Function, t, elem ID) Builtin {
	switch f.Name {
	case "array.add":
		if len(f.Params) > 1 && (l.TypeKind(f.Return) == Void || l.kind(f.Return, Integer)) {
			return l.bindListAppend(f, t, false)
		}
	case "array.insert":
		return l.bindListInsert(f, elem)
	case "array.delete", "array.setlength", "array.clear":
		return l.bindListResize(f)
	case "array.pack":
		if f.Return == t && len(f.Params) == 1 && l.kind(elem, String) {
			return listPack
		}
	default:
		if l.kind(elem, Float) && f.Return == t {
			return l.bindListMath(f)
		}
	}
	return nil
}

func (l *Layout) bindListResize(f *Function) Builtin {
	if l.TypeKind(f.Return) != Void {
		return nil
	}
	switch f.Name {
	case "array.delete":
		if l.listIntParams(f, 1, 2) {
			return listDeleteCall
		}
	case "array.setlength":
		if l.listIntParams(f, 1, 1) {
			return listResize
		}
	case "array.clear":
		if len(f.Params) == 1 {
			return listResize
		}
	}
	return nil
}

func listResize(r *Runtime, args []any) any {
	a := as[*Array](args[0])
	var n int64
	if len(args) == 2 {
		n = as[int64](args[1])
	}
	if a != nil || n != 0 {
		r.Resize(a, n)
	}
	return nil
}

func listPack(_ *Runtime, args []any) any {
	if a, ok := args[0].(*Array); ok && a != nil {
		a.Cells = slices.DeleteFunc(a.Cells, func(c Cell) bool { return c.Value == Text("") })
	}
	return args[0]
}
