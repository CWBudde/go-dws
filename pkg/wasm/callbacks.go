//go:build js && wasm

package wasm

import (
	"fmt"
	"syscall/js"
)

// Callbacks manages JavaScript callbacks for Go code.
// This enables JavaScript → Go communication for events like output, errors, etc.
type Callbacks struct {
	onOutput js.Value
	onError  js.Value
	onInput  js.Value
}

// NewCallbacks creates a new Callbacks instance.
func NewCallbacks() *Callbacks {
	return &Callbacks{
		onOutput: js.Null(),
		onError:  js.Null(),
		onInput:  js.Null(),
	}
}

// SetOutputCallback sets the callback for program output.
// JavaScript usage: dws.on("output", text => { ... })
func (c *Callbacks) SetOutputCallback(callback js.Value) {
	if callback.Type() == js.TypeFunction {
		c.onOutput = callback
	}
}

// SetErrorCallback sets the callback for errors.
// JavaScript usage: dws.on("error", error => { ... })
func (c *Callbacks) SetErrorCallback(callback js.Value) {
	if callback.Type() == js.TypeFunction {
		c.onError = callback
	}
}

// SetInputCallback sets the callback for input requests.
// JavaScript usage: dws.on("input", prompt => userInput)
func (c *Callbacks) SetInputCallback(callback js.Value) {
	if callback.Type() == js.TypeFunction {
		c.onInput = callback
	}
}

// Output invokes the output callback if set.
func (c *Callbacks) Output(text string) {
	if !c.onOutput.IsNull() && c.onOutput.Type() == js.TypeFunction {
		c.onOutput.Invoke(text)
	}
}

// Error invokes the error callback if set.
func (c *Callbacks) Error(err error) {
	c.notifyError(WrapError(err))
}

// notifyError passes the very same Error object back to the listener. A
// listener exception must not replace the script failure returned to the caller.
func (c *Callbacks) notifyError(err js.Value) {
	if !c.HasErrorCallback() {
		return
	}
	defer ignoreJSException()
	c.onError.Invoke(err)
}

// notifyPartialOutput runs only after a script has already failed.
func (c *Callbacks) notifyPartialOutput(text string) {
	defer ignoreJSException()
	c.Output(text)
}

// Ignore JS exceptions when a script error is already being reported or
// when testing whether a callback returned a native Promise.
// Go panics still go through the outer API recovery boundary.
func ignoreJSException() {
	if r := recover(); r != nil {
		if _, thrown := r.(js.Error); !thrown {
			panic(r)
		}
	}
}

// Input invokes the synchronous input callback. An empty string is valid.
// A missing listener, an exception or a non-string result returns an error.
func (c *Callbacks) Input(prompt string) (text string, err error) {
	if !c.HasInputCallback() {
		return "", fmt.Errorf("no input callback registered")
	}
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("input callback failed: %w", jsPanicToError(r))
		}
	}()

	result := c.onInput.Invoke(prompt)
	switch argumentType(result) {
	case js.TypeString:
		return result.String(), nil
	case js.TypeObject:
		if observeInputPromise(result) {
			return "", fmt.Errorf("input callback must be synchronous and return a string (received a Promise)")
		}
	}
	return "", fmt.Errorf("input callback must return a string, got %s", jsTypeName(result))
}

// observeInputPromise handles rejections without blocking the JS event loop
// or retaining a Go callback. Calling the built-in then directly works across
// realms and throws for non-Promises without reading a user-defined then.
func observeInputPromise(value js.Value) bool {
	defer ignoreJSException()
	then, err := jsGetProperty(js.Global().Get("Promise").Get("prototype"), "then")
	if err != nil || argumentType(then) != js.TypeFunction {
		return false
	}
	// Reduce either outcome to a primitive so the child Promise cannot
	// re-read a then property on a previously fulfilled object.
	discard := js.Global().Get("Boolean")
	then.Call("call", value, discard, discard)
	return true
}

// HasOutputCallback returns true if an output callback is set.
func (c *Callbacks) HasOutputCallback() bool {
	return !c.onOutput.IsNull() && c.onOutput.Type() == js.TypeFunction
}

// HasErrorCallback returns true if an error callback is set.
func (c *Callbacks) HasErrorCallback() bool {
	return !c.onError.IsNull() && c.onError.Type() == js.TypeFunction
}

// HasInputCallback returns true if an input callback is set.
func (c *Callbacks) HasInputCallback() bool {
	return !c.onInput.IsNull() && c.onInput.Type() == js.TypeFunction
}

// Clear removes all callbacks.
func (c *Callbacks) Clear() {
	c.onOutput = js.Null()
	c.onError = js.Null()
	c.onInput = js.Null()
}
