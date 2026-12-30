package rt

import (
	"math"
	"testing"
)

const (
	storageObject ID = iota + 8
	numbers
	pair
	fixedPairs
	pairs
	objects
	tree
	blocks
	extreme
)

func storageRuntime(t *testing.T) *Runtime {
	t.Helper()
	r, err := New(Layout{Version: Version, Types: []Type{
		{}, {Kind: Void}, {Kind: Boolean}, {Kind: Integer}, {Kind: Float},
		{Kind: String}, {Kind: Variant}, {Kind: ExceptionKind},
		storageObject: {Kind: Class, Name: "THolder", Fields: []Field{{Name: "Value", Type: storageObject}}},
		numbers:       {Kind: ArrayKind, Elem: 3, Len: -1},
		pair: {Kind: RecordKind, Fields: []Field{
			{Name: "N", Type: 3}, {Name: "Numbers", Type: numbers}, {Name: "Item", Type: storageObject},
		}},
		fixedPairs: {Kind: ArrayKind, Elem: pair, Low: -2, Len: 2},
		pairs:      {Kind: ArrayKind, Elem: pair, Len: -1},
		objects:    {Kind: ArrayKind, Elem: storageObject, Len: -1},
		tree:       {Kind: ArrayKind, Elem: tree, Len: -1},
		blocks:     {Kind: ArrayKind, Elem: fixedPairs, Len: -1},
		extreme:    {Kind: ArrayKind, Elem: 3, Low: math.MinInt64 + 1, Len: 2},
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// A managed leaf lets the tests observe excess retains as well as early releases.
type storageProbe struct {
	onRelease func()
	refs      int
}

func (p *storageProbe) retain(*Runtime) { p.refs++ }
func (p *storageProbe) release(*Runtime) {
	p.refs--
	if p.onRelease != nil {
		p.onRelease()
	}
}

func TestStorage_AssignThroughVar(t *testing.T) {
	r := storageRuntime(t)
	p := new(storageProbe)
	local := new(Cell)
	r.Store(local, p)
	if p.refs != 0 || r.Load(local) != p {
		t.Fatal("plain OpStore must leave ownership to explicit IR effects")
	}
	r.Store(local, nil)
	r.Assign(local, p)
	holder := r.NewObject(storageObject)
	field := r.Field(holder, storageObject, 0)
	r.Assign(field, p)
	r.Store(field, p)
	if p.refs != 2 || r.Load(field) != p {
		t.Fatalf("local and field own %d references, want 2", p.refs)
	}
	r.Assign(local, nil)
	r.Free(holder)
	if p.refs != 0 || r.Failed() {
		t.Fatalf("after clearing local and freeing holder: %d refs, error %v", p.refs, r.Take())
	}
	if r.Load(field) != nil || !r.Failed() {
		t.Fatal("field address stayed valid after Free")
	}
}

func TestStorage_InvalidAddresses(t *testing.T) {
	r := storageRuntime(t)
	record := r.NewRecord(pair)
	for _, f := range []func(){
		func() { r.Load(nil) },
		func() { r.Store(nil, 1) },
		func() { r.Assign(nil, 1) },
		func() { r.Field(nil, storageObject, 0) },
		func() { r.Field(record, pair, math.MaxUint32) },
		func() { r.Field(record, storageObject, 0) },
		func() { r.Field(int64(0), pair, 0) },
		func() { r.Index(record, 0) },
		func() { r.NewRecord(numbers) },
		func() { r.NewRecord(math.MaxUint32) },
		func() { r.NewArray(pair, 0) },
		func() { r.NewArray(math.MaxUint32, 0) },
		func() { r.NewArray(fixedPairs, 1) },
		func() { r.Resize(nil, 1) },
		func() { r.Resize(r.NewArray(fixedPairs, 2), 1) },
	} {
		f()
		if r.Take() == nil {
			t.Fatal("invalid address or layout did not signal an exception")
		}
	}
}

func TestStorage_ReentrantAssignment(t *testing.T) {
	r := storageRuntime(t)
	var slot Cell
	first, next, last := new(storageProbe), new(storageProbe), new(storageProbe)
	first.onRelease = func() {
		first.onRelease = nil
		if r.Load(&slot) != next || next.refs != 1 {
			t.Error("replacement not yet owned on destructor entry")
		}
		r.Assign(&slot, last)
		r.Fail("raised after reassignment")
	}
	r.Assign(&slot, first)
	r.Assign(&slot, next)
	if e := r.Take(); e == nil || e.Message != "raised after reassignment" {
		t.Fatalf("missing destructor exception: %v", e)
	}
	if r.Load(&slot) != last || first.refs != 0 || next.refs != 0 || last.refs != 1 {
		t.Fatalf("reentrant assignment: slot=%v, refs=%d,%d,%d", r.Load(&slot), first.refs, next.refs, last.refs)
	}
	r.Assign(&slot, nil)
	if last.refs != 0 {
		t.Fatalf("last value still has %d references", last.refs)
	}
}
