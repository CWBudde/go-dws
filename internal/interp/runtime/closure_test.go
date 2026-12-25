package runtime

import (
	"errors"
	"testing"

	"github.com/cwbudde/go-dws/internal/types"
)

func TestClosureCells(t *testing.T) {
	mgr := &defaultRefCountManager{}
	ctx := NewExecutionContext(NewEnvironment())
	ctx.SetRefCountManager(mgr)
	ctx.TrackProgramScope(ctx.Env())
	ctx.DefineVariable("Global", &IntegerValue{})
	env := ctx.PushEnv()
	ctx.DefineVariable("item", &NilValue{})
	nested := ctx.PushEnv()
	nested.Define("arg", NewReferenceValue("item", func() (Value, error) {
		t.Fatal("a capture evaluated a getter")
		return nil, nil
	}, nil).FromVariable(env))

	first, second := &FunctionPointerValue{}, &FunctionPointerValue{}
	if !first.Capture(nested, "Global") || first.Capture(nested, "missing") || first.captures != nil {
		t.Fatal("the program already owns its globals")
	}
	if !first.Capture(nested, "ArG") || !first.Capture(nested, "Item") || !second.Capture(env, "iTeM") {
		t.Fatal("alias or slot was not resolved")
	}
	mgr.IncrementRef(first)
	mgr.IncrementRef(first)
	mgr.IncrementRef(second)
	cell := env.cells["item"]
	checkSharedCell(t, cell, first, second)
	ctx.PopEnv()
	ctx.PopEnv()
	mgr.DecrementRef(first)
	obj := &ObjectInstance{}
	if err := env.Set("ITEM", mgr.IncrementRef(obj)); err != nil {
		t.Fatal(err)
	}
	mgr.DecrementRef(second)
	if cell.refs != 1 || obj.RefCount != 1 {
		t.Fatalf("before last release, cell=%d object=%d", cell.refs, obj.RefCount)
	}
	mgr.DecrementRef(first)
	if cell.refs != 0 || obj.RefCount != 0 || len(mgr.fields.order) != 0 {
		t.Fatalf("after last release, cell=%d object=%d tracked=%d", cell.refs, obj.RefCount, len(mgr.fields.order))
	}
}

func checkSharedCell(t *testing.T, cell *captureCell, callbacks ...*FunctionPointerValue) {
	t.Helper()
	if cell == nil || cell.refs != 1+len(callbacks) {
		t.Fatal("expected one reference per closure plus the enclosing scope")
	}
	for _, cb := range callbacks {
		if cb.captures == nil || len(cb.captures.deps) != 1 || cb.captures.deps[0] != cell {
			t.Fatal("callbacks must share a single cell, including through aliases")
		}
	}
}

func TestClosureCells_ScalarCycleAtProgramEnd(t *testing.T) {
	mgr := &defaultRefCountManager{}
	ctx := NewExecutionContext(NewEnvironment())
	ctx.SetRefCountManager(mgr)
	ctx.TrackProgramScope(ctx.Env())
	env := ctx.PushEnv()
	ctx.DefineVariable("again", &NilValue{})
	ctx.DefineVariable("count", &IntegerValue{Value: 42})
	cb := &FunctionPointerValue{}
	cb.Capture(env, "count")
	cb.Capture(env, "again")
	ctx.DefineVariable("again", cb)
	mgr.IncrementRef(cb)
	ctx.PopEnv()
	ctx.DefineVariable("saved", cb)
	mgr.DecrementRef(cb)
	if err := ctx.ReleaseProgramBindings(); err != nil {
		t.Fatal(err)
	}
	if len(mgr.fields.order) != 0 || cb.captures.owners.count != 0 || env.cells["count"].refs != 0 {
		t.Fatalf("remaining tracked owners=%d callback owners=%d captured slot owners=%d", len(mgr.fields.order), cb.captures.owners.count, env.cells["count"].refs)
	}
}

func TestClosureCells_TypedViewsShareCapture(t *testing.T) {
	first := types.NewFunctionPointerType(nil, nil)
	second := types.NewFunctionPointerType([]types.Type{types.INTEGER}, nil)
	original := &FunctionPointerValue{captures: &captureSet{}}
	a := StorageView(&FunctionPointerValue{PointerType: first}, original).(*FunctionPointerValue)
	b := StorageView(&FunctionPointerValue{PointerType: second}, original).(*FunctionPointerValue)
	if original.PointerType != nil || a.PointerType != first || b.PointerType != second {
		t.Fatal("the destination signature must belong to the destination alone")
	}
	if a.captures != original.captures || b.captures != original.captures {
		t.Fatal("typed callback views must share the same captures")
	}
}

func TestClosureCells_TemporaryReference(t *testing.T) {
	mgr := &defaultRefCountManager{}
	ctx := NewExecutionContext(NewEnvironment())
	ctx.SetRefCountManager(mgr)
	receiver, old, next := &ObjectInstance{}, &ObjectInstance{}, &ObjectInstance{}
	ctx.HoldTemporary(receiver)
	rejected := errors.New("write rejected")
	alias := ctx.TemporaryReference("value", old, receiver, func(value Value) error {
		if value != next {
			return rejected
		}
		return nil
	})
	ctx.Env().Define("arg", alias)
	cb := &FunctionPointerValue{}
	cb.Capture(ctx.Env(), "arg")
	mgr.IncrementRef(cb)
	ctx.ReleaseTemporaries(0)
	if receiver.RefCount != 1 || old.RefCount != 1 {
		t.Fatal("escaped writable argument lost its receiver or current value")
	}
	if err := alias.Assign(&NilValue{}); err != rejected {
		t.Errorf("Assign returned %v", err)
	}
	if current, err := alias.Dereference(); err != nil || current != old || old.RefCount != 1 {
		t.Fatal("a rejected write must preserve the slot")
	}
	if err := alias.Assign(next); err != nil {
		t.Fatal(err)
	}
	if old.RefCount != 0 || next.RefCount != 1 {
		t.Fatal("a successful write must transfer ownership")
	}
	mgr.DecrementRef(cb)
	if receiver.RefCount != 0 || next.RefCount != 0 || len(mgr.fields.order) != 0 {
		t.Fatal("last callback release must drop the receiver and new value")
	}
}
