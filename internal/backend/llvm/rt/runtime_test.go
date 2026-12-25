package rt

import (
	"math"
	"strings"
	"testing"
)

func baseLayout() Layout {
	return Layout{Version: Version, Types: []Type{{}, {Kind: Void}, {Kind: Integer}, {Kind: Float}, {Kind: String}, {Kind: Boolean}, {Kind: ExceptionKind}},
		Functions: []Function{{}, {Name: "main", Return: 1}, {Name: "next", Return: 2, Params: []ID{2}}}}
}

func TestRuntimeLayout(t *testing.T) {
	l := baseLayout()
	l.Types = append(l.Types, Type{Kind: RecordKind, Fields: []Field{{Type: 2}, {Type: 2}}}, Type{Kind: ArrayKind, Len: 12, Elem: 7},
		Type{Kind: Enum, Members: []Member{{Name: "Minus", Ordinal: -1}}}, Type{Kind: ArrayKind, Elem: 10, Len: -1})
	l.Globals = []ID{4, 5, 7, 9, 10}
	r, err := New(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Width(7) != 3 || r.Width(8) != 37 || r.Width(10) != 1 {
		t.Fatal("wrong expanded layout")
	}
	for i, v := range []any{Text(""), false, nil, int64(-1)} {
		if i != 2 && r.Globals[i].Value != v {
			t.Fatalf("global %d = %#v", i, r.Globals[i].Value)
		}
	}
	if _, ok := r.Globals[2].Value.(*Record); !ok {
		t.Fatal("missing record")
	}
	if _, ok := r.Globals[4].Value.(*Array); !ok {
		t.Fatal("missing dynamic array")
	}
}

func TestRuntimeRejectsMalformedLayout(t *testing.T) {
	for _, tc := range []struct {
		change func(*Layout)
		name   string
	}{
		{func(l *Layout) { l.Version++ }, "version"},
		{func(l *Layout) { l.Types = nil }, "missingTypes"},
		{func(l *Layout) { l.Types = append(l.Types, Type{Kind: ArrayKind, Elem: 2, Len: 0, Low: math.MinInt64}) }, "nil high"},
		{func(l *Layout) { l.Types = append(l.Types, Type{Kind: ArrayKind, Elem: 2, Len: -1, Low: 1}) }, "dynamic low"},
		{func(l *Layout) { l.Types = append(l.Types, Type{Kind: ArrayKind, Elem: 38}) }, "badElement"},
		{func(l *Layout) { l.Globals = []ID{0} }, "badGlobal"},
		{func(l *Layout) { l.Functions[2].Params = []ID{40} }, "badParam"},
		{func(l *Layout) { l.Types = append(l.Types, Type{Kind: RecordKind, Fields: []Field{{Type: 7}}}) }, "cycle"},
		{func(l *Layout) { l.Types = append(l.Types, Type{Kind: Class, Parent: 7}) }, "inheritance"},
		{func(l *Layout) { l.Types = append(l.Types, Type{Kind: ArrayKind, Elem: 2, Len: math.MaxInt64}) }, "large"},
		{func(l *Layout) {
			l.Types = append(l.Types, Type{Kind: ArrayKind, Elem: 2, Len: 1 << 14}, Type{Kind: ArrayKind, Elem: 7, Len: 1 << 14})
		}, "product"},
		{func(l *Layout) { l.Types = append(l.Types, Type{Kind: Class, Destructor: 3}) }, "destructor"},
		{func(l *Layout) {
			l.Types = append(l.Types, Type{Kind: Class, Methods: []Method{{Signature: 2, Target: 99}}})
		}, "slot"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := baseLayout()
			tc.change(&l)
			if _, err := New(l, nil); err == nil {
				t.Fatal("malformed metadata accepted")
			}
		})
	}
}

func TestRuntimeRejectsMismatchedBindings(t *testing.T) {
	for _, tc := range []struct {
		change func(*Layout)
		name   string
	}{
		{func(l *Layout) { c := &l.Types[objBase]; c.Methods = append(c.Methods, c.Methods[0]) }, "duplicate slot"},
		{func(l *Layout) {
			c := &l.Types[objBase]
			c.Interfaces = append(c.Interfaces, Implementation{Type: objReader, Indirect: true})
		}, "duplicate interface"},
		{func(l *Layout) { l.Types[objBase].Destructor = objVirtual }, "destructor result"},
		{func(l *Layout) { l.Types[objBase].Destructor = objDestroyChild }, "destructor receiver"},
		{func(l *Layout) { l.Functions[objOverride].Params[0] = objOther }, "foreign receiver"},
		{func(l *Layout) { l.Functions[objOverride].Params[0] = objChildRef }, "receiver kind"},
		{func(l *Layout) { l.Functions[objOverride].Params[1] = objString }, "parameter type"},
		{func(l *Layout) { l.Functions[objOverride].Params = nil }, "missing receiver"},
		{func(l *Layout) { l.Functions[objOverride].Abstract = true }, "abstract target"},
		{func(l *Layout) { l.Types[objBaseRef].Elem = objString }, "bad class pointer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := objectLayout()
			tc.change(&l)
			if _, err := New(l, nil); err == nil {
				t.Fatal("mismatched metadata accepted")
			}
		})
	}
}

func TestRuntimeUnwind(t *testing.T) {
	var r *Runtime
	var err error
	r, err = New(baseLayout(), func(_ ID, args []any) any {
		if r.Failed() {
			t.Error("callback inherited pending exception")
		}
		r.At = Position{Line: 3, Column: 5, Routine: "next"}
		if args[0] == int64(0) {
			r.Fail("second")
		}
		return args[0]
	})
	if err != nil {
		t.Fatal(err)
	}
	pos := Position{Line: 17, Column: 2}
	r.At = pos
	r.Fail("first")
	if result := r.Call(2, []any{int64(9)}); result != int64(9) || r.At != pos {
		t.Fatal("wrong result or position")
	}
	first := r.Take()
	if first == nil || first.Message != "first" || first.Position != pos || r.Failed() {
		t.Fatalf("pending: %+v", first)
	}
	r.Raise(first)
	r.Call(2, []any{int64(0)})
	if e := r.Take(); e == nil || e.Message != "second" || e.Position.Line != 3 || e.Position.Routine != "next" {
		t.Fatalf("replacement: %+v", e)
	}
	r.Raise(first)
	if r.Take() != first {
		t.Fatal("rethrow lost identity")
	}
}

func TestRuntimeInvalidCalls(t *testing.T) {
	r, err := New(baseLayout(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []ID{0, 2, 3} {
		r.Call(bad, nil)
		if e := r.Take(); e == nil || e.Message == "" {
			t.Fatal("invalid call accepted", bad)
		}
	}
	r.Raise(nil)
	if e := r.Take(); e == nil || !strings.Contains(e.Message, "nil") {
		t.Fatal("nil throw accepted")
	}
}

type tracked struct {
	label string
	refs  int
	fail  bool
}

func (v *tracked) retain(*Runtime) { v.refs++ }
func (v *tracked) release(r *Runtime) {
	v.refs--
	if v.fail {
		r.Fail(v.label)
	}
}

func TestRuntimeStoreRef(t *testing.T) {
	r, err := New(baseLayout(), nil)
	if err != nil {
		t.Fatal(err)
	}
	a, b := &tracked{label: "a"}, &tracked{label: "b"}
	cell := new(Cell)
	r.StoreRef(cell, a)
	r.StoreRef(cell, a)
	if a.refs != 1 {
		t.Fatal("self assignment", a.refs)
	}
	r.StoreRef(cell, b)
	if a.refs != 0 || b.refs != 1 {
		t.Fatal("replacement", a, b)
	}
	b.fail = true
	r.StoreRef(cell, a)
	if e := r.Take(); e == nil || e.Message != "b" || cell.Value != a || a.refs != 1 || b.refs != 0 {
		t.Fatal("unwinding", a, b, e)
	}
	a.fail = true
	r.Retain(b)
	r.Drop([]Cell{*cell, {Value: b}})
	if e := r.Take(); e == nil || e.Message != "b" || a.refs != 0 || b.refs != 0 {
		t.Fatal("cleanup failed", a, b, e)
	}
}
