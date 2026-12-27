// Package irexec executes the scalar subset of verified SSA for backend tests.
// It provides no host facilities and is deliberately bounded for fixture runs.
package irexec

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/ir"
)

// Target returns the in-memory IR backend. The module must remain immutable
// for the lifetime of the program. Each run owns its globals and call frames.
func Target() backend.Target {
	return backend.Target{Name: "ir", Compile: compile}
}

type program struct {
	module   *ir.Module
	builtins map[*ir.Function]intrinsic
}

func compile(ctx context.Context, m *ir.Module, _ string) (backend.Program, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := ir.Verify(m); err != nil {
		return nil, fmt.Errorf("invalid IR: %w", err)
	}
	if len(m.Functions) == 0 || m.Functions[0].Builtin || m.Functions[0].Return != ir.Void || len(m.Functions[0].Params) != 0 {
		return nil, errors.New("IR requires a parameterless procedure as entry")
	}
	for _, d := range m.Types {
		if d.Kind != ir.AddressType || d.Elem == ir.Exception {
			return nil, fmt.Errorf("%w: non-scalar type %q", backend.ErrUnsupported, d.Name)
		}
	}
	for _, g := range m.Globals {
		if g.Type == ir.Exception {
			return nil, fmt.Errorf("%w: exception global", backend.ErrUnsupported)
		}
	}
	p := &program{module: m, builtins: make(map[*ir.Function]intrinsic)}
	for _, fn := range m.Functions {
		if err := p.check(fn); err != nil {
			return nil, fmt.Errorf("%w: %w", backend.ErrUnsupported, err)
		}
	}
	return p, nil
}

// Check the whole graph, including untaken branches and uncalled functions.
// Verification already established the operand types and call signatures.
func (p *program) check(fn *ir.Function) error {
	if fn.Builtin {
		b := p.bindBuiltin(fn)
		if b == nil {
			return fmt.Errorf("builtin %q with this signature", fn.Name)
		}
		p.builtins[fn] = b
		return nil
	}
	if fn.Return == ir.Exception || fn.Abstract {
		return errors.New("exceptions")
	}
	for _, param := range fn.Params {
		if param.Type == ir.Exception {
			return errors.New("exception parameter")
		}
	}
	handlers := make(map[*ir.Block]bool)
	for _, r := range fn.Regions {
		if r.Kind != ir.Finally || !scalarCleanup(r.Handler) {
			return errors.New("exceptions")
		}
		handlers[r.Handler] = true
	}
	for _, block := range fn.Blocks {
		if handlers[block] {
			continue
		}
		if block.Term.Kind == ir.Throw {
			return errors.New("throw")
		}
		for _, in := range block.Instrs {
			if !supported(in) {
				return fmt.Errorf("operation %s in %q", in.Op, fn.Name)
			}
		}
	}
	return nil
}

// The preflight rejects every non-scalar layout. Scalar Variants cannot
// hold destructible values, so an unwind that only releases a Variant and
// rethrows the same exception has no observable effect on this executor.
func scalarCleanup(b *ir.Block) bool {
	if len(b.Phis) != 0 || b.Term.Kind != ir.Throw || len(b.Instrs) < 2 || len(b.Instrs) > 3 {
		return false
	}
	first, last := b.Instrs[0], b.Instrs[len(b.Instrs)-1]
	if first.Op != ir.OpException || b.Term.Value != first.Result || last.Op != ir.OpRelease || last.Args[0].Type != ir.Variant {
		return false
	}
	return len(b.Instrs) == 2 || b.Instrs[1].Op == ir.OpLoad && b.Instrs[1].Result == last.Args[0]
}

func (p *program) bindBuiltin(fn *ir.Function) intrinsic {
	if fn.Name == "object.assign" && fn.Return == ir.Void && len(fn.Params) == 2 && fn.Params[1].Type == ir.Variant {
		t := fn.Params[0].Type
		if t >= ir.FirstUser && p.module.Types[t-ir.FirstUser].Elem == ir.Variant {
			return func(_ *machine, _ *ir.Instr, args []value) (value, error) {
				*args[0].addr = args[1]
				return value{}, nil
			}
		}
	}
	return bind(fn)
}

func supported(in *ir.Instr) bool {
	if in.Result != nil && in.Result.Type == ir.Exception {
		return false
	}
	switch in.Op {
	case ir.OpRetain, ir.OpRelease:
		return in.Args[0].Type == ir.Variant
	case ir.OpEq, ir.OpNe:
		return in.Args[0].Type != ir.Variant
	case ir.OpConst, ir.OpAlloc, ir.OpGlobal, ir.OpLoad, ir.OpStore, ir.OpCall, ir.OpConvert, ir.OpLen,
		ir.OpAdd, ir.OpSub, ir.OpMul, ir.OpDiv, ir.OpCheckedDiv, ir.OpIntDiv, ir.OpMod, ir.OpNeg,
		ir.OpAnd, ir.OpOr, ir.OpXor, ir.OpNot, ir.OpShl, ir.OpShr, ir.OpLt, ir.OpLe, ir.OpGt, ir.OpGe:
		return true
	}
	return false
}

const (
	maxDepth       = 512
	maxSteps       = 1_000_000
	maxOutput      = 1 << 20
	maxStringBytes = 16 << 20
)

type machine struct {
	*program
	globals            map[*ir.Global]*value
	out                strings.Builder
	steps, stringBytes int
}

type failure backend.Failure

func (f *failure) Error() string { return f.Message }

func fault(in *ir.Instr, msg string) error {
	return &failure{Message: msg, Line: in.Pos.Line, Column: in.Pos.Column}
}

func (p *program) Run(ctx context.Context, _ string) (backend.Result, error) {
	m := &machine{program: p, globals: make(map[*ir.Global]*value), steps: maxSteps, stringBytes: maxStringBytes}
	for _, g := range p.module.Globals {
		m.globals[g] = &value{typ: g.Type}
	}
	_, err := m.call(ctx, p.module.Functions[0], nil, 0)
	result := backend.Result{Output: m.out.String()}
	var f *failure
	if errors.As(err, &f) {
		result.Failure = (*backend.Failure)(f)
		return result, nil
	}
	return result, err
}

type frame map[*ir.Value]value

func (m *machine) call(ctx context.Context, fn *ir.Function, args []value, depth int) (value, error) {
	if depth >= maxDepth {
		return value{}, fmt.Errorf("%w: IR recursion limit exceeded", backend.ErrUnsupported)
	}
	env := make(frame)
	for i, p := range fn.Params {
		env[p] = args[i]
	}
	var prev *ir.Block
	block := fn.Blocks[0]
	for {
		if err := ctx.Err(); err != nil {
			return value{}, err
		}
		// Charge the terminator even for an otherwise empty infinite loop.
		m.steps -= 1 + len(block.Instrs) + len(block.Phis)
		if m.steps < 0 {
			return value{}, fmt.Errorf("%w: IR step limit exceeded", backend.ErrUnsupported)
		}
		env.merge(block.Phis, prev)
		for _, in := range block.Instrs {
			v, err := m.eval(ctx, in, env, depth)
			if err != nil {
				return value{}, err
			}
			if in.Result != nil {
				env[in.Result] = v
			}
		}
		term := block.Term
		if term.Kind == ir.Return {
			return env[term.Value], nil
		}
		prev, block = block, term.Targets[0]
		if term.Kind == ir.Branch && !env[term.Value].b {
			block = term.Targets[1]
		}
	}
}

// Read every incoming edge before overwriting any loop-carried definitions.
func (env frame) merge(phis []*ir.Phi, prev *ir.Block) {
	incoming := make([]value, len(phis))
	for i, p := range phis {
		for _, input := range p.Inputs {
			if input.From == prev {
				incoming[i] = env[input.Value]
				break
			}
		}
	}
	for i, p := range phis {
		env[p.Result] = incoming[i]
	}
}

func (m *machine) eval(ctx context.Context, in *ir.Instr, env frame, depth int) (value, error) {
	switch in.Op {
	case ir.OpRetain, ir.OpRelease:
		return value{}, nil
	case ir.OpConst:
		return literal(in), nil
	case ir.OpGlobal:
		return value{addr: m.globals[in.Global]}, nil
	case ir.OpAlloc:
		return value{addr: &value{typ: m.module.Types[in.Result.Type-ir.FirstUser].Elem}}, nil
	case ir.OpLoad:
		return *env[in.Args[0]].addr, nil
	case ir.OpStore:
		*env[in.Args[0]].addr = env[in.Args[1]]
		return value{}, nil
	case ir.OpCall:
		m.steps -= len(in.Args)
		if m.steps < 0 {
			return value{}, fmt.Errorf("%w: IR step limit exceeded", backend.ErrUnsupported)
		}
		args := make([]value, len(in.Args))
		for i, arg := range in.Args {
			args[i] = env[arg]
		}
		if in.Callee.Builtin {
			return m.builtins[in.Callee](m, in, args)
		}
		return m.call(ctx, in.Callee, args, depth+1)
	}
	x := env[in.Args[0]]
	var y value
	if len(in.Args) == 2 {
		y = env[in.Args[1]]
	}
	// Bound cumulative work on strings, including repeated scans as well
	// as concatenation. Charge before allocating a possibly larger result.
	m.stringBytes -= len(x.s) + len(y.s)
	if m.stringBytes < 0 {
		return value{}, fmt.Errorf("%w: IR string limit exceeded", backend.ErrUnsupported)
	}
	return scalar(in, x, y)
}
