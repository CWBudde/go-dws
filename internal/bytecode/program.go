package bytecode

import (
	"context"
	"errors"
	"fmt"
	"math"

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
	builtin   builtins.BuiltinFunc
	intrinsic rt.Builtin
	name      string
	unit      string
	slots     []ir.Type
	blocks    []block
	regions   []region
	scratch   int
	phase     backend.UnitPhase
	record    bool
}

type region struct {
	handler, parent uint32
	kind            ir.RegionKind
}

type block struct {
	code                   []operation
	edges                  []edge
	raiseLine, raiseColumn int
	result, region         uint32
	firstPhi, phiCount     uint32
	kind                   ir.TermKind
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
	return target("bytecode", false)
}

// ReloadTarget serializes each compiled program and executes only the
// independently linked artifact. It uses the same host policy as Target.
func ReloadTarget() backend.Target {
	return target("bytecode-reload", true)
}

func target(name string, reload bool) backend.Target {
	return backend.Target{Name: name, HostFiles: true, Compile: func(ctx context.Context, m *ir.Module, _ string) (backend.Program, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		p, err := Compile(m)
		if err != nil {
			return nil, err
		}
		if reload {
			data, err := p.MarshalBinary()
			if err != nil {
				return nil, err
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			p, err = Load(data)
			if err != nil {
				return nil, err
			}
		}
		if err := ctx.Err(); err != nil {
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
	if err := checkLimits(m); err != nil {
		return nil, fmt.Errorf("invalid bytecode: %w", err)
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
		if f.Builtin && !p.routines[i+1].bound() {
			return nil, fmt.Errorf("%w: builtin %q with this signature", backend.ErrUnsupported, f.Name)
		}
	}
	return p, nil
}

func (f *routine) bound() bool { return f.builtin != nil || f.intrinsic != nil }

func (p *Program) declare(m *ir.Module) {
	for i, f := range m.Functions {
		decl := &p.layout.Functions[i+1]
		p.routines[i+1].name = f.Name
		p.routines[i+1].unit = f.Unit
		p.routines[i+1].record = f.RecordMethod
		p.routines[i+1].phase = unitPhase(f)
		if p.routines[i+1].phase != 0 {
			// A top-level unit section has no script routine frame.
			decl.Name = ""
		} else if f.Unit != "" && !f.Builtin {
			decl.Name = f.Unit + "." + f.Name
		}
		if f.Builtin {
			fn := &p.routines[i+1]
			fn.builtin = bindRegistry(&p.layout, decl)
			if fn.builtin == nil {
				fn.intrinsic = bindIntrinsic(&p.layout, decl)
			}
			p.files = p.files || decl.Name == "savetexttofile" || decl.Name == "loadtextfromfile"
		}
	}
}

func (f *routine) assignSlots(src *ir.Function) map[*ir.Value]uint32 {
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
	return slots
}

func (p *Program) emit(f *routine, src *ir.Function, tables *compiled.Tables) error {
	slots := f.assignSlots(src)
	blocks := make(map[*ir.Block]uint32, len(src.Blocks))
	for i, b := range src.Blocks {
		blocks[b] = uint32(i)
	}
	regions := make(map[*ir.Region]uint32, len(src.Regions))
	for i, r := range src.Regions {
		regions[r] = uint32(i + 1)
	}
	f.regions = make([]region, len(src.Regions)+1)
	for i, r := range src.Regions {
		f.regions[i+1] = region{kind: r.Kind, parent: regions[r.Parent], handler: blocks[r.Handler]}
	}
	f.blocks = make([]block, len(src.Blocks))
	for i, b := range src.Blocks {
		dst := &f.blocks[i]
		dst.region = regions[b.Region]
		if len(b.Phis) > 0 {
			dst.firstPhi = slots[b.Phis[0].Result]
			dst.phiCount = uint32(len(b.Phis))
		}
		dst.kind, dst.result = b.Term.Kind, slots[b.Term.Value]
		dst.raiseLine, dst.raiseColumn = b.Term.RaisePos.Line, b.Term.RaisePos.Column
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
	case in.Op == ir.OpField || in.Op == ir.OpVirtualCall || in.Op == ir.OpInterfaceCall:
		if uint64(in.Index) > math.MaxUint32 {
			return operation{}, fmt.Errorf("%w: %s %s: %s index %d", backend.ErrUnsupported, f.name, in.Pos, in.Op, in.Index)
		}
		op.index = uint32(in.Index)
	case in.Op == ir.OpCall:
		if in.Callee.Builtin && !p.routines[op.callee].bound() {
			return operation{}, fmt.Errorf("%w: %s %s: call %q with this signature", backend.ErrUnsupported, f.name, in.Pos, in.Callee.Name)
		}
	case in.Op < ir.OpAdd || in.Op > ir.OpClassRef:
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
