package ir

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/token"
)

func methodDecl(m *Module, receiver Type) *Function {
	f := m.AddFunction("get", Int)
	f.Builtin = true
	f.AddParam("self", receiver)
	f.AddParam("index", Int)
	return f
}

func TestDispatch_Resolution(t *testing.T) {
	m := ruleModule(t)
	child := m.AddType(TypeDef{Kind: ClassType, Parent: derived})
	sig := methodDecl(m, base)
	second := methodDecl(m, base)
	contract := methodDecl(m, iface)
	override := methodDecl(m, derived)
	m.Interfaces = []Implementation{{Class: base, Interface: iface}}
	m.Dispatch = []Method{
		{Class: base, Signature: sig, Slot: 0, Target: sig},
		{Class: derived, Signature: sig, Slot: 0, Target: override},
		{Class: base, Signature: second, Slot: 0, Target: second},
		{Class: base, Signature: sig, Slot: 1, Target: second},
		{Class: derived, Signature: contract, Slot: 0, Target: sig},
	}
	f := m.AddFunction("caller", Void)
	block := f.AddBlock("entry")
	b := NewBuilder(block)
	instance := b.Emit(OpNew, child)
	index := b.Const(Int, int64(0))
	pos := token.Position{Line: 20, Column: 5}
	b.DispatchAt(pos, OpVirtualCall, sig, 0, b.Emit(OpConvert, base, instance), index)
	b.DispatchAt(pos, OpInterfaceCall, contract, 0, b.Emit(OpConvert, iface, instance), index)
	b.Return(nil)
	if err := Verify(m); err != nil {
		t.Fatal(err)
	}
	for _, in := range block.Instrs {
		if (in.Op == OpVirtualCall || in.Op == OpInterfaceCall) && in.Pos != pos {
			t.Errorf("lost %s position", in.Op)
		}
	}
	for _, tc := range []struct {
		signature, want *Function
		slot            int
		class           Type
	}{
		{sig, sig, 0, base},
		{sig, override, 0, derived},
		{sig, override, 0, child},
		{second, second, 0, child},
		{sig, second, 1, child},
		{contract, sig, 0, child},
		{sig, nil, 2, child},
		{sig, nil, 0, unrelated},
		{&Function{Name: "get"}, nil, 0, derived},
	} {
		if got := m.ResolveMethod(tc.class, tc.signature, tc.slot); got != tc.want {
			t.Errorf("class %d slot %d signature %p: got %p, want %p", tc.class, tc.slot, tc.signature, got, tc.want)
		}
	}
	if !m.Implements(base, iface) || !m.Implements(child, iface) || m.Implements(unrelated, iface) {
		t.Error("incorrect interface membership")
	}
	dump := Dump(m)
	for _, line := range []string{"implements t4 t6\n", "dispatch t4 f0[0] -> f0\n", "dispatch t5 f0[0] -> f3\n", "dispatch t5 f2[0] -> f0\n"} {
		if !strings.Contains(dump, line) {
			t.Errorf("missing %q in:\n%s", line, dump)
		}
	}
}

func TestDispatch_InvalidBinding(t *testing.T) {
	for _, tc := range []struct {
		change func(*Module, *Method)
		name   string
	}{
		{func(_ *Module, d *Method) { d.Class = iface }, "nonclass"},
		{func(_ *Module, d *Method) { d.Class = 999 }, "unknown class"},
		{func(_ *Module, d *Method) { d.Slot = -1 }, "negative slot"},
		{func(_ *Module, d *Method) { d.Signature = nil }, "nil signature"},
		{func(_ *Module, d *Method) { d.Target = nil }, "nil target"},
		{func(_ *Module, d *Method) { d.Signature = methodDecl(new(Module), base) }, "foreign signature"},
		{func(_ *Module, d *Method) { d.Target = methodDecl(new(Module), derived) }, "foreign target"},
		{func(_ *Module, d *Method) { d.Signature.Params = nil }, "missing receiver"},
		{func(_ *Module, d *Method) { d.Target.Params = nil }, "missing target parameters"},
		{func(_ *Module, d *Method) { d.Signature.Params[0].Type = Int }, "primitive signature receiver"},
		{func(_ *Module, d *Method) { d.Signature.Params[0].Type = unrelated }, "unrelated signature receiver"},
		{func(_ *Module, d *Method) { d.Target.Params[0].Type = unrelated }, "unrelated target receiver"},
		{func(_ *Module, d *Method) { d.Target.Params[0].Type = iface }, "interface target receiver"},
		{func(_ *Module, d *Method) { d.Class = base }, "narrow target receiver"},
		{func(_ *Module, d *Method) { d.Target.Params[1].Type = Float }, "parameter mismatch"},
		{func(_ *Module, d *Method) { d.Target.Return = Void }, "return mismatch"},
		{func(m *Module, d *Method) {
			dupe := *d
			dupe.Target = d.Signature
			m.Dispatch = append(m.Dispatch, dupe)
		}, "duplicate key"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := ruleModule(t)
			m.Dispatch = []Method{{Class: derived, Signature: methodDecl(m, base), Target: methodDecl(m, derived)}}
			tc.change(m, &m.Dispatch[0])
			if err := Verify(m); err == nil {
				t.Fatal("invalid dispatch binding accepted")
			}
		})
	}
}

func TestDispatch_InterfaceDeclarations(t *testing.T) {
	m := ruleModule(t)
	m.Interfaces = []Implementation{{Class: base, Interface: iface}}
	if err := Verify(m); err != nil {
		t.Fatal(err)
	}
	for _, d := range []Implementation{
		{Class: base, Interface: iface},
		{Class: iface, Interface: iface},
		{Class: base, Interface: derived},
		{Class: base, Interface: 999},
	} {
		m.Interfaces = append(m.Interfaces[:1], d)
		if err := Verify(m); err == nil {
			t.Errorf("invalid declaration accepted %+v", d)
		}
	}
}

func TestDispatch_AbstractSignatures(t *testing.T) {
	for _, receiver := range []Type{base, iface} {
		m := ruleModule(t)
		sig := methodDecl(m, receiver)
		sig.Builtin = false
		sig.Abstract = true
		m.Interfaces = []Implementation{{Class: derived, Interface: iface}}
		m.Dispatch = []Method{{Class: derived, Signature: sig, Target: methodDecl(m, derived)}}
		b := NewBuilder(m.AddFunction("main", Void).AddBlock("entry"))
		op := OpVirtualCall
		if receiver == iface {
			op = OpInterfaceCall
		}
		b.Dispatch(op, sig, 0, b.Const(receiver, nil), b.Const(Int, int64(0)))
		b.Return(nil)
		if err := Verify(m); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(Dump(m), "abstract f0 ") {
			t.Fatal("missing abstract declaration")
		}
		b.block.Instrs[len(b.block.Instrs)-1].Op = OpCall
		if err := Verify(m); err == nil {
			t.Fatal("accepted direct call of abstract method")
		}
	}
}

func TestDispatch_InvalidAbstract(t *testing.T) {
	for _, change := range []func(*Module, *Function){
		func(_ *Module, f *Function) { f.Builtin = true },
		func(_ *Module, f *Function) { f.Params = nil },
		func(_ *Module, f *Function) { f.Params[0].Type = Int },
		func(_ *Module, f *Function) { f.AddBlock("") },
		func(_ *Module, f *Function) { f.AddRegion(Catch, nil, nil) },
		func(m *Module, f *Function) { m.Dispatch = []Method{{Class: base, Signature: f, Target: f}} },
	} {
		m := ruleModule(t)
		f := methodDecl(m, base)
		f.Builtin = false
		f.Abstract = true
		change(m, f)
		if err := Verify(m); err == nil {
			t.Error("accepted invalid abstract method")
		}
	}
}

func TestDispatch_Destructor(t *testing.T) {
	m := ruleModule(t)
	destroy := m.AddFunction("Destroy", Void)
	destroy.Builtin = true
	destroy.AddParam("self", base)
	m.Types[base-FirstUser].Destructor = destroy
	b := NewBuilder(m.AddFunction("main", Void).AddBlock("entry"))
	object := b.Emit(OpNew, base)
	pos := token.Position{Line: 3, Column: 7}
	b.FieldAt(pos, object, 1, intAddr)
	b.Effect(OpRelease, object)
	b.Return(nil)
	if err := Verify(m); err != nil {
		t.Fatal(err)
	}
	if b.block.Instrs[1].Pos != pos || !strings.Contains(Dump(m), "destructor f0") {
		t.Fatal("missing field position or destructor label")
	}
	wrongResult := m.AddFunction("Destroy", Int)
	wrongResult.Builtin = true
	wrongResult.AddParam("self", base)
	abstract := m.AddFunction("Destroy", Void)
	abstract.Abstract = true
	abstract.AddParam("self", base)
	extraArg := methodDecl(m, base)
	extraArg.Return = Void
	for _, tc := range []struct {
		fn    *Function
		owner Type
	}{
		{destroy, derived}, {destroy, iface}, {&Function{}, base}, {wrongResult, base}, {abstract, base}, {extraArg, base},
	} {
		m.Types[tc.owner-FirstUser].Destructor = tc.fn
		if err := Verify(m); err == nil {
			t.Errorf("accepted invalid destructor for %d", tc.owner)
		}
		m.Types[tc.owner-FirstUser].Destructor = nil
	}
}
