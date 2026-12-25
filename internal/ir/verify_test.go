package ir

import (
	"strings"
	"testing"
)

// The latch follows the header in control flow, but precedes it in storage.
func loopModule() *Module {
	initial, cond := &Value{Type: Int}, &Value{Type: Bool}
	current, next := &Value{Type: Int}, &Value{Type: Int}
	entry, header, latch := &Block{}, &Block{}, &Block{}
	exit := &Block{Term: &Term{Kind: Return, Value: current}}
	entry.Term = &Term{Kind: Jump, Targets: []*Block{header}}
	header.Phis = []*Phi{{Result: current, Inputs: []Input{
		{From: entry, Value: initial},
		{From: latch, Value: next},
	}}}
	header.Term = &Term{Kind: Branch, Value: cond, Targets: []*Block{latch, exit}}
	latch.Instrs = []*Instr{{Op: OpNeg, Result: next, Args: []*Value{current}}}
	latch.Term = &Term{Kind: Jump, Targets: []*Block{header}}
	return &Module{Functions: []*Function{{
		Name: "loop", Params: []*Value{initial, cond}, Return: Int,
		Blocks: []*Block{entry, latch, header, exit},
	}}}
}

func requireInvalidGraph(t *testing.T, m *Module, want string) {
	t.Helper()
	err := Verify(m)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("Verify() = %v, want error containing %q", err, want)
	}
}

func TestVerify_Loop(t *testing.T) {
	if err := Verify(loopModule()); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		mutate     func(f *Function, entry, latch, header, exit *Block)
		name, want string
	}{
		{name: "missing input", want: "predecessor", mutate: func(_ *Function, _, _, h, _ *Block) { h.Phis[0].Inputs = h.Phis[0].Inputs[:1] }},
		{name: "duplicate input", want: "predecessor", mutate: func(_ *Function, e, _, h, _ *Block) { h.Phis[0].Inputs[1].From = e }},
		{name: "wrong predecessor", want: "predecessor", mutate: func(_ *Function, _, _, h, x *Block) { h.Phis[0].Inputs[1].From = x }},
		{name: "foreign predecessor", want: "predecessor", mutate: func(_ *Function, _, _, h, _ *Block) { h.Phis[0].Inputs[1].From = &Block{} }},
		{name: "nil predecessor", want: "predecessor", mutate: func(_ *Function, _, _, h, _ *Block) { h.Phis[0].Inputs[0].From = nil }},
		{name: "nil input", want: "nil", mutate: func(_ *Function, _, _, h, _ *Block) { h.Phis[0].Inputs[0].Value = nil }},
		{name: "wrong type", want: "type", mutate: func(f *Function, _, _, h, _ *Block) { h.Phis[0].Inputs[0].Value = f.Params[1] }},
		{name: "swapped input", want: "dominate", mutate: func(_ *Function, _, l, h, _ *Block) { h.Phis[0].Inputs[0].Value = l.Instrs[0].Result }},
		{name: "phi before loop", want: "dominate", mutate: func(_ *Function, _, _, h, _ *Block) { h.Phis[0].Inputs[0].Value = h.Phis[0].Result }},
		{name: "loop may skip latch", want: "dominate", mutate: func(_ *Function, _, l, _, x *Block) { x.Term.Value = l.Instrs[0].Result }},
		{name: "self reference", want: "dominate", mutate: func(_ *Function, _, l, _, _ *Block) { l.Instrs[0].Args[0] = l.Instrs[0].Result }},
		{name: "undefined", want: "undefined", mutate: func(_ *Function, _, l, _, _ *Block) { l.Instrs[0].Args[0] = &Value{Type: Int} }},
		{name: "duplicate result", want: "duplicate", mutate: func(f *Function, _, l, _, _ *Block) { l.Instrs[0].Result = f.Params[0] }},
		{name: "nil result", want: "nil", mutate: func(_ *Function, _, _, h, _ *Block) { h.Phis[0].Result = nil }},
		{name: "invalid result", want: "type", mutate: func(_ *Function, _, l, _, _ *Block) { l.Instrs[0].Result.Type = FirstUser }},
		{name: "nil phi", want: "nil", mutate: func(_ *Function, _, _, h, _ *Block) { h.Phis[0] = nil }},
		{name: "nil instruction", want: "nil", mutate: func(_ *Function, _, l, _, _ *Block) { l.Instrs[0] = nil }},
		{name: "nil operand", want: "nil", mutate: func(_ *Function, _, l, _, _ *Block) { l.Instrs[0].Args[0] = nil }},
		{name: "entry phi", want: "entry", mutate: func(_ *Function, e, _, _, _ *Block) { e.Phis = []*Phi{{Result: &Value{Type: Int}}} }},
		{name: "backedge to entry", want: "entry", mutate: func(_ *Function, e, l, _, _ *Block) { l.Term.Targets[0] = e }},
		{name: "jump value", want: "jump", mutate: func(f *Function, e, _, _, _ *Block) { e.Term.Value = f.Params[0] }},
		{name: "no destination", want: "jump", mutate: func(_ *Function, e, _, _, _ *Block) { e.Term.Targets = nil }},
		{name: "nil target", want: "target", mutate: func(_ *Function, e, _, _, _ *Block) { e.Term.Targets[0] = nil }},
		{name: "foreign target", want: "target", mutate: func(_ *Function, e, _, _, _ *Block) { e.Term.Targets[0] = &Block{} }},
		{name: "no condition", want: "branch", mutate: func(_ *Function, _, _, h, _ *Block) { h.Term.Value = nil }},
		{name: "wrong condition", want: "branch", mutate: func(f *Function, _, _, h, _ *Block) { h.Term.Value = f.Params[0] }},
		{name: "one successor", want: "branch", mutate: func(_ *Function, _, _, h, _ *Block) { h.Term.Targets = h.Term.Targets[:1] }},
		{name: "no return", want: "return", mutate: func(_ *Function, _, _, _, x *Block) { x.Term.Value = nil }},
		{name: "wrong return", want: "return", mutate: func(f *Function, _, _, _, x *Block) { x.Term.Value = f.Params[1] }},
		{name: "return target", want: "return", mutate: func(_ *Function, _, _, _, x *Block) { x.Term.Targets = []*Block{x} }},
		{name: "throw number", want: "throw", mutate: func(_ *Function, _, _, _, x *Block) { x.Term.Kind = Throw }},
		{name: "unknown terminator", want: "terminator", mutate: func(_ *Function, _, _, _, x *Block) { x.Term.Kind = 255 }},
		{name: "missing terminator", want: "terminator", mutate: func(_ *Function, _, _, _, x *Block) { x.Term = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := loopModule()
			f := m.Functions[0]
			tc.mutate(f, f.Blocks[0], f.Blocks[1], f.Blocks[2], f.Blocks[3])
			requireInvalidGraph(t, m, tc.want)
		})
	}
}

func TestVerify_Integrity(t *testing.T) {
	requireInvalidGraph(t, nil, "nil")
	for _, tc := range []struct {
		mutate     func(m *Module, f *Function)
		name, want string
	}{
		{name: "duplicate function", want: "duplicate", mutate: func(m *Module, f *Function) { m.Functions = append(m.Functions, f) }},
		{name: "duplicate global", want: "duplicate", mutate: func(m *Module, _ *Function) {
			g := &Global{Type: Int}
			m.Globals = []*Global{g, g}
		}},
		{name: "duplicate parameter", want: "duplicate", mutate: func(_ *Module, f *Function) { f.Params = append(f.Params, f.Params[0]) }},
		{name: "builtin with body", want: "builtin", mutate: func(_ *Module, f *Function) { f.Builtin = true }},
		{name: "empty body", want: "entry", mutate: func(_ *Module, f *Function) { f.Blocks = nil }},
		{name: "nil block", want: "nil", mutate: func(_ *Module, f *Function) { f.Blocks = append(f.Blocks, nil) }},
		{name: "duplicate block", want: "duplicate", mutate: func(_ *Module, f *Function) { f.Blocks = append(f.Blocks, f.Blocks[0]) }},
		{name: "dead predecessor", want: "unreachable", mutate: func(_ *Module, f *Function) {
			dead := &Block{Term: &Term{Kind: Jump, Targets: []*Block{f.Blocks[1]}}}
			f.Blocks = append(f.Blocks, dead)
		}},
		{name: "foreign definition", want: "undefined", mutate: func(m *Module, f *Function) {
			other := loopModule().Functions[0]
			m.Functions = append(m.Functions, other)
			f.Blocks[3].Term.Value = other.Params[0]
		}},
		{name: "shared parameter", want: "duplicate", mutate: func(m *Module, f *Function) {
			other := &Function{Builtin: true, Return: Void, Params: f.Params}
			m.Functions = append(m.Functions, other)
		}},
		{name: "foreign global", want: "global", mutate: func(m *Module, f *Function) {
			m.Types = []TypeDef{{Kind: AddressType, Elem: Int}}
			f.Blocks[0].Instrs = []*Instr{{Op: OpGlobal, Result: &Value{Type: FirstUser}, Global: &Global{Type: Int}}}
		}},
		{name: "foreign function", want: "callee", mutate: func(_ *Module, f *Function) {
			f.Blocks[0].Instrs = []*Instr{{Op: OpCall, Callee: &Function{Builtin: true, Return: Void}}}
		}},
		{name: "shared effect", want: "duplicate", mutate: func(m *Module, f *Function) {
			log := &Function{Builtin: true, Return: Void}
			m.Functions = append(m.Functions, log)
			call := &Instr{Op: OpCall, Callee: log}
			f.Blocks[0].Instrs = []*Instr{call, call}
		}},
		{name: "shared terminator", want: "duplicate", mutate: func(_ *Module, f *Function) { f.Blocks[1].Term = f.Blocks[0].Term }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := loopModule()
			tc.mutate(m, m.Functions[0])
			requireInvalidGraph(t, m, tc.want)
		})
	}
}

func protectedModule() *Module {
	value, saved := &Value{Type: Int}, &Value{Type: Int}
	entry, body, handler, join := &Block{}, &Block{}, &Block{}, &Block{}
	entry.Term = &Term{Kind: Jump, Targets: []*Block{body}}
	body.Region = &Region{Kind: Catch, Handler: handler}
	body.Instrs = []*Instr{{Op: OpNeg, Result: value, Args: []*Value{saved}}}
	body.Term = &Term{Kind: Jump, Targets: []*Block{join}}
	handler.Instrs = []*Instr{{Op: OpException, Result: &Value{Type: Exception}}}
	handler.Term = &Term{Kind: Jump, Targets: []*Block{join}}
	join.Phis = []*Phi{{Result: &Value{Type: Int}, Inputs: []Input{
		{From: body, Value: value}, {From: handler, Value: saved},
	}}}
	join.Term = &Term{Kind: Return, Value: join.Phis[0].Result}
	return &Module{Functions: []*Function{{
		Name: "protected", Params: []*Value{saved}, Return: Int,
		Blocks: []*Block{entry, body, handler, join}, Regions: []*Region{body.Region},
	}}}
}

func TestVerify_Regions(t *testing.T) {
	if err := Verify(protectedModule()); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		mutate     func(f *Function, body, handler, join *Block)
		name, want string
	}{
		{name: "nil region", want: "nil", mutate: func(f *Function, _, _, _ *Block) { f.Regions[0] = nil }},
		{name: "duplicate region", want: "duplicate", mutate: func(f *Function, b, _, _ *Block) { f.Regions = append(f.Regions, b.Region) }},
		{name: "unknown kind", want: "kind", mutate: func(_ *Function, b, _, _ *Block) { b.Region.Kind = 0 }},
		{name: "foreign region", want: "region", mutate: func(f *Function, _, _, _ *Block) { f.Regions = nil }},
		{name: "foreign parent", want: "parent", mutate: func(_ *Function, b, _, _ *Block) { b.Region.Parent = &Region{} }},
		{name: "cycle", want: "cycle", mutate: func(_ *Function, b, h, _ *Block) {
			b.Region.Parent = b.Region
			h.Region = b.Region
		}},
		{name: "inactive", want: "unreachable", mutate: func(_ *Function, b, _, _ *Block) { b.Region = nil }},
		{name: "nil handler", want: "handler", mutate: func(_ *Function, b, _, _ *Block) { b.Region.Handler = nil }},
		{name: "foreign handler", want: "handler", mutate: func(_ *Function, b, _, _ *Block) { b.Region.Handler = &Block{} }},
		{name: "entry handler", want: "handler", mutate: func(f *Function, b, _, _ *Block) { b.Region.Handler = f.Blocks[0] }},
		{name: "shared handler", want: "handler", mutate: func(f *Function, _, h, _ *Block) {
			f.Regions = append(f.Regions, &Region{Kind: Catch, Handler: h})
		}},
		{name: "handler region", want: "parent", mutate: func(_ *Function, b, h, _ *Block) { h.Region = b.Region }},
		{name: "normal jump", want: "handler", mutate: func(_ *Function, b, h, _ *Block) { b.Term.Targets[0] = h }},
		{name: "handler phi", want: "handler", mutate: func(_ *Function, _, h, _ *Block) { h.Phis = []*Phi{{}} }},
		{name: "missing exception", want: "exception", mutate: func(_ *Function, _, h, _ *Block) { h.Instrs = nil }},
		{name: "nil first instruction", want: "nil", mutate: func(_ *Function, _, h, _ *Block) { h.Instrs[0] = nil }},
		{name: "extra exception", want: "exception", mutate: func(_ *Function, _, h, _ *Block) {
			h.Instrs = append(h.Instrs, &Instr{Op: OpException, Result: &Value{Type: Exception}})
		}},
		{name: "exception outside handler", want: "exception", mutate: func(_ *Function, b, _, _ *Block) {
			b.Instrs = append(b.Instrs, &Instr{Op: OpException, Result: &Value{Type: Exception}})
		}},
		{name: "unwind through phi", want: "dominate", mutate: func(_ *Function, b, _, j *Block) { j.Phis[0].Inputs[1].Value = b.Instrs[0].Result }},
		{name: "unwind through join", want: "dominate", mutate: func(_ *Function, b, _, j *Block) { j.Term.Value = b.Instrs[0].Result }},
		{name: "unwind to handler", want: "dominate", mutate: func(_ *Function, b, h, _ *Block) {
			h.Instrs = append(h.Instrs, &Instr{Op: OpNeg, Result: &Value{Type: Int}, Args: []*Value{b.Instrs[0].Result}})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := protectedModule()
			f := m.Functions[0]
			tc.mutate(f, f.Blocks[1], f.Blocks[2], f.Blocks[3])
			requireInvalidGraph(t, m, tc.want)
		})
	}
}

func TestVerify_NestedHandlers(t *testing.T) {
	m := protectedModule()
	f := m.Functions[0]
	inner := &Region{Kind: Finally, Parent: f.Regions[0]}
	exc := &Value{Type: Exception}
	inner.Handler = &Block{
		Region: inner.Parent,
		Instrs: []*Instr{{Op: OpException, Result: exc}},
		Term:   &Term{Kind: Throw, Value: exc},
	}
	f.Blocks[1].Region = inner
	f.Blocks = append(f.Blocks, inner.Handler)
	f.Regions = []*Region{inner, inner.Parent}
	if err := Verify(m); err != nil {
		t.Fatal(err)
	}
	// The outer handler may run before even the inner OpException.
	outer := inner.Parent.Handler
	outer.Term = &Term{Kind: Throw, Value: exc}
	f.Blocks[3].Phis[0].Inputs = f.Blocks[3].Phis[0].Inputs[:1]
	requireInvalidGraph(t, m, "dominate")
}
