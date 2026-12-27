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

func TestClosureCycle_CollectedWhileRunning(t *testing.T) {
	mgr := &defaultRefCountManager{}
	ctx := NewExecutionContext(NewEnvironment())
	ctx.SetRefCountManager(mgr)
	drops := 0
	mgr.SetDestructorCallback(func(obj *ObjectInstance) {
		obj.Destroyed = true
		obj.ReleaseFields()
		drops++
	})
	recursive := func(extra string, value Value) *FunctionPointerValue {
		env := ctx.PushEnv()
		defer ctx.PopEnv()
		ctx.DefineVariable("again", &NilValue{})
		cb := &FunctionPointerValue{}
		cb.Capture(env, "again")
		if extra != "" {
			ctx.DefineVariable(extra, value)
		}
		cb.Capture(env, "item")
		cb.Capture(env, "shared")
		ctx.DefineVariable("again", cb)
		return cb
	}

	main := ctx.PushEnv()
	ctx.DefineVariable("shared", &IntegerValue{})
	held := recursive("", nil)
	mgr.IncrementRef(held)
	item := &ObjectInstance{fieldManager: mgr}
	abandoned := recursive("item", item)
	parent := &ObjectInstance{Fields: make(map[string]Value), fieldManager: mgr}
	action := recursive("", nil)
	parent.Fields["self"] = mgr.IncrementRef(parent)
	parent.Fields["action"] = mgr.IncrementRef(action)
	mgr.fields.track(parent)

	for range 10 * minClosureGrowth {
		recursive("", nil)
		ctx.FinishStatement(ctx.TemporaryMark())
	}
	if n := len(mgr.fields.order); n > 2*minClosureGrowth {
		t.Fatalf("%d abandoned closures remain", n)
	}
	for name, cb := range map[string]*FunctionPointerValue{"held": held, "with object": abandoned, "of object": action} {
		if cb.captures.owners.count == 0 {
			t.Errorf("collected closure %s", name)
		}
	}
	if drops != 0 {
		t.Fatalf("collection ran %d destructors", drops)
	}

	mgr.DecrementRef(held)
	for mgr.releaseCycles() {
	}
	if drops != 2 || len(mgr.fields.order) != 0 || mgr.fields.closures != 0 {
		t.Fatalf("after cleanup: drops=%d, owners=%d, closures=%d", drops, len(mgr.fields.order), mgr.fields.closures)
	}
	if refs := main.cells["shared"].refs; refs != 1 {
		t.Fatalf("shared variable has %d owners, want its scope only", refs)
	}
}
