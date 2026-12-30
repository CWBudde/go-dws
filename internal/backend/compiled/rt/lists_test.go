package rt

import (
	"math"
	"slices"
	"testing"
)

const (
	listVoid ID = iota + 1
	listInt
	listFloat
	listString
	listBool
	listException
	listVariant
	listInts
	listFloats
	listStrings
	listVariants
	listPair
	listPairs
	listMatrix
	listCompare
	listBase
	listChild
	listBases
	listChildren
	listRecord
	listRecords
	listFunction
	listFunctions
)

func listRuntime(t *testing.T, call func(ID, []any) any) *Runtime {
	t.Helper()
	l := baseLayout()
	l.Types = append(l.Types,
		Type{Kind: Variant},
		Type{Kind: ArrayKind, Elem: listInt, Len: -1},
		Type{Kind: ArrayKind, Elem: listFloat, Len: -1},
		Type{Kind: ArrayKind, Elem: listString, Len: -1},
		Type{Kind: ArrayKind, Elem: listVariant, Len: -1},
		Type{Kind: ArrayKind, Elem: listInt, Len: 2, Low: -2},
		Type{Kind: ArrayKind, Elem: listPair, Len: -1},
		Type{Kind: ArrayKind, Elem: listInts, Len: -1},
		Type{Kind: FunctionKind, Params: []ID{listInt, listInt}, Return: listInt},
		Type{Kind: Class},
		Type{Kind: Class, Parent: listBase},
		Type{Kind: ArrayKind, Elem: listBase, Len: -1},
		Type{Kind: ArrayKind, Elem: listChild, Len: -1},
		Type{Kind: RecordKind, Fields: []Field{{Type: listInt}}},
		Type{Kind: ArrayKind, Elem: listRecord, Len: -1},
		Type{Kind: FunctionKind, Return: listVoid},
		Type{Kind: ArrayKind, Elem: listFunction, Len: -1},
	)
	l.Functions = append(l.Functions, Function{Name: "compare", Params: []ID{listInt, listInt}, Return: listInt},
		Function{Name: "method", Params: []ID{listBase}, Return: listVoid})
	r, err := New(l, call)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func listCall(t *testing.T, r *Runtime, name string, result ID, params ...ID) Builtin {
	t.Helper()
	f := r.bindList(&Function{Name: "array." + name, Return: result, Params: params})
	if f == nil {
		t.Fatalf("missing array.%s %v -> %d", name, params, result)
	}
	return f
}

func checkList(t *testing.T, a *Array, want ...any) {
	t.Helper()
	if a == nil || len(a.Cells) != len(want) {
		t.Fatalf("array = %v, want %v", a, want)
	}
	for i := range want {
		if a.Cells[i].Value != want[i] {
			t.Fatalf("array[%d] = %v, want %v", i, a.Cells[i].Value, want[i])
		}
	}
}

func TestLists_AddCopyAndConcat(t *testing.T) {
	r := listRuntime(t, nil)
	a := r.NewArray(listInts, 0)
	row := r.NewArray(listPair, 2)
	r.Store(r.Index(row, -2), int64(1))
	r.Store(r.Index(row, -1), int64(2))
	add := listCall(t, r, "add", listInt, listInts, listPair, listInt)
	if start := add(r, []any{a, row, int64(3)}); start != int64(0) {
		t.Fatalf("add start %v", start)
	}
	listCall(t, r, "add", listVoid, listInts, listInts)(r, []any{a, a})
	checkList(t, a, int64(1), int64(2), int64(3), int64(1), int64(2), int64(3))
	copied := listCall(t, r, "copy", listInts, listInts, listInt, listInt)(r, []any{a, int64(4), int64(math.MaxInt64)}).(*Array)
	r.Store(r.Index(a, 4), int64(0))
	checkList(t, copied, int64(2), int64(3))
	b := listCall(t, r, "concat", listVariants, listInts, listString)(r, []any{copied, TextOf("four")}).(*Array)
	checkList(t, b, int64(2), int64(3), TextOf("four"))
	pairs := r.NewArray(listPairs, 0)
	listCall(t, r, "add", listVoid, listPairs, listPair)(r, []any{pairs, row})
	r.Store(r.Index(row, -2), int64(7))
	checkList(t, pairs.Cells[0].Value.(*Array), int64(1), int64(2))
	matrix := r.NewArray(listMatrix, 0)
	listCall(t, r, "add", listVoid, listMatrix, listInts)(r, []any{matrix, a})
	checkList(t, matrix, a)
	if r.Failed() {
		t.Fatal(r.Take())
	}
}

func TestLists_Indexes(t *testing.T) {
	r := listRuntime(t, nil)
	a := r.NewArray(listPair, 2)
	r.Store(r.Index(a, -1), int64(7))
	contains := listCall(t, r, "contains", listBool, listPair, listInt)
	if contains(r, []any{a, int64(7)}) != true {
		t.Fatal("negative index treated as absent")
	}
	index := listCall(t, r, "indexof", listInt, listPair, listInt, listInt)
	if index(r, []any{a, int64(0), int64(math.MaxInt64)}) != int64(-1) || index(r, []any{a, int64(0), int64(math.MinInt64)}) != int64(-2) {
		t.Fatal("static bounds")
	}
	vIndex := listCall(t, r, "index", listInt, listVariant)
	if vIndex(r, []any{TextOf("5")}) != int64(5) || vIndex(r, []any{false}) != int64(0) {
		t.Fatal("variant index")
	}
	r.At = Position{Line: 3, Column: 5}
	vIndex(r, []any{Text("")})
	if e := r.Take(); e == nil || e.displayMessage() != TextOf("Could not cast variant from String to Integer") {
		t.Fatalf("empty index: %v", e)
	}
}

func TestLists_StaleAddress(t *testing.T) {
	r := listRuntime(t, nil)
	a := r.NewArray(listRecords, 1)
	r.At = Position{Routine: "Run", Line: 2, Column: 7}
	r.Index(a, 1)
	if e := r.Take(); e == nil || e.Position != r.At {
		t.Fatalf("initial bounds: %v", e)
	}
	addr := r.Field(r.Index(a, 0), listRecord, 0)
	r.Resize(a, 0)
	for _, access := range []func(){func() { r.Load(addr) }, func() { r.Store(addr, int64(7)) }} {
		access()
		if e := r.Take(); e == nil || e.Message != "Upper bound exceeded! Index 0" || e.Position != (Position{}) {
			t.Fatalf("stale index: %v", e)
		}
	}
	r.Resize(a, 1)
	r.Store(addr, int64(9))
	if r.Load(addr) != int64(9) {
		t.Fatal("address failed after regrowth")
	}
}

func TestLists_CallbackSort(t *testing.T) {
	var r *Runtime
	calls := 0
	r = listRuntime(t, func(id ID, args []any) any {
		if id != 3 || len(args) != 2 {
			t.Fatalf("callback %d %v", id, args)
		}
		calls++
		return args[1].(int64) - args[0].(int64)
	})
	a := r.NewArray(listInts, 3)
	a.Cells[0].Value = int64(1)
	a.Cells[2].Value = int64(3)
	callback := r.BindClosure(3, nil)
	sort := listCall(t, r, "sort", listInts, listInts, listCompare)
	if sort(r, []any{a, callback}) != a || calls == 0 {
		t.Fatal("missing callback")
	}
	checkList(t, a, int64(3), int64(1), int64(0))
	r.call = func(ID, []any) any { r.Fail("abort"); return nil }
	sort(r, []any{a, callback})
	if e := r.Take(); e == nil || e.Message != "abort" {
		t.Fatalf("sort exception: %v", e)
	}
	checkList(t, a, int64(3), int64(1), int64(0))
	r.call = func(ID, []any) any { r.Resize(a, 0); return int64(0) }
	sort(r, []any{a, callback})
	if !r.Failed() || len(a.Cells) != 0 {
		t.Fatal("resize during sort replaced storage")
	}
}

func TestLists_BoundMethods(t *testing.T) {
	r := listRuntime(t, nil)
	o := r.NewObject(listBase)
	method := func(receiver *Object) *Closure { return r.BindClosure(4, []any{receiver}) }
	a := r.NewArray(listFunctions, 0)
	listCall(t, r, "add", listVoid, listFunctions, listFunction)(r, []any{a, method(o)})
	index := listCall(t, r, "indexof", listInt, listFunctions, listFunction)
	if index(r, []any{a, method(o)}) != int64(0) || index(r, []any{a, method(r.NewObject(listBase))}) != int64(-1) {
		t.Fatal("bound method identity")
	}
}

func TestLists_OrderAndRemove(t *testing.T) {
	r := listRuntime(t, nil)
	a := r.NewArray(listStrings, 0)
	x, y, z := TextOf("x"), TextOf("y"), TextOf("z")
	listCall(t, r, "add", listVoid, listStrings, listString, listString, listString, listString)(r, []any{a, z, x, Text(""), y})
	listCall(t, r, "pack", listStrings, listStrings)(r, []any{a})
	checkList(t, a, z, x, y)
	listCall(t, r, "sort", listStrings, listStrings)(r, []any{a})
	checkList(t, a, x, y, z)
	listCall(t, r, "swap", listStrings, listStrings, listInt, listInt)(r, []any{a, int64(0), int64(2)})
	checkList(t, a, z, y, x)
	listCall(t, r, "reverse", listStrings, listStrings)(r, []any{a})
	move := listCall(t, r, "move", listVoid, listStrings, listInt, listInt)
	move(r, []any{a, int64(2), int64(0)})
	checkList(t, a, z, x, y)
	move(r, []any{a, int64(0), int64(2)})
	checkList(t, a, x, y, z)
	remove := listCall(t, r, "remove", listInt, listStrings, listString, listInt)
	if remove(r, []any{a, y, int64(2)}) != int64(-1) || remove(r, []any{a, y, int64(1)}) != int64(1) {
		t.Fatal("remove start")
	}
	checkList(t, a, x, z)
}

func TestLists_InsertAndMath(t *testing.T) {
	r := listRuntime(t, nil)
	a := r.NewArray(listFloats, 0)
	insert := listCall(t, r, "insert", listVoid, listFloats, listInt, listVariant)
	insert(r, []any{a, int64(0), TextOf("2,5")})
	r.At = Position{Line: 3, Column: 5}
	insert(r, []any{a, int64(0), TextOf("bad")})
	if e := r.Take(); e == nil || e.Class != "Exception" || e.displayMessage() != TextOf("\"bad\" is not a valid floating point value") {
		t.Fatalf("insert cast: %v", e)
	}
	insert(r, []any{a, int64(-1), TextOf("bad")})
	if e := r.Take(); e == nil || e.Message != "Lower bound exceeded! Index -1" {
		t.Fatalf("insert bounds: %v", e)
	}
	checkList(t, a, 2.5)
	insert(r, []any{a, int64(0), int64(3)})
	listCall(t, r, "offset", listFloats, listFloats, listFloat)(r, []any{a, 0.5})
	listCall(t, r, "multiply", listFloats, listFloats, listFloat)(r, []any{a, 2.0})
	listCall(t, r, "multiplyadd", listFloats, listFloats, listFloat, listFloat)(r, []any{a, 2.0, 1.0})
	checkList(t, a, 15.0, 13.0)
	listCall(t, r, "reciprocal", listFloats, listFloats)(r, []any{a})
	checkList(t, a, 1.0/15, 1.0/13)
}

func TestLists_Ownership(t *testing.T) {
	r := listRuntime(t, nil)
	a := r.NewArray(listBases, 0)
	r.Retain(a)
	var drops []int
	probe := func(i int) *storageProbe { return &storageProbe{onRelease: func() { drops = append(drops, i) }} }
	first, second, last := probe(1), probe(2), probe(3)
	listCall(t, r, "add", listVoid, listBases, listBase, listBase, listBase)(r, []any{a, first, second, last})
	if first.refs != 1 || second.refs != 1 || last.refs != 1 {
		t.Fatal("missing element ownership")
	}
	if listCall(t, r, "peek", listBase, listBases)(r, []any{a}) != last {
		t.Fatal("peek value")
	}
	if listCall(t, r, "pop", listBase, listBases)(r, []any{a}) != last || last.refs != 1 {
		t.Fatal("pop did not transfer ownership")
	}
	first.onRelease = func() { drops = append(drops, 1); r.Resize(a, 1); r.Fail("drop") }
	listCall(t, r, "delete", listVoid, listBases, listInt, listInt)(r, []any{a, int64(0), int64(math.MaxInt64)})
	if e := r.Take(); e == nil || e.Message != "drop" || !slices.Equal(drops, []int{1, 2}) {
		t.Fatalf("delete: %v, %v", drops, e)
	}
	checkList(t, a, nil)
	r.Release(last)
	r.Release(a)
	if !slices.Equal(drops, []int{1, 2, 3}) {
		t.Fatalf("final drops: %v", drops)
	}
}

func TestLists_InvalidSignatures(t *testing.T) {
	r := listRuntime(t, nil)
	for _, f := range []Function{
		{Name: "array.add", Params: []ID{listPair, listInt}, Return: listVoid},
		{Name: "array.add", Params: []ID{listInts, listString}, Return: listVoid},
		{Name: "array.copy", Params: []ID{listInts}, Return: listFloats},
		{Name: "array.sort", Params: []ID{listFloats, listCompare}, Return: listFloats},
		{Name: "array.indexof", Params: []ID{listInts, listString}, Return: listInt},
		{Name: "array.upcast", Params: []ID{listBases}, Return: listChildren},
		{Name: "array.setlength", Params: []ID{listInts, listString}, Return: listVoid},
		{Name: "array.insert", Params: []ID{listInts, listInt, listVariant}, Return: listVoid},
		{Name: "array.swap", Params: []ID{listInts, listInt}, Return: listInts},
	} {
		if r.bindList(&f) != nil {
			t.Errorf("accepted %+v", f)
		}
	}
	a := r.NewArray(listChildren, 0)
	if listCall(t, r, "upcast", listBases, listChildren)(r, []any{a}) != a {
		t.Fatal("upcast lost identity")
	}
}

func TestLists_MutationErrors(t *testing.T) {
	r := listRuntime(t, nil)
	a := r.NewArray(listInts, 0)
	resize := listCall(t, r, "setlength", listVoid, listInts, listInt)
	clearList := listCall(t, r, "clear", listVoid, listInts)
	copyList := listCall(t, r, "copy", listInts, listInts, listInt, listInt)
	deleteList := listCall(t, r, "delete", listVoid, listInts, listInt, listInt)
	swap := listCall(t, r, "swap", listInts, listInts, listInt, listInt)
	move := listCall(t, r, "move", listVoid, listInts, listInt, listInt)
	resize(r, []any{a, int64(2)})
	a.Cells[0].Value = int64(1)
	for _, tc := range []struct {
		call          Builtin
		message       string
		first, second int64
	}{
		{copyList, "Positive count expected (got -1)", 0, -1},
		{copyList, "Upper bound exceeded! Index 2", 2, 0},
		{deleteList, "Array.Delete index 2 out of bounds (0..1)", 2, 0},
		{deleteList, "Array.Delete count must be non-negative, got -2", 0, -2},
		{swap, "Lower bound exceeded! Index -1", -1, 3},
		{swap, "Upper bound exceeded! Index 2", 1, 2},
		{move, "Lower bound exceeded! Index -1", 0, -1},
		{move, "Upper bound exceeded! Index 2", 2, 0},
	} {
		tc.call(r, []any{a, tc.first, tc.second})
		if e := r.Take(); e == nil || e.Message != tc.message {
			t.Errorf("want %q got %v", tc.message, e)
		}
		checkList(t, a, int64(1), int64(0))
	}
	deleteList(r, []any{a, int64(0), int64(0)})
	listCall(t, r, "sort", listInts, listInts)(r, []any{a})
	checkList(t, a, int64(0), int64(1))
	clearList(r, []any{a})
	checkList(t, a)
	listCall(t, r, "peek", listInt, listInts)(r, []any{nil})
	if e := r.Take(); e == nil || e.Message != "Upper bound exceeded! Index 0" {
		t.Errorf("nil peek %v", e)
	}
}

func TestLists_PreflightSelfAppend(t *testing.T) {
	r := listRuntime(t, nil)
	a := r.NewArray(listInts, 1)
	a.Cells[0].Value = int64(1)
	add := listCall(t, r, "add", listVoid, listInts, listInt, listInts, listInts)
	add(r, []any{a, int64(2), a, a})
	checkList(t, a, int64(1), int64(2), int64(1), int64(2), int64(1), int64(2), int64(1), int64(2))
	params := make([]ID, 22)
	args := make([]any, len(params))
	for i := range params {
		params[i] = listInts
		args[i] = a
	}
	listCall(t, r, "add", listVoid, params...)(r, args)
	if e := r.Take(); e == nil || e.Message != "Array length too large" || len(a.Cells) != 8 {
		t.Fatalf("partial append: %v, %d", e, len(a.Cells))
	}
}

func TestLists_PopFromBorrowedCopy(t *testing.T) {
	r := listRuntime(t, nil)
	source := r.NewArray(listBases, 1)
	r.Retain(source)
	obj := r.NewObject(listBase)
	r.Store(r.Index(source, 0), obj)
	copyList := listCall(t, r, "copy", listBases, listBases)(r, []any{source})
	result := listCall(t, r, "pop", listBase, listBases)(r, []any{copyList})
	if result != obj || obj.refs != 2 {
		t.Fatalf("Pop did not acquire the borrowed object, refs %d", obj.refs)
	}
	r.Release(result)
	if obj.destroyed || obj.refs != 1 || r.Load(r.Index(source, 0)) != obj {
		t.Fatal("releasing Pop destroyed the source object")
	}
	r.Release(source)
	if !obj.destroyed || r.Failed() {
		t.Fatalf("source release leaked the object: %v", r.Take())
	}
}

func TestLists_PopFromBorrowedInlineCopy(t *testing.T) {
	r := storageRuntime(t)
	source := r.NewArray(blocks, 1)
	r.Retain(source)
	raw := r.Index(source, 0)
	field := r.Field(r.Index(raw, -2), pair, 2)
	obj := r.NewObject(storageObject)
	r.Store(field, obj)
	copied := listCall(t, r, "copy", blocks, blocks)(r, []any{source})
	result := listCall(t, r, "pop", fixedPairs, blocks)(r, []any{copied}).(*Array)
	rec := r.Load(r.Index(result, -2)).(*Record)
	if result.borrowed || rec.borrowed || obj.refs != 2 {
		t.Fatalf("borrowed inline result: array %v record %v refs %d", result.borrowed, rec.borrowed, obj.refs)
	}
	r.Store(r.Field(rec, pair, 2), nil)
	if obj.refs != 1 || obj.destroyed {
		t.Fatal("owner not released by assignment")
	}
	r.Release(result)
	if obj.refs != 1 || r.Load(field) != obj {
		t.Fatal("inline Pop changed original element")
	}
	r.Release(source)
	if !obj.destroyed || r.Failed() {
		t.Fatalf("source release: %v", r.Take())
	}
}
