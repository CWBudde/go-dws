package bytecode

import (
	"context"
	"errors"
	"fmt"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Program is an immutable register program. Slot and routine numbers start
// at one. Zero is reserved for absent operands and effect-only instructions.
type Program struct {
	routines []routine
}

type routine struct {
	name   string
	slots  []ir.Type
	blocks []block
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
	return backend.Target{Name: "bytecode", Compile: func(ctx context.Context, m *ir.Module, _ string) (backend.Program, error) {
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
	p := &Program{routines: make([]routine, len(m.Functions)+1)}
	ids := make(map[*ir.Function]uint32, len(m.Functions))
	for i, f := range m.Functions {
		ids[f] = uint32(i + 1)
		p.routines[i+1].name = f.Name
	}
	for i, f := range m.Functions {
		if err := p.routines[i+1].emit(f, ids); err != nil {
			return nil, err
		}
	}
	for _, f := range m.Functions {
		if f.Builtin && !supportsBuiltin(f) {
			return nil, fmt.Errorf("%w: builtin %q with this signature", backend.ErrUnsupported, f.Name)
		}
	}
	return p, nil
}

func supportsBuiltin(f *ir.Function) bool {
	if !f.Builtin || f.Return != ir.Void || !ident.Contains([]string{"print", "println"}, f.Name) {
		return false
	}
	for _, param := range f.Params {
		if param.Type < ir.Bool || param.Type > ir.String {
			return false
		}
	}
	return true
}

func (f *routine) emit(src *ir.Function, ids map[*ir.Function]uint32) error {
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
			op := operation{op: in.Op, line: in.Pos.Line, column: in.Pos.Column, dst: slots[in.Result], callee: ids[in.Callee]}
			for _, arg := range in.Args {
				op.args = append(op.args, slots[arg])
			}
			switch in.Op {
			case ir.OpConst:
				op.constant = literal(in.Literal)
			case ir.OpCall:
				if !supportsBuiltin(in.Callee) {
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
