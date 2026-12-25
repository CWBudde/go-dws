package runtime

import "testing"

func TestClosureCycle_HostRetainsCallback(t *testing.T) {
	mgr := &defaultRefCountManager{}
	ctx := NewExecutionContext(NewEnvironment())
	ctx.SetRefCountManager(mgr)
	ctx.TrackProgramScope(ctx.Env())
	parent := &ObjectInstance{Fields: make(map[string]Value), fieldManager: mgr}
	child := &ObjectInstance{fieldManager: mgr}
	env := ctx.PushEnv()
	ctx.DefineVariable("parent", parent)
	ctx.DefineVariable("child", child)
	callback := &FunctionPointerValue{}
	callback.Capture(env, "parent")
	callback.Capture(env, "child")
	parent.Fields["callback"] = mgr.IncrementRef(callback)
	mgr.fields.track(parent)
	release := ctx.RetainHostObject(parent)
	ctx.PopEnv()
	drops := 0
	mgr.SetDestructorCallback(func(obj *ObjectInstance) {
		if obj == parent && (child.Destroyed || child.RefCount != 1) {
			t.Error("parent lost the callback's child before its destructor")
		}
		obj.Destroyed = true
		obj.ReleaseFields()
		drops++
	})
	if err := ctx.ReleaseProgramBindings(); err != nil {
		t.Fatal(err)
	}
	if drops != 0 || child.RefCount != 1 || parent.RefCount != 2 {
		t.Fatalf("with host: drops=%d, parent refs=%d, child refs=%d", drops, parent.RefCount, child.RefCount)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if drops != 2 || !parent.Destroyed || !child.Destroyed || len(mgr.fields.order) != 0 {
		t.Fatalf("after host release: drops=%d, remaining owners=%d", drops, len(mgr.fields.order))
	}
}

func TestClosureCycle_PublishDuringCleanup(t *testing.T) {
	mgr := &defaultRefCountManager{}
	ctx := NewExecutionContext(NewEnvironment())
	ctx.SetRefCountManager(mgr)
	child := &ObjectInstance{fieldManager: mgr}
	env := ctx.PushEnv()
	ctx.DefineVariable("child", child)
	ctx.DefineVariable("again", &NilValue{})
	callback := &FunctionPointerValue{}
	callback.Capture(env, "again")
	callback.Capture(env, "child")
	ctx.DefineVariable("again", callback)
	parent := &ObjectInstance{Fields: make(map[string]Value), fieldManager: mgr}
	parent.Fields["callback"] = mgr.IncrementRef(callback)
	parent.Fields["self"] = mgr.IncrementRef(parent)
	mgr.fields.track(parent)
	ctx.PopEnv()
	var saved Value
	mgr.SetDestructorCallback(func(obj *ObjectInstance) {
		if obj == parent {
			saved = mgr.IncrementRef(callback)
		}
		obj.Destroyed = true
		obj.ReleaseFields()
	})
	if !mgr.releaseCycles() || !parent.Destroyed || child.Destroyed {
		t.Fatal("cleanup failed to preserve the published closure")
	}
	if mgr.releaseCycles() {
		t.Fatal("published closure was incorrectly treated as unreachable")
	}
	mgr.DecrementRef(saved)
	if !mgr.releaseCycles() || !child.Destroyed || len(mgr.fields.order) != 0 {
		t.Fatalf("lost last release, remaining owners: %d", len(mgr.fields.order))
	}
}
