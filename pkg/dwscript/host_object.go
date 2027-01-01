package dwscript

import (
	"errors"
	"reflect"

	"github.com/cwbudde/go-dws/internal/interp"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
)

// Object represents a borrowed TObject. A named Go struct whose only
// field embeds Object selects the corresponding script class by name.
// Object is comparable. The zero value represents script nil. A handle
// must be used synchronously within its owning run. Copies do not prolong
// the object's lifetime. Use Attach to associate state and cleanup with
// the instance, and State to retrieve that state.
type Object = runtime.HostObject

// CallContext is an optional first parameter for a registered Go function.
// The engine supplies it for the duration of the call. Use it synchronously
// on the calling goroutine, including when calling back into the script.
type CallContext struct{ frame *callFrame }
type callFrame struct{ caller *interp.Interpreter }

func contextOffset(fn reflect.Type) int {
	if fn.NumIn() > 0 && fn.In(0) == reflect.TypeFor[CallContext]() {
		return 1
	}
	return 0
}

func (c CallContext) active() (*interp.Interpreter, error) {
	if c.frame == nil || c.frame.caller == nil {
		return nil, errors.New("host call has ended")
	}
	return c.frame.caller, nil
}

// NewObject runs the named class's parameterless Create constructor in the
// calling execution. Return the handle to the script to transfer ownership.
func (c CallContext) NewObject(name string) (Object, error) {
	caller, err := c.active()
	if err != nil {
		return Object{}, err
	}
	return caller.NewHostObject(name)
}
