package rt

import "testing"

func TestDynamicArrayIdentity(t *testing.T) {
	l := baseLayout()
	l.Types = append(l.Types, Type{Kind: ArrayKind, Elem: 2, Len: -1})
	r, err := New(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	a, b := r.NewArray(7, 0), r.NewArray(7, 1)
	if !r.Same(7, a, nil) || !r.Same(7, nil, a) || r.Same(7, b, nil) || r.Same(7, a, b) || !r.Same(7, b, b) {
		t.Error("wrong dynamic array nil or identity comparison")
	}
	r.Resize(b, 0)
	if !r.Same(7, b, nil) {
		t.Error("cleared array must coalesce")
	}
}

func TestAggregateVariants(t *testing.T) {
	l := baseLayout()
	l.Types = append(l.Types, Type{Kind: Variant}, Type{Kind: ArrayKind, Elem: 2, Len: 2}, Type{Kind: MapKind, Key: 4, Elem: 2}, Type{Kind: MapKind, Key: 2, Elem: 2}, Type{Kind: RecordKind, Fields: []Field{{Type: 7}}})
	r, err := New(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	arr := r.NewArray(8, 2)
	r.Store(r.Index(arr, 0), int64(42))
	v := r.NewCell(7)
	r.Store(v, int64(9))
	boxed := r.Convert(8, 7, arr)
	r.Retain(boxed)
	r.Store(v, boxed)
	r.Store(r.Index(arr, 0), int64(13))
	if r.Failed() {
		t.Fatal(r.Take())
	}
	val := r.Load(v)
	if !variantArray(scalar(val)) || variantType(val) != 8204 {
		t.Errorf("variant no longer an array")
	}
	if got := variantIndex(r, []any{val, int64(0)}); got != int64(42) {
		t.Errorf("index %v", got)
	}
	if got := r.Load(r.Index(r.Convert(7, 8, val), 0)); got != int64(42) {
		t.Errorf("lost snapshot %v", got)
	}
	rec := r.NewRecord(11)
	rec.Fields[0].Value = val
	rec2 := r.NewRecord(11)
	rec2.Fields[0].Value = int64(1)
	r.Assign(&Cell{Value: rec2}, rec)
	if r.Failed() {
		t.Error(r.Take())
	}
	r.Release(rec2)
	r.Release(boxed)
}

func TestVariantArrayBounds(t *testing.T) {
	r := &Runtime{At: Position{Line: 4, Column: 7}}
	a := &Array{Static: true, Low: -2, Cells: []Cell{{Value: int64(1)}, {Value: int64(2)}}}
	for _, tc := range []struct {
		want  any
		index int64
	}{{int64(1), -2}, {int64(2), -1}, {nil, -3}, {nil, 0}, {nil, 1<<63 - 1}} {
		if got := variantIndex(r, []any{boxInline(a), tc.index}); got != tc.want {
			t.Errorf("v[%d] = %v, want %v", tc.index, got, tc.want)
		}
		if e := r.Take(); (e == nil) != (tc.want != nil) || e != nil && e.Position != r.At {
			t.Errorf("index %d: unexpected error %v", tc.index, e)
		}
	}
}

func TestVariantMapKey(t *testing.T) {
	l := baseLayout()
	l.Types = append(l.Types, Type{Kind: Variant}, Type{Kind: MapKind, Key: 4, Elem: 2}, Type{Kind: MapKind, Key: 2, Elem: 2})
	r, err := New(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := r.NewMap(8)
	v := r.Convert(8, 7, a)
	if r.Convert(7, 8, v) != a {
		t.Fatal("map identity lost")
	}
	if got := r.Convert(7, 9, v); got != nil || r.Take() == nil {
		t.Error("incompatible map key accepted")
	}
}

func TestConvert(t *testing.T) {
	l := baseLayout()
	l.Types = append(l.Types, Type{Kind: Variant}, Type{Kind: Class, Name: "Box", Interfaces: []Implementation{{Type: 9}}}, Type{Kind: Interface, Name: "IBox"}, Type{Kind: SetKind, Elem: 2}, Type{Kind: FunctionKind, Return: 1})
	r, err := New(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	o := r.NewObject(8)
	for _, tc := range []struct {
		input any
		want  any
		from  ID
		to    ID
	}{
		{2.5, int64(2), 3, 2}, {TextOf(" 3!"), int64(3), 7, 2}, {TextOf("1.25"), 1.25, 7, 3}, {true, TextOf("True"), 7, 4}, {TextOf("001"), true, 7, 5},
		{o, o, 8, 9}, {o, interfaceView{o}, 9, 7}, {interfaceView{o}, o, 7, 8}, {nil, interfaceView{}, 9, 7}, {interfaceView{}, nil, 7, 9},
	} {
		if got := r.Convert(tc.from, tc.to, tc.input); r.Failed() || got != tc.want {
			t.Errorf("%v: got %v, %v", tc, got, r.Take())
		}
	}
	if !r.Same(10, EmptySet(), EmptySet()) || !r.Same(11, r.BindClosure(1, nil), r.BindClosure(1, nil)) || r.Same(8, r.NewObject(8), o) || r.Same(8, o, nil) {
		t.Error("wrong equality")
	}
	if r.Concat(TextOf("a"), TextOf("😀")) != TextOf("a😀") {
		t.Error("wrong concat")
	}
	r.Convert(7, 8, int64(3))
	if r.Take() == nil {
		t.Fatal("invalid conversion")
	}
}
