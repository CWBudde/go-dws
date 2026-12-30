package rt

import (
	"math"
	"testing"
)

func TestArray_LiveIndex(t *testing.T) {
	r := storageRuntime(t)
	a := r.NewArray(numbers, 2)
	alias := Clone(a).(*Array)
	base := &Cell{Value: a}
	index := r.Index(base, 1)
	r.Store(index, int64(7))
	r.Resize(alias, 200)
	if got := r.Load(index); got != int64(7) {
		t.Fatalf("after growing through alias got %v", got)
	}
	a.Cells[0], a.Cells[1] = a.Cells[1], a.Cells[0]
	if got := r.Load(index); got != int64(0) {
		t.Fatalf("after reorder got %v", got)
	}
	r.Resize(a, 0)
	r.Store(index, int64(3))
	if e := r.Take(); e == nil || e.Message != "Upper bound exceeded! Index 1" {
		t.Fatalf("stale write error = %v", e)
	}
	r.Resize(a, 2)
	if got := r.Load(index); got != int64(0) {
		t.Fatalf("after regrowth got %v", got)
	}
	r.Store(index, int64(19))
	if got := r.Load(r.Index(alias, 1)); got != int64(19) {
		t.Fatalf("after regrowth write got %v", got)
	}
	replacement := r.NewArray(numbers, 2)
	r.Store(base, replacement)
	r.Store(index, int64(21))
	if replacement.Cells[1].Value != int64(21) || a.Cells[1].Value != int64(19) || r.Failed() {
		t.Fatalf("old, new, exception = %v, %v, %v", a.Cells[1].Value, replacement.Cells[1].Value, r.Take())
	}
}

func TestArray_Bounds(t *testing.T) {
	r := storageRuntime(t)
	r.At = Position{Line: 3, Column: 7}
	a := r.NewArray(extreme, 2)
	r.Store(r.Index(a, math.MinInt64+2), int64(1))
	if a.Cells[1].Value != int64(1) {
		t.Fatal("index lost precision")
	}
	for _, tc := range []struct {
		base  any
		want  string
		index int64
	}{
		{a, "Lower bound exceeded! Index -9223372036854775808", math.MinInt64},
		{a, "Upper bound exceeded! Index 9223372036854775807", math.MaxInt64},
		{nil, "Lower bound exceeded! Index -1", -1},
		{nil, "Upper bound exceeded! Index 0", 0},
	} {
		if addr := r.Index(tc.base, tc.index); addr != nil {
			t.Fatalf("Index(%d) returned a usable address", tc.index)
		}
		if e := r.Take(); e == nil || e.Message != tc.want || e.Position != r.At {
			t.Errorf("Index(%d) error = %#v, want %s at %#v", tc.index, e, tc.want, r.At)
		}
		r.Load(r.Index(tc.base, tc.index))
		if e := r.Take(); e == nil || e.Message != tc.want {
			t.Errorf("load lost bounds error for %d: %v", tc.index, e)
		}
	}
}

func TestArray_LengthErrors(t *testing.T) {
	r := storageRuntime(t)
	a := r.NewArray(numbers, 1)
	for _, tc := range []struct {
		want string
		n    int64
	}{
		{"Array.SetLength expects non-negative length, got -9223372036854775808", math.MinInt64},
		{"Array length too large", MaxElements + 1},
		{"Array length too large", math.MaxInt64},
	} {
		r.Resize(a, tc.n)
		if e := r.Take(); e == nil || e.Message != tc.want || len(a.Cells) != 1 {
			t.Errorf("Resize(%d) error = %v, resulting length = %d", tc.n, e, len(a.Cells))
		}
	}
	if a := r.NewArray(blocks, MaxElements/2); a != nil {
		t.Fatal("accepted oversized nested inline array")
	}
	if e := r.Take(); e == nil || e.Message != "Array length too large" {
		t.Fatalf("nested allocation error = %v", e)
	}
}

func TestArray_SharedLifetime(t *testing.T) {
	r := storageRuntime(t)
	a := r.NewArray(objects, 1)
	p := new(storageProbe)
	r.Store(r.Index(a, 0), p)
	if p.refs != 0 {
		t.Fatal("array literal acquired ownership before its first retain")
	}
	r.Retain(a)
	r.Retain(a)
	r.Resize(a, 2)
	r.Store(r.Index(a, 1), p)
	r.Release(a)
	if p.refs != 2 {
		t.Fatalf("two elements and one remaining owner: %d refs", p.refs)
	}
	r.Resize(a, 1)
	if p.refs != 1 {
		t.Fatalf("one remaining element: %d refs", p.refs)
	}
	r.Release(a)
	if p.refs != 0 || r.Failed() {
		t.Fatalf("after last release: %d refs, error %v", p.refs, r.Take())
	}
}

func TestArray_ShrinkCleanup(t *testing.T) {
	r := storageRuntime(t)
	a := r.NewArray(objects, 2)
	r.Retain(a)
	first := &storageProbe{onRelease: func() {
		// Destructors can repopulate the very array being truncated.
		r.Resize(a, 1)
		r.Fail("release failed")
	}}
	second := new(storageProbe)
	r.Assign(r.Index(a, 0), first)
	r.Assign(r.Index(a, 1), second)
	r.Resize(a, 0)
	if e := r.Take(); e == nil || e.Message != "release failed" {
		t.Fatalf("destructor exception = %v", e)
	}
	if first.refs != 0 || second.refs != 0 || len(a.Cells) != 1 || a.Cells[0].Value != nil {
		t.Fatalf("after shrink refs = %d and %d, cells = %v", first.refs, second.refs, a.Cells)
	}
}

func TestArray_RecursiveReferences(t *testing.T) {
	r := storageRuntime(t)
	a := r.NewArray(tree, 2)
	if a.Cells[0].Value == a.Cells[1].Value {
		t.Fatal("default nested dynamic arrays share storage")
	}
	r.Retain(a)
	r.Store(r.Index(a, 0), a)
	if Clone(a) != a || r.Load(r.Index(a, 0)) != a {
		t.Fatal("recursive dynamic reference was copied")
	}
	r.Resize(a, 0)
	r.Release(a)
	if r.Failed() {
		t.Fatal(r.Take())
	}
}

func TestArray_LastReleaseCleanup(t *testing.T) {
	r := storageRuntime(t)
	a := r.NewArray(objects, 2)
	r.Retain(a)
	second := new(storageProbe)
	sibling := r.Index(a, 1)
	first := &storageProbe{onRelease: func() {
		if r.Load(sibling) != second {
			t.Error("borrowed sibling inaccessible during final release")
		}
		r.Resize(a, 0)
	}}
	r.Store(r.Index(a, 0), first)
	r.Store(sibling, second)
	r.Release(a)
	if first.refs != 0 || second.refs != 0 || r.Failed() {
		t.Fatalf("after reentrant final release: %d and %d refs, error %v", first.refs, second.refs, r.Take())
	}
}

func TestArray_ReplaceDuringResize(t *testing.T) {
	var r *Runtime
	var a *Array
	var first *Object
	r = objectRuntime(t, func(_ ID, args []any) any {
		if args[0] == first {
			r.Resize(a, 100)
		}
		return nil
	})
	a = r.NewArray(objList, 1)
	r.Retain(a)
	first = r.NewObject(objBase)
	second := r.NewObject(objBase)
	addr := r.Index(a, 0)
	r.Store(addr, first)
	r.Store(addr, second)
	if !first.destroyed || r.Load(addr) != second || len(a.Cells) != 100 {
		t.Error("destructor resize lost the replacement")
	}
	r.Release(a)
	if !second.destroyed || r.Failed() {
		t.Fatalf("replacement still has %d references, error %v", second.refs, r.Take())
	}
}

func TestArray_ReplaceAndRaise(t *testing.T) {
	r := storageRuntime(t)
	a := r.NewArray(objects, 1)
	r.Retain(a)
	addr := r.Index(a, 0)
	first := &storageProbe{onRelease: func() { r.Fail("raised") }}
	r.Store(addr, first)
	r.Store(addr, nil)
	if e := r.Take(); e == nil || e.Message != "raised" || r.Load(addr) != nil {
		t.Errorf("replacement not visible after failed destructor: %v", e)
	}
	r.Release(a)
	if first.refs != 0 || r.Failed() {
		t.Fatalf("after unwind: %d refs, error %v", first.refs, r.Take())
	}
}

func TestArray_DefaultGlobal(t *testing.T) {
	l := objectLayout()
	l.Globals = []ID{objList}
	r, err := New(l, func(_ ID, _ []any) any { return nil })
	if err != nil {
		t.Fatal(err)
	}
	global := &r.Globals[0]
	a := r.Load(global).(*Array)
	child := r.NewObject(objBase)
	r.Resize(a, 1)
	r.Store(r.Index(global, 0), child)
	r.Resize(a, 0)
	if !child.destroyed || r.Failed() {
		t.Fatalf("shrink of default global left %d refs, error %v", child.refs, r.Take())
	}
}
