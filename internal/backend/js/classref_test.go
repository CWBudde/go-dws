package js_test

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/token"
)

func TestEmit_ClassReferences(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	base := m.AddType(ir.TypeDef{Kind: ir.ClassType, Name: "Base"})
	child := m.AddType(ir.TypeDef{Kind: ir.ClassType, Name: "Child", Parent: base})
	iface := m.AddType(ir.TypeDef{Kind: ir.InterfaceType})
	m.Interfaces = []ir.Implementation{{Class: base, Interface: iface}}
	class := m.AddType(ir.TypeDef{Kind: ir.ClassRefType, Elem: base})
	derived := m.AddType(ir.TypeDef{Kind: ir.ClassRefType, Elem: child, Name: "Derived"})
	parent := intrinsic(m, "object.classparent", class, class)
	name := intrinsic(m, "object.classname", ir.String, class)
	inherits := intrinsic(m, "object.inheritsfrom", ir.Bool, class, class)
	is := intrinsic(m, "object.is", ir.Bool, base, derived)
	implements := intrinsic(m, "object.implements", ir.Bool, class, ir.Int)
	out, bit := printer(m, ir.String), printer(m, ir.Bool)
	root := b.Emit(ir.OpClassRef, class)
	leaf := b.Emit(ir.OpClassRef, derived)
	asBase := b.Emit(ir.OpConvert, class, leaf)
	instance := b.Emit(ir.OpNew, base, asBase)
	runtimeClass := b.Emit(ir.OpClassRef, class, instance)
	b.Call(out, b.Call(name, runtimeClass))
	b.Call(out, b.Call(name, b.Call(parent, runtimeClass)))
	b.Call(bit, b.Emit(ir.OpEq, ir.Bool, asBase, runtimeClass))
	b.Call(bit, b.Emit(ir.OpEq, ir.Bool, b.Call(parent, root), b.Const(class, nil)))
	b.Call(bit, b.Call(inherits, asBase, root))
	b.Call(bit, b.Call(inherits, root, asBase))
	b.Call(bit, b.Call(is, instance, leaf))
	b.Call(bit, b.Call(implements, runtimeClass, b.Const(ir.Int, int64(iface))))
	b.Call(bit, b.Emit(ir.OpEq, ir.Bool, leaf, b.Emit(ir.OpConvert, derived, asBase)))
	b.EmitAt(token.Position{Line: 3, Column: 4}, ir.OpConvert, derived, root)
	b.Return(nil)
	execute(t, emit(t, m), ".js", "ChildBaseTrueTrueTrueFalseTrueTrueTrue", "{\"message\":\"Cannot cast \\\"Base\\\" to class \\\"Derived\\\"\",\"line\":3,\"column\":4}\n")
}

func TestEmit_VirtualClassMethod(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	base := m.AddType(ir.TypeDef{Kind: ir.ClassType, Name: "Base"})
	child := m.AddType(ir.TypeDef{Kind: ir.ClassType, Name: "Derived", Parent: base})
	class := m.AddType(ir.TypeDef{Kind: ir.ClassRefType, Elem: base})
	derived := m.AddType(ir.TypeDef{Kind: ir.ClassRefType, Elem: child})
	signature := m.AddFunction("Name", ir.String)
	signature.Abstract = true
	signature.AddParam("Self", class)
	f := m.AddFunction("Name", ir.String)
	self := f.AddParam("Self", derived)
	body := ir.NewBuilder(f.AddBlock("start"))
	body.Return(body.Call(intrinsic(m, "object.classname", ir.String, derived), self))
	m.Dispatch = []ir.Method{{Class: child, Signature: signature, Target: f}}
	ref := b.Emit(ir.OpConvert, class, b.Emit(ir.OpClassRef, derived))
	b.Call(printer(m, ir.String), b.Dispatch(ir.OpVirtualCall, signature, 0, ref))
	b.EmitAt(token.Position{Line: 2, Column: 5}, ir.OpNew, base, b.Const(class, nil))
	b.Return(nil)
	execute(t, emit(t, m), ".js", "Derived", "{\"message\":\"ClassType is nil\",\"line\":2,\"column\":5}\n")
}

func TestEmit_NilClassName(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	base := m.AddType(ir.TypeDef{Kind: ir.ClassType})
	ref := m.AddType(ir.TypeDef{Kind: ir.ClassRefType, Elem: base})
	b.CallAt(token.Position{Line: 3, Column: 7}, intrinsic(m, "object.classname", ir.String, ref), b.Const(ref, nil))
	b.Return(nil)
	execute(t, emit(t, m), ".js", "", "{\"message\":\"Object not instantiated\",\"line\":3,\"column\":7}\n")
}
