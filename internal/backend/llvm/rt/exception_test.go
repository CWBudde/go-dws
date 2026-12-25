package rt

import "testing"

func TestDispatchMembership(t *testing.T) {
	l := objectLayout()
	// A receiver declaration alone does not grant interface membership.
	l.Types[objBase].Interfaces = nil
	if _, err := New(l, nil); err == nil {
		t.Fatal("dispatch on undeclared interface was accepted")
	}
	l = objectLayout()
	l.Types[objChild].Methods = append(l.Types[objChild].Methods, Method{Signature: objRead, Slot: 5, Target: objOverride})
	if _, err := New(l, nil); err != nil {
		t.Fatal("inherited interface rejected:", err)
	}
}

func TestExceptionIdentity(t *testing.T) {
	r := objectRuntime(t, nil)
	e := r.NewException(ClassRef(objLeaf), TextOf("explicit failure"))
	if e == nil || e.Class != "Leaf" || e.Position != r.At || e.Message != "explicit failure" {
		t.Fatalf("exception %+v", e)
	}
	r.Raise(e)
	caught := r.Take()
	if !r.ExceptionIs(caught, objBase) || !r.ExceptionIs(caught, objChild) || r.ExceptionIs(caught, objOther) || r.ExceptionIs(caught, objReader) {
		t.Fatal("wrong exception ancestry")
	}
	r.At = Position{Line: 29, Column: 1}
	r.Raise(caught)
	if x := r.Take(); x != e || x.Position.Line != 3 {
		t.Fatal("rethrow lost identity or position")
	}
}

func TestExceptionBuiltin(t *testing.T) {
	r := objectRuntime(t, nil)
	named := r.NewException(TextOf("Exception"), TextOf("named"))
	if named.Class != "Exception" || named.Message != "named" || r.ExceptionIs(named, objLeaf) {
		t.Fatalf("built-in class %+v", named)
	}
	if bad := r.NewException(ClassRef(0), Text("")); bad != nil || r.Take() == nil {
		t.Fatal("nil class reference accepted")
	}
}

func TestExceptionMessageUnits(t *testing.T) {
	r := objectRuntime(t, nil)
	msg, err := TextOf("😀").Unit(1)
	if err != nil {
		t.Fatal(err)
	}
	e := r.NewException(TextOf("Exception"), msg)
	if e.MessageText() != msg {
		t.Fatal("split surrogate changed during catch")
	}
	r.Fail("Upper bound exceeded!")
	if r.Take().MessageText() != TextOf("Upper bound exceeded!") {
		t.Fatal("missing host error message")
	}
}

func TestLocalDefaultOwnership(t *testing.T) {
	r := objectRuntime(t, func(ID, []any) any { return nil })
	cell := r.NewCell(objList)
	a := r.Load(cell).(*Array)
	child := r.NewObject(objBase)
	r.Resize(a, 1)
	r.Store(r.Index(cell, 0), child)
	if child.refs != 1 {
		t.Fatal("stored without ownership")
	}
	r.Resize(a, 0)
	if !child.destroyed || r.Failed() {
		t.Fatal("child was not released", r.Take())
	}
}
