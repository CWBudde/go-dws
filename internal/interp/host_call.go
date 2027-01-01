package interp

import (
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
)

// HostCall is the lifetime of one synchronous call into Go. Nested calls
// get separate frames. Wrappers borrow a slot so keeping one in Go cannot
// retain a receiver, closure, exception or interpreter after Close.
type HostCall struct {
	caller     *Interpreter
	exceptions map[*callbackError]*runtime.ExceptionValue
	callbacks  []*FunctionPointerValue
	unit       bool
}

// NewHostCall begins a call. A unit binding can propagate script exceptions
// unchanged. Standalone registrations keep the original EHost contract.
func NewHostCall(caller *Interpreter, unit bool) *HostCall {
	return &HostCall{caller: caller, unit: unit}
}

// Close expires the context and all its callbacks, including on panic.
func (c *HostCall) Close() { *c = HostCall{} }

func (c *HostCall) active() error {
	if c == nil || c.caller == nil {
		return errors.New("host call has ended")
	}
	return nil
}

// LookupCallback resolves a checked implementation in the main program.
// Never select a local, a unit-private routine, or an external binding
// through the string lookup path. Only an exact overload is callable.
func (c *HostCall) LookupCallback(name string, target reflect.Type, want *types.FunctionType) (any, error) {
	if err := c.active(); err != nil {
		return nil, err
	}
	i := c.caller
	info := i.engineState.SemanticInfo
	if info == nil {
		return nil, errors.New("callback lookup requires type checking")
	}
	var selected *FunctionPointerValue
	for _, fn := range i.globalFunctionOverloads(name) {
		unit, known := i.typeSystem.NodeUnit(fn.Name)
		if !known || unit != "" || fn.Body == nil || fn.IsExternal || fn.ClassName != nil {
			continue
		}
		sig, ok := info.GetResolvedType(fn.Name).(*types.FunctionType)
		if !ok || !sig.Equals(want) || !slices.Equal(sig.VarParams, want.VarParams) || !slices.Equal(sig.LazyParams, want.LazyParams) {
			continue
		}
		if selected != nil {
			return nil, fmt.Errorf("ambiguous script callback %q", name)
		}
		selected = &FunctionPointerValue{Function: fn, PointerType: types.FunctionPointerFromFunctionType(sig)}
	}
	if selected == nil {
		return nil, fmt.Errorf("no script callback %q with signature %s", name, want)
	}
	return MarshalToGo(selected, target, c)
}

type callbackError struct{ message string }

func (e *callbackError) Error() string { return e.message }

// takeException gives Go a diagnostic without leaking the script instance.
// If Go handles it, the statement releases the temporary as usual.
func (c *HostCall) takeException() error {
	i := c.caller
	exc := i.exceptionValue()
	if exc == nil {
		return nil
	}
	name := "Exception"
	if exc.Metadata != nil {
		name = exc.Metadata.Name
	}
	err := &callbackError{fmt.Sprintf("DWScript callback exception [%s]: %s", name, exc.Message)}
	if c.unit {
		if c.exceptions == nil {
			c.exceptions = make(map[*callbackError]*runtime.ExceptionValue)
		}
		if exc.Instance != nil {
			i.ctx.HoldTemporary(exc.Instance)
		}
		c.exceptions[err] = exc
	}
	i.clearException()
	return err
}

// Propagate restores a callback exception returned by its own unit binding.
// Returning an unrelated or previously saved error still raises EHost.
func (c *HostCall) Propagate(err error) bool {
	var script *callbackError
	if len(c.exceptions) == 0 || !errors.As(err, &script) {
		return false
	}
	exc := c.exceptions[script]
	if exc == nil {
		return false
	}
	c.caller.setExceptionValue(exc)
	return true
}
