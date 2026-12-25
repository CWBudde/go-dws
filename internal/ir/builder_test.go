package ir

import "testing"

func TestBuilder_TerminatedBlock(t *testing.T) {
	m := new(Module)
	f := m.AddFunction("main", Int)
	entry := f.AddBlock("entry")
	b := NewBuilder(entry)
	v := b.Const(Int, int64(7))
	b.Return(v)
	if err := b.Err(); err != nil {
		t.Fatal(err)
	}
	if b.Const(Int, int64(8)) != nil || b.Err() == nil {
		t.Fatal("instruction after return accepted")
	}
	if b.Phi(Int) != nil || len(entry.Phis) != 0 {
		t.Fatal("phi appended to terminated block")
	}
	second := NewBuilder(entry)
	second.Return(nil)
	if second.Err() == nil || entry.Term.Value != v || len(entry.Instrs) != 1 {
		t.Fatal("terminated block was modified")
	}
}

func TestBuilder_InvalidInsertion(t *testing.T) {
	for _, tc := range []struct {
		emit func(*Builder)
		name string
	}{
		{func(b *Builder) { b.Phi(Int) }, "late phi"},
		{func(b *Builder) { b.Call(nil) }, "nil call"},
		{func(b *Builder) { b.Dispatch(OpCall, &Function{Return: Void}, 0) }, "wrong dispatch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			block := new(Block)
			b := NewBuilder(block)
			b.Const(Bool, false)
			tc.emit(b)
			first := b.Err()
			b.Return(nil)
			b.Call(nil)
			if first == nil || b.Err() != first || len(block.Instrs) != 1 || len(block.Phis) != 0 || block.Term != nil {
				t.Fatal("builder should stop at the first insertion error")
			}
		})
	}
	var b Builder
	b.Return(nil)
	if b.Err() == nil {
		t.Fatal("builder accepted missing block")
	}
}

func TestBuilder_OwnsSlices(t *testing.T) {
	m := new(Module)
	fields := []Field{{Name: "member", Type: Int}}
	m.AddType(TypeDef{Kind: RecordType, Fields: fields})
	fields[0].Type = Bool
	members := []EnumMember{{Name: "first", Ordinal: 1}}
	m.AddType(TypeDef{Kind: EnumType, Members: members})
	members[0].Ordinal = 3
	if m.Types[1].Members[0].Ordinal != 1 {
		t.Fatal("builder retained caller-owned enum member slice")
	}
	f := m.AddFunction("f", Int)
	param := f.AddParam("p", Int)
	entry := f.AddBlock("")
	block := f.AddBlock("")
	NewBuilder(entry).Jump(block)
	b := NewBuilder(block)
	inputs := []Input{{From: entry, Value: param}}
	p := b.Phi(Int, inputs...)
	inputs[0].Value = nil
	args := []*Value{p.Result}
	v := b.Emit(OpNeg, Int, args...)
	args[0] = nil
	b.Return(v)
	if m.Types[0].Fields[0].Type != Int || p.Inputs[0].Value != param || block.Instrs[0].Args[0] != p.Result {
		t.Fatal("builder retained caller-owned slice")
	}
}
