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

// An unassigned metaclass variable holds the nil handle, not ClassRef(0).
func TestExceptionNilClassVariable(t *testing.T) {
	l := baseLayout()
	class := ID(len(l.Types))
	l.Types = append(l.Types, Type{Kind: Class, Name: "Exception"}, Type{Kind: ClassRefKind, Elem: class})
	r, err := New(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	unassigned := r.Load(r.NewCell(class + 1))
	for _, ref := range []any{unassigned, ClassRef(0)} {
		if e := r.NewException(ref, TextOf("x")); e != nil {
			t.Errorf("created %+v from %v", e, ref)
		}
		if e := r.Take(); e == nil || e.Message != "ClassType is nil" {
			t.Errorf("fault for %v: %+v", ref, e)
		}
	}
}

func TestExceptionBuiltinHandlers(t *testing.T) {
	l := objectLayout()
	l.Types[objBase].Name = "Exception"
	l.Types[objChild].Name = "EScriptError"
	l.Types[objLeaf].Name = "EScriptStackOverflow"
	r, err := New(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Fail("bounds")
	fault := r.Take()
	r.Cast(r.NewObject(objBase), objOther, false)
	cast := r.Take()
	r.Raise(nil)
	for _, tc := range []struct {
		e           *Exception
		name        string
		fault, deep bool
	}{
		{e: fault, name: "fault", fault: true},
		{e: r.Take(), name: "raise nil", fault: true},
		{e: cast, name: "failed cast"},
		{e: r.NewException(TextOf("exCEPTion"), TextOf("named")), name: "named base"},
		{e: r.NewException(TextOf("eScriptStackOVERFLOW"), TextOf("named")), name: "named subclass", fault: true, deep: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !r.ExceptionIs(tc.e, objBase) || r.ExceptionIs(tc.e, objChild) != tc.fault || r.ExceptionIs(tc.e, objLeaf) != tc.deep {
				t.Fatalf("wrong handler for %+v", tc.e)
			}
			for _, id := range []ID{0, objOther, objReader, objString, ID(len(r.Types))} {
				if r.ExceptionIs(tc.e, id) {
					t.Errorf("caught %+v as unrelated type %d", tc.e, id)
				}
			}
		})
	}
	if r.ExceptionIs(nil, objBase) || r.ExceptionIs(&Exception{}, objBase) {
		t.Fatal("missing exception matched")
	}
}

func TestExceptionNominalIdentity(t *testing.T) {
	l := objectLayout()
	l.Types[objBase].Name = "Exception"
	l.Types[objChild].Name = "ESame"
	l.Types[objOther].Name = "ESame"
	r, err := New(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	// A program can omit the concrete class for a built-in runtime fault.
	r.Fail("bounds")
	if !r.ExceptionIs(r.Take(), objBase) {
		t.Fatal("root handler missed a fault with no concrete layout")
	}
	e := r.NewException(ClassRef(objOther), TextOf("unrelated class with the same name"))
	if !r.ExceptionIs(e, objOther) || r.ExceptionIs(e, objChild) || r.ExceptionIs(e, objBase) {
		t.Fatal("a name overrode nominal identity")
	}
}

func TestExceptionBuiltinPerUnit(t *testing.T) {
	// Each unit can contribute its own built-in class declarations. Resolve
	// the named fault in both hierarchies, independent of declaration order.
	l := baseLayout()
	first := len(l.Types)
	for range 2 {
		base := ID(len(l.Types))
		l.Types = append(l.Types,
			Type{Kind: Class, Name: "Exception"},
			Type{Kind: Class, Name: "EScriptError", Parent: base},
			Type{Kind: Class, Name: "EScriptStackOverflow", Parent: base + 1},
		)
	}
	r, err := New(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Fail("bounds")
	fault := r.Take()
	deep := r.NewException(TextOf("escriptstackoverflow"), TextOf("deep"))
	for i := first; i < len(l.Types); i += 3 {
		base := ID(i)
		if !r.ExceptionIs(fault, base) || !r.ExceptionIs(fault, base+1) || r.ExceptionIs(fault, base+2) {
			t.Errorf("incorrect bounds handler in hierarchy %d", base)
		}
		if !r.ExceptionIs(deep, base+1) || !r.ExceptionIs(deep, base+2) {
			t.Errorf("missing nested handler in hierarchy %d", base)
		}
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
