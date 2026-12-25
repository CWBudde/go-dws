package rt

import (
	"math"
	"slices"
	"testing"
)

const (
	objVoid ID = iota + 1
	objInt
	objString
	objBase
	objChild
	objLeaf
	objReader
	objWriter
	objMarker
	objOther
	objList
	objBaseRef
	objChildRef
)

const (
	objDestroyBase ID = iota + 1
	objDestroyChild
	objVirtual
	objOverride
	objOverload
	objOtherSlot
	objRead
	objReadString
	objWrite
	objClassMethod
	objClassOverride
)

func objectLayout() Layout {
	method := func(params ...ID) Function {
		abstract := params[0] == objReader || params[0] == objWriter
		return Function{Name: "Run", Params: params, Return: objInt, Abstract: abstract}
	}
	return Layout{Version: Version, Types: []Type{
		{}, {Kind: Void}, {Kind: Integer}, {Kind: String},
		objBase: {Kind: Class, Name: "Base", Destructor: objDestroyBase,
			Fields:     []Field{{Type: objInt}, {Type: objBase}, {Type: objList}},
			Interfaces: []Implementation{{Type: objReader}, {Type: objMarker, Indirect: true}},
			Methods: []Method{
				{Signature: objVirtual, Target: objVirtual},
				{Signature: objVirtual, Slot: 1, Target: objOtherSlot},
				{Signature: objOverload, Target: objOverload},
				{Signature: objRead, Target: objVirtual},
				{Signature: objReadString, Target: objOverload},
				{Signature: objClassMethod, Target: objClassMethod},
			}},
		objChild: {Kind: Class, Name: "Child", Parent: objBase, Destructor: objDestroyChild,
			Fields:     []Field{{Type: objInt}, {Type: objReader}},
			Interfaces: []Implementation{{Type: objWriter}},
			Methods: []Method{
				{Signature: objVirtual, Target: objOverride},
				{Signature: objWrite, Target: objOtherSlot},
				{Signature: objClassMethod, Target: objClassOverride},
			}},
		objLeaf:     {Kind: Class, Name: "Leaf", Parent: objChild},
		objReader:   {Kind: Interface, Name: "IReader"},
		objWriter:   {Kind: Interface, Name: "IWriter"},
		objMarker:   {Kind: Interface, Name: "IMarker"},
		objOther:    {Kind: Class, Name: "Other", Fields: []Field{{Type: objInt}}},
		objList:     {Kind: ArrayKind, Elem: objBase, Len: -1},
		objBaseRef:  {Kind: ClassRefKind, Elem: objBase, Name: "BaseClass"},
		objChildRef: {Kind: ClassRefKind, Elem: objChild, Name: "ChildClass"},
	}, Functions: []Function{
		{},
		objDestroyBase:   {Name: "Destroy", Params: []ID{objBase}, Return: objVoid},
		objDestroyChild:  {Name: "Destroy", Params: []ID{objChild}, Return: objVoid},
		objVirtual:       method(objBase, objInt),
		objOverride:      method(objChild, objInt),
		objOverload:      method(objBase, objString),
		objOtherSlot:     method(objBase, objInt),
		objRead:          method(objReader, objInt),
		objReadString:    method(objReader, objString),
		objWrite:         method(objWriter, objInt),
		objClassMethod:   method(objBaseRef),
		objClassOverride: method(objChildRef),
	}}
}

func objectRuntime(t *testing.T, call func(ID, []any) any) *Runtime {
	t.Helper()
	r, err := New(objectLayout(), call)
	if err != nil {
		t.Fatal(err)
	}
	r.At = Position{Line: 3, Column: 7, Routine: "main"}
	return r
}

func objectFault(t *testing.T, r *Runtime, message string) *Exception {
	t.Helper()
	e := r.Take()
	if e == nil || e.Message != message || e.Position != r.At {
		t.Fatalf("exception = %+v, want %q at %+v", e, message, r.At)
	}
	return e
}

func TestObject_InheritedFields(t *testing.T) {
	r := objectRuntime(t, nil)
	x, y := r.NewObject(objLeaf), r.NewObject(objLeaf)
	a, b := r.ObjectField(x, objBase, 0), r.ObjectField(x, objChild, 0)
	if a != &x.Fields[0] || b != &x.Fields[3] || a.Value != int64(0) || b.Value != int64(0) {
		t.Fatalf("inherited layout = %+v", x.Fields)
	}
	a.Value, b.Value = int64(42), int64(7)
	if a.Value != int64(42) || r.ObjectField(y, objBase, 0).Value != int64(0) ||
		r.ObjectField(x, objBase, 2).Value == r.ObjectField(y, objBase, 2).Value {
		t.Fatal("object fields overlap or share initial storage")
	}
	for _, tc := range [][2]ID{{objLeaf, 0}, {objOther, 0}, {objBase, 3}, {objBase, math.MaxUint32}, {0, 0}} {
		if r.ObjectField(x, tc[0], tc[1]) != nil || r.Take() == nil {
			t.Fatalf("invalid field %v accepted", tc)
		}
	}
	if r.ObjectField(nil, objBase, 0) != nil {
		t.Fatal("nil object has a field")
	}
	objectFault(t, r, "Object not instantiated")
	for _, id := range []ID{0, objInt, objReader, math.MaxUint32} {
		if r.NewObject(id) != nil || r.Take() == nil {
			t.Fatalf("allocated non-class %d", id)
		}
	}
}

func TestClass_IdentityAndInterfaces(t *testing.T) {
	r := objectRuntime(t, nil)
	x := r.NewObject(objLeaf)
	ref := r.ClassOf(x)
	if ref != ClassRef(objLeaf) || r.Cast(ref, objBaseRef, false) != ref || r.Cast(ref, objChildRef, false) != ref {
		t.Fatal("lost runtime class")
	}
	for _, value := range []any{x, ref} {
		for _, tc := range []struct {
			target     ID
			is, direct bool
		}{
			{objBase, true, false}, {objLeaf, true, false}, {objOther, false, false},
			{objReader, true, true}, {objWriter, true, true}, {objMarker, true, false},
		} {
			if r.Is(value, tc.target, false) != tc.is || r.Is(value, tc.target, true) != tc.direct {
				t.Errorf("wrong type test for %T against %d", value, tc.target)
			}
		}
	}
	reader := r.Cast(x, objReader, false)
	if reader != x || r.Cast(reader, objWriter, true) != x || r.Cast(reader, objBase, true) != x ||
		r.Cast(reader, objMarker, true) != x {
		t.Fatal("interface casts changed identity")
	}
}

func TestClass_Nil(t *testing.T) {
	r := objectRuntime(t, nil)
	for _, v := range []any{nil, ClassRef(0)} {
		if r.Is(v, objBase, false) || r.Cast(v, objBaseRef, false) != nil || r.Failed() {
			t.Fatal("nil class reference", r.Take())
		}
	}
	if r.Cast(nil, objBase, true) != nil || r.Cast(nil, objReader, false) != nil || r.Failed() {
		t.Fatal("nil object", r.Take())
	}
}

func TestClass_CastErrors(t *testing.T) {
	r := objectRuntime(t, nil)
	base := r.NewObject(objBase)
	for _, tc := range []struct {
		source        any
		message       string
		target        ID
		fromInterface bool
	}{
		{base, `Cannot cast instance of type "Base" to class "Child"`, objChild, false},
		{base, `Class "Base" does not implement interface "IWriter"`, objWriter, false},
		{base, `Cannot cast interface of "Base" to class "Child"`, objChild, true},
		{base, `Cannot cast interface of "Base" to interface "IWriter"`, objWriter, true},
		{ClassRef(objBase), `Cannot cast "Base" to class "ChildClass"`, objChildRef, false},
		{int64(1), `Cannot cast instance of type "Variant" to class "Base"`, objBase, false},
		{base, "Invalid cast target", objInt, false},
		{base, "Invalid cast target", math.MaxUint32, false},
	} {
		if r.Cast(tc.source, tc.target, tc.fromInterface) != nil {
			t.Fatal("invalid cast succeeded", tc)
		}
		want := "EScriptError"
		if r.kind(tc.target, Class) {
			want = "Exception"
		}
		if e := objectFault(t, r, tc.message); e.Class != want {
			t.Errorf("exception class = %q, want %q", e.Class, want)
		}
	}
}

func TestDispatch_DeclarationAndSlot(t *testing.T) {
	for _, target := range []ID{objOverride, objOtherSlot} {
		layout := objectLayout()
		layout.Types[objChild].Methods[0].Target = target
		r, err := New(layout, nil)
		if err != nil {
			t.Fatal(err)
		}
		base, leaf := r.NewObject(objBase), r.NewObject(objLeaf)
		for _, tc := range []struct {
			value                 any
			signature, slot, want ID
			iface                 bool
		}{
			{base, objVirtual, 0, objVirtual, false},
			{leaf, objVirtual, 0, target, false},
			{leaf, objVirtual, 1, objOtherSlot, false},
			{leaf, objOverload, 0, objOverload, false},
			{leaf, objRead, 0, objVirtual, true},
			{leaf, objReadString, 0, objOverload, true},
			{leaf, objWrite, 0, objOtherSlot, true},
			{r.ClassOf(base), objClassMethod, 0, objClassMethod, false},
			{r.ClassOf(leaf), objClassMethod, 0, objClassOverride, false},
		} {
			if got := r.Resolve(tc.value, tc.signature, tc.slot, tc.iface); got != tc.want || r.Failed() {
				t.Errorf("Resolve(%T, %d, %d) = %d, want %d, exception %+v", tc.value, tc.signature, tc.slot, got, tc.want, r.Take())
			}
		}
	}
}

func TestDispatch_Errors(t *testing.T) {
	r := objectRuntime(t, nil)
	live, dead := r.NewObject(objLeaf), r.NewObject(objOther)
	r.Free(dead)
	for _, tc := range []struct {
		value           any
		message         string
		signature, slot ID
		iface           bool
	}{
		{nil, "Object not instantiated", objVirtual, 0, false},
		{nil, "Interface is nil", objRead, 0, true},
		{nil, "ClassType is nil", objClassMethod, 0, false},
		{dead, "Object already destroyed", objVirtual, 0, false},
		{dead, "Object already destroyed", objRead, 0, true},
		{live, "Trying to call an abstract method", objRead, 1, true},
		{live, "Trying to call an abstract method", objVirtual, 2, false},
		{live, "Invalid method signature", math.MaxUint32, 0, false},
		{live, "Invalid method receiver", objClassMethod, 0, false},
		{ClassRef(objBase), "Invalid method receiver", objVirtual, 0, false},
		{ClassRef(math.MaxUint32), "Invalid class type", objClassMethod, 0, false},
		{&Object{Type: objInt}, "Invalid class type", objVirtual, 0, false},
	} {
		if r.Resolve(tc.value, tc.signature, tc.slot, tc.iface) != 0 {
			t.Fatal("invalid dispatch succeeded", tc)
		}
		objectFault(t, r, tc.message)
	}
	r.ClassOf(dead)
	objectFault(t, r, "Object already destroyed")
	r.ClassOf(nil)
	objectFault(t, r, "Object not instantiated")
}

func TestObject_FinalRelease(t *testing.T) {
	var r *Runtime
	var self *Object
	var calls []ID
	r = objectRuntime(t, func(id ID, args []any) any {
		if len(calls) != 0 {
			t.Fatal("recursive destruction")
		}
		calls = append(calls, id)
		if args[0] != self || r.ObjectField(self, objBase, 0).Value != int64(5) {
			t.Fatal("destructor lost Self or its fields")
		}
		r.Free(self)
		r.Retain(self)
		r.Release(self)
		return nil
	})
	self = r.NewObject(objLeaf)
	r.ObjectField(self, objBase, 0).Value = int64(5)
	view := r.Cast(self, objReader, false)
	r.Retain(self)
	r.Retain(view)
	r.Release(self)
	if len(calls) != 0 {
		t.Fatal("destroyed with an outstanding interface reference")
	}
	r.Release(view)
	r.Release(self)
	if !slices.Equal(calls, []ID{objDestroyChild}) || r.Failed() {
		t.Fatalf("destructor calls = %v, exception %+v", calls, r.Take())
	}
	r.ObjectField(self, objBase, 0)
	objectFault(t, r, "Object already destroyed")
	r.Free(self)
	objectFault(t, r, "Object already destroyed")
}

func TestObject_FreeUnwindsFields(t *testing.T) {
	var r *Runtime
	var calls []*Object
	r = objectRuntime(t, func(id ID, args []any) any {
		if r.Failed() {
			t.Fatal("a pending exception leaked into a destructor")
		}
		calls = append(calls, args[0].(*Object))
		if id == objDestroyChild {
			r.Fail("child destructor failed")
		}
		return nil
	})
	x, a, b := r.NewObject(objChild), r.NewObject(objBase), r.NewObject(objBase)
	r.Retain(x)
	r.StoreRef(r.ObjectField(x, objBase, 1), a)
	// Explicit Free must also tolerate the last field referring back to Self.
	r.StoreRef(r.ObjectField(x, objChild, 1), r.Cast(x, objReader, false))
	list := r.ObjectField(x, objBase, 2).Value.(*Array)
	r.Resize(list, 1)
	r.Store(r.Index(list, 0), b)
	r.Free(nil)
	if r.Failed() {
		t.Fatal("field setup or nil Free failed", r.Take())
	}
	r.Fail("original exception")
	r.Free(x)
	objectFault(t, r, "child destructor failed")
	r.Release(x)
	if !slices.Equal(calls, []*Object{x, a, b}) || r.Failed() {
		t.Fatalf("destructor order = %v, exception %+v", calls, r.Take())
	}
	r.ClassOf(x)
	objectFault(t, r, "Object already destroyed")
}
