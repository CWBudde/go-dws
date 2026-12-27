package js_test

import (
	"errors"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/js"
	"github.com/cwbudde/go-dws/internal/ir"
)

func TestEmit_EnumName(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	const payload = "x\"); process.exit(1); //"
	const high = 9007199254740993
	enum := m.AddType(ir.TypeDef{Kind: ir.EnumType, Members: []ir.EnumMember{
		{Name: "Zero"}, {Name: payload, Ordinal: high}, {Name: "alias", Ordinal: high},
	}})
	x := b.Emit(ir.OpConvert, enum, b.Const(ir.Int, int64(high)))
	y := b.Emit(ir.OpConvert, enum, b.Const(ir.Int, int64(high-1)))
	name := intrinsic(m, "Enum.Name", ir.String, enum)
	b.Call(printer(m, ir.String), b.Call(name, x))
	b.Call(printer(m, ir.String), b.Call(name, y))
	b.Call(printer(m, ir.Bool), b.Emit(ir.OpGt, ir.Bool, x, y))
	b.Call(printer(m, enum), x)
	b.Call(printer(m, ir.Int), b.Emit(ir.OpConvert, ir.Int, y))
	b.Return(nil)
	execute(t, emit(t, m), ".js", payload+"?True90071992547409939007199254740992", "")
}

func TestEmit_SetAlgebra(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	set := m.AddType(ir.TypeDef{Kind: ir.SetType, Elem: ir.Int})
	items := m.AddType(ir.TypeDef{Kind: ir.ArrayType, Elem: ir.Int, Len: -1})
	n := func(x int64) *ir.Value { return b.Const(ir.Int, x) }
	out, bit := printer(m, ir.Int), printer(m, ir.Bool)
	mask := intrinsic(m, "set.toint", ir.Int, set)
	interval := intrinsic(m, "set.range", set, ir.Int, ir.Int)
	has := intrinsic(m, "set.contains", ir.Bool, set, ir.Int)
	x := b.Call(interval, n(1), n(9223372036854775807))
	y := b.Call(interval, n(2), n(3))
	z := b.Call(intrinsic(m, "set.sub", set, set, set), x, y)
	b.Call(bit, b.Call(has, z, n(3)))
	b.Call(bit, b.Call(has, z, n(9007199254740993)))
	b.Call(bit, b.Call(intrinsic(m, "set.le", ir.Bool, set, set), z, x))
	b.Call(bit, b.Emit(ir.OpEq, ir.Bool, x, b.Call(intrinsic(m, "set.add", set, set, set), z, y)))
	b.Call(bit, b.Emit(ir.OpNe, ir.Bool, y, z))
	b.Call(out, b.Call(mask, z))
	b.Call(out, b.Call(mask, b.Call(intrinsic(m, "set.mul", set, set, set), x, y)))
	a := b.Call(intrinsic(m, "set.empty", set))
	c := b.Call(intrinsic(m, "set.include", set, set, ir.Int), a, n(2))
	d := b.Call(intrinsic(m, "set.exclude", set, set, ir.Int), c, n(2))
	b.Call(out, b.Call(mask, a))
	b.Call(out, b.Call(mask, c))
	b.Call(out, b.Call(mask, d))
	b.Call(out, b.Call(mask, b.Call(intrinsic(m, "set.fromint", set, ir.Int), n(-1))))
	array := b.Call(intrinsic(m, "set.items", items, set), y)
	b.Call(out, b.Call(intrinsic(m, "array.peek", ir.Int, items), array))
	b.Call(bit, b.Emit(ir.OpEq, ir.Bool, y, b.Call(intrinsic(m, "set.fromarray", set, items), array)))
	b.Call(printer(m, ir.Variant), b.Call(intrinsic(m, "set.tovariant", ir.Variant, set), y))
	b.Return(nil)
	execute(t, emit(t, m), ".js", "FalseTrueTrueTrueTrue-1412040-13True[12]", "")
}

func TestEmit_MapSlots(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	strings := m.AddType(ir.TypeDef{Kind: ir.ArrayType, Elem: ir.String, Len: -1})
	rec := m.AddType(ir.TypeDef{Kind: ir.RecordType, Fields: []ir.Field{{Type: ir.Int}}})
	ptr := m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: rec})
	p := m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: ir.Int})
	typ := m.AddType(ir.TypeDef{Kind: ir.MapType, Key: ir.String, Elem: rec})
	a := b.Emit(ir.OpNew, typ)
	x, y := b.Const(ir.String, "a"), b.Const(ir.String, "b")
	out, bit := printer(m, ir.Int), printer(m, ir.Bool)
	k := b.Emit(ir.OpIndex, ptr, a, x)
	field := b.Field(k, 0, p)
	b.Call(out, b.Emit(ir.OpLoad, ir.Int, field))
	b.Call(out, b.Emit(ir.OpLen, ir.Int, a))
	b.Effect(ir.OpStore, field, b.Const(ir.Int, int64(7)))
	b.Effect(ir.OpStore, b.Emit(ir.OpIndex, ptr, a, y), b.Emit(ir.OpLoad, rec, k))
	b.Call(out, b.Emit(ir.OpLen, ir.Int, a))
	b.Call(bit, b.Call(intrinsic(m, "map.contains", ir.Bool, typ, ir.String), a, x))
	keys := b.Call(intrinsic(m, "map.keys", strings, typ), a)
	b.Call(printer(m, ir.String), b.Call(intrinsic(m, "strjoin", ir.String, strings, ir.String), keys, b.Const(ir.String, ",")))
	del := intrinsic(m, "map.delete", ir.Bool, typ, ir.String)
	b.Call(bit, b.Call(del, a, x))
	b.Call(bit, b.Call(del, a, x))
	b.Call(out, b.Emit(ir.OpLoad, ir.Int, field))
	b.Effect(ir.OpStore, field, b.Const(ir.Int, int64(8)))
	b.Call(out, b.Emit(ir.OpLoad, ir.Int, b.Field(b.Emit(ir.OpIndex, ptr, a, y), 0, p)))
	b.Call(out, b.Emit(ir.OpLoad, ir.Int, b.Field(b.Emit(ir.OpIndex, ptr, a, x), 0, p)))
	b.Call(intrinsic(m, "map.clear", ir.Void, typ), a)
	b.Call(out, b.Emit(ir.OpLen, ir.Int, a))
	b.Return(nil)
	execute(t, emit(t, m), ".js", "002Trueb,aTrueFalse0780", "")
}

func TestEmit_MapKeySnapshots(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	arr := m.AddType(ir.TypeDef{Kind: ir.ArrayType, Elem: ir.Int, Len: -1})
	key := m.AddType(ir.TypeDef{Kind: ir.ArrayType, Elem: ir.Int, Len: 1})
	elem := m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: ir.Int})
	keys := m.AddType(ir.TypeDef{Kind: ir.ArrayType, Elem: key, Len: -1})
	keyptr := m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: key})
	p := m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: arr})
	typ := m.AddType(ir.TypeDef{Kind: ir.MapType, Key: key, Elem: arr})
	a := b.Emit(ir.OpNew, typ)
	k := b.Emit(ir.OpArray, key)
	zero := b.Const(ir.Int, int64(0))
	index := func(x *ir.Value) *ir.Value { return b.Emit(ir.OpIndex, elem, x, zero) }
	ref := b.Emit(ir.OpIndex, p, a, k)
	values := b.Emit(ir.OpLoad, arr, ref)
	b.Call(printer(m, ir.Int), b.Emit(ir.OpLen, ir.Int, a))
	b.Effect(ir.OpStore, index(k), b.Const(ir.Int, int64(4)))
	b.Call(intrinsic(m, "array.add", ir.Void, arr, ir.Int), values, b.Const(ir.Int, int64(9)))
	b.Call(printer(m, ir.Int), b.Emit(ir.OpLen, ir.Int, a))
	list := b.Call(intrinsic(m, "map.keys", keys, typ), a)
	b.Effect(ir.OpStore, index(b.Emit(ir.OpIndex, keyptr, list, zero)), b.Const(ir.Int, int64(7)))
	old := b.Emit(ir.OpArray, key)
	read := b.Emit(ir.OpLoad, arr, b.Emit(ir.OpIndex, p, a, old))
	b.Call(printer(m, ir.Int), b.Emit(ir.OpLoad, ir.Int, index(read)))
	b.Call(printer(m, ir.Bool), b.Call(intrinsic(m, "map.contains", ir.Bool, typ, key), a, k))
	b.Return(nil)
	execute(t, emit(t, m), ".js", "019False", "")
}

func TestEmit_InvalidCollectionSignatures(t *testing.T) {
	m := new(ir.Module)
	ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start")).Return(nil)
	set := m.AddType(ir.TypeDef{Kind: ir.SetType, Elem: ir.Int})
	typ := m.AddType(ir.TypeDef{Kind: ir.MapType, Key: ir.String, Elem: ir.Int})
	for _, tc := range []struct {
		name   string
		params []ir.Type
		result ir.Type
	}{
		{"enum.name", []ir.Type{ir.Int}, ir.String},
		{"map.keys", []ir.Type{typ}, ir.Int},
		{"map.delete", []ir.Type{typ, ir.Int}, ir.Bool},
		{"set.empty", nil, ir.Int},
		{"set.add", []ir.Type{set, ir.Int}, set},
		{"set.fromarray", []ir.Type{ir.Int}, set},
		{"set.include", []ir.Type{set, ir.Bool}, set},
		{"set.contains", []ir.Type{set, ir.Int}, set},
	} {
		m.Functions = m.Functions[:1]
		intrinsic(m, tc.name, tc.result, tc.params...)
		if code, err := js.Emit(m); code != nil || !errors.Is(err, backend.ErrUnsupported) {
			t.Errorf("accepted %s: %v", tc.name, err)
		}
	}
}
