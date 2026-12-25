//go:build js && wasm

package wasm

import (
	"bytes"
	"fmt"
	"syscall/js"
	"time"

	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/platform/wasm"
)

// RegisterAPI registers the DWScript API with JavaScript.
// This makes the DWScript class available as window.DWScript.
func RegisterAPI() {
	// Create the DWScript constructor function
	constructor := js.FuncOf(newDWScriptInstance)
	js.Global().Set("DWScript", constructor)
}

// newDWScriptInstance creates a new DWScript instance for JavaScript.
// This is called when JavaScript does: new DWScript()
func newDWScriptInstance(_ js.Value, _ []js.Value) (result any) {
	// Recover from panics and return them as JavaScript errors
	defer func() {
		if r := recover(); r != nil {
			result = CreateErrorObject("InitializationError", jsPanicToError(r).Error(), nil)
		}
	}()

	ctx, err := newContext()
	if err != nil {
		return CreateErrorObject("InitializationError", err.Error(), nil)
	}
	return ctx.jsObject()
}

func newContext() (*Context, error) {
	// Create platform with output capture.
	//
	// The platform carries the filesystem installed via init({fs}) /
	// setFileSystem(), and is handed to the engine below so the file
	// built-ins read and write through it. SetFileSystem mutates this same
	// instance, so a host that swaps its filesystem after init affects
	// subsequent runs without rebuilding the engine.
	var outputBuffer bytes.Buffer
	wasmPlat, ok := wasm.NewWASMPlatformWithIO(&outputBuffer).(*wasm.WASMPlatform)
	if !ok {
		return nil, fmt.Errorf("expected a WASM platform")
	}

	// Create a Go DWScript engine configured to write to our buffer
	engine, err := dwscript.New(
		dwscript.WithOutput(&outputBuffer),
		dwscript.WithPlatform(wasmPlat),
	)
	if err != nil {
		return nil, err
	}

	return &Context{
		engine:       engine,
		platform:     wasmPlat,
		outputBuffer: &outputBuffer,
		callbacks:    NewCallbacks(),
		programs:     make(map[int]compiledProgram),
	}, nil
}

func (ctx *Context) jsObject() js.Value {
	// Create JavaScript object with methods
	obj := js.Global().Get("Object").New()

	// Bind methods and store function references for cleanup
	ctx.bindMethod(obj, "init", initFunc)
	ctx.bindMethod(obj, "compile", compileFunc)
	ctx.bindMethod(obj, "run", runFunc)
	ctx.bindMethod(obj, "release", releaseFunc)
	ctx.bindMethod(obj, "eval", evalFunc)
	ctx.bindMethod(obj, "on", onFunc)
	ctx.bindMethod(obj, "setFileSystem", setFileSystemFunc)
	ctx.bindMethod(obj, "version", versionFunc)
	ctx.bindMethod(obj, "dispose", disposeFunc)

	return obj
}

// Program IDs are local to an instance. Keep the original JavaScript object
// alongside the program so another object with the same ID cannot select it.
type compiledProgram struct {
	handle  js.Value
	program *dwscript.Program
}

// Context holds the state for a DWScript instance.
type Context struct {
	engine       *dwscript.Engine
	platform     *wasm.WASMPlatform
	outputBuffer *bytes.Buffer
	callbacks    *Callbacks
	programs     map[int]compiledProgram
	funcRefs     []js.Func // Store func references for proper cleanup
	nextID       int
}

// bindMethod binds a method to the JavaScript object and tracks the function reference.
func (ctx *Context) bindMethod(obj js.Value, name string, fn func(*Context, []js.Value) interface{}) {
	jsFunc := js.FuncOf(func(_ js.Value, args []js.Value) (result any) {
		defer func() {
			if r := recover(); r != nil {
				failure := CreateErrorObject("InternalError", name+": "+jsPanicToError(r).Error(), nil)
				if name == "init" {
					result = js.Global().Get("Promise").Call("reject", failure)
				} else {
					result = failure
				}
			}
		}()
		return fn(ctx, args)
	})
	ctx.funcRefs = append(ctx.funcRefs, jsFunc)
	obj.Set(name, jsFunc)
}

// initFunc initializes the DWScript instance with options.
// JavaScript usage: await dws.init({ onOutput: fn, onError: fn, fs: customFS })
func initFunc(ctx *Context, args []js.Value) interface{} {
	promise := js.Global().Get("Promise")
	if len(args) > 0 && !args[0].IsUndefined() {
		if err := ctx.applyOptions(args[0]); err != nil {
			return promise.Call("reject", CreateErrorObject("ArgumentError", err.Error(), nil))
		}
	}
	return promise.Call("resolve", js.Null())
}

// A revoked Proxy makes Array.isArray throw. Treat that like any unreadable
// options object, so init rejects with ArgumentError.
func validOptionsObject(value js.Value) (valid bool) {
	defer func() {
		if recover() != nil {
			valid = false
		}
	}()
	return value.Type() == js.TypeObject && !js.Global().Get("Array").Call("isArray", value).Bool()
}

// Validate all supplied options before changing any callback or filesystem.
// Read each property once through the guarded Reflect.get path.
func (ctx *Context) applyOptions(options js.Value) error {
	if !validOptionsObject(options) {
		return fmt.Errorf("init options must be an object")
	}
	callbacks := *ctx.callbacks
	for _, option := range []struct {
		set  func(js.Value)
		name string
	}{
		{callbacks.SetOutputCallback, "onOutput"},
		{callbacks.SetErrorCallback, "onError"},
		{callbacks.SetInputCallback, "onInput"},
	} {
		value, err := jsGetProperty(options, option.name)
		if err != nil {
			return fmt.Errorf("reading %s: %w", option.name, err)
		}
		if value.IsUndefined() {
			continue
		}
		if argumentType(value) != js.TypeFunction {
			return fmt.Errorf("%s must be a function", option.name)
		}
		option.set(value)
	}
	fs, err := jsGetProperty(options, "fs")
	if err != nil {
		return fmt.Errorf("reading fs: %w", err)
	}
	if !fs.IsNull() && !fs.IsUndefined() {
		if err := ctx.installFileSystem(fs); err != nil {
			return err
		}
	}
	*ctx.callbacks = callbacks
	return nil
}

// compileFunc returns an instance-bound program handle valid until release or dispose.
// JavaScript usage: program = dws.compile(sourceCode)
func compileFunc(ctx *Context, args []js.Value) interface{} {
	if len(args) < 1 || argumentType(args[0]) != js.TypeString {
		return CreateErrorObject("ArgumentError", "compile requires source code as a string", nil)
	}

	program, err := ctx.engine.Compile(args[0].String())
	if err != nil {
		failure := WrapError(err)
		failure.Set("source", args[0])
		ctx.callbacks.notifyError(failure)
		return failure
	}

	ctx.nextID++
	handle := js.Global().Get("Object").New()
	handle.Set("id", ctx.nextID)
	handle.Set("success", true)
	ctx.programs[ctx.nextID] = compiledProgram{handle: handle, program: program}
	return handle
}

// programHandleID returns zero for malformed handles. As in jsGetProperty,
// use a guarded Reflect.get so a throwing getter cannot unwind through WASM.
// Discard the exception without inspecting it, since JS can throw any value.
func programHandleID(handle js.Value) (id int) {
	defer func() {
		if recover() != nil {
			id = 0
		}
	}()
	if handle.Type() != js.TypeObject {
		return 0
	}
	value := js.Global().Get("Reflect").Call("get", handle, "id")
	if !js.Global().Get("Number").Call("isSafeInteger", value).Bool() || value.Float() < 1 {
		return 0
	}
	return value.Int()
}

// lookupProgram requires the original handle from this instance. Return the
// validated ID so release never reads a potentially changing JS getter twice.
func (ctx *Context) lookupProgram(method string, args []js.Value) (int, compiledProgram, js.Value) {
	if len(args) < 1 {
		return 0, compiledProgram{}, CreateErrorObject("ArgumentError", method+" requires 1 argument: program object", nil)
	}

	id := programHandleID(args[0])
	if id == 0 {
		return 0, compiledProgram{}, CreateErrorObject("ArgumentError", "invalid program object", nil)
	}

	entry, exists := ctx.programs[id]
	if !exists || !entry.handle.Equal(args[0]) {
		return 0, compiledProgram{}, CreateErrorObject("ProgramError", fmt.Sprintf("program not found: %d", id), nil)
	}
	return id, entry, js.Null()
}

// releaseFunc drops a single compiled program. A second release, like a run
// with the stale handle, returns a ProgramError.
// JavaScript usage: dws.release(program)
func releaseFunc(ctx *Context, args []js.Value) interface{} {
	id, _, jsErr := ctx.lookupProgram("release", args)
	if !jsErr.IsNull() {
		return jsErr
	}
	delete(ctx.programs, id)
	return js.Null()
}

// runFunc executes a previously compiled program.
// JavaScript usage: result = dws.run(program)
func runFunc(ctx *Context, args []js.Value) interface{} {
	_, entry, jsErr := ctx.lookupProgram("run", args)
	if !jsErr.IsNull() {
		return jsErr
	}

	ctx.outputBuffer.Reset()
	start := time.Now()
	_, err := ctx.engine.Run(entry.program)
	return ctx.executionResult(start, js.Undefined(), err)
}

// evalFunc compiles and runs DWScript code in one step.
// JavaScript usage: result = dws.eval(sourceCode)
func evalFunc(ctx *Context, args []js.Value) interface{} {
	if len(args) < 1 || argumentType(args[0]) != js.TypeString {
		return CreateErrorObject("ArgumentError", "eval requires source code as a string", nil)
	}

	ctx.outputBuffer.Reset()
	start := time.Now()
	_, err := ctx.engine.Eval(args[0].String())
	return ctx.executionResult(start, args[0], err)
}

// executionResult keeps partial output and preserves the phase of a failed
// evaluation. Only eval supplies source text. Both methods report milliseconds.
func (ctx *Context) executionResult(start time.Time, source js.Value, err error) js.Value {
	elapsed := time.Since(start).Milliseconds()
	output := ctx.outputBuffer.String()
	result := CreateObject()
	result.Set("success", err == nil)
	result.Set("output", output)
	result.Set("executionTime", elapsed)
	if err != nil {
		failure := WrapError(err)
		failure.Set("executionTime", elapsed)
		if !source.IsUndefined() {
			failure.Set("source", source)
		}
		result.Set("error", failure)
		if output != "" {
			ctx.callbacks.notifyPartialOutput(output)
		}
		ctx.callbacks.notifyError(failure)
	} else if output != "" {
		ctx.callbacks.Output(output)
	}
	return result
}

// onFunc registers an event listener.
// JavaScript usage: dws.on('output', (text) => {...})
func onFunc(ctx *Context, args []js.Value) interface{} {
	if len(args) < 2 || argumentType(args[0]) != js.TypeString {
		return CreateErrorObject("ArgumentError", "on requires 2 arguments: event name and callback", nil)
	}

	eventName := args[0].String()
	callback := args[1]

	if argumentType(callback) != js.TypeFunction {
		return CreateErrorObject("ArgumentError", "callback must be a function", nil)
	}

	switch eventName {
	case "output":
		ctx.callbacks.SetOutputCallback(callback)
	case "error":
		ctx.callbacks.SetErrorCallback(callback)
	case "input":
		ctx.callbacks.SetInputCallback(callback)
	default:
		return CreateErrorObject("ArgumentError", fmt.Sprintf("unknown event: %s", eventName), nil)
	}

	return js.Null()
}

// setFileSystemFunc sets a custom filesystem implementation.
//
// The argument must be an object implementing RequiredFileSystemMethods with
// synchronous methods (see the package documentation). Passing null or
// undefined restores the built-in in-memory virtual filesystem.
//
// JavaScript usage: dws.setFileSystem(customFS)
func setFileSystemFunc(ctx *Context, args []js.Value) interface{} {
	if len(args) < 1 {
		return CreateErrorObject("ArgumentError", "setFileSystem requires 1 argument: filesystem object", nil)
	}

	if err := ctx.installFileSystem(args[0]); err != nil {
		return CreateErrorObject("ArgumentError", err.Error(), nil)
	}
	return js.Null()
}

// installFileSystem validates and installs a host-supplied filesystem object
// on this instance's platform. A null or undefined value resets the platform
// to its built-in in-memory virtual filesystem.
func (ctx *Context) installFileSystem(value js.Value) error {
	if value.IsNull() || value.IsUndefined() {
		ctx.platform.ResetFileSystem()
		return nil
	}

	fs, err := NewJSFileSystem(value)
	if err != nil {
		return err
	}
	ctx.platform.SetFileSystem(fs)
	return nil
}

// versionFunc returns version information.
// JavaScript usage: version = dws.version()
func versionFunc(_ *Context, _ []js.Value) interface{} {
	result := js.Global().Get("Object").New()
	result.Set("version", "0.1.0")
	result.Set("build", "wasm")
	result.Set("platform", "javascript")
	return result
}

// disposeFunc cleans up resources and releases function references.
// JavaScript usage: dws.dispose()
func disposeFunc(ctx *Context, _ []js.Value) interface{} {
	// Release all function references
	for _, fn := range ctx.funcRefs {
		fn.Release()
	}
	ctx.funcRefs = nil

	// Clear programs
	ctx.programs = nil

	// Clear callbacks
	ctx.callbacks.Clear()

	ConsoleLog("DWScript instance disposed")
	return js.Null()
}
