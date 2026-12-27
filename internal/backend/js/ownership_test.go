package js_test

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/ir"
)

func trackedObject(m *ir.Module) (ir.Type, ir.Type) {
	obj := m.AddType(ir.TypeDef{Kind: ir.ClassType, Fields: []ir.Field{{Type: ir.String}}})
	ptr := m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: ir.String})
	destroy := m.AddFunction("Destroy", ir.Void)
	self := destroy.AddParam("Self", obj)
	b := ir.NewBuilder(destroy.AddBlock("start"))
	b.Call(printer(m, ir.String), b.Emit(ir.OpLoad, ir.String, b.Field(self, 0, ptr)))
	b.Return(nil)
	m.Types[obj-ir.FirstUser].Destructor = destroy
	return obj, ptr
}

func TestEmit_MapOwnership(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	obj, ptr := trackedObject(m)
	typ := m.AddType(ir.TypeDef{Kind: ir.MapType, Key: obj, Elem: obj})
	addr := m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: obj})
	tracked := func(label string) *ir.Value {
		x := b.Emit(ir.OpNew, obj)
		b.Effect(ir.OpStore, b.Field(x, 0, ptr), b.Const(ir.String, label))
		return x
	}
	dict := b.Emit(ir.OpNew, typ)
	b.Effect(ir.OpRetain, dict)
	b.Effect(ir.OpRetain, dict)
	slot := func(key *ir.Value) *ir.Value { return b.Emit(ir.OpIndex, addr, dict, key) }
	k := tracked("key")
	b.Effect(ir.OpRetain, k)
	v := tracked("first")
	b.Effect(ir.OpStore, slot(k), v)
	b.Effect(ir.OpStore, slot(k), v)
	b.Effect(ir.OpStore, slot(k), tracked("second"))
	out := printer(m, ir.String)
	b.Call(out, b.Const(ir.String, "|"))
	b.Call(intrinsic(m, "map.delete", ir.Bool, typ, obj), dict, k)
	b.Effect(ir.OpStore, slot(tracked("clear-key")), tracked("clear-value"))
	b.Call(intrinsic(m, "map.clear", ir.Void, typ), dict)
	b.Effect(ir.OpStore, slot(k), tracked("last"))
	b.Effect(ir.OpRelease, k)
	b.Effect(ir.OpRelease, dict)
	b.Call(out, b.Const(ir.String, "|"))
	b.Effect(ir.OpRelease, dict)
	b.Return(nil)
	execute(t, emit(t, m), ".js", "first|secondclear-valueclear-key|keylast", "")
}

func TestEmit_NilInterfaceContext(t *testing.T) {
	const source = `type IRun = interface procedure Run; end;
type TJob = record
  Worker: IRun;
  procedure Start;
  begin
    Worker.Run;
  end;
end;
var job: TJob;
job.Start;`
	const want = "{\"message\":\"Interface is nil in TJob.Start [line: 6, column: 12]\",\"line\":6,\"column\":12}\n"
	execute(t, emit(t, checked(t, source, "")), ".js", "", want)
}

func TestEmit_OwnedSlots(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	obj, ptr := trackedObject(m)
	holder := m.AddType(ir.TypeDef{Kind: ir.ClassType, Fields: []ir.Field{{Type: obj}}})
	arr := m.AddType(ir.TypeDef{Kind: ir.ArrayType, Elem: obj, Len: -1})
	addr := m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: obj})
	tracked := func(label string) *ir.Value {
		x := b.Emit(ir.OpNew, obj)
		b.Effect(ir.OpStore, b.Field(x, 0, ptr), b.Const(ir.String, label))
		return x
	}
	assign := intrinsic(m, "object.assign", ir.Void, addr, obj)
	local := b.Emit(ir.OpAlloc, addr)
	first := tracked("A")
	b.Call(assign, local, first)
	owner := b.Emit(ir.OpNew, holder)
	b.Effect(ir.OpRetain, owner)
	field := b.Field(owner, 0, addr)
	b.Call(assign, field, first)
	b.Call(assign, local, b.Const(obj, nil))
	a := b.Emit(ir.OpArray, arr, b.Const(ir.Int, int64(0)))
	b.Effect(ir.OpRetain, a)
	b.Call(intrinsic(m, "array.add", ir.Void, arr, obj), a, first)
	b.Call(assign, field, tracked("C"))
	b.Call(assign, b.Emit(ir.OpIndex, addr, a, b.Const(ir.Int, int64(0))), tracked("B"))
	b.Call(printer(m, ir.String), b.Const(ir.String, "|"))
	b.Effect(ir.OpRelease, a)
	b.Effect(ir.OpRelease, owner)
	b.Return(nil)
	execute(t, emit(t, m), ".js", "A|BC", "")
}

func TestEmit_ClassOwnsDefaultArray(t *testing.T) {
	const source = `type TItem = class
  Value: Integer;
  destructor Destroy; override; begin PrintLn('drop') end;
end;
type TList = class
  Items: array of TItem;
  procedure Append;
  begin
    var item := new TItem;
    item.Value := 42;
    Items.Add(item);
  end;
end;
var list := new TList;
list.Append;
PrintLn(list.Items[0].Value);
list.Free;`
	execute(t, emit(t, checked(t, source, "")), ".js", "42\ndrop\n", "")
}
