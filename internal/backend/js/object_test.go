package js_test

import (
	"fmt"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend/js"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/token"
)

func TestEmit_ClassFields(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	i := m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: ir.Int})
	base := m.AddType(ir.TypeDef{Kind: ir.ClassType, Name: "Base", Fields: []ir.Field{{Type: ir.Int}}})
	const label = "child\"); process.exit(1); //"
	child := m.AddType(ir.TypeDef{Kind: ir.ClassType, Parent: base, Name: label, Fields: []ir.Field{{Type: ir.Int}}})
	leaf := m.AddType(ir.TypeDef{Kind: ir.ClassType, Parent: child})
	addr := m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: base})
	x := b.Emit(ir.OpNew, child)
	y := b.Emit(ir.OpConvert, base, x)
	b.Effect(ir.OpStore, b.Field(x, 0, i), b.Const(ir.Int, int64(11)))
	b.Effect(ir.OpStore, b.Field(y, 0, i), b.Const(ir.Int, int64(42)))
	out, bit := printer(m, ir.Int), printer(m, ir.Bool)
	b.Call(out, b.Emit(ir.OpLoad, ir.Int, b.Field(y, 0, i)))
	b.Call(out, b.Emit(ir.OpLoad, ir.Int, b.Field(x, 0, i)))
	b.Call(out, b.Emit(ir.OpLoad, ir.Int, b.Field(b.Emit(ir.OpNew, child), 0, i)))
	b.Call(printer(m, ir.String), b.Call(intrinsic(m, "Object.ClassName", ir.String, base), y))
	box := b.Emit(ir.OpConvert, ir.Variant, x)
	b.Call(bit, b.Emit(ir.OpEq, ir.Bool, y, b.Emit(ir.OpConvert, base, box)))
	b.Call(bit, b.Emit(ir.OpNe, ir.Bool, x, b.Emit(ir.OpNew, child)))
	nilBase := b.Emit(ir.OpLoad, base, b.Emit(ir.OpAlloc, addr))
	b.Call(bit, b.Emit(ir.OpEq, ir.Bool, b.Emit(ir.OpConvert, child, nilBase), b.Const(child, nil)))
	is := intrinsic(m, "object.is", ir.Bool, base, ir.Int)
	b.Call(bit, b.Call(is, y, b.Const(ir.Int, int64(child))))
	b.Call(bit, b.Call(is, y, b.Const(ir.Int, int64(leaf))))
	b.Call(bit, b.Call(is, nilBase, b.Const(ir.Int, int64(base))))
	free := intrinsic(m, "object.free", ir.Void, base)
	b.Call(free, nilBase)
	b.Call(free, y)
	b.Return(nil)
	execute(t, emit(t, m), ".js", "42110"+label+"TrueTrueTrueTrueFalseFalse", "")
}

func TestEmit_ClassDiagnostics(t *testing.T) {
	for _, tc := range []struct{ kind, msg string }{
		{"nil", "Object not instantiated"},
		{"freed", "Object already destroyed"},
		{"downcast", "Cannot cast instance of type \"Base\" to class \"Child\""},
		{"interface", "Class \"Base\" does not implement interface \"I\""},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			m := new(ir.Module)
			b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
			base := m.AddType(ir.TypeDef{Kind: ir.ClassType, Name: "Base"})
			sub := m.AddType(ir.TypeDef{Kind: ir.ClassType, Parent: base, Name: "Child"})
			iface := m.AddType(ir.TypeDef{Kind: ir.InterfaceType, Name: "I"})
			pos := token.Position{Line: 3, Column: 7}
			x := b.Emit(ir.OpNew, base)
			switch tc.kind {
			case "downcast":
				b.EmitAt(pos, ir.OpConvert, sub, x)
			case "interface":
				b.EmitAt(pos, ir.OpConvert, iface, x)
			default:
				if tc.kind == "nil" {
					x = b.Const(base, nil)
				} else {
					b.Call(intrinsic(m, "object.free", ir.Void, base), x)
				}
				b.CallAt(pos, intrinsic(m, "object.classname", ir.String, base), x)
			}
			b.Return(nil)
			execute(t, emit(t, m), ".js", "", fmt.Sprintf("{\"message\":%q,\"line\":3,\"column\":7}\n", tc.msg))
		})
	}
}

func TestEmit_ClassDispatch(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	base := m.AddType(ir.TypeDef{Kind: ir.ClassType})
	sub := m.AddType(ir.TypeDef{Kind: ir.ClassType, Parent: base})
	leaf := m.AddType(ir.TypeDef{Kind: ir.ClassType, Parent: sub})
	iface := m.AddType(ir.TypeDef{Kind: ir.InterfaceType})
	m.Interfaces = []ir.Implementation{{Class: base, Interface: iface}}
	fn := func(recv ir.Type, result string) *ir.Function {
		f := m.AddFunction("method", ir.String)
		f.AddParam("Self", recv)
		if result == "" {
			f.Abstract = true
		} else {
			body := ir.NewBuilder(f.AddBlock("start"))
			body.Return(body.Const(ir.String, result))
		}
		return f
	}
	virtual, invoke := fn(base, "base"), fn(iface, "")
	override := fn(sub, "sub")
	m.Dispatch = []ir.Method{
		{Signature: virtual, Target: virtual, Class: base, Slot: 2},
		{Signature: virtual, Target: override, Class: sub, Slot: 2},
		{Signature: invoke, Target: virtual, Class: base, Slot: 2},
	}
	x := b.Emit(ir.OpNew, leaf)
	obj := b.Emit(ir.OpConvert, base, x)
	i := b.Emit(ir.OpConvert, iface, obj)
	out := printer(m, ir.String)
	b.Call(out, b.Dispatch(ir.OpVirtualCall, virtual, 2, obj))
	b.Call(out, b.Dispatch(ir.OpInterfaceCall, invoke, 2, i))
	b.Call(out, b.Call(virtual, obj))
	b.Call(printer(m, ir.Bool), b.Emit(ir.OpEq, ir.Bool, x, b.Emit(ir.OpConvert, leaf, i)))
	v := b.Emit(ir.OpConvert, ir.Variant, i)
	b.Call(printer(m, ir.Bool), b.Emit(ir.OpEq, ir.Bool, i, b.Emit(ir.OpConvert, iface, v)))
	b.DispatchAt(token.Position{Line: 3, Column: 1}, ir.OpInterfaceCall, invoke, 2, b.Const(iface, nil))
	b.Return(nil)
	execute(t, emit(t, m), ".js", "subbasebaseTrueTrue", "{\"message\":\"Interface is nil\",\"line\":3,\"column\":1}\n")
}

func TestEmit_ObjectLifetime(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	base := m.AddType(ir.TypeDef{Kind: ir.ClassType})
	child := m.AddType(ir.TypeDef{Kind: ir.ClassType, Parent: base})
	iface := m.AddType(ir.TypeDef{Kind: ir.InterfaceType})
	m.Interfaces = []ir.Implementation{{Class: base, Interface: iface}}
	out := printer(m, ir.String)
	free := intrinsic(m, "object.free", ir.Void, child)
	f := m.AddFunction("destructor", ir.Void)
	f.AddParam("Self", base)
	body := ir.NewBuilder(f.AddBlock("start"))
	body.Call(out, body.Const(ir.String, "destroy"))
	body.Return(nil)
	m.Types[base-ir.FirstUser].Destructor = f
	x := b.Emit(ir.OpNew, child)
	i := b.Emit(ir.OpConvert, iface, x)
	b.Effect(ir.OpRetain, i)
	b.Effect(ir.OpRetain, x)
	b.Effect(ir.OpRelease, i)
	b.Call(out, b.Const(ir.String, "live"))
	b.Effect(ir.OpRelease, x)
	b.Call(out, b.Const(ir.String, "free"))
	b.Call(free, b.Emit(ir.OpNew, child))
	b.Effect(ir.OpRelease, b.Const(iface, nil))
	b.Return(nil)
	execute(t, emit(t, m), ".js", "livedestroyfreedestroy", "")
}

func TestEmit_InterfaceViews(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	base := m.AddType(ir.TypeDef{Kind: ir.ClassType, Name: "Base"})
	i := m.AddType(ir.TypeDef{Kind: ir.InterfaceType, Name: "I"})
	j := m.AddType(ir.TypeDef{Kind: ir.InterfaceType, Name: "J"})
	m.Interfaces = []ir.Implementation{{Class: base, Interface: i}, {Class: base, Interface: j}}
	x := b.Emit(ir.OpNew, base)
	y := b.Emit(ir.OpNew, base)
	equal := intrinsic(m, "object.equal", ir.Bool, i, j)
	bit := printer(m, ir.Bool)
	same := b.Emit(ir.OpConvert, i, x)
	b.Call(bit, b.Call(equal, same, b.Emit(ir.OpConvert, j, x)))
	b.Call(bit, b.Call(equal, same, b.Emit(ir.OpConvert, j, y)))
	b.Call(bit, b.Call(equal, b.Const(i, nil), b.Const(j, nil)))
	out := printer(m, ir.Variant)
	v := b.Emit(ir.OpConvert, ir.Variant, same)
	b.Call(out, v)
	b.Call(out, b.Emit(ir.OpConvert, ir.Variant, b.Const(i, nil)))
	b.Call(bit, b.Emit(ir.OpEq, ir.Bool, b.Emit(ir.OpConvert, base, v), x))
	b.Return(nil)
	execute(t, emit(t, m), ".js", "TrueFalseTrueTInterfaceSymbolnilTrue", "")
	code, err := js.EmitForUJSCodeGen(m)
	if err != nil {
		t.Fatal(err)
	}
	execute(t, string(code), ".js", "TrueFalseTrue[]NullTrue", "")
	execute(t, emit(t, m), ".mjs", "TrueFalseTrueTInterfaceSymbolnilTrue", "")
}

func TestEmit_CastMessages(t *testing.T) {
	for _, tc := range []struct{ source, target, msg string }{
		{"class", "class", "Cannot cast instance of type \"C\" to class \"D\""},
		{"interface", "class", "Cannot cast interface of \"C\" to class \"D\""},
		{"interface", "interface", "Cannot cast interface of \"C\" to interface \"J\" [line: 7, column: 8]"},
	} {
		t.Run(tc.source+" to "+tc.target, func(t *testing.T) {
			m := new(ir.Module)
			f := m.AddFunction("entry", ir.Void)
			start, handler := f.AddBlock("main"), f.AddBlock("catch")
			start.Region = f.AddRegion(ir.Catch, handler, nil)
			b, h := ir.NewBuilder(start), ir.NewBuilder(handler)
			c := m.AddType(ir.TypeDef{Kind: ir.ClassType, Name: "C"})
			d := m.AddType(ir.TypeDef{Kind: ir.ClassType, Name: "D", Parent: c})
			i := m.AddType(ir.TypeDef{Kind: ir.InterfaceType, Name: "I"})
			j := m.AddType(ir.TypeDef{Kind: ir.InterfaceType, Name: "J"})
			m.Interfaces = []ir.Implementation{{Class: c, Interface: i}}
			v := b.Emit(ir.OpNew, c)
			if tc.source == "interface" {
				v = b.Emit(ir.OpConvert, i, v)
			}
			if tc.target == "interface" {
				d = j
			}
			b.EmitAt(token.Position{Line: 7, Column: 8}, ir.OpConvert, d, v)
			b.Return(nil)
			ex := h.Emit(ir.OpException, ir.Exception)
			h.Call(printer(m, ir.String), h.Call(intrinsic(m, "exception.message", ir.String, ir.Exception), ex))
			h.Return(nil)
			execute(t, emit(t, m), ".js", tc.msg, "")
		})
	}
}

func TestEmit_DeclaredInterfaces(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	base := m.AddType(ir.TypeDef{Kind: ir.ClassType})
	sub := m.AddType(ir.TypeDef{Kind: ir.ClassType, Parent: base})
	i := m.AddType(ir.TypeDef{Kind: ir.InterfaceType})
	j := m.AddType(ir.TypeDef{Kind: ir.InterfaceType})
	m.Interfaces = []ir.Implementation{{Class: base, Interface: i}, {Class: base, Interface: j, Indirect: true}}
	x := b.Emit(ir.OpNew, sub)
	is := intrinsic(m, "object.is", ir.Bool, sub, ir.Int)
	implements := intrinsic(m, "object.implements", ir.Bool, sub, ir.Int)
	out := printer(m, ir.Bool)
	b.Call(out, b.Call(implements, x, b.Const(ir.Int, int64(i))))
	b.Call(out, b.Call(implements, x, b.Const(ir.Int, int64(j))))
	b.Call(out, b.Call(implements, x, b.Const(ir.Int, int64(base))))
	b.Call(out, b.Call(implements, b.Const(sub, nil), b.Const(ir.Int, int64(i))))
	b.Call(out, b.Call(is, x, b.Const(ir.Int, int64(j))))
	b.Return(nil)
	execute(t, emit(t, m), ".js", "TrueFalseFalseFalseTrue", "")
}

func TestEmit_ClassPrograms(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{"inherited fields and dispatch", `type
 IReader = interface function ReadValue: Integer; end;
type TBase = class(TObject, IReader)
   N: Integer;
   function ReadValue: Integer; virtual; begin Result := N end;
 end;
type TChild = class(TBase)
   Delta: Integer;
   function ReadValue: Integer; override; begin Result := inherited ReadValue + Delta end;
 end;
 var c := new TChild;
 c.N := 41;
 c.Delta := 1;
 var i: IReader := c;
 PrintLn(i.ReadValue);
 PrintLn((i as TBase).ClassName);`, "42\nTChild\n"},
		{"last interface release", `type
 IView = interface end;
type TView = class(TObject, IView)
   destructor Destroy; override; begin PrintLn('drop') end;
 end;
 var a: IView := new TView;
 var b: IView := a;
 a := nil;
 PrintLn('live');
 b := nil;
 PrintLn('done');`, "live\ndrop\ndone\n"},
		{"nil direct method", `type C = class
   procedure Check; begin PrintLn(Assigned(Self)) end;
 end;
 var x: C;
 x.Check;`, "False\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			execute(t, emit(t, checked(t, tc.source, "")), ".js", tc.want, "")
		})
	}
}
