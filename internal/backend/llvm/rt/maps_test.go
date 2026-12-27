package rt

import (
	"fmt"
	"math"
	"slices"
	"testing"
)

const (
	mapText ID = iota + 7
	mapPair
	mapPairs
	mapNumbers
	mapItems
	mapKeys
	mapObjects
	mapClass
)

func mapRuntime(t *testing.T) *Runtime {
	t.Helper()
	l := baseLayout()
	l.Types = append(l.Types,
		Type{Kind: MapKind, Key: 4, Elem: 2},
		Type{Kind: RecordKind, Fields: []Field{{Type: 2}}},
		Type{Kind: MapKind, Key: 4, Elem: mapPair},
		Type{Kind: ArrayKind, Elem: 2, Len: -1},
		Type{Kind: MapKind, Key: mapPair, Elem: mapNumbers},
		Type{Kind: ArrayKind, Elem: 4, Len: -1},
		Type{Kind: MapKind, Key: mapClass, Elem: mapClass},
		Type{Kind: Class},
	)
	r, err := New(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestMaps_BucketOrder(t *testing.T) {
	r := mapRuntime(t)
	m := r.NewMap(mapText)
	for _, key := range []string{"a", "b"} {
		r.Store(r.MapIndex(m, TextOf(key), 2), int64(1))
	}
	keys := r.bindMap(&Function{Name: "map.keys", Params: []ID{mapText}, Return: mapKeys})(r, []any{m}).(*Array)
	if len(keys.Cells) != 2 || keys.Cells[0].Value != TextOf("b") || keys.Cells[1].Value != TextOf("a") {
		t.Fatalf("key order %v", keys.Cells)
	}
	if got := mapStringHash(TextOf("\u6261\u6463\u6665\u6867\u6a69\u6c6b\u6e6d\u706f")); got != 0x9d2d8b62 {
		t.Fatalf("long UTF-16 hash = %x", got)
	}
	if got := r.mapHash(int64(10)); got != 2295946489 {
		t.Fatalf("integer hash = %d", got)
	}
	if r.bindMap(&Function{Name: "map.delete", Params: []ID{mapText, 2}, Return: 5}) != nil {
		t.Fatal("wrong key type accepted")
	}
}

func TestMaps_GrowthAndDeletion(t *testing.T) {
	r := mapRuntime(t)
	m := r.NewMap(mapText)
	key := func(i int) Text { return TextOf(fmt.Sprintf("long key 🎵%d", i)) }
	slot := func(i int) *Cell { return r.MapIndex(m, key(i), 2) }
	first := slot(0)
	for i := range 160 {
		r.Store(slot(i), int64(i+1))
	}
	if r.Load(first) != int64(1) {
		t.Fatal("address lost after growth")
	}
	del := r.bindMap(&Function{Name: "map.delete", Params: []ID{mapText, 4}, Return: 5})
	for i := 0; i < 160; i += 3 {
		if del(r, []any{m, key(i)}) != true || del(r, []any{m, key(i)}) != false {
			t.Fatalf("delete %d", i)
		}
	}
	for i := range 160 {
		want := int64(i + 1)
		if i%3 == 0 {
			want = 0
		}
		if got := r.Load(slot(i)); got != want {
			t.Fatalf("key %d = %v, want %d", i, got, want)
		}
	}
	if m.Len() != 106 {
		t.Fatalf("missing key inserted on read, length %d", m.Len())
	}
	r.Store(first, int64(42))
	if r.Load(slot(0)) != int64(42) {
		t.Fatal("address lost after deletion")
	}
	r.bindMap(&Function{Name: "map.clear", Params: []ID{mapText}, Return: 1})(r, []any{m})
	if r.Load(first) != int64(0) || m.Len() != 0 || r.Failed() {
		t.Fatalf("clear: %v", r.Take())
	}
}

func TestMaps_MissingKey(t *testing.T) {
	r := mapRuntime(t)
	m := r.NewMap(mapPairs)
	entry := r.MapIndex(&Cell{Value: m}, TextOf("x"), mapPair)
	field := r.Field(entry, mapPair, 0)
	if r.Load(field) != int64(0) || m.Len() != 0 {
		t.Fatal("field read inserted default")
	}
	r.Store(field, int64(7))
	if m.Len() != 1 || r.Load(field) != int64(7) {
		t.Fatal("field write lost")
	}
	empty := r.MapIndex(nil, TextOf("x"), 2)
	if r.Load(empty) != int64(0) {
		t.Fatal("nil map read")
	}
	r.Store(empty, int64(7))
	if e := r.Take(); e == nil || e.Message != "Cannot write to nil associative array" {
		t.Fatalf("nil map write: %v", e)
	}
}

func TestMaps_SnapshotAndLazyArray(t *testing.T) {
	r := mapRuntime(t)
	m := r.NewMap(mapItems)
	k := r.NewRecord(mapPair)
	a := r.Load(r.MapIndex(m, k, mapNumbers)).(*Array)
	if m.Len() != 0 {
		t.Fatal("array read inserted default")
	}
	k.Fields[0].Value = int64(1)
	r.Resize(a, 1)
	if m.Len() != 1 || r.Load(r.MapIndex(m, r.NewRecord(mapPair), mapNumbers)) != a {
		t.Fatal("write missed original key")
	}
	if r.Load(r.MapIndex(m, k, mapNumbers)) == a || m.Len() != 1 {
		t.Fatal("changed key matched")
	}
}

func TestMaps_CleanupOrder(t *testing.T) {
	r := mapRuntime(t)
	m := r.NewMap(mapObjects)
	r.Retain(m)
	var drops []string
	probe := func(name string) *storageProbe {
		return &storageProbe{onRelease: func() { drops = append(drops, name) }}
	}
	k, v := probe("key"), probe("value")
	r.Store(r.MapIndex(m, k, mapClass), v)
	if k.refs != 1 || v.refs != 1 {
		t.Fatal("entry owners")
	}
	r.bindMap(&Function{Name: "map.clear", Params: []ID{mapObjects}, Return: 1})(r, []any{m})
	r.Store(r.MapIndex(m, k, mapClass), v)
	r.Release(m)
	if !slices.Equal(drops, []string{"value", "key", "key", "value"}) || k.refs != 0 || v.refs != 0 {
		t.Fatalf("cleanup: %v", drops)
	}
}

func TestMaps_LazyNestedWrites(t *testing.T) {
	r := mapRuntime(t)
	k := TextOf("nested")
	for _, elem := range []ID{mapNumbers, mapText} {
		// Retrying a failed mutation of a default must not turn it into a
		// detached, writable collection.
		value := r.Load(r.MapIndex(nil, k, elem))
		for attempt := range 2 {
			if elem == mapNumbers {
				r.Resize(value.(*Array), 1)
			} else {
				r.Store(r.MapIndex(value, k, 2), int64(7))
			}
			if e := r.Take(); e == nil || e.Message != "Cannot write to nil associative array" {
				t.Errorf("type %d retry %d: %v", elem, attempt, e)
			}
		}
	}
}

func TestMaps_ReentrantCleanup(t *testing.T) {
	l := baseLayout()
	l.Types = append(l.Types, Type{Kind: Class}, Type{Kind: RecordKind, Fields: []Field{{Type: 7}, {Type: 7}}}, Type{Kind: MapKind, Key: 2, Elem: 8})
	r, err := New(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, clearMap := range []bool{false, true} {
		m := r.NewMap(9)
		r.Retain(m)
		slot := r.MapIndex(m, int64(1), 8)
		first, second, other := new(storageProbe), new(storageProbe), new(storageProbe)
		r.Store(r.Field(slot, 8, 0), first)
		r.Store(r.Field(slot, 8, 1), second)
		previous := r.Load(slot)
		first.onRelease = func() {
			if m.Len() != 0 {
				t.Error("removed entry visible to its destructor")
			}
			r.Store(r.Field(previous, 8, 1), other)
			if second.refs != 1 {
				t.Error("later owner released before first destructor returned")
			}
			r.Store(r.Field(slot, 8, 0), other)
			r.Fail("cleanup")
		}
		if clearMap {
			m.clear(r, false)
		} else {
			m.delete(r, int64(1))
		}
		if e := r.Take(); e == nil || e.Message != "cleanup" {
			t.Fatalf("cleanup: %v", e)
		}
		if first.refs != 0 || second.refs != 0 || other.refs != 1 || m.Len() != 1 {
			t.Errorf("cleanup refs: %d %d %d, count %d", first.refs, second.refs, other.refs, m.Len())
		}
		r.Release(m)
		if other.refs != 0 {
			t.Fatal("leftover reference")
		}
	}
}

func TestMaps_KeyEqualityAndHashes(t *testing.T) {
	r := mapRuntime(t)
	nested := r.NewRecord(mapPair)
	nested.Fields[0].Value = int64(-6)
	pair := &Array{Static: true, Cells: []Cell{{Value: nested}, {Value: int64(15)}}}
	for _, tc := range []struct{ a, b any }{
		{nil, nil},
		{float64(0), math.Copysign(0, -1)},
		{int64(1<<50 + 7), int64(1<<50 + 7)},
		{1.25, 1.25}, {true, true}, {false, false}, {ClassRef(3), ClassRef(3)},
		{setRange(3, 4), setFromMask(24)},
		{pair, Clone(pair)},
		{r.BindClosure(2, nil), r.BindClosure(2, nil)},
	} {
		if !r.sameElement(tc.a, tc.b) || r.mapHash(tc.a) != r.mapHash(tc.b) {
			t.Errorf("mismatched hash or identity: %v %v", tc.a, tc.b)
		}
	}
	if r.sameElement(r.NewArray(mapNumbers, 0), r.NewArray(mapNumbers, 0)) {
		t.Fatal("dynamic arrays lost reference identity")
	}
}

func TestMaps_TypeIdentity(t *testing.T) {
	r := mapRuntime(t)
	m := r.NewMap(mapItems)
	if m.key != mapPair || m.elem != mapNumbers {
		t.Fatalf("map key and element IDs = %d, %d", m.key, m.elem)
	}
}

func TestMaps_DeferredRecordArray(t *testing.T) {
	l := baseLayout()
	l.Types = append(l.Types,
		Type{Kind: ArrayKind, Elem: 2, Len: -1},
		Type{Kind: RecordKind, Fields: []Field{{Name: "xs", Type: 7}}},
		Type{Kind: MapKind, Key: 4, Elem: 8},
	)
	r, err := New(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := r.NewMap(9)
	r.Retain(m)
	slot := r.MapIndex(m, TextOf("a"), 8)
	xs := r.Field(slot, 8, 0)
	a := r.Load(xs).(*Array)
	if len(a.Cells) != 0 || m.Len() != 0 {
		t.Fatal("field read inserted default record")
	}
	listCall(t, r, "add", 1, 7, 2)(r, []any{a, int64(1)})
	if m.Len() != 1 || r.Load(xs) != a || a.refs != 1 {
		t.Fatalf("write through missing record: length %d refs %d exception %v", m.Len(), a.refs, r.Take())
	}
	checkList(t, r.Load(xs).(*Array), int64(1))
	r.Release(m)
	if a.refs != 0 {
		t.Fatalf("default record kept %d array references", a.refs)
	}
}

func TestMaps_DeferredInlineLeaves(t *testing.T) {
	l := baseLayout()
	l.Types = append(l.Types,
		Type{Kind: ArrayKind, Elem: 2, Len: -1},
		Type{Kind: MapKind, Key: 4, Elem: 7},
		Type{Kind: RecordKind, Fields: []Field{{Name: "lookup", Type: 8}, {Name: "xs", Type: 7}}},
		Type{Kind: ArrayKind, Elem: 9, Low: 1, Len: 2},
		Type{Kind: MapKind, Key: 4, Elem: 10},
	)
	r, err := New(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	outer := r.NewMap(11)
	key := TextOf("a")
	slot := r.MapIndex(outer, key, 10)
	// The two records originate in one as-yet absent static array.
	rows := r.Load(slot)
	lookup := r.Load(r.Field(r.Index(rows, 1), 9, 0)).(*Map)
	sibling := r.Load(r.Field(r.Index(rows, 2), 9, 1)).(*Array)
	xs := r.Load(r.MapIndex(lookup, TextOf("b"), 7)).(*Array)
	if outer.Len() != 0 || lookup.Len() != 0 {
		t.Fatal("nested lookup inserted a key")
	}
	listCall(t, r, "add", 1, 7, 2)(r, []any{xs, int64(6)})
	if outer.Len() != 1 || lookup.Len() != 1 || r.Load(r.Field(r.Index(slot, 1), 9, 0)) != lookup {
		t.Fatalf("nested mutation lost, lengths %d, %d", outer.Len(), lookup.Len())
	}
	if !outer.delete(r, key) {
		t.Fatal("missing nested entry")
	}
	r.Resize(sibling, 1)
	if outer.Len() != 0 || r.Failed() {
		t.Fatalf("stale sibling resurrected entry: %v", r.Take())
	}
}

func TestMaps_DeferredWriteDoesNotReplaceNewerEntry(t *testing.T) {
	l := baseLayout()
	l.Types = append(l.Types,
		Type{Kind: ArrayKind, Elem: 2, Len: -1},
		Type{Kind: RecordKind, Fields: []Field{{Type: 7}, {Type: 7}}},
		Type{Kind: MapKind, Key: 4, Elem: 8},
	)
	r, err := New(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := r.NewMap(9)
	k := TextOf("a")
	slot := r.MapIndex(m, k, 8)
	previous := r.Load(slot).(*Record)
	a := previous.Fields[0].Value.(*Array)
	b := previous.Fields[1].Value.(*Array)
	r.Store(slot, r.NewRecord(8))
	r.Resize(a, 1)
	if r.Load(r.Field(slot, 8, 0)) == a {
		t.Fatal("stale default replaced the current entry")
	}
	m.delete(r, k)
	r.Resize(b, 1)
	if m.Len() != 0 || r.Failed() {
		t.Fatalf("default committed twice: %v", r.Take())
	}
}
