package rt

import (
	"slices"
	"sort"
)

// Set is an immutable sequence of disjoint half-open ordinal intervals.
// Unsigned endpoints can represent MaxInt64+1 without wrapping.
type Set struct {
	bounds []uint64
}

// EmptySet returns a set with no members.
func EmptySet() *Set { return &Set{} }

// Equal compares two canonical sets by value.
func (s *Set) Equal(other *Set) bool {
	if s == nil || other == nil {
		return s == other
	}
	return slices.Equal(s.bounds, other.bounds)
}

func setRange(a, b int64) *Set {
	if a > b {
		a, b = b, a
	}
	if b < 0 {
		return EmptySet()
	}
	return &Set{bounds: []uint64{uint64(max(0, a)), uint64(b) + 1}}
}

func (s *Set) contains(n int64) bool {
	i := sort.Search(len(s.bounds), func(i int) bool { return s.bounds[i] > uint64(n) })
	return i%2 == 1
}

func setFromMask(n int64) *Set {
	s := EmptySet()
	for i := uint64(0); i <= 64; i++ {
		if uint64(n)>>i&1 != uint64(len(s.bounds)%2) {
			s.bounds = append(s.bounds, i)
		}
	}
	return s
}

func (s *Set) mask() int64 {
	var mask uint64
	for i := 0; i < len(s.bounds) && s.bounds[i] < 64; i += 2 {
		mask |= (uint64(1) << s.bounds[i+1]) - (uint64(1) << s.bounds[i])
	}
	return int64(mask)
}

// Merge both ordered streams of boundaries. A boundary toggles membership
// of that input. Coincident boundaries must be consumed together so touching
// intervals merge and single-point gaps survive subtraction.
func (s *Set) combine(other *Set, op string) *Set {
	a, b := s.bounds, other.bounds
	result := EmptySet()
	for i, j := 0, 0; i < len(a) || j < len(b); {
		var next uint64
		if j == len(b) || i < len(a) && a[i] < b[j] {
			next = a[i]
		} else {
			next = b[j]
		}
		if i < len(a) && a[i] == next {
			i++
		}
		if j < len(b) && b[j] == next {
			j++
		}
		inside := setMembership(op, i%2 == 1, j%2 == 1)
		if inside != (len(result.bounds)%2 == 1) {
			result.bounds = append(result.bounds, next)
		}
	}
	return result
}

func setMembership(op string, left, right bool) bool {
	switch op {
	case "set.add":
		return left || right
	case "set.mul":
		return left && right
	default:
		return left && !right
	}
}

func setOrdinal(x any) int64 {
	if x == true {
		return 1
	}
	n := as[int64](x)
	return n
}

func setFromArray(a *Array) *Set {
	s := EmptySet()
	if a == nil {
		return s
	}
	values := make([]int64, len(a.Cells))
	for i := range a.Cells {
		values[i] = setOrdinal(a.Cells[i].Value)
	}
	slices.Sort(values)
	for _, n := range values {
		if n < 0 {
			continue
		}
		u := uint64(n)
		last := len(s.bounds) - 1
		if last < 0 || u > s.bounds[last] {
			s.bounds = append(s.bounds, u, u+1)
		} else if u == s.bounds[last] {
			s.bounds[last]++
		}
	}
	return s
}

func (s *Set) items(r *Runtime, t ID) *Array {
	var size uint64
	for i := 0; i < len(s.bounds); i += 2 {
		size += s.bounds[i+1] - s.bounds[i]
		if size > MaxElements {
			r.Fail("Array length too large")
			return nil
		}
	}
	a := r.NewArray(t, int64(size))
	if a == nil {
		return nil
	}
	boolean := r.kind(a.Elem, Boolean)
	j := 0
	for i := 0; i < len(s.bounds); i += 2 {
		for n := s.bounds[i]; n < s.bounds[i+1]; n++ {
			if boolean {
				a.Cells[j].Value = n != 0
			} else {
				a.Cells[j].Value = int64(n)
			}
			j++
		}
	}
	return a
}

func (l *Layout) bindSet(f *Function) Builtin {
	t := f.Return
	if !l.kind(t, SetKind) && len(f.Params) > 0 {
		t = f.Params[0]
	}
	if !l.kind(t, SetKind) {
		return nil
	}
	elem := l.Types[t].Elem
	switch l.TypeKind(elem) {
	case Enum, Integer, Boolean:
	default:
		return nil
	}
	if f.Return != t {
		return l.bindSetQuery(f, t, elem)
	}
	switch f.Name {
	case "set.include", "set.exclude":
		if slices.Equal(f.Params, []ID{t, elem}) {
			op := "set.add"
			if f.Name == "set.exclude" {
				op = "set.sub"
			}
			return func(_ *Runtime, args []any) any {
				n := setOrdinal(args[1])
				return as[*Set](args[0]).combine(setRange(n, n), op)
			}
		}
	case "set.add", "set.sub", "set.mul":
		if slices.Equal(f.Params, []ID{t, t}) {
			return func(_ *Runtime, args []any) any { return as[*Set](args[0]).combine(as[*Set](args[1]), f.Name) }
		}
	default:
		return l.bindSetConstructor(f, elem)
	}
	return nil
}

func (l *Layout) bindSetQuery(f *Function, t, elem ID) Builtin {
	switch f.Name {
	case "set.toint", "set.tovariant":
		result := Integer
		if f.Name == "set.tovariant" {
			result = Variant
		}
		if l.signature(f, result, SetKind) {
			// Native Variants store the same signed mask as Integer(set).
			return func(_ *Runtime, args []any) any { return as[*Set](args[0]).mask() }
		}
	case "set.contains":
		if l.kind(f.Return, Boolean) && slices.Equal(f.Params, []ID{t, elem}) {
			return func(_ *Runtime, args []any) any { return as[*Set](args[0]).contains(setOrdinal(args[1])) }
		}
	case "set.items":
		if len(f.Params) == 1 && l.dynamicList(f.Return, elem) {
			return func(r *Runtime, args []any) any { return as[*Set](args[0]).items(r, f.Return) }
		}
	case "set.le", "set.ge":
		if l.kind(f.Return, Boolean) && slices.Equal(f.Params, []ID{t, t}) {
			return func(_ *Runtime, args []any) any {
				a, b := args[0], args[1]
				if f.Name == "set.ge" {
					a, b = b, a
				}
				return len(as[*Set](a).combine(as[*Set](b), "set.sub").bounds) == 0
			}
		}
	}
	return nil
}

func (l *Layout) bindSetConstructor(f *Function, elem ID) Builtin {
	switch f.Name {
	case "set.empty":
		if len(f.Params) == 0 {
			return func(*Runtime, []any) any { return EmptySet() }
		}
	case "set.fromint":
		if l.signature(f, SetKind, Integer) {
			return func(_ *Runtime, args []any) any { return setFromMask(as[int64](args[0])) }
		}
	case "set.fromarray":
		if len(f.Params) == 1 && l.kind(f.Params[0], ArrayKind) && l.Types[f.Params[0]].Elem == elem {
			return func(_ *Runtime, args []any) any {
				a := as[*Array](args[0])
				return setFromArray(a)
			}
		}
	case "set.range":
		if slices.Equal(f.Params, []ID{elem, elem}) {
			return func(_ *Runtime, args []any) any { return setRange(setOrdinal(args[0]), setOrdinal(args[1])) }
		}
	}
	return nil
}
