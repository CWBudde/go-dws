package runtime

import "testing"

func TestEnvironment_DeclaredClass(t *testing.T) {
	outer := NewEnvironment()
	outer.Define("a", &NilValue{})
	base := NewClassInfo("Base")
	outer.BindDeclaredClass("a", base)

	child := NewEnclosedEnvironment(outer)
	if got := child.DeclaredClass("A"); got != base {
		t.Fatal("declared class missing from enclosing scope")
	}
	imported := NewEnvironment()
	imported.Define("a", &NilValue{})
	other := NewClassInfo("Other")
	imported.BindDeclaredClass("A", other)
	child.ImportUnit(imported)
	if got := child.DeclaredClass("a"); got != other {
		t.Fatal("import should take precedence over enclosing scope")
	}
	if err := child.Set("A", NewObjectInstance(base)); err != nil {
		t.Fatal(err)
	}
	if got := child.DeclaredClass("A"); got != other {
		t.Fatal("assignment changed the imported slot's declared class")
	}
	child.Define("A", &NilValue{})
	if child.DeclaredClass("a") != nil {
		t.Fatal("untyped local failed to hide the imported class")
	}
	child.BindDeclaredClass("a", base)
	child.Define("a", &NilValue{})
	if child.DeclaredClass("A") != nil {
		t.Fatal("redefining a slot retained its old class")
	}
}

func TestEnvironment_MethodFrame(t *testing.T) {
	root := NewEnvironment()
	if method, frame := root.MethodFrame(); method != nil || frame != nil {
		t.Fatal("unexpected method on top-level scope")
	}
	receiver := NewEnclosedEnvironment(root)
	method := &MethodMetadata{Name: "Update"}
	receiver.BindReceiverMethod(method)
	parameters := NewEnclosedEnvironment(receiver)
	body := NewEnclosedEnvironment(parameters)
	if got, frame := body.MethodFrame(); got != method || frame != parameters {
		t.Fatal("block lost the method's parameter frame")
	}
	other := &MethodMetadata{Name: "Update"}
	nested := NewEnclosedEnvironment(body)
	nested.BindReceiverMethod(other)
	call := NewEnclosedEnvironment(nested)
	if got, frame := call.MethodFrame(); got != other || frame != call {
		t.Fatal("nested call resolved an outer method with the same name")
	}
}
