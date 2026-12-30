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
}

type block struct {
	code []operation
}

type operation struct {
	constant     runtime.Value
	args         []uint32
	line, column int
	dst, callee  uint32
	op           ir.Op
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
	for _, b := range src.Blocks {
		var dst block
		for _, in := range b.Instrs {
			op := operation{op: in.Op, line: in.Pos.Line, column: in.Pos.Column, dst: slots[in.Result], callee: tables.IDs[in.Callee]}
			for _, arg := range in.Args {
				op.args = append(op.args, slots[arg])
			}
			switch in.Op {
			case ir.OpConst:
				op.constant = literal(in.Literal)
			case ir.OpCall:
				if p.routines[op.callee].builtin == nil {
					return fmt.Errorf("%w: %s %s: call %q with this signature", backend.ErrUnsupported, f.name, in.Pos, in.Callee.Name)
				}
			default:
				return fmt.Errorf("%w: %s %s: %s", backend.ErrUnsupported, f.name, in.Pos, in.Op)
			}
			dst.code = append(dst.code, op)
		}
		if b.Term.Kind != ir.Return || len(b.Phis) != 0 || b.Region != nil {
			return fmt.Errorf("%w: %s: control flow", backend.ErrUnsupported, f.name)
		}
		f.blocks = append(f.blocks, dst)
	}
	return nil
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
