package interp

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
)

// HostObjectClass matches an opaque handle or a named script class wrapper.
// Extra fields, pointers and unrelated Go structs are never inspected.
func HostObjectClass(t reflect.Type) string {
	obj := reflect.TypeFor[runtime.HostObject]()
	if t == obj {
		return "TObject"
	}
	if t.Kind() == reflect.Struct && t.Name() != "" && t.NumField() == 1 {
		if f := t.Field(0); f.Anonymous && f.IsExported() && f.Type == obj {
			return t.Name()
		}
	}
	return ""
}

func (c *HostCall) marshalObject(v Value, target reflect.Type) (any, error) {
	if err := c.active(); err != nil {
		return nil, err
	}
	class := HostObjectClass(target)
	if class == "" {
		return nil, fmt.Errorf("unsupported object target %s", target)
	}
	obj, err := c.caller.ctx.BorrowObject(v, class)
	if err != nil {
		return nil, err
	}
	if target == reflect.TypeFor[runtime.HostObject]() {
		return obj, nil
	}
	result := reflect.New(target).Elem()
	result.Field(0).Set(reflect.ValueOf(obj))
	return result.Interface(), nil
}

// MarshalHostValue converts a Go result or callback argument in the current
// execution. Only the execution that lent a handle can accept it back.
func (i *Interpreter) MarshalHostValue(value reflect.Value) (Value, error) {
	if class := HostObjectClass(value.Type()); class != "" {
		if i == nil {
			return nil, fmt.Errorf("host object requires an active execution")
		}
		if value.Type() != reflect.TypeFor[runtime.HostObject]() {
			value = value.Field(0)
		}
		obj, ok := value.Interface().(runtime.HostObject)
		if !ok {
			return nil, fmt.Errorf("invalid host object for %s", class)
		}
		return i.ctx.ResolveObject(obj, class)
	}
	return MarshalToDWS(value.Interface())
}

// NewHostObject constructs a script object on the active call frame. Its
// first owner is the statement, including when Go returns an error.
func (c *HostCall) NewHostObject(name string) (runtime.HostObject, error) {
	if err := c.active(); err != nil {
		return runtime.HostObject{}, err
	}
	i := c.caller
	value := i.evaluatorInstance.ConstructHostObject(name, i.ctx)
	if err := c.takeException(); err != nil {
		return runtime.HostObject{}, fmt.Errorf("constructor: %w", err)
	}
	if isError(value) {
		// EHost.Message carries the diagnostic. The caller formats an
		// uncaught error, including its prefix, exactly once.
		return runtime.HostObject{}, errors.New(strings.TrimPrefix(value.String(), "ERROR: "))
	}
	i.ctx.HoldTemporary(value)
	return i.ctx.BorrowObject(value, name)
}

// CloseHostObjects revokes this execution's remaining host handles.
func (i *Interpreter) CloseHostObjects() error { return i.ctx.CloseHostObjects() }
