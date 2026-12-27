package rt

import (
	"math"
	"testing"
)

func TestSets_Masks(t *testing.T) {
	for i := int64(0); i < 16; i++ {
		for j := int64(0); j < 16; j++ {
			a, b := setFromMask(i), setFromMask(j)
			for op, want := range map[string]int64{"set.add": i | j, "set.mul": i & j, "set.sub": i &^ j} {
				if got := a.combine(b, op); got.mask() != want || !got.Equal(setFromMask(want)) {
					t.Fatalf("%d %s %d: got %d, want %d", i, op, j, got.mask(), want)
				}
			}
			if a.mask() != i || b.mask() != j {
				t.Fatalf("set operation mutated its arguments")
			}
		}
	}
	for _, n := range []int64{-1, math.MaxInt64, math.MinInt64, 1 << 52} {
		if got := setFromMask(n).mask(); got != n {
			t.Errorf("mask %d became %d", n, got)
		}
	}
}

func TestSets_Ranges(t *testing.T) {
	r := storageRuntime(t)
	full := setRange(math.MaxInt64, math.MinInt64)
	hole := setRange(3, 2)
	diff := full.combine(hole, "set.sub")
	if !diff.contains(math.MaxInt64) || diff.contains(2) || diff.contains(-1) || !diff.combine(hole, "set.add").Equal(full) {
		t.Fatalf("range boundaries %v", diff)
	}
	if full.items(r, numbers) != nil || !r.Failed() {
		t.Fatal("oversized array accepted")
	}
	r.Take()
	if got := hole.items(r, numbers); got == nil || len(got.Cells) != 2 || got.Cells[0].Value != int64(2) || !setFromArray(got).Equal(hole) {
		t.Fatalf("range items %v, %v", got, r.Take())
	}
}

func TestSets_Binding(t *testing.T) {
	l := baseLayout()
	l.Types = append(l.Types, Type{Kind: SetKind, Elem: 5}, Type{Kind: ArrayKind, Elem: 5, Len: -1}, Type{Kind: Variant})
	r, err := New(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	bind := func(name string, result ID, params ...ID) Builtin {
		t.Helper()
		f := l.bindSet(&Function{Name: name, Return: result, Params: params})
		if f == nil {
			t.Fatalf("missing %s", name)
		}
		return f
	}
	s := bind("set.include", 7, 7, 5)(r, []any{EmptySet(), true})
	items := bind("set.items", 8, 7)(r, []any{s}).(*Array)
	if len(items.Cells) != 1 || items.Cells[0].Value != true {
		t.Fatalf("boolean items %v", items.Cells)
	}
	if got := bind("set.tovariant", 9, 7)(r, []any{s}); got != int64(2) {
		t.Fatalf("Variant(set) = %v", got)
	}
	if l.bindSet(&Function{Name: "set.include", Return: 7, Params: []ID{7, 2}}) != nil {
		t.Fatal("invalid element accepted")
	}
}

func TestSets_Operators(t *testing.T) {
	l := baseLayout()
	l.Types = append(l.Types, Type{Kind: SetKind, Elem: 2}, Type{Kind: ArrayKind, Elem: 2, Len: -1}, Type{Kind: SetKind, Elem: 2})
	r, err := New(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	bind := func(name string, result ID, params ...ID) Builtin {
		t.Helper()
		f := l.bindSet(&Function{Name: "set." + name, Return: result, Params: params})
		if f == nil {
			t.Fatalf("missing set.%s", name)
		}
		return f
	}
	a := r.NewArray(8, 5)
	for i, n := range []int64{5, 3, 4, 3, -2} {
		a.Cells[i].Value = n
	}
	x := bind("fromarray", 7, 8)(r, []any{a})
	y := bind("range", 7, 2, 2)(r, []any{int64(4), int64(6)})
	mask := bind("toint", 2, 7)
	for name, want := range map[string]int64{"add": 120, "sub": 8, "mul": 48} {
		v := bind(name, 7, 7, 7)(r, []any{x, y})
		if got := mask(r, []any{v}); got != want {
			t.Errorf("%s mask %v, want %d", name, got, want)
		}
	}
	z := bind("fromint", 7, 2)(r, []any{int64(8)})
	if bind("le", 5, 7, 7)(r, []any{z, x}) != true || bind("ge", 5, 7, 7)(r, []any{z, x}) != false {
		t.Fatal("subset ordering")
	}
	z = bind("exclude", 7, 7, 2)(r, []any{z, int64(3)})
	if !z.(*Set).Equal(bind("empty", 7)(r, nil).(*Set)) || bind("contains", 5, 7, 2)(r, []any{z, int64(3)}) != false {
		t.Fatal("exclusion")
	}
	if !setRange(-9, -5).Equal(EmptySet()) || !setFromArray(nil).Equal(EmptySet()) {
		t.Fatal("empty range or nil array")
	}
	if l.bindSet(&Function{Name: "set.add", Params: []ID{7, 9}, Return: 7}) != nil {
		t.Fatal("mixing distinct types accepted")
	}
}
