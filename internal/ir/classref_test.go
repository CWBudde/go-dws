package ir

import (
	"strings"
	"testing"
)

func TestModuleTypes_ClassRef(t *testing.T) {
	m := ruleModule(t)
	ref := m.AddType(TypeDef{Kind: ClassRefType, Elem: base})
	m.AddGlobal("kind", ref)
	m.Types[base-FirstUser].Fields = append(m.Types[base-FirstUser].Fields, Field{Type: ref})
	if err := Verify(m); err != nil {
		t.Fatal(err)
	}
	for _, def := range []TypeDef{
		{Kind: ClassRefType},
		{Kind: ClassRefType, Elem: Int},
		{Kind: ClassRefType, Elem: iface},
		{Kind: ClassRefType, Elem: baseAddr},
		{Kind: ClassRefType, Elem: ref},
		{Kind: ClassRefType, Elem: 999},
		{Kind: ClassRefType, Elem: base, Parent: derived},
		{Kind: ClassRefType, Elem: base, Fields: []Field{{Type: Int}}},
		{Kind: ClassRefType, Elem: base, Return: Void},
	} {
		m.AddType(def)
		if err := Verify(m); err == nil {
			t.Errorf("accepted invalid type %+v", def)
		}
		m.Types = m.Types[:len(m.Types)-1]
	}
}

func TestRules_ClassRef(t *testing.T) {
	m := ruleModule(t)
	ref := m.AddType(TypeDef{Kind: ClassRefType, Elem: base})
	child := m.AddType(TypeDef{Kind: ClassRefType, Elem: derived})
	other := m.AddType(TypeDef{Kind: ClassRefType, Elem: unrelated})
	alias := m.AddType(TypeDef{Kind: ClassRefType, Elem: base, Name: "Alias"})
	for _, in := range []*Instr{
		instruction(OpConvert, alias, ref), instruction(OpConvert, ref, alias),
		instruction(OpClassRef, ref), instruction(OpClassRef, ref, base),
		instruction(OpNew, base, ref), instruction(OpConst, ref),
		instruction(OpConvert, child, ref), instruction(OpConvert, ref, child),
		instruction(OpEq, Bool, ref, ref), instruction(OpNe, Bool, ref, ref),
		instruction(OpRetain, Void, ref), instruction(OpRelease, Void, ref),
	} {
		checkRule(t, m, in, true)
	}
	for _, in := range []*Instr{
		instruction(OpClassRef, base), instruction(OpClassRef, iface),
		instruction(OpClassRef, ref, child), instruction(OpClassRef, ref, derived),
		instruction(OpClassRef, child, base), instruction(OpClassRef, ref, iface),
		instruction(OpNew, ref), instruction(OpNew, base, child), instruction(OpNew, row, ref),
		instruction(OpConvert, other, ref), instruction(OpConvert, base, ref), instruction(OpConvert, ref, base),
		instruction(OpLt, Bool, ref, ref), instruction(OpEq, Bool, ref, child),
	} {
		checkRule(t, m, in, false)
	}
}

func TestDispatch_ClassRef(t *testing.T) {
	m := ruleModule(t)
	ref := m.AddType(TypeDef{Kind: ClassRefType, Elem: base})
	child := m.AddType(TypeDef{Kind: ClassRefType, Elem: derived})
	sig, target := methodDecl(m, ref), methodDecl(m, child)
	sig.Abstract, sig.Builtin = true, false
	m.Dispatch = []Method{{Class: derived, Signature: sig, Target: target}}
	b := NewBuilder(m.AddFunction("main", Int).AddBlock("entry"))
	concrete := b.Emit(OpClassRef, child)
	view := b.Emit(OpConvert, ref, concrete)
	allocated := b.Emit(OpNew, base, view)
	actual := b.Emit(OpClassRef, ref, allocated)
	b.Return(b.Dispatch(OpVirtualCall, sig, 0, actual, b.Const(Int, int64(0))))
	if err := Verify(m); err != nil {
		t.Fatal(err)
	}
	if got := m.ResolveMethod(derived, sig, 0); got != target {
		t.Fatalf("got %p, want %p", got, target)
	}
	dump := Dump(m)
	for _, want := range []string{"classref t4", "classref t5", " = classref\n", " = new %1", " = classref %2", "virtualcall f0[0](%3, %4)"} {
		if !strings.Contains(dump, want) {
			t.Fatalf("missing %q in:\n%s", want, dump)
		}
	}
	b.block.Instrs[len(b.block.Instrs)-1].Op = OpInterfaceCall
	requireInvalidGraph(t, m, "receiver")
}

func TestDispatch_InvalidClassRef(t *testing.T) {
	m := ruleModule(t)
	ref := m.AddType(TypeDef{Kind: ClassRefType, Elem: base})
	child := m.AddType(TypeDef{Kind: ClassRefType, Elem: derived})
	other := m.AddType(TypeDef{Kind: ClassRefType, Elem: unrelated})
	sig, target := methodDecl(m, ref), methodDecl(m, child)
	for _, tc := range []struct{ class, signature, receiver Type }{
		{child, ref, child}, {derived, ref, derived}, {derived, base, child},
		{derived, iface, child}, {derived, other, child}, {derived, ref, other},
		{base, ref, child}, {base, child, ref},
	} {
		sig.Params[0].Type = tc.signature
		target.Params[0].Type = tc.receiver
		m.Dispatch = []Method{{Class: tc.class, Signature: sig, Target: target}}
		if err := Verify(m); err == nil {
			t.Errorf("accepted invalid binding %+v", tc)
		}
	}
}
