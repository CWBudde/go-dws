package ir

import "testing"

const (
	intAddr Type = FirstUser + iota
	row
	staticInts
	dynamicInts
	base
	derived
	iface
	color
	palette
	unrelated
	matrix
	matrixAddr
	staticIntsAddr
	baseAddr
	dynamicIntsAddr
)

func ruleModule(t *testing.T) *Module {
	t.Helper()
	m := &Module{Types: []TypeDef{
		{Kind: AddressType, Elem: Int},
		{Kind: RecordType, Fields: []Field{{Type: Int}}},
		{Kind: ArrayType, Elem: Int, Low: -4, Len: 5},
		{Kind: ArrayType, Elem: Int, Len: -1},
		{Kind: ClassType, Fields: []Field{{Type: String}, {Type: Int}}},
		{Kind: ClassType, Parent: base},
		{Kind: InterfaceType},
		{Kind: EnumType},
		{Kind: SetType, Elem: color},
		{Kind: ClassType},
		{Kind: RecordType, Fields: []Field{{Type: staticInts}}},
		{Kind: AddressType, Elem: matrix},
		{Kind: AddressType, Elem: staticInts},
		{Kind: AddressType, Elem: base},
		{Kind: AddressType, Elem: dynamicInts},
	}}
	if err := checkModuleTypes(m); err != nil {
		t.Fatal(err)
	}
	return m
}

func instruction(op Op, result Type, args ...Type) *Instr {
	in := &Instr{Op: op}
	if result != Void {
		in.Result = &Value{Type: result}
	}
	for _, a := range args {
		in.Args = append(in.Args, &Value{Type: a})
	}
	return in
}

func checkRule(t *testing.T, m *Module, in *Instr, valid bool) {
	t.Helper()
	err := checkInstr(m, in)
	if (err == nil) != valid {
		t.Errorf("checkInstr(%+v) = %v, want valid=%t", in, err, valid)
	}
	if !valid {
		return
	}
	extra := *in
	extra.Args = append(extra.Args, &Value{Type: Int})
	if checkInstr(m, &extra) == nil {
		t.Errorf("%s accepted an extra argument", in.Op)
	}
	wrong := *in
	if in.Result == nil {
		wrong.Result = &Value{Type: Int}
	} else {
		wrong.Result = nil
	}
	if checkInstr(m, &wrong) == nil {
		t.Errorf("%s accepted incorrect result presence", in.Op)
	}
}

func TestRules_Constants(t *testing.T) {
	m := ruleModule(t)
	for _, tc := range []struct {
		lit any
		typ Type
	}{
		{lit: true, typ: Bool}, {lit: int64(4), typ: Int}, {lit: 3.14, typ: Float}, {lit: "test", typ: String},
		{typ: Variant}, {typ: Exception}, {typ: base}, {typ: iface}, {typ: dynamicInts},
	} {
		in := instruction(OpConst, tc.typ)
		in.Literal = tc.lit
		checkRule(t, m, in, true)
		in.Literal = []byte("bad")
		checkRule(t, m, in, false)
	}
	for _, typ := range []Type{Int, Float, Bool, String, row, staticInts, color, palette} {
		checkRule(t, m, instruction(OpConst, typ), false)
	}
	for _, lit := range []any{true, 5, "5", 5.0} {
		checkRule(t, m, &Instr{Op: OpConst, Literal: lit, Result: &Value{Type: Int}}, false)
	}
}

func TestRules_Operators(t *testing.T) {
	m := ruleModule(t)
	for _, tc := range []struct {
		ops       []Op
		good, bad Type
	}{
		{ops: []Op{OpAdd, OpSub, OpMul}, good: Float, bad: Bool},
		{ops: []Op{OpDiv, OpCheckedDiv}, good: Float, bad: Int},
		{ops: []Op{OpIntDiv, OpMod, OpShl, OpShr}, good: Int, bad: Float},
		{ops: []Op{OpAnd, OpOr, OpXor}, good: Bool, bad: String},
	} {
		for _, op := range tc.ops {
			checkRule(t, m, instruction(op, tc.good, tc.good, tc.good), true)
			checkRule(t, m, instruction(op, tc.bad, tc.bad, tc.bad), false)
			checkRule(t, m, instruction(op, tc.bad, tc.good, tc.good), false)
			checkRule(t, m, instruction(op, tc.good, tc.good, tc.bad), false)
		}
	}
	for _, op := range []Op{OpEq, OpNe, OpLt, OpLe, OpGt, OpGe} {
		checkRule(t, m, instruction(op, Bool, color, color), true)
		checkRule(t, m, instruction(op, Bool, Float, Int), false)
		checkRule(t, m, instruction(op, String, String, String), false)
	}
	checkRule(t, m, instruction(OpEq, Bool, base, base), true)
	checkRule(t, m, instruction(OpLt, Bool, base, base), false)
	checkRule(t, m, instruction(OpAdd, String, String, String), true)
	checkRule(t, m, instruction(OpNeg, Int, Int), true)
	checkRule(t, m, instruction(OpNeg, Bool, Bool), false)
	checkRule(t, m, instruction(OpNot, Bool, Bool), true)
	checkRule(t, m, instruction(OpNot, Float, Float), false)
}

func TestRules_Convert(t *testing.T) {
	m := ruleModule(t)
	for _, tc := range []struct {
		from, to Type
		ok       bool
	}{
		{from: Int, to: Float, ok: true}, {from: Float, to: Int, ok: true},
		{from: Int, to: color, ok: true}, {from: Bool, to: Int, ok: true},
		{from: String, to: Variant, ok: true}, {from: Variant, to: Float, ok: true},
		{from: derived, to: base, ok: true}, {from: base, to: derived, ok: true},
		{from: base, to: iface, ok: true}, {from: base, to: Exception, ok: true},
		{from: unrelated, to: derived}, {from: Float, to: base},
		{from: staticInts, to: dynamicInts}, {from: Variant, to: intAddr},
		{from: intAddr, to: Int}, {from: row, to: Int},
		{from: intAddr, to: Variant}, {from: row, to: Variant, ok: true},
	} {
		checkRule(t, m, instruction(OpConvert, tc.to, tc.from), tc.ok)
	}
}

func TestRules_Storage(t *testing.T) {
	m := ruleModule(t)
	g := &Global{Type: Int}
	m.Globals = []*Global{g}
	for _, in := range []*Instr{
		instruction(OpAlloc, intAddr), {Op: OpGlobal, Global: g, Result: &Value{Type: intAddr}},
		instruction(OpLoad, Int, intAddr), instruction(OpStore, Void, intAddr, Int),
		instruction(OpNew, row), instruction(OpNew, base), instruction(OpField, intAddr, row),
		{Op: OpField, Args: []*Value{{Type: base}}, Index: 1, Result: &Value{Type: intAddr}},
		instruction(OpArray, staticInts), instruction(OpArray, dynamicInts, Int),
		instruction(OpLen, Int, String), instruction(OpLen, Int, dynamicInts),
		instruction(OpIndex, intAddr, staticInts, Int),
	} {
		checkRule(t, m, in, true)
	}
	for _, in := range []*Instr{
		instruction(OpAlloc, Int), instruction(OpGlobal, intAddr),
		{Op: OpGlobal, Global: g, Result: &Value{Type: Int}},
		instruction(OpLoad, Float, intAddr), instruction(OpLoad, Int, staticInts),
		instruction(OpStore, Void, Int, intAddr), instruction(OpStore, Void, intAddr, Float),
		instruction(OpNew, iface), instruction(OpField, intAddr, derived),
		instruction(OpField, intAddr, base), instruction(OpField, Int, row),
		{Op: OpField, Args: []*Value{{Type: base}}, Index: -1, Result: &Value{Type: intAddr}},
		instruction(OpArray, dynamicInts), instruction(OpArray, dynamicInts, Float),
		instruction(OpArray, row), instruction(OpLen, Bool, String), instruction(OpLen, Int, Int),
		instruction(OpIndex, Int, dynamicInts, Int), instruction(OpIndex, intAddr, staticInts, Float),
		instruction(OpIndex, intAddr, intAddr, Int),
	} {
		checkRule(t, m, in, false)
	}
}

func TestRules_NestedStorage(t *testing.T) {
	m := ruleModule(t)
	// Project into a var parameter without copying the record or its array.
	field := instruction(OpField, staticIntsAddr, matrixAddr)
	checkRule(t, m, field, true)
	index := instruction(OpIndex, intAddr, staticIntsAddr, Int)
	index.Args[0] = field.Result
	checkRule(t, m, index, true)
	store := instruction(OpStore, Void, intAddr, Int)
	store.Args[0] = index.Result
	checkRule(t, m, store, true)

	// A reference held in a slot needs an explicit load first.
	indirect := instruction(OpField, intAddr, baseAddr)
	indirect.Index = 1
	checkRule(t, m, indirect, false)
	checkRule(t, m, instruction(OpIndex, intAddr, dynamicIntsAddr, Int), false)
	checkRule(t, m, instruction(OpIndex, intAddr, matrixAddr, Int), false)
	checkRule(t, m, instruction(OpField, intAddr, staticIntsAddr), false)
}

func TestRules_ByReference(t *testing.T) {
	m := ruleModule(t)
	update := m.AddFunction("update", Void)
	update.Builtin = true
	update.AddParam("dest", intAddr)
	f := m.AddFunction("choose", Void)
	dest := f.AddParam("dest", intAddr)
	useLocal := f.AddParam("useLocal", Bool)
	entry := f.AddBlock("entry")
	local := f.AddBlock("local")
	join := f.AddBlock("join")
	NewBuilder(entry).Branch(useLocal, local, join)
	b := NewBuilder(local)
	tmp := b.Emit(OpAlloc, intAddr)
	b.Jump(join)
	b = NewBuilder(join)
	addr := b.Phi(intAddr, Input{From: entry, Value: dest}, Input{From: local, Value: tmp})
	b.Call(update, addr.Result)
	b.Return(nil)
	if err := Verify(m); err != nil {
		t.Fatal(err)
	}
}

func TestRules_Calls(t *testing.T) {
	m := ruleModule(t)
	for _, tc := range []struct {
		op   Op
		recv Type
	}{
		{op: OpCall, recv: Int}, {op: OpVirtualCall, recv: base}, {op: OpInterfaceCall, recv: iface},
	} {
		f := &Function{Return: Int, Params: []*Value{{Type: tc.recv}}, Builtin: true}
		m.Functions = []*Function{f}
		in := instruction(tc.op, Int, tc.recv)
		checkRule(t, m, in, false)
		in.Callee = f
		checkRule(t, m, in, true)
		in.Index = -1
		checkRule(t, m, in, false)
		in.Index = 3
		checkRule(t, m, in, tc.op != OpCall)
		in.Index = 0
		f.Return = Void
		checkRule(t, m, in, false)
		in.Result = nil
		checkRule(t, m, in, true)
		in.Args[0].Type = derived
		checkRule(t, m, in, false)
		f.Params[0].Type, in.Args[0].Type = Bool, Bool
		checkRule(t, m, in, tc.op == OpCall)
		f.Params, in.Args = nil, nil
		checkRule(t, m, in, tc.op == OpCall)
	}
}

func TestRules_EffectsAndPayloads(t *testing.T) {
	m := ruleModule(t)
	for _, op := range []Op{OpRetain, OpRelease} {
		for _, typ := range []Type{String, Exception, Variant, dynamicInts, base, iface} {
			checkRule(t, m, instruction(op, Void, typ), true)
		}
		for _, typ := range []Type{Int, intAddr, row, staticInts} {
			checkRule(t, m, instruction(op, Void, typ), false)
		}
	}
	checkRule(t, m, instruction(OpException, Exception), true)
	checkRule(t, m, instruction(OpException, Int), false)
	checkRule(t, m, instruction(255, Int), false)
	for _, in := range []*Instr{
		{Literal: int64(1)}, {Index: 1}, {Callee: &Function{}}, {Global: &Global{}},
	} {
		in.Op = OpException
		in.Result = &Value{Type: Exception}
		checkRule(t, m, in, false)
	}
}
