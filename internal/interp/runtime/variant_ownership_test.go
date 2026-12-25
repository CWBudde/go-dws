package runtime

import "testing"

func TestVariantOwnership(t *testing.T) {
	for _, tc := range []struct {
		wrap func(*ObjectInstance) Value
		name string
	}{
		{name: "object", wrap: func(obj *ObjectInstance) Value { return obj }},
		{name: "interface", wrap: func(obj *ObjectInstance) Value { return &InterfaceInstance{Object: obj} }},
		{name: "array", wrap: func(obj *ObjectInstance) Value { return &ArrayValue{Elements: []Value{BoxVariant(obj)}} }},
		{name: "record", wrap: func(obj *ObjectInstance) Value {
			return &RecordValue{Fields: map[string]Value{"item": BoxVariant(obj)}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mgr := NewRefCountManager()
			obj := &ObjectInstance{}
			var drops int
			mgr.SetDestructorCallback(func(current *ObjectInstance) {
				if current != obj {
					t.Errorf("dropped %p instead of %p", current, obj)
				}
				drops++
			})
			value := tc.wrap(obj)
			v := BoxVariant(value)
			if obj.RefCount != 0 || !HasManagedStorage(v) {
				t.Fatal("boxing must borrow a managed payload")
			}
			if retained := mgr.IncrementRef(v); retained != v {
				t.Fatal("retention changed the value")
			}
			if obj.RefCount != 1 {
				t.Fatalf("first binding retained %d times", obj.RefCount)
			}
			if node, refs := storageNode(v); node == nil || refs != 1 {
				t.Errorf("boxed storage node %T, owners %d", node, refs)
			}
			if _, ok := teardownReplacement(v).(*VariantValue); !ok {
				t.Error("empty replacement lost its Variant type")
			}
			alias := BoxVariant(v)
			mgr.IncrementRef(alias)
			mgr.DecrementRef(v)
			if drops != 0 || obj.RefCount != 1 {
				t.Errorf("drops=%d, refs=%d while copy is live", drops, obj.RefCount)
			}
			mgr.DecrementRef(alias)
			if drops != 1 || obj.RefCount != 0 {
				t.Errorf("drops=%d, refs=%d after last owner", drops, obj.RefCount)
			}
		})
	}
}

func TestVariantOwnership_Scalars(t *testing.T) {
	for _, v := range []Value{(*VariantValue)(nil), BoxVariant(nil), BoxVariant(&NullValue{}), BoxVariant(&IntegerValue{Value: 42})} {
		if HasManagedStorage(v) {
			t.Errorf("scalar %T acquired managed storage", v)
		}
	}
}
