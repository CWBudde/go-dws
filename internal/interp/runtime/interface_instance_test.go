package runtime

import "testing"

func TestInterfaceView_Declaration(t *testing.T) {
	base := NewMutableInterfaceInfo("IFoo")
	child := NewMutableInterfaceInfo("IChild")
	child.Parent = base
	unrelated := NewMutableInterfaceInfo("iFoo")
	caller := NewMutableInterfaceInfo("IFoo")
	cls := NewClassInfo("TBase")
	cls.Interfaces = []*MutableInterfaceInfo{child}
	derived := NewClassInfo("TBox")
	derived.Parent = cls
	obj := &ObjectInstance{Class: derived}
	view, ok := InterfaceView(unrelated, obj)
	if !ok || view.Interface != base || view.Object != obj || obj.RefCount != 0 {
		t.Fatal("view must borrow the implementing class's inherited interface")
	}

	// A nearer declaration with the same spelling cannot replace an exact match.
	derived.Interfaces = []*MutableInterfaceInfo{caller}
	view, ok = InterfaceView(base, obj)
	if !ok || view.Interface != base {
		t.Fatal("lost the exact interface declaration")
	}
	view, ok = InterfaceView(unrelated, obj)
	if !ok || view.Interface != caller {
		t.Fatal("name-only lookup did not select the nearest declaration")
	}
}
