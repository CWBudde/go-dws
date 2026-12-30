package bytecode

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/compiled/rt"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/platform"
)

// Options supplies host facilities for a single execution. A nil output
// discards writes. A platform can opt into sharing a global variable store.
type Options struct {
	Platform platform.Platform
	Output   io.Writer
}

type frame struct {
	fn      *routine
	slots   []runtime.Value
	scratch []runtime.Value
}
type machine struct {
	ctx   context.Context
	prog  *Program
	store *rt.Runtime
	err   error
	services
}

// Run executes in a private working directory for the backend harness.
// Context cancellation and host failures invalidate the measurement.
func (p *Program) Run(ctx context.Context, dir string) (backend.Result, error) {
	var output strings.Builder
	opts := Options{Output: &output}
	if p.files {
		host, err := newDirectoryHost(dir)
		if err != nil {
			return backend.Result{}, err
		}
		opts.Platform = host
		failure, err := p.Execute(ctx, opts)
		return backend.Result{Output: output.String(), Failure: failure}, errors.Join(err, host.root.Close())
	}
	failure, err := p.Execute(ctx, opts)
	return backend.Result{Output: output.String(), Failure: failure}, err
}

// Execute starts a fresh execution of p. A script failure retains its source
// position. An underlying I/O error is returned separately for errors.Is.
func (p *Program) Execute(ctx context.Context, opts Options) (*backend.Failure, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m := machine{services: newServices(opts), ctx: ctx, prog: p}
	store, err := rt.NewWithDispatcher(p.layout, nil)
	if err != nil {
		return nil, err
	}
	m.store = store
	m.run(1, nil)
	if m.err != nil {
		return nil, m.err
	}
	if e := store.Take(); e != nil {
		return &backend.Failure{Message: e.DiagnosticMessage(), Line: e.Position.Line, Column: e.Position.Column}, m.writerErr
	}
	return nil, m.writerErr
}

func (m *machine) run(id uint32, args []runtime.Value) runtime.Value {
	fn := &m.prog.routines[id]
	f := frame{fn: fn, slots: make([]runtime.Value, len(fn.slots)), scratch: make([]runtime.Value, fn.scratch)}
	copy(f.slots[1:], args)
	var pc uint32
	for {
		if err := m.ctx.Err(); err != nil {
			m.err = err
			return nil
		}
		b := &f.fn.blocks[pc]
		m.step(&f, b, m.prog.layout.Functions[id].Name)
		if m.err != nil || m.store.Failed() {
			return nil
		}
		switch b.kind {
		case ir.Return:
			return f.slots[b.result]
		case ir.Jump:
			pc = f.transfer(&b.edges[0])
		case ir.Branch:
			test, ok := f.slots[b.result].(*runtime.BooleanValue)
			if !ok {
				m.err = errors.New("bytecode: invalid branch condition")
				return nil
			}
			n := 0
			if !test.Value {
				n = 1
			}
			pc = f.transfer(&b.edges[n])
		default:
			m.err = fmt.Errorf("bytecode: invalid terminator %d", b.kind)
			return nil
		}
	}
}

func (f *frame) transfer(e *edge) uint32 {
	for i, c := range e.moves {
		f.scratch[i] = f.slots[c.src]
	}
	for i, c := range e.moves {
		f.slots[c.dst] = f.scratch[i]
	}
	return e.target
}

func (m *machine) step(f *frame, b *block, routine string) {
	for i := range b.code {
		if i&255 == 255 && m.ctx.Err() != nil {
			m.err = m.ctx.Err()
			return
		}
		in := &b.code[i]
		m.store.At = rt.Position{Routine: routine, Line: in.line, Column: in.column}
		out := m.execute(f, in)
		if m.err != nil || m.store.Failed() {
			return
		}
		if in.dst != 0 {
			f.slots[in.dst] = out
		}
	}
}

func (m *machine) execute(f *frame, in *operation) runtime.Value {
	switch in.op {
	case ir.OpConst:
		return in.constant
	case ir.OpGlobal:
		return wrap(&m.store.Globals[in.index])
	case ir.OpAlloc:
		return wrap(m.store.NewCell(m.store.Types[f.fn.slots[in.dst]].Elem))
	case ir.OpLoad:
		return wrap(m.store.Load(m.address(f.slots[in.args[0]])))
	case ir.OpStore:
		m.store.Store(m.address(f.slots[in.args[0]]), raw(f.slots[in.args[1]]))
		return nil
	case ir.OpCall:
		args := make([]runtime.Value, len(in.args))
		for i, s := range in.args {
			args[i] = f.slots[s]
		}
		return m.builtin(in.callee, args)
	case ir.OpLen:
		return literal(int64(utf8.RuneCountInString(f.slots[in.args[0]].String())))
	case ir.OpConvert:
		a := in.args[0]
		return wrap(m.store.Convert(uint32(f.fn.slots[a]), uint32(f.fn.slots[in.dst]), raw(f.slots[a])))
	default:
		return m.scalar(f, in)
	}
}

func (m *machine) builtin(id uint32, args []runtime.Value) runtime.Value {
	result := m.prog.routines[id].builtin(m, args)
	if m.failure != nil {
		result = m.failure
		m.failure = nil
	}
	if failure, ok := result.(*runtime.ErrorValue); ok {
		m.store.Fail(failure.Message)
		return nil
	}
	return result
}
