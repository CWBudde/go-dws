//go:build js && wasm

package wasm

import (
	"errors"
	"fmt"
	"syscall/js"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

// WrapError converts a DWScript evaluation error to a JavaScript CompileError
// or RuntimeError. It preserves the entire diagnostic text and selects the
// first positioned error, skipping hints and warnings. A nil error maps to null.
func WrapError(err error) js.Value {
	if err == nil {
		return js.Null()
	}

	var compileErr *dwscript.CompileError
	if !errors.As(err, &compileErr) {
		return CreateErrorObject("RuntimeError", err.Error(), nil)
	}

	obj := CreateErrorObject("CompileError", err.Error(), nil)
	for _, diag := range compileErr.Errors {
		if diag.IsError() && diag.Line > 0 && diag.Column > 0 {
			obj.Set("line", diag.Line)
			obj.Set("column", diag.Column)
			break
		}
	}
	return obj
}

// argumentType reports an unknown type for JavaScript values such as BigInt
// that syscall/js cannot classify. They are invalid arguments, not Go failures.
func argumentType(value js.Value) (kind js.Type) {
	defer func() {
		if recover() != nil {
			kind = -1
		}
	}()
	return value.Type()
}

// WrapValue wraps a Go value as a JavaScript value.
func WrapValue(v interface{}) js.Value {
	switch val := v.(type) {
	case string:
		return js.ValueOf(val)
	case int:
		return js.ValueOf(val)
	case int64:
		return js.ValueOf(int(val))
	case float64:
		return js.ValueOf(val)
	case bool:
		return js.ValueOf(val)
	case nil:
		return js.Null()
	default:
		return js.ValueOf(fmt.Sprint(val))
	}
}

// UnwrapValue converts a JavaScript value to a Go value.
func UnwrapValue(v js.Value) interface{} {
	switch v.Type() {
	case js.TypeString:
		return v.String()
	case js.TypeNumber:
		return v.Float()
	case js.TypeBoolean:
		return v.Bool()
	case js.TypeNull, js.TypeUndefined:
		return nil
	default:
		return v.String()
	}
}

// CreateObject creates a new JavaScript object.
func CreateObject() js.Value {
	return js.Global().Get("Object").New()
}

// CreateArray creates a new JavaScript array.
func CreateArray(length int) js.Value {
	return js.Global().Get("Array").New(length)
}

// SetProperty sets a property on a JavaScript object.
func SetProperty(obj js.Value, key string, value interface{}) {
	obj.Set(key, WrapValue(value))
}

// GetProperty gets a property from a JavaScript object.
func GetProperty(obj js.Value, key string) interface{} {
	return UnwrapValue(obj.Get(key))
}

// ConsoleLog logs a message to the JavaScript console.
func ConsoleLog(msg string) {
	js.Global().Get("console").Call("log", msg)
}

// ConsoleError logs an error to the JavaScript console.
func ConsoleError(msg string) {
	js.Global().Get("console").Call("error", msg)
}

// ConsoleWarn logs a warning to the JavaScript console.
func ConsoleWarn(msg string) {
	js.Global().Get("console").Call("warn", msg)
}

// CreateErrorObject creates a structured JavaScript error object.
// This provides detailed error information for DWScript runtime errors.
func CreateErrorObject(errorType, message string, details map[string]interface{}) js.Value {
	errObj := js.Global().Get("Error").New(message)
	errObj.Set("type", errorType)
	for key, value := range details {
		errObj.Set(key, WrapValue(value))
	}

	return errObj
}
