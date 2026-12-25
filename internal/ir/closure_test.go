package ir

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/token"
)

func TestClosureBuilder(t *testing.T) {
	m := new(Module)
	params := []Type{Int}
	fnType := m.AddType(TypeDef{Kind: FunctionType, Params: params, Return: Float})
	params[0] = Bool
	procType := m.AddType(TypeDef{Kind: FunctionType, Return: Void})
	f := m.AddFunction("capture", Float)
	value := f.AddParam("value", Float)
	f.AddParam("n", Int)
	NewBuilder(f.AddBlock("")).Return(value)
	proc := m.AddFunction("action", Void)
	NewBuilder(proc.AddBlock("")).Return(nil)

	entry := m.AddFunction("main", Float).AddBlock("")
	b := NewBuilder(entry)
	pos := token.Position{Line: 3, Column: 4}
	captures := []*Value{b.Const(Float, 1.5)}
	fn := b.ClosureAt(pos, fnType, f, captures...)
	captures[0] = nil
	args := []*Value{b.Const(Int, int64(1))}
	result := b.InvokeAt(pos, Float, fn, args...)
	args[0] = nil
	callback := b.ClosureAt(pos, procType, proc)
	if got := b.InvokeAt(pos, Void, callback); got != nil {
		t.Fatal("procedure invocation produced a result")
	}
	b.Return(result)
	if err := b.Err(); err != nil {
		t.Fatal(err)
	}
	if err := Verify(m); err != nil {
		t.Fatal(err)
	}
	for _, in := range entry.Instrs {
		if in.Op != OpConst && in.Pos != pos {
			t.Errorf("missing position on %s", in.Op)
		}
	}
	dump := Dump(m)
	for _, want := range []string{
		"type t0 = function(int) -> float", "type t1 = function() -> void",
		"%1: t0 = closure f0(%0)", "%3: float = invoke %1, %2",
		"%4: t1 = closure f1()", "invoke %4",
	} {
		if !strings.Contains(dump, want) {
			t.Errorf("missing %q in dump:\n%s", want, dump)
		}
	}
	foreign := *f
	entry.Instrs[1].Callee = &foreign
	requireInvalidGraph(t, m, "callee outside module")
}

func TestClosureBuilder_InvalidTarget(t *testing.T) {
	for _, emit := range []func(*Builder){
		func(b *Builder) { b.ClosureAt(token.Position{}, FirstUser, nil) },
		func(b *Builder) { b.InvokeAt(token.Position{}, Void, nil) },
	} {
		block := new(Block)
		b := NewBuilder(block)
		emit(b)
		b.Return(nil)
		if b.Err() == nil || len(block.Instrs) != 0 || block.Term != nil {
			t.Fatal("builder did not latch missing target")
		}
	}
}

func TestModuleTypes_Function(t *testing.T) {
	m := ruleModule(t)
	// Recursive signatures only describe references, not inline storage.
	self := FirstUser + Type(len(m.Types))
	m.AddType(TypeDef{Kind: FunctionType, Params: []Type{self, intAddr}, Return: self})
	if err := Verify(m); err != nil {
		t.Fatal(err)
	}
	for _, d := range []TypeDef{
		{Kind: FunctionType},
		{Kind: FunctionType, Return: intAddr},
		{Kind: FunctionType, Return: 999},
		{Kind: FunctionType, Return: Void, Params: []Type{Void}},
		{Kind: FunctionType, Return: Void, Params: []Type{999}},
		{Kind: FunctionType, Return: Void, Elem: Int},
		{Kind: FunctionType, Return: Void, Fields: []Field{{Type: Int}}},
		{Kind: RecordType, Params: []Type{Int}},
		{Kind: ArrayType, Elem: Int, Return: Void},
	} {
		invalid := ruleModule(t)
		invalid.AddType(d)
		if err := Verify(invalid); err == nil {
			t.Errorf("accepted invalid type %+v", d)
		}
	}
}

func TestRules_Closure(t *testing.T) {
	m := ruleModule(t)
	sig := m.AddType(TypeDef{Kind: FunctionType, Params: []Type{Int, intAddr}, Return: Float})
	target := &Function{Return: Float, Params: []*Value{{Type: Bool}, {Type: Int}, {Type: intAddr}}}
	makeClosure := func(result Type, fn *Function, captures ...Type) *Instr {
		in := instruction(OpClosure, result, captures...)
		in.Callee = fn
		return in
	}
	for _, in := range []*Instr{
		makeClosure(sig, target, Bool),
		instruction(OpInvoke, Float, sig, Int, intAddr),
		instruction(OpConst, sig), instruction(OpEq, Bool, sig, sig), instruction(OpNe, Bool, sig, sig),
		instruction(OpRetain, Void, sig), instruction(OpRelease, Void, sig),
	} {
		checkRule(t, m, in, true)
	}
	abstract, builtin := *target, *target
	abstract.Abstract, builtin.Builtin = true, true
	wrongParam := m.AddType(TypeDef{Kind: FunctionType, Params: []Type{Float, intAddr}, Return: Float})
	wrongReturn := m.AddType(TypeDef{Kind: FunctionType, Params: []Type{Int, intAddr}, Return: Void})
	escapes := m.AddType(TypeDef{Kind: FunctionType, Return: Float})
	indirect := instruction(OpInvoke, Float, sig, Int, intAddr)
	indirect.Callee = target
	for _, in := range []*Instr{
		makeClosure(sig, nil, Bool), makeClosure(sig, target), makeClosure(Int, target, Bool),
		makeClosure(sig, target, Int), makeClosure(wrongParam, target, Bool), makeClosure(wrongReturn, target, Bool),
		makeClosure(sig, &abstract, Bool), makeClosure(sig, &builtin, Bool),
		makeClosure(escapes, target, Bool, Int, intAddr),
		indirect, instruction(OpInvoke, Void), instruction(OpInvoke, Float, Bool, Int, intAddr),
		instruction(OpInvoke, Float, sig, Int), instruction(OpInvoke, Float, sig, Float, intAddr),
		instruction(OpInvoke, Int, sig, Int, intAddr), instruction(OpInvoke, Float, sig, Int, Int),
		instruction(OpLt, Bool, sig, sig), instruction(OpEq, Bool, sig, wrongParam),
		instruction(OpConvert, sig, wrongParam), instruction(OpConvert, sig, Variant),
	} {
		checkRule(t, m, in, false)
	}
}
