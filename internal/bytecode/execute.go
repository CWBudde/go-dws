package bytecode

import (
	"context"
	"strings"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ident"
)

type frame struct {
	fn    *routine
	slots []runtime.Value
}
type machine struct {
	output strings.Builder
}

func (m *machine) Write(s string) runtime.Value { m.output.WriteString(s); return nil }
func (m *machine) WriteLine(s string) runtime.Value {
	m.output.WriteString(s)
	m.output.WriteByte('\n')
	return nil
}

// Run executes the program in a fresh frame, retaining any output written
// before a script error. Context cancellation is a host failure.
func (p *Program) Run(ctx context.Context, _ string) (backend.Result, error) {
	var m machine
	entry := &p.routines[1]
	f := frame{fn: entry, slots: make([]runtime.Value, len(entry.slots))}
	for _, in := range f.fn.blocks[0].code {
		if err := ctx.Err(); err != nil {
			return backend.Result{}, err
		}
		switch in.op {
		case ir.OpConst:
			f.slots[in.dst] = in.constant
		case ir.OpCall:
			args := make([]runtime.Value, len(in.args))
			for i, s := range in.args {
				args[i] = f.slots[s]
			}
			result := builtins.PrintValues(&m, args, ident.Equal(p.routines[in.callee].name, "println"))
			if failure, ok := result.(*runtime.ErrorValue); ok {
				return backend.Result{Output: m.output.String(), Failure: &backend.Failure{Message: failure.Message, Line: in.line, Column: in.column}}, nil
			}
		}
	}
	return backend.Result{Output: m.output.String()}, nil
}
