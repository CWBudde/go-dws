// Package rt implements shared storage, lifetime management and intrinsics
// for compiled DWScript programs. Each backend supplies script control flow.
package rt

import (
	"fmt"
	"io"
	"os"
)

// Runtime owns one program's globals, current source position and unwind state.
// A generated program calls into a single Runtime on one thread at a time.
// Calls to script methods, including destructors, can reenter that runtime.
type Runtime struct {
	services
	Output   io.Writer
	bindings []Builtin
	Layout
	pending  *Exception
	call     func(ID, []any) any
	snapshot func(Position) string
	Globals  []Cell
	widths   []int64
	At       Position
	// CodePointFields makes LeftStr and Format count Unicode code points.
	// Native programs retain their UTF-16 field widths by default.
	CodePointFields bool
}

// New checks the program metadata before allocating any script storage.
// The callback dispatches to compiled functions by their declaration ID.
func New(layout Layout, call func(ID, []any) any) (*Runtime, error) {
	return newRuntime(layout, call, true)
}

// NewWithDispatcher installs a backend that has already resolved all its
// builtin signatures. Script callbacks use the same dispatcher as direct
// calls, including any calls made by storage operations during unwinding.
func NewWithDispatcher(layout Layout, call func(ID, []any) any) (*Runtime, error) {
	return newRuntime(layout, call, false)
}

func newRuntime(layout Layout, call func(ID, []any) any, native bool) (*Runtime, error) {
	widths, err := layout.validate()
	if err != nil {
		return nil, err
	}
	r := &Runtime{Layout: layout, Output: os.Stdout, call: call, widths: widths, Globals: make([]Cell, len(layout.Globals))}
	r.bindings = make([]Builtin, len(layout.Functions))
	for i := range r.Functions {
		fn := &r.Functions[i]
		if !native || !fn.Builtin {
			continue
		}
		r.bindings[i] = r.Bind(fn)
		if r.bindings[i] == nil {
			return nil, fmt.Errorf("unknown native builtin %q", fn.Name)
		}
	}
	for i, t := range layout.Globals {
		r.Globals[i] = *r.NewCell(t)
		if e := r.Take(); e != nil {
			return nil, fmt.Errorf("initializing global %d: %s", i, e.Message)
		}
	}
	return r, nil
}

// Width counts the storage cell and every inline child. A dynamic array
// occupies one cell regardless of its current length.
func (r *Runtime) Width(t ID) int64 { return r.widths[t] }

// NewCell creates an owning variable, including ownership of default
// dynamic arrays reachable through a record or static array.
func (r *Runtime) NewCell(t ID) *Cell {
	value := r.Initial(t)
	r.Retain(value)
	return &Cell{Value: value}
}

// Initial creates fresh default storage for a verified type.
func (r *Runtime) Initial(t ID) any {
	d := &r.Types[t]
	switch d.Kind {
	case Boolean:
		return false
	case Integer:
		return int64(0)
	case Float:
		return float64(0)
	case String:
		return Text("")
	case Enum:
		if len(d.Members) > 0 {
			return d.Members[0].Ordinal
		}
		return int64(0)
	case ArrayKind:
		return r.NewArray(t, max(0, d.Len))
	case RecordKind:
		return r.NewRecord(t)
	case MapKind:
		return r.NewMap(t)
	case SetKind:
		return EmptySet()
	default:
		return nil
	}
}

// Call transfers control to a compiled function. A destructor can run during
// an unwind. Hide that exception while the callback executes and restore it
// unless the callback raised a replacement.
func (r *Runtime) Call(id ID, args []any) any {
	if !r.routine(id) || r.Functions[id].Abstract || len(args) != len(r.Functions[id].Params) || (r.call == nil && r.bindings[id] == nil) {
		r.Fail("Invalid native callback")
		return nil
	}
	at, saved := r.At, r.Take()
	var value any
	if fn := r.bindings[id]; fn != nil {
		value = fn(r, args)
	} else {
		value = r.call(id, args)
	}
	r.At = at
	if !r.Failed() {
		r.pending = saved
	}
	return value
}

// Position identifies a potentially failing operation in the original source.
type Position struct {
	Routine      string
	Line, Column int
	RecordMethod bool
}

// Exception is a script exception. Native handlers take the same object on a
// rethrow, preserving both its DWScript class and the original source position.
type Exception struct {
	Message, Class     string
	trace              string
	units              Text
	Position           Position
	reRaise            Position
	Type               ID
	explicit           bool
	thrown, userRaised bool
}

// Fail raises a runtime fault at the current source location and returns
// the diagnostic so a host can retain it across script exception handlers.
func (r *Runtime) Fail(message string) *Exception {
	e := &Exception{Message: message, Class: "EScriptError", Position: r.At}
	r.Raise(e)
	return e
}

// Raise initiates an unwind. No Go panic crosses the native call boundary.
func (r *Runtime) Raise(e *Exception) {
	if e == nil {
		e = &Exception{Class: "EScriptError", Message: "Cannot raise nil", Position: r.At}
	}
	if e.trace == "" {
		e.trace = r.trace(e.Position)
	}
	e.thrown = true
	r.pending = e
}

// RaiseAt distinguishes an explicit raise from a bare rethrow. Clone the
// diagnostic so a nested catch cannot modify the outer handler's exception.
func (r *Runtime) RaiseAt(e *Exception, pos Position) {
	if e == nil || pos.Line == 0 {
		r.Raise(e)
		return
	}
	next := *e
	switch {
	case e.thrown:
		next.reRaise = pos
		next.trace = r.trace(pos)
	case e.explicit:
		next.userRaised = true
		next.Position = pos
	}
	r.Raise(&next)
}

// Failed reports whether generated code must branch to an exception edge.
func (r *Runtime) Failed() bool { return r.pending != nil }

// Pending identifies the exception currently unwinding, without consuming it.
func (r *Runtime) Pending() *Exception { return r.pending }

// UserRaised reports whether the script explicitly raised an exception object.
func (e *Exception) UserRaised() bool { return e.userRaised }

// Take transfers the pending exception to the handler and resumes ordinary execution.
func (r *Runtime) Take() *Exception {
	e := r.pending
	r.pending = nil
	return e
}

// References in language storage control observable destructor calls. The Go
// garbage collector separately reclaims memory, including temporary handles.
type managed interface {
	retain(*Runtime)
	release(*Runtime)
}

// Retain adds a language owner, including owners of inline fields.
func (r *Runtime) Retain(v any) {
	if x, ok := v.(managed); ok {
		x.retain(r)
	}
}

// Release drops a language owner. It may invoke compiled code and raise.
func (r *Runtime) Release(v any) {
	if x, ok := v.(managed); ok {
		x.release(r)
	}
}

// StoreRef updates a concrete owning slot. Publish the new owner before
// releasing the old one. A destructor can raise, reassign the same slot or
// invalidate its address by resizing an array, so there is no later write.
func (r *Runtime) StoreRef(a *Cell, value any) {
	r.Retain(value)
	old := a.Value
	a.Value = value
	r.Release(old)
}

// Drop releases every field in order, even when a destructor raises.
func (r *Runtime) Drop(cells []Cell) {
	for i := range cells {
		r.Release(cells[i].Value)
	}
}
