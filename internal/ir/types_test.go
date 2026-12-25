package ir

import (
	"math"
	"testing"
)

func TestModuleTypes_ForwardReferences(t *testing.T) {
	m := &Module{Types: []TypeDef{
		{Kind: RecordType, Fields: []Field{{Type: FirstUser + 2}, {Type: FirstUser + 3}}},
		{Kind: AddressType, Elem: FirstUser},
		{Kind: ArrayType, Elem: FirstUser, Len: -1},
		{Kind: ClassType, Parent: FirstUser + 4},
		{Kind: ClassType, Fields: []Field{{Type: FirstUser + 3}}},
		{Kind: ArrayType, Elem: FirstUser, Low: math.MaxInt64, Len: 1},
		{Kind: SetType, Elem: FirstUser + 7},
		{Kind: EnumType},
	}}
	if err := checkModuleTypes(m); err != nil {
		t.Fatal(err)
	}
}

func TestModuleTypes_ArrayHighBound(t *testing.T) {
	for _, d := range []TypeDef{
		{Kind: ArrayType, Elem: Int, Low: math.MinInt64 + 1, Len: 0},
		{Kind: ArrayType, Elem: Int, Low: math.MinInt64, Len: 1},
		{Kind: ArrayType, Elem: Int, Len: -1},
	} {
		if err := checkModuleTypes(&Module{Types: []TypeDef{d}}); err != nil {
			t.Errorf("valid array %+v: %v", d, err)
		}
	}
}

func TestModuleTypes_AddressEscape(t *testing.T) {
	addr := TypeDef{Kind: AddressType, Elem: Int}
	for _, tc := range []struct {
		name      string
		container TypeDef
	}{
		{name: "record", container: TypeDef{Kind: RecordType, Fields: []Field{{Type: FirstUser + 1}}}},
		{name: "class", container: TypeDef{Kind: ClassType, Fields: []Field{{Type: FirstUser + 1}}}},
		{name: "static array", container: TypeDef{Kind: ArrayType, Elem: FirstUser + 1, Len: 1}},
		{name: "dynamic array", container: TypeDef{Kind: ArrayType, Elem: FirstUser + 1, Len: -1}},
		{name: "address", container: TypeDef{Kind: AddressType, Elem: FirstUser + 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := checkModuleTypes(&Module{Types: []TypeDef{tc.container, addr}}); err == nil {
				t.Fatal("address accepted as stored data")
			}
		})
	}
	if err := checkModuleTypes(&Module{Types: []TypeDef{addr}, Globals: []*Global{{Type: FirstUser}}}); err == nil {
		t.Error("address accepted as a global value")
	}
	if err := checkModuleTypes(&Module{Types: []TypeDef{addr}, Functions: []*Function{{Return: FirstUser}}}); err == nil {
		t.Error("address accepted as a return type")
	}
}

func TestModuleTypes_InvalidDefinitions(t *testing.T) {
	for _, tc := range []struct {
		name string
		defs []TypeDef
	}{
		{name: "unknown kind", defs: []TypeDef{{Kind: 255}}},
		{name: "missing pointee", defs: []TypeDef{{Kind: AddressType}}},
		{name: "void element", defs: []TypeDef{{Kind: ArrayType, Elem: Void}}},
		{name: "invalid length", defs: []TypeDef{{Kind: ArrayType, Elem: Int, Len: -2}}},
		{name: "dynamic low", defs: []TypeDef{{Kind: ArrayType, Elem: Int, Low: 1, Len: -1}}},
		{name: "high underflow", defs: []TypeDef{{Kind: ArrayType, Elem: Int, Low: math.MinInt64, Len: 0}}},
		{name: "high overflow", defs: []TypeDef{{Kind: ArrayType, Elem: Int, Low: math.MaxInt64, Len: 2}}},
		{name: "non-ordinal set", defs: []TypeDef{{Kind: SetType, Elem: Float}}},
		{name: "bad field", defs: []TypeDef{{Kind: ClassType, Fields: []Field{{Type: math.MaxUint32}}}}},
		{name: "bad parent", defs: []TypeDef{{Kind: ClassType, Parent: Int}}},
		{name: "unexpected parent", defs: []TypeDef{{Kind: RecordType, Parent: FirstUser}}},
		{name: "unexpected element", defs: []TypeDef{{Kind: ClassType, Elem: Bool}}},
		{name: "unexpected length", defs: []TypeDef{{Kind: InterfaceType, Len: 1}}},
		{name: "unexpected fields", defs: []TypeDef{{Kind: EnumType, Fields: []Field{{Type: Int}}}}},
		{name: "recursive record", defs: []TypeDef{{Kind: RecordType, Fields: []Field{{Type: FirstUser}}}}},
		{name: "recursive array", defs: []TypeDef{
			{Kind: RecordType, Fields: []Field{{Type: Int}, {Type: FirstUser + 1}}},
			{Kind: ArrayType, Len: 2, Elem: FirstUser},
		}},
		{name: "inheritance cycle", defs: []TypeDef{
			{Kind: ClassType, Parent: FirstUser + 1},
			{Kind: ClassType, Parent: FirstUser},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := checkModuleTypes(&Module{Types: tc.defs}); err == nil {
				t.Fatal("invalid type definition accepted")
			}
		})
	}
}

func TestModuleTypes_InvalidSignatures(t *testing.T) {
	for _, m := range []*Module{
		{Globals: []*Global{nil}},
		{Globals: []*Global{{Type: Void}}},
		{Functions: []*Function{nil}},
		{Functions: []*Function{{Return: Invalid}}},
		{Functions: []*Function{{Return: FirstUser}}},
		{Functions: []*Function{{Return: Void, Params: []*Value{nil}}}},
		{Functions: []*Function{{Return: Int, Params: []*Value{{Type: Void}}}}},
	} {
		if err := checkModuleTypes(m); err == nil {
			t.Errorf("invalid signature accepted for %+v", m)
		}
	}
}
