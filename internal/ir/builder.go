package ir

import (
	"errors"
	"slices"

	"github.com/cwbudde/go-dws/pkg/token"
)

// AddType appends a type definition and returns its module-local ID.
func (m *Module) AddType(def TypeDef) Type {
	t := FirstUser + Type(len(m.Types))
	def.Fields = slices.Clone(def.Fields)
	def.Members = slices.Clone(def.Members)
	def.Params = slices.Clone(def.Params)
	m.Types = append(m.Types, def)
	return t
}

// AddGlobal declares storage of type t.
func (m *Module) AddGlobal(name string, t Type) *Global {
	g := &Global{Name: name, Type: t}
	m.Globals = append(m.Globals, g)
	return g
}

// AddFunction declares a function returning ret. Set Builtin for an intrinsic
// or append blocks for an ordinary function after declaring its parameters.
func (m *Module) AddFunction(name string, ret Type) *Function {
	f := &Function{Name: name, Return: ret}
	m.Functions = append(m.Functions, f)
	return f
}

// AddParam appends a parameter to the signature and returns its SSA definition.
func (f *Function) AddParam(name string, t Type) *Value {
	v := &Value{Name: name, Type: t}
	f.Params = append(f.Params, v)
	return v
}

// AddBlock appends a block to f. The first block becomes the entry.
func (f *Function) AddBlock(name string) *Block {
	block := &Block{Name: name}
	f.Blocks = append(f.Blocks, block)
	return block
}

// AddRegion declares a protected scope. Set Block.Region on protected blocks
// to this region and on the handler to parent.
func (f *Function) AddRegion(kind RegionKind, handler *Block, parent *Region) *Region {
	r := &Region{Kind: kind, Handler: handler, Parent: parent}
	f.Regions = append(f.Regions, r)
	return r
}

// Builder appends to one block until its terminator. Check Err after building
// each block. On an insertion error further operations do nothing and return
// nil where applicable. Verify checks types and graph invariants on completion.
type Builder struct {
	err   error
	block *Block
}

// NewBuilder returns a builder for block. The caller may interleave
// builders for different blocks while constructing a loop.
func NewBuilder(block *Block) *Builder {
	return &Builder{block: block}
}

// Err returns the first insertion error, if any.
func (b *Builder) Err() error { return b.err }

func (b *Builder) writable() bool {
	switch {
	case b.err != nil:
		return false
	case b.block == nil:
		b.err = errors.New("ir: missing insertion block")
	case b.block.Term != nil:
		b.err = errors.New("ir: block already terminated")
	default:
		return true
	}
	return false
}

// Phi appends a phi before any ordinary instructions in the block.
func (b *Builder) Phi(t Type, inputs ...Input) *Phi {
	if !b.writable() {
		return nil
	}
	if len(b.block.Instrs) != 0 {
		b.err = errors.New("ir: phi after instruction")
		return nil
	}
	p := &Phi{Result: &Value{Type: t}, Inputs: slices.Clone(inputs)}
	b.block.Phis = append(b.block.Phis, p)
	return p
}

// AddInput appends an incoming value, including for a back edge discovered
// after the phi's block was terminated.
func (p *Phi) AddInput(from *Block, v *Value) {
	p.Inputs = append(p.Inputs, Input{From: from, Value: v})
}

func (b *Builder) appendInstr(in *Instr) *Value {
	if !b.writable() {
		return nil
	}
	in.Args = slices.Clone(in.Args)
	b.block.Instrs = append(b.block.Instrs, in)
	return in.Result
}

// Const defines a typed literal. Integer and floating literals use int64 and
// float64 respectively. Use nil for a typed null reference.
func (b *Builder) Const(t Type, literal any) *Value {
	return b.appendInstr(&Instr{Op: OpConst, Result: &Value{Type: t}, Literal: literal})
}

// Emit defines a result of type t for an operation with only SSA operands.
func (b *Builder) Emit(op Op, t Type, args ...*Value) *Value {
	return b.EmitAt(token.Position{}, op, t, args...)
}

// EmitAt records the operator location for runtime diagnostics.
func (b *Builder) EmitAt(pos token.Position, op Op, t Type, args ...*Value) *Value {
	return b.appendInstr(&Instr{Op: op, Pos: pos, Result: &Value{Type: t}, Args: args})
}

// Effect emits a resultless operation such as store, retain or release.
func (b *Builder) Effect(op Op, args ...*Value) {
	b.appendInstr(&Instr{Op: op, Args: args})
}

// Global takes the address of g, with address type addr.
func (b *Builder) Global(g *Global, addr Type) *Value {
	return b.appendInstr(&Instr{Op: OpGlobal, Result: &Value{Type: addr}, Global: g})
}

// Field takes the address of a field by layout index, with address type addr.
func (b *Builder) Field(receiver *Value, index int, addr Type) *Value {
	return b.FieldAt(token.Position{}, receiver, index, addr)
}

// FieldAt records the source location for field-access diagnostics.
func (b *Builder) FieldAt(pos token.Position, receiver *Value, index int, addr Type) *Value {
	return b.appendInstr(&Instr{
		Op: OpField, Pos: pos, Result: &Value{Type: addr}, Args: []*Value{receiver}, Index: index,
	})
}

// Call emits a resolved direct call. Void callees produce no result.
func (b *Builder) Call(callee *Function, args ...*Value) *Value {
	return b.CallAt(token.Position{}, callee, args...)
}

// CallAt records the source call site for runtime diagnostics.
func (b *Builder) CallAt(pos token.Position, callee *Function, args ...*Value) *Value {
	return b.call(pos, OpCall, callee, 0, args)
}

// ClosureAt binds captures to the leading parameters of fn. The function
// type typ describes only the remaining parameters and the return type.
func (b *Builder) ClosureAt(pos token.Position, typ Type, fn *Function, captures ...*Value) *Value {
	if fn == nil {
		if b.writable() {
			b.err = errors.New("ir: missing closure target")
		}
		return nil
	}
	return b.appendInstr(&Instr{Op: OpClosure, Pos: pos, Result: &Value{Type: typ}, Callee: fn, Args: captures})
}

// InvokeAt calls a function value with explicit arguments. Pass the signature's
// return type as ret. Void procedures produce no result.
func (b *Builder) InvokeAt(pos token.Position, ret Type, fn *Value, args ...*Value) *Value {
	if fn == nil {
		if b.writable() {
			b.err = errors.New("ir: missing function value")
		}
		return nil
	}
	in := &Instr{Op: OpInvoke, Pos: pos, Args: append([]*Value{fn}, args...)}
	if ret != Void {
		in.Result = &Value{Type: ret}
	}
	return b.appendInstr(in)
}

// Dispatch emits an OpVirtualCall or OpInterfaceCall using a resolved
// signature and slot. The receiver is the first argument.
func (b *Builder) Dispatch(op Op, signature *Function, slot int, args ...*Value) *Value {
	return b.DispatchAt(token.Position{}, op, signature, slot, args...)
}

// DispatchAt records the source location of a virtual or interface call.
func (b *Builder) DispatchAt(pos token.Position, op Op, signature *Function, slot int, args ...*Value) *Value {
	if op != OpVirtualCall && op != OpInterfaceCall {
		if b.writable() {
			b.err = errors.New("ir: expected virtual or interface call")
		}
		return nil
	}
	return b.call(pos, op, signature, slot, args)
}

func (b *Builder) call(pos token.Position, op Op, callee *Function, slot int, args []*Value) *Value {
	if callee == nil {
		if b.writable() {
			b.err = errors.New("ir: missing callee")
		}
		return nil
	}
	in := &Instr{Op: op, Pos: pos, Callee: callee, Index: slot, Args: args}
	if callee.Return != Void {
		in.Result = &Value{Type: callee.Return}
	}
	return b.appendInstr(in)
}

func (b *Builder) terminate(term *Term) {
	if b.writable() {
		b.block.Term = term
	}
}

// Jump ends the block with an unconditional transfer.
func (b *Builder) Jump(to *Block) {
	b.terminate(&Term{Kind: Jump, Targets: []*Block{to}})
}

// Branch transfers to yes if cond is true, otherwise to no.
func (b *Builder) Branch(cond *Value, yes, no *Block) {
	b.terminate(&Term{Kind: Branch, Value: cond, Targets: []*Block{yes, no}})
}

// Return finishes the function with result v, or nil for Void.
func (b *Builder) Return(v *Value) {
	b.terminate(&Term{Kind: Return, Value: v})
}

// Throw raises or rethrows an exception.
func (b *Builder) Throw(v *Value) {
	b.ThrowAt(token.Position{}, v)
}

// ThrowAt preserves the reporting position of an explicit raise. An exception's
// construction site is independent and remains visible on its stack trace.
func (b *Builder) ThrowAt(pos token.Position, v *Value) {
	b.terminate(&Term{Kind: Throw, Value: v, RaisePos: pos})
}
