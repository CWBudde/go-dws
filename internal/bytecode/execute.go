package bytecode

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/compiled/rt"
	"github.com/cwbudde/go-dws/internal/hostplatform"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/platform"
)

// Options supplies host facilities for a single execution. A nil output
// discards writes. A platform can opt into sharing a global variable store.
type Options struct {
	Access            *hostplatform.Access
	Platform          platform.Platform
	Output            io.Writer
	MaxRecursionDepth int
}

type frame struct {
	fn      *routine
	slots   []runtime.Value
	scratch []runtime.Value
}

type machine struct {
	ctx          context.Context
	prog         *Program
	store        *rt.Runtime
	writeFailure *backend.Failure
	unitFailure  *unitFailure
	err          error
	services
	frames           []callSite
	limit, liveSlots int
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
	m.limit = opts.MaxRecursionDepth
	if m.limit <= 0 {
		m.limit = 1024
	}
	store, err := rt.NewWithDispatcher(p.layout, m.callback)
	if err != nil {
		return nil, err
	}
	m.store = store
	store.CodePointFields = true
	store.SetStackTrace(m.stackTrace)
	m.run(1, nil)
	if m.writeFailure != nil {
		return m.writeFailure, errors.Join(m.writerErr, m.err)
	}
	if m.err != nil {
		return nil, m.err
	}
	if e := store.Take(); e != nil {
		failure := scriptFailure(e)
		if u := m.unitFailure; u != nil && u.cause == e {
			u.annotate(failure)
		}
		return failure, nil
	}
	return nil, nil
}

func scriptFailure(e *rt.Exception) *backend.Failure {
	return &backend.Failure{Message: e.UnhandledMessage(), Line: e.Position.Line, Column: e.Position.Column, Callers: e.Callers()}
}

func (m *machine) stackTrace(p rt.Position) string {
	return rt.FormatTrace(p, len(m.frames), func(i int) rt.Position { return m.frames[i].saved })
}

func (m *machine) run(id uint32, args []runtime.Value) runtime.Value {
	fn := &m.prog.routines[id]
	if m.recursionExceeded() {
		m.store.Raise(&rt.Exception{Class: "EScriptStackOverflow", Message: fmt.Sprintf("Maximal recursion exceeded (%d)", m.limit), Position: m.store.At})
		return nil
	}
	size := len(fn.slots) + fn.scratch
	if size > rt.MaxElements || m.liveSlots > 4*rt.MaxElements-size || len(m.frames) >= 1<<15 {
		m.err = errors.New("bytecode call stack exceeds resource limit")
		return nil
	}
	m.frames = append(m.frames, callSite{saved: m.store.At, fn: id})
	m.liveSlots += size
	f := frame{fn: fn, slots: make([]runtime.Value, len(fn.slots)), scratch: make([]runtime.Value, fn.scratch)}
	copy(f.slots[1:], args)
	value := m.loop(&f, m.prog.layout.Functions[id].Name)
	if fn.phase != 0 && m.store.Failed() && m.unitFailure == nil {
		// A later finalizer may fail during unwinding. Only attach context
		// if this very exception survives the remaining cleanup.
		m.unitFailure = &unitFailure{cause: m.store.Pending(), section: fn}
	}
	last := len(m.frames) - 1
	m.store.At = m.frames[last].saved
	m.frames = m.frames[:last]
	m.liveSlots -= size
	return value
}

func (m *machine) loop(f *frame, name string) runtime.Value {
	var pc uint32
	for {
		if err := m.ctx.Err(); err != nil {
			m.err = err
			return nil
		}
		b := &f.fn.blocks[pc]
		m.step(f, b, name)
		if m.err != nil {
			return nil
		}
		if !m.store.Failed() && b.kind == ir.Throw {
			e, ok := raw(f.slots[b.result]).(*rt.Exception)
			if !ok {
				e = nil
			}
			m.store.RaiseAt(e, rt.Position{Routine: name, Line: b.raiseLine, Column: b.raiseColumn, RecordMethod: f.fn.record})
		}
		if m.store.Failed() {
			if b.region == 0 {
				return nil
			}
			// The verifier requires OpException first in every handler.
			pc = f.fn.regions[b.region].handler
			continue
		}
		if b.kind == ir.Return {
			return f.slots[b.result]
		}
		edge := 0
		if b.kind == ir.Branch {
			test, ok := f.slots[b.result].(*runtime.BooleanValue)
			if !ok {
				m.err = errors.New("bytecode: invalid branch condition")
				return nil
			}
			if !test.Value {
				edge = 1
			}
		}
		pc = f.transfer(&b.edges[edge])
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
		m.store.At = rt.Position{Routine: routine, Line: in.line, Column: in.column, RecordMethod: f.fn.record}
		out := m.execute(f, in)
		if m.err != nil || m.store.Failed() {
			return
		}
		if in.dst != 0 {
			f.slots[in.dst] = typed(f.fn.slots[in.dst], out)
		}
	}
}

func (m *machine) execute(f *frame, in *operation) runtime.Value {
	switch in.op {
	case ir.OpConst:
		return in.constant
	case ir.OpCall, ir.OpClosure, ir.OpInvoke, ir.OpVirtualCall, ir.OpInterfaceCall:
		return m.call(f, in)
	case ir.OpNew, ir.OpClassRef:
		return m.construct(f, in)
	case ir.OpException:
		return wrap(m.store.Take())
	case ir.OpConvert:
		a := in.args[0]
		return wrap(m.store.Convert(uint32(f.fn.slots[a]), uint32(f.fn.slots[in.dst]), raw(f.slots[a])))
	default:
		if in.op >= ir.OpAdd && in.op <= ir.OpGe {
			return m.scalar(f, in)
		}
		return m.storage(f, in)
	}
}

func (m *machine) builtin(id uint32, args []runtime.Value) runtime.Value {
	decl := &m.prog.layout.Functions[id]
	if decl.Name == "print" || decl.Name == "println" {
		// Keep the declared receiver view and private runtime markers
		// (typed nil, JSON, comparisons) until the last formatting step.
		for i, t := range decl.Params {
			switch m.store.TypeKind(t) {
			case rt.Variant, rt.Class, rt.Interface:
				args[i] = literal(m.store.PrintArgument(t, raw(args[i])))
			}
		}
	}
	result := m.prog.routines[id].builtin(m, args)
	if m.failure != nil {
		result = m.failure
		m.failure = nil
	}
	if failure, ok := result.(*runtime.ErrorValue); ok {
		e := m.store.Fail(failure.Message)
		// Script handlers and cleanup can raise a different exception. The
		// host still needs the diagnostic for its original writer failure.
		if m.writerErr != nil && m.writeFailure == nil {
			m.writeFailure = scriptFailure(e)
		}
		return nil
	}
	return result
}
