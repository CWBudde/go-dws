package bytecode

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/cwbudde/go-dws/internal/backend"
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
	fn    *routine
	slots []runtime.Value
}
type machine struct {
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
	m := machine{services: newServices(opts)}
	entry := &p.routines[1]
	f := frame{fn: entry, slots: make([]runtime.Value, len(entry.slots))}
	for _, in := range f.fn.blocks[0].code {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		switch in.op {
		case ir.OpConst:
			f.slots[in.dst] = in.constant
		case ir.OpCall:
			args := make([]runtime.Value, len(in.args))
			for i, s := range in.args {
				args[i] = f.slots[s]
			}
			result := p.routines[in.callee].builtin(&m, args)
			if m.failure != nil {
				result = m.failure
			}
			if failure, ok := result.(*runtime.ErrorValue); ok {
				return &backend.Failure{Message: failure.Message, Line: in.line, Column: in.column}, m.writerErr
			}
			if in.dst != 0 {
				f.slots[in.dst] = result
			}
		}
	}
	return nil, nil
}
