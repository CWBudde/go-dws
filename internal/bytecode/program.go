package bytecode

import (
	"context"
	"errors"
	"fmt"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/compiled"
	"github.com/cwbudde/go-dws/internal/backend/compiled/rt"
	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/ir"
)

// Program is an immutable register program. Slot and routine numbers start
// at one. Zero is reserved for absent operands and effect-only instructions.
type Program struct {
	routines []routine
	layout   rt.Layout
	files    bool
}

type routine struct {
	builtin builtins.BuiltinFunc
	name    string
	slots   []ir.Type
	blocks  []block
	scratch int
}

type block struct {
	code   []operation
	edges  []edge
	result uint32
	kind   ir.TermKind
}

// Every transfer performs a simultaneous assignment of the destination
// block's phi operands before executing its first instruction.
type edge struct {
	moves  []move
	target uint32
}

type move struct{ dst, src uint32 }

type operation struct {
	constant           runtime.Value
	args               []uint32
	line, column       int
	dst, callee, index uint32
	op                 ir.Op
}

// Target runs verified bytecode in memory with fresh state on each invocation.
func Target() backend.Target {
	return backend.Target{Name: "bytecode", HostFiles: true, Compile: func(ctx context.Context, m *ir.Module, _ string) (backend.Program, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		p, err := Compile(m)
		if err != nil {
			return nil, err
		}
		return p, nil
	}}
}

// Compile emits executable bytecode for a checked SSA module. It validates
// every routine before returning, including ones never reached from entry.
func Compile(m *ir.Module) (*Program, error) {
	if err := ir.Verify(m); err != nil {
		return nil, fmt.Errorf("invalid IR: %w", err)
	}
	if len(m.Functions) == 0 {
		return nil, errors.New("bytecode requires an entry procedure")
	}
	main := m.Functions[0]
	if main.Builtin || main.Abstract || main.Return != ir.Void || len(main.Params) > 0 {
		return nil, errors.New("bytecode requires a parameterless procedure as entry")
	}
	tables, err := compiled.Describe(m)
	if err != nil {
		return nil, err
	}
	p := &Program{layout: tables.Layout, routines: make([]routine, len(m.Functions)+1)}
	p.declare(m)
	for i, f := range m.Functions {
		if err := p.emit(&p.routines[i+1], f, tables); err != nil {
			return nil, err
		}
	}
	for i, f := range m.Functions {
		if f.Builtin && p.routines[i+1].builtin == nil {
			return nil, fmt.Errorf("%w: builtin %q with this signature", backend.ErrUnsupported, f.Name)
		}
	}
	return p, nil
}

func (p *Program) declare(m *ir.Module) {
	for i, f := range m.Functions {
		decl := &p.layout.Functions[i+1]
		p.routines[i+1].name = f.Name
		if f.Builtin {
			p.routines[i+1].builtin = bindRegistry(&p.layout, decl)
			p.files = p.files || decl.Name == "savetexttofile" || decl.Name == "loadtextfromfile"
		}
	}
}

func (p *Program) emit(f *routine, src *ir.Function, tables *compiled.Tables) error {
	slots := make(map[*ir.Value]uint32)
	f.slots = []ir.Type{ir.Void}
	define := func(v *ir.Value) {
		if v != nil {
			slots[v] = uint32(len(f.slots))
			f.slots = append(f.slots, v.Type)
		}
	}
	for _, v := range src.Params {
		define(v)
	}
	for _, b := range src.Blocks {
		for _, phi := range b.Phis {
			define(phi.Result)
		}
		for _, in := range b.Instrs {
			define(in.Result)
		}
	}
	blocks := make(map[*ir.Block]uint32, len(src.Blocks))
	for i, b := range src.Blocks {
		blocks[b] = uint32(i)
	}
	f.blocks = make([]block, len(src.Blocks))
	for i, b := range src.Blocks {
		dst := &f.blocks[i]
		dst.kind, dst.result = b.Term.Kind, slots[b.Term.Value]
		for _, target := range b.Term.Targets {
			dst.edges = append(dst.edges, edge{target: blocks[target]})
		}
		dst.code = make([]operation, len(b.Instrs))
		for n, in := range b.Instrs {
			op, err := p.encode(f, in, tables, slots)
			if err != nil {
				return err
			}
			dst.code[n] = op
		}
		if b.Term.Kind == ir.Throw || b.Region != nil {
			return fmt.Errorf("%w: %s: exception handling", backend.ErrUnsupported, f.name)
		}
	}
	f.linkPhis(src, slots, blocks)
	return nil
}

func (f *routine) linkPhis(src *ir.Function, slots map[*ir.Value]uint32, blocks map[*ir.Block]uint32) {
	for i, b := range src.Blocks {
		f.scratch = max(f.scratch, len(b.Phis))
		for _, phi := range b.Phis {
			for _, input := range phi.Inputs {
				pred := &f.blocks[blocks[input.From]]
				for k := range pred.edges {
					e := &pred.edges[k]
					if e.target == uint32(i) {
						e.moves = append(e.moves, move{dst: slots[phi.Result], src: slots[input.Value]})
					}
				}
			}
		}
	}
}

func (p *Program) encode(f *routine, in *ir.Instr, tables *compiled.Tables, slots map[*ir.Value]uint32) (operation, error) {
	op := operation{op: in.Op, line: in.Pos.Line, column: in.Pos.Column, dst: slots[in.Result], callee: tables.IDs[in.Callee], args: make([]uint32, len(in.Args))}
	for i, arg := range in.Args {
		op.args[i] = slots[arg]
	}
	switch {
	case in.Op == ir.OpConst:
		op.constant = literal(in.Literal)
	case in.Op == ir.OpGlobal:
		op.index = tables.Globals[in.Global]
	case in.Op >= ir.OpAdd && in.Op <= ir.OpStore:
	case in.Op == ir.OpLen && in.Args[0].Type == ir.String:
	case in.Op == ir.OpCall:
		if p.routines[op.callee].builtin == nil {
			return operation{}, fmt.Errorf("%w: %s %s: call %q with this signature", backend.ErrUnsupported, f.name, in.Pos, in.Callee.Name)
		}
	default:
		return operation{}, fmt.Errorf("%w: %s %s: %s", backend.ErrUnsupported, f.name, in.Pos, in.Op)
	}
	return op, nil
}

func literal(x any) runtime.Value {
	switch v := x.(type) {
	case int64:
		return &runtime.IntegerValue{Value: v}
	case bool:
		return &runtime.BooleanValue{Value: v}
	case string:
		return &runtime.StringValue{Value: v}
	case float64:
		return &runtime.FloatValue{Value: v}
	default:
		return &runtime.NilValue{}
	}
}
