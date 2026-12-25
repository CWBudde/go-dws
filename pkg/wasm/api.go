//go:build js && wasm

package wasm

import (
	"bytes"
	"fmt"
	"runtime/debug"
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
func newDWScriptInstance(this js.Value, args []js.Value) interface{} {
	// Recover from panics and return them as JavaScript errors
	defer func() {
		if r := recover(); r != nil {
			ConsoleError(fmt.Sprintf("Panic creating DWScript instance: %v", r))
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
	wasmPlat := wasm.NewWASMPlatformWithIO(&outputBuffer)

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
		platform:     wasmPlat.(*wasm.WASMPlatform),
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
	nextID       int
	funcRefs     []js.Func // Store func references for proper cleanup
}

// bindMethod binds a method to the JavaScript object and tracks the function reference.
func (ctx *Context) bindMethod(obj js.Value, name string, fn func(*Context, []js.Value) interface{}) {
	jsFunc := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		// Wrap in panic recovery
		defer func() {
			if r := recover(); r != nil {
				stack := string(debug.Stack())
				ConsoleError(fmt.Sprintf("Panic in %s: %v\n%s", name, r, stack))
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
	// Options are optional
	if len(args) > 0 && args[0].Type() == js.TypeObject {
		options := args[0]

		// Set output callback if provided
		if onOutput := options.Get("onOutput"); onOutput.Type() == js.TypeFunction {
			ctx.callbacks.SetOutputCallback(onOutput)
		}

		// Set error callback if provided
		if onError := options.Get("onError"); onError.Type() == js.TypeFunction {
			ctx.callbacks.SetErrorCallback(onError)
		}

		// Set input callback if provided
		if onInput := options.Get("onInput"); onInput.Type() == js.TypeFunction {
			ctx.callbacks.SetInputCallback(onInput)
		}

		// Set custom filesystem if provided
		if fs := options.Get("fs"); !fs.IsNull() && !fs.IsUndefined() {
			if err := ctx.installFileSystem(fs); err != nil {
				// init() always settles a promise, so report the bad
				// filesystem as a rejection rather than a bare error object.
				return js.Global().Get("Promise").Call("reject",
					CreateErrorObject("ArgumentError", err.Error(), nil))
			}
		}
	}

	// Return a resolved promise for async compatibility
	promise := js.Global().Get("Promise")
	return promise.Call("resolve", js.Null())
}

// compileFunc returns an instance-bound program handle valid until release or dispose.
// JavaScript usage: program = dws.compile(sourceCode)
func compileFunc(ctx *Context, args []js.Value) interface{} {
	if len(args) < 1 {
		return CreateErrorObject("ArgumentError", "compile requires 1 argument: source code", nil)
	}

	sourceCode := args[0].String()

	// Compile the program
	program, err := ctx.engine.Compile(sourceCode)
	if err != nil {
		return CreateErrorObject("CompileError", err.Error(), map[string]interface{}{
			"source": sourceCode,
		})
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

	// Clear output buffer
	ctx.outputBuffer.Reset()

	// Execute program
	startTime := time.Now()
	_, err := ctx.engine.Run(entry.program)
	executionTime := time.Since(startTime).Milliseconds()

	// Emit output event if there's output
	output := ctx.outputBuffer.String()
	if output != "" && ctx.callbacks.HasOutputCallback() {
		ctx.callbacks.Output(output)
	}

	// Build result object
	resultObj := js.Global().Get("Object").New()
	resultObj.Set("success", err == nil)
	resultObj.Set("output", output)
	resultObj.Set("executionTime", executionTime)

	if err != nil {
		errObj := CreateErrorObject("RuntimeError", err.Error(), map[string]interface{}{
			"executionTime": executionTime,
		})
		resultObj.Set("error", errObj)

		// Emit error event
		if ctx.callbacks.HasErrorCallback() {
			ctx.callbacks.Error(err)
		}
	}

	return resultObj
}

// evalFunc compiles and runs DWScript code in one step.
// JavaScript usage: result = dws.eval(sourceCode)
func evalFunc(ctx *Context, args []js.Value) interface{} {
	if len(args) < 1 {
		return CreateErrorObject("ArgumentError", "eval requires 1 argument: source code", nil)
	}

	sourceCode := args[0].String()

	// Clear output buffer
	ctx.outputBuffer.Reset()

	// Compile and run
	startTime := time.Now()
	_, err := ctx.engine.Eval(sourceCode)
	executionTime := time.Since(startTime).Milliseconds()

	// Emit output event if there's output
	output := ctx.outputBuffer.String()
	if output != "" && ctx.callbacks.HasOutputCallback() {
		ctx.callbacks.Output(output)
	}

	// Build result object
	resultObj := js.Global().Get("Object").New()
	resultObj.Set("success", err == nil)
	resultObj.Set("output", output)
	resultObj.Set("executionTime", executionTime)

	if err != nil {
		errObj := CreateErrorObject("RuntimeError", err.Error(), map[string]interface{}{
			"source":        sourceCode,
			"executionTime": executionTime,
		})
		resultObj.Set("error", errObj)

		// Emit error event
		if ctx.callbacks.HasErrorCallback() {
			ctx.callbacks.Error(err)
		}
	}

	return resultObj
}

// onFunc registers an event listener.
// JavaScript usage: dws.on('output', (text) => {...})
func onFunc(ctx *Context, args []js.Value) interface{} {
	if len(args) < 2 {
		return CreateErrorObject("ArgumentError", "on requires 2 arguments: event name and callback", nil)
	}

	eventName := args[0].String()
	callback := args[1]

	if callback.Type() != js.TypeFunction {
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
func versionFunc(ctx *Context, args []js.Value) interface{} {
	result := js.Global().Get("Object").New()
	result.Set("version", "0.1.0")
	result.Set("build", "wasm")
	result.Set("platform", "javascript")
	return result
}

// disposeFunc cleans up resources and releases function references.
// JavaScript usage: dws.dispose()
func disposeFunc(ctx *Context, args []js.Value) interface{} {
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
