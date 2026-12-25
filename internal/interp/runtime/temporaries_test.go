package runtime

import (
	"slices"
	"testing"
)

func TestTemporaryLifetime(t *testing.T) {
	parent := NewExecutionContext(NewEnvironment())
	manager := NewRefCountManager()
	parent.SetRefCountManager(manager)
	first, inner, nested := &ObjectInstance{}, &ObjectInstance{}, &ObjectInstance{}
	var released []*ObjectInstance
	manager.SetDestructorCallback(func(obj *ObjectInstance) {
		released = append(released, obj)
		if obj == inner {
			// A destructor can evaluate a new call while the stack is popping.
			parent.AdoptTemporary(manager.IncrementRef(nested))
		}
	})
	parent.AdoptTemporary(manager.IncrementRef(first))
	mark := parent.TemporaryMark()
	callee := parent.Clone()
	callee.AdoptTemporary(manager.IncrementRef(inner))
	parent.ReleaseTemporaries(mark)
	if !slices.Equal(released, []*ObjectInstance{inner, nested}) || first.RefCount != 1 {
		t.Fatalf("nested release %p, first has %d references", released, first.RefCount)
	}
	parent.ReleaseTemporaries(0)
	if !slices.Equal(released, []*ObjectInstance{inner, nested, first}) || callee.TemporaryMark() != 0 {
		t.Fatalf("release order %p, remaining %d", released, callee.TemporaryMark())
	}
}

func TestAggregateLifetime_ReentrantRelease(t *testing.T) {
	for _, name := range []string{"array", "record"} {
		t.Run(name, func(t *testing.T) {
			first, second := &ObjectInstance{}, &ObjectInstance{}
			a := &ArrayValue{Elements: []Value{first, second}}
			r := &RecordValue{Fields: map[string]Value{"a": first, "b": second}}
			var v Value = a
			if name == "record" {
				v = r
			}
			manager := NewRefCountManager()
			manager.SetDestructorCallback(func(obj *ObjectInstance) {
				if obj == second {
					clear(a.Elements)
					clear(r.Fields)
				}
			})
			manager.IncrementRef(v)
			manager.DecrementRef(v)
			if first.RefCount != 0 || second.RefCount != 0 {
				t.Fatalf("references after nested mutation = %d, %d", first.RefCount, second.RefCount)
			}
		})
	}
}

func TestTemporaryLifetime_CyclePass(t *testing.T) {
	for _, tc := range []struct {
		name    string
		publish bool
	}{
		{"temporary", false}, {"published", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mgr := &defaultRefCountManager{}
			ctx := NewExecutionContext(NewEnvironment())
			ctx.SetRefCountManager(mgr)
			child := &ObjectInstance{Fields: make(map[string]Value), RefCount: 2, fieldManager: mgr}
			child.Fields["self"] = child
			parent := &ObjectInstance{Fields: map[string]Value{"child": child}, RefCount: 1, fieldManager: mgr}
			parent.Fields["self"] = parent
			mgr.fields.track(parent)
			mgr.fields.track(child)
			mgr.SetDestructorCallback(func(obj *ObjectInstance) {
				if obj == parent {
					mark := ctx.TemporaryMark()
					ctx.HoldTemporary(child)
					if tc.publish {
						mgr.IncrementRef(child)
					}
					ctx.ReleaseTemporaries(mark)
				}
				obj.Destroyed = true
				obj.ReleaseFields()
			})
			if !mgr.releaseCycles() || !parent.Destroyed || child.Destroyed == tc.publish {
				t.Fatalf("first pass destroyed parent %v, child %v", parent.Destroyed, child.Destroyed)
			}
			if tc.publish {
				if mgr.releaseCycles() {
					t.Fatal("published child lost its owner")
				}
				mgr.ReleaseObject(child)
				if !mgr.releaseCycles() || !child.Destroyed {
					t.Fatal("released child left behind")
				}
			}
		})
	}
}
