package ir

import (
	"strings"
	"testing"
)

func TestMapInstructions(t *testing.T) {
	m := ruleModule(t)
	dict := m.AddType(TypeDef{Kind: MapType, Key: String, Elem: Int})
	slot := m.AddType(TypeDef{Kind: AddressType, Elem: dict})
	if err := Verify(m); err != nil {
		t.Fatal(err)
	}
	for _, in := range []*Instr{
		instruction(OpNew, dict), instruction(OpConst, dict),
		instruction(OpIndex, intAddr, dict, String), instruction(OpLen, Int, dict),
		instruction(OpEq, Bool, dict, dict), instruction(OpNe, Bool, dict, dict),
		instruction(OpRetain, Void, dict), instruction(OpRelease, Void, dict),
	} {
		checkRule(t, m, in, true)
	}
	for _, in := range []*Instr{
		instruction(OpNew, dict, Int), instruction(OpArray, dict, Int),
		instruction(OpIndex, intAddr, dict, Int), instruction(OpIndex, Int, dict, String),
		instruction(OpIndex, baseAddr, dict, String), instruction(OpIndex, intAddr, slot, String),
		instruction(OpLen, Int, slot), instruction(OpLen, Float, dict),
		instruction(OpLt, Bool, dict, dict), instruction(OpEq, Bool, dict, dynamicInts),
	} {
		checkRule(t, m, in, false)
	}
}

func TestMapAndEnumDump(t *testing.T) {
	m := new(Module)
	key := m.AddType(TypeDef{Kind: EnumType, Members: []EnumMember{
		{Name: "Red", Ordinal: -1}, {Name: "Crimson", Ordinal: -1}, {Name: "Blue", Ordinal: 25},
	}})
	dict := m.AddType(TypeDef{Kind: MapType, Key: key, Elem: String})
	addr := m.AddType(TypeDef{Kind: AddressType, Elem: String})
	b := NewBuilder(m.AddFunction("main", Void).AddBlock("entry"))
	table := b.Emit(OpNew, dict)
	id := b.Emit(OpConvert, key, b.Const(Int, int64(-1)))
	ptr := b.Emit(OpIndex, addr, table, id)
	b.Effect(OpStore, ptr, b.Const(String, "value"))
	b.Emit(OpLoad, String, ptr)
	b.Emit(OpLen, Int, table)
	b.Emit(OpNe, Bool, table, b.Const(dict, nil))
	b.Return(nil)
	if err := Verify(m); err != nil {
		t.Fatal(err)
	}
	const want = `type t0 = enum {"Red" = -1, "Crimson" = -1, "Blue" = 25}
type t1 = map[t0] string
`
	if got := Dump(m); !strings.HasPrefix(got, want) {
		t.Fatalf("dump:\n%s\nwant prefix:\n%s", got, want)
	}
}

func TestModuleTypes_MapAndEnum(t *testing.T) {
	m := ruleModule(t)
	for _, key := range []Type{Int, Float, String, Bool, base, row, color, staticInts, palette} {
		m.AddType(TypeDef{Kind: MapType, Key: key, Elem: row})
	}
	// A map holds its entries by reference, allowing recursive declarations.
	self := FirstUser + Type(len(m.Types))
	m.AddType(TypeDef{Kind: MapType, Key: Int, Elem: self})
	if err := Verify(m); err != nil {
		t.Fatal(err)
	}
	for _, d := range []TypeDef{
		{Kind: MapType, Key: intAddr, Elem: Int},
		{Kind: MapType, Key: String, Elem: intAddr},
		{Kind: MapType, Key: Void, Elem: Int},
		{Kind: MapType, Key: String},
		{Kind: MapType, Elem: String},
		{Kind: MapType, Key: 999, Elem: String},
		{Kind: MapType, Key: Int, Elem: Int, Len: -1},
		{Kind: ArrayType, Key: Int, Elem: String},
		{Kind: RecordType, Members: []EnumMember{{Name: "X"}}},
		{Kind: EnumType, Members: []EnumMember{{Name: "Blue"}, {Name: "bLue", Ordinal: 2}}},
		{Kind: EnumType, Members: []EnumMember{{Name: ""}}},
	} {
		invalid := ruleModule(t)
		invalid.AddType(d)
		if err := Verify(invalid); err == nil {
			t.Errorf("accepted invalid type %+v", d)
		}
	}
}
