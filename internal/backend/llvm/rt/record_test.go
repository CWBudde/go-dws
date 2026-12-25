package rt

import "testing"

func TestRecord_InlineCopy(t *testing.T) {
	r := storageRuntime(t)
	src := r.NewArray(fixedPairs, 2)
	dst := &Cell{Value: r.NewArray(fixedPairs, 2)}
	first := r.Index(dst, -2)
	old := r.Load(first)
	alias := r.Field(old, pair, 0)
	elem := r.Index(src, -2)
	r.Store(r.Field(elem, pair, 0), int64(3))
	shared := r.NewArray(numbers, 1)
	r.Store(r.Field(elem, pair, 1), shared)
	r.Store(dst, src)
	if r.Load(first) != old || r.Load(alias) != int64(3) {
		t.Fatal("whole-array assignment replaced existing field storage")
	}
	r.Store(alias, int64(7))
	clone := Clone(r.Load(dst)).(*Array)
	r.Store(r.Field(r.Index(clone, -2), pair, 0), int64(11))
	if r.Load(alias) != int64(7) || r.Load(r.Field(elem, pair, 0)) != int64(3) {
		t.Fatal("inline values aliased after assignment or clone")
	}
	for _, base := range []any{dst, src, clone} {
		if r.Load(r.Field(r.Index(base, -2), pair, 1)) != shared {
			t.Fatal("copied dynamic array lost its identity")
		}
	}
	r.Store(dst, r.NewArray(fixedPairs, 2))
	if r.Load(alias) != int64(0) || r.Failed() {
		t.Fatalf("reset through outer assignment failed: %v", r.Take())
	}
}

func TestRecord_LiveFieldAcrossResize(t *testing.T) {
	r := storageRuntime(t)
	a := r.NewArray(pairs, 1)
	field := r.Field(r.Index(a, 0), pair, 0)
	r.Store(field, int64(42))
	r.Resize(a, 0)
	if r.Load(field) != nil || r.Take() == nil {
		t.Fatal("read through truncated element")
	}
	r.Resize(a, 1)
	if r.Load(field) != int64(0) {
		t.Fatal("new record reused old field")
	}
	r.Store(field, int64(19))
	if r.Load(r.Field(r.Index(a, 0), pair, 0)) != int64(19) || r.Failed() {
		t.Fatal("write did not reach new record")
	}
}

func TestRecord_RecursiveOwnership(t *testing.T) {
	r := storageRuntime(t)
	a := r.NewArray(blocks, 0)
	r.Retain(a)
	r.Resize(a, 1)
	rec := r.Index(r.Index(a, 0), -2)
	p := new(storageProbe)
	r.Store(r.Field(rec, pair, 2), p)
	v := Clone(r.Load(r.Index(a, 0)))
	r.Retain(v)
	var dst Cell
	r.Store(&dst, v)
	if p.refs != 3 {
		t.Fatalf("three copies own %d references", p.refs)
	}
	r.Release(v)
	r.Store(&dst, r.NewArray(fixedPairs, 2))
	if p.refs != 1 {
		t.Fatalf("after freeing two copies, %d references remain", p.refs)
	}
	r.Release(a)
	if p.refs != 0 || r.Failed() {
		t.Fatalf("after last release: %d refs, error %v", p.refs, r.Take())
	}
}

func TestRecord_BorrowedArrayLiteral(t *testing.T) {
	r := storageRuntime(t)
	a := r.NewArray(blocks, 1)
	item := r.Field(r.Index(r.Index(a, 0), -2), pair, 2)
	p := new(storageProbe)
	r.Store(item, p)
	loaded := r.Load(r.Index(a, 0))
	alias := r.Field(r.Load(r.Index(loaded, -1)), pair, 2)
	r.Store(alias, p)
	if p.refs != 0 {
		t.Fatal("an unbound array literal acquired a nested field")
	}
	r.Retain(a)
	if p.refs != 2 {
		t.Fatalf("bound array owns %d references", p.refs)
	}
	r.Assign(item, nil)
	r.Assign(alias, nil)
	r.Release(a)
	if p.refs != 0 || r.Failed() {
		t.Fatalf("released array: %d refs, error %v", p.refs, r.Take())
	}
}

func TestRecord_DetachLoadedArray(t *testing.T) {
	for _, mode := range []string{"shrink", "final release"} {
		t.Run(mode, func(t *testing.T) {
			r := storageRuntime(t)
			a := r.NewArray(blocks, 2)
			r.Retain(a)
			block := r.Load(r.Index(a, 1))
			second := new(storageProbe)
			first := &storageProbe{onRelease: func() {
				r.Store(r.Index(block, -1), r.NewRecord(pair))
			}}
			r.Store(r.Field(r.Index(block, -2), pair, 2), first)
			r.Store(r.Field(r.Index(block, -1), pair, 2), second)
			if mode == "shrink" {
				discarded := &a.Cells[1]
				r.Resize(a, 1)
				if discarded.Value != nil {
					t.Fatal("discarded slot still holds removed storage")
				}
			}
			r.Release(a)
			if first.refs != 0 || second.refs != 0 || r.Failed() {
				t.Fatalf("detached array: %d and %d refs, error %v", first.refs, second.refs, r.Take())
			}
		})
	}
}

func TestRecord_NestedReleaseSnapshot(t *testing.T) {
	for _, mode := range []string{"direct", "indirect", "loaded record"} {
		t.Run(mode, func(t *testing.T) {
			r := storageRuntime(t)
			a := r.NewArray(pairs, 2)
			r.Retain(a)
			var base any = a
			if mode == "indirect" {
				base = &Cell{Value: a}
			}
			var element any = r.Index(base, 1)
			if mode == "loaded record" {
				element = r.Load(r.Index(base, 1))
			}
			sibling := r.Field(element, pair, 2)
			p := new(storageProbe)
			first := &storageProbe{onRelease: func() { r.Store(sibling, nil) }}
			r.Store(r.Field(r.Index(base, 0), pair, 2), first)
			r.Store(sibling, p)
			r.Release(a)
			if p.refs != 0 || first.refs != 0 || r.Failed() {
				t.Fatalf("nested release: %d and %d refs, error %v", first.refs, p.refs, r.Take())
			}
		})
	}
}

func TestRecord_ReplaceDuringResize(t *testing.T) {
	r := storageRuntime(t)
	a := r.NewArray(blocks, 1)
	r.Retain(a)
	item := r.Index(a, 0)
	sibling := r.Field(r.Index(item, -1), pair, 2)
	next := new(storageProbe)
	old := &storageProbe{onRelease: func() {
		if r.Load(sibling) != next || next.refs != 2 {
			t.Error("partially assigned inline value on destructor entry")
		}
		r.Resize(a, 0)
	}}
	r.Store(r.Field(r.Index(item, -2), pair, 2), old)
	fresh := r.NewArray(fixedPairs, 2)
	r.Store(r.Field(r.Index(fresh, -1), pair, 2), next)
	r.Store(item, fresh)
	r.Release(fresh)
	r.Release(a)
	if old.refs != 0 || next.refs != 0 || r.Failed() {
		t.Fatalf("after detaching inline storage: %d and %d refs, error %v", old.refs, next.refs, r.Take())
	}
}

func TestRecord_ReplaceAndRaise(t *testing.T) {
	r := storageRuntime(t)
	dst := &Cell{Value: r.NewArray(fixedPairs, 2)}
	alias := r.Field(r.Load(r.Index(dst, -1)), pair, 2)
	first := &storageProbe{onRelease: func() { r.Fail("raised") }}
	last, next := new(storageProbe), new(storageProbe)
	r.Store(r.Field(r.Index(dst, -2), pair, 2), first)
	r.Store(alias, last)
	src := r.NewArray(fixedPairs, 2)
	r.Store(r.Field(r.Index(src, -1), pair, 2), next)
	r.Store(dst, src)
	if e := r.Take(); e == nil || e.Message != "raised" {
		t.Fatalf("destructor exception: %v", e)
	}
	if r.Load(alias) != next || first.refs != 0 || last.refs != 0 || next.refs != 2 {
		t.Fatalf("after destructor failure: alias=%v, refs=%d,%d,%d", r.Load(alias), first.refs, last.refs, next.refs)
	}
	r.Release(src)
	r.Release(r.Load(dst))
	if next.refs != 0 || r.Failed() {
		t.Fatalf("after cleanup: %d refs, error %v", next.refs, r.Take())
	}
}
