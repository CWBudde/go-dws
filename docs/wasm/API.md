# DWScript WebAssembly JavaScript API

This document describes the JavaScript API for the DWScript WebAssembly module.

## Table of Contents

- [Installation](#installation)
- [Quick Start](#quick-start)
- [API Reference](#api-reference)
  - [DWScript Class](#dwscript-class)
  - [Methods](#methods)
  - [Events](#events)
  - [Types](#types)
- [Examples](#examples)
- [Error Handling](#error-handling)
- [Performance](#performance)
- [Browser Compatibility](#browser-compatibility)

## Installation

### Browser (CDN)

```html
<script src="wasm_exec.js"></script>
<script>
    const go = new Go();
    WebAssembly.instantiateStreaming(fetch("dwscript.wasm"), go.importObject)
        .then((result) => {
            go.run(result.instance);
            // DWScript is now available globally
        });
</script>
```

### npm package

```bash
npm install @cwbudde/dwscript
```

```javascript
import createDWScript from '@cwbudde/dwscript';

const dws = await createDWScript();
```

## Quick Start

```javascript
// Load WASM module
const go = new Go();
const { instance } = await WebAssembly.instantiateStreaming(
    fetch('dwscript.wasm'),
    go.importObject
);
go.run(instance);

// Create DWScript instance
const dws = new DWScript();
if (dws instanceof Error) throw dws;
await dws.init();

// Run some DWScript code
const result = dws.eval(`
    var x: Integer := 42;
    PrintLn('The answer is ' + IntToStr(x));
`);

if (result instanceof Error) throw result;
if (!result.success) throw result.error;
console.log(result.output); // "The answer is 42\n"
dws.dispose();
```

## API Reference

### DWScript Class

The `DWScript` class provides the main interface for running DWScript code in JavaScript.

#### Constructor

```javascript
const dws = new DWScript();
```

Check `dws instanceof Error` before using a directly constructed instance.
The constructor returns `InitializationError` on failure. The npm factory
`createDWScript()` rejects instead. Each successful instance has its own:
- Compilation context
- Variable scope
- Compiled programs cache

### Methods

#### `init(options)`

Initialize the DWScript instance with optional configuration.

**Parameters:**
- `options` (Object, optional) - Configuration options
  - `onOutput` (Function) - Callback for program output
  - `onError` (Function) - Callback for errors
  - `onInput` (Function) - Synchronous string provider for `ReadLine()`
  - `fs` (Object) - Custom filesystem implementation, see [`setFileSystem(fs)`](#setfilesystemfs).
    An invalid object rejects the returned promise with an `ArgumentError`.

Resolves to `null`. Invalid options reject with `ArgumentError`. A recovered
internal failure rejects with `InternalError`. See [Error handling](#error-handling).

**Example:**
```javascript
await dws.init({
    onOutput: (text) => {
        console.log('Output:', text);
    },
    onError: (error) => {
        console.error('Error:', error);
    }
});
```

#### `compile(source)`

Compile DWScript source code without executing it.

**Parameters:**
- `source` (String) - DWScript source code

Returns a program with `success: true` and an instance-local numeric ID.
A failed compilation returns a `CompileError` directly. Check for an error
before accessing the ID or passing the program to `run`.

```javascript
const program = dws.compile('PrintLn(42);');
if (program instanceof Error) {
    console.error(program.type, program.message);
} else {
    console.log('Compiled program ID:', program.id);
    dws.release(program);
}
```

#### `run(program)`

Pass the original object returned by `compile()` to the same instance's
`run()` method. Keep that object to run the program again. Two instances can
assign the same numeric ID to different programs. Copying a handle with
`{ ...program }` or recreating it from JSON loses its identity.

An invalid handle returns an `Error` before script execution or output callbacks.
Check `result instanceof Error` before reading the execution result.
A missing or malformed ID returns `ArgumentError`. An unknown ID, a copy
or a handle from another instance returns `ProgramError`. Disposing the
owner invalidates its handles.

**Parameters:**
- `program` (Program) - Program object from `compile()`

**Returns:** `Result` object
- `success` (Boolean) - Execution status
- `output` (String) - Program output
- `executionTime` (Number) - Execution time in milliseconds
- `error` (Error, optional) - Error object if execution failed

**Example:**
```javascript
const program = dws.compile('PrintLn("Hello!");');
if (program instanceof Error) throw program;
const result = dws.run(program);

if (result instanceof Error) {
    console.error(result.type, result.message);
} else if (result.success) {
    console.log('Output:', result.output);
    console.log('Took:', result.executionTime, 'ms');
} else {
    console.error('Runtime error:', result.error.message);
}
dws.release(program);
```

#### `release(program)`

Remove one compiled program from its instance. Pass the original handle
returned by `compile()`. The instance holds that handle until release or
disposal, even if your code drops its own references. Use `release()` for
long-lived instances that compile many scripts.

Success returns `null`. The program does not run, and the instance keeps
its other programs and callbacks. As with `run()`, a missing or malformed
handle returns an `ArgumentError`. A copy, an unknown ID or a handle from
another instance returns a `ProgramError`. Both methods return `ProgramError`
if you reuse a released handle. These errors are returned directly.

```javascript
const error = dws.release(program);
if (error !== null) console.error(error.type, error.message);
```

#### `eval(source)`

Compile and execute DWScript code in one step.

**Parameters:**
- `source` (String) - DWScript source code

Returns a `Result` for script outcomes. A failed result can contain either
a `CompileError` or a `RuntimeError`. Invalid calls return an `Error` directly.

**Example:**
```javascript
const result = dws.eval(`
    var x: Integer := 5;
    var y: Integer := 7;
    PrintLn('Sum: ' + IntToStr(x + y));
`);

if (result instanceof Error) throw result;
if (!result.success) throw result.error;
console.log(result.output); // "Sum: 12\n"
```

#### `on(event, callback)`

Register an event listener.

**Parameters:**
- `event` (String) - Event name: `'output'`, `'error'`, or `'input'`
- `callback` (Function) - Event handler function

Returns `null` on success or an `ArgumentError` for an unknown event or invalid listener.

**Example:**
```javascript
dws.on('output', (text) => {
    document.getElementById('console').innerText += text;
});

dws.on('error', (error) => {
    console.error(error.type, error.message);
});

dws.on('input', (prompt) => {
    const line = window.prompt(prompt);
    if (line === null) throw new Error('Input cancelled');
    return line;
});
```

#### `setFileSystem(fs)`

Install a host-supplied filesystem, replacing the built-in in-memory virtual
filesystem. Pass `null` or `undefined` to restore the built-in one.

**Parameters:**
- `fs` (Object) - Filesystem object with **synchronous** methods:
  - `readFile(path)` → `Uint8Array | string` (throw if the file does not exist)
  - `writeFile(path, data: Uint8Array)` → ignored
  - `listDir(path)` → `Array<string | { name, size?, isDir?, modTime? }>`
  - `delete(path)` → ignored
  - `exists(path)` → `boolean`

**Returns:** `null` on success, or an `Error` with `type === 'ArgumentError'`
when the value is not an object, a required method is missing, or reading a
required method throws (a `Proxy` trap or a getter that raises). Validation
happens on installation, not at first use.

**Paths** are normalized before the host sees them: backslashes become forward
slashes, `.`/`..` are resolved, and the path is always absolute (`a/b.txt` →
`/a/b.txt`). Whitespace is never stripped: `'/ reports '` stays
`'/ reports '`, so it addresses a different file than `'/reports'`, exactly as
it would on a native filesystem. Directory-entry names are passed through the
same way.

**Synchronous only.** `platform.FileSystem` on the Go side is a synchronous
interface, and blocking a goroutine on a JavaScript Promise deadlocks the
single-threaded WASM event loop. A method that returns a thenable therefore
fails with an explicit error instead of hanging. Hosts whose storage is async
(IndexedDB, `fetch`) must pre-load into memory and serve the cached copy
synchronously.

**Example:**
```javascript
const files = new Map([['/hello.txt', 'world']]);
const enc = new TextEncoder();
const dec = new TextDecoder();

const result = dws.setFileSystem({
    readFile(path) {
        if (!files.has(path)) throw new Error(`file not found: ${path}`);
        return enc.encode(files.get(path));
    },
    writeFile(path, data) { files.set(path, dec.decode(data)); },
    listDir(path) {
        return [...files.keys()]
            .filter((p) => p.startsWith(path))
            .map((p) => ({ name: p.slice(path.length).replace(/^\//, '') }));
    },
    delete(path) { files.delete(path); },
    exists(path) { return files.has(path); },
});
if (result instanceof Error) throw result;
```

Scripts read and write through this filesystem: the instance's platform is
handed to the engine at creation, and the `LoadTextFromFile` / `SaveTextToFile`
built-ins go through `platform.FS()` and nowhere else. A filesystem installed
after `init()` applies to subsequent runs, because `setFileSystem` replaces the
filesystem on the same platform instance the engine already holds.

```javascript
dws.setFileSystem(myFS);
dws.eval("SaveTextToFile('greeting.txt', 'hello'); PrintLn(LoadTextFromFile('greeting.txt'));");
// myFS.writeFile('/greeting.txt', ...) and myFS.readFile('/greeting.txt') are called
```

Each instance starts with an empty in-memory filesystem. Files persist across
runs on that instance. Installing a host filesystem leaves the virtual files
intact. Even a program compiled before the switch uses the current filesystem
on its next run. A rejected installation leaves that choice unchanged.
Use `dws.setFileSystem(null)` to return to the original virtual files.

The JavaScript wrapper keeps the default file grants. Both text file
built-ins can use the installed filesystem. Restrict paths and operations
in the adapter you supply. The [Go embedding API](../guide/host-capabilities.md)
also supports explicit per-engine grants on js/wasm. Host source roots
are unavailable under an explicit policy there. The JavaScript wrapper
does not expose `WithCapabilities`.

#### `version()`

Get version information.

**Returns:** Object
- `version` (String) - Version number
- `build` (String) - Build type ("wasm")
- `platform` (String) - Platform ("javascript")

**Example:**
```javascript
const version = dws.version();
console.log(`DWScript ${version.version} (${version.build})`);
```

#### `dispose()`

Release all remaining programs and callbacks. Call this once when you
finish using the instance. Its methods are no longer available afterward.

**Returns:** `null`

**Example:**
```javascript
// When done
dws.dispose();
```

### Events

The DWScript instance can emit the following events:

#### `'output'`

Emitted when the program produces output. If this listener throws after a
successful script, the method returns an `InternalError`. If the script
already failed, the method preserves the script error and partial output
even when both the output and error listeners throw.

**Callback signature:** `(text: string) => void`

**Example:**
```javascript
dws.on('output', (text) => {
    console.log('Program output:', text);
});
```

#### `'error'`

The active listener receives the same `CompileError` or `RuntimeError`
returned by the method, once per failed script. Direct argument and
program-handle errors do not trigger this callback. If the error listener
throws, the caller still receives the original script error.

**Callback signature:** `(error: Error) => void`

**Example:**
```javascript
dws.on('error', (error) => {
    console.error('Error type:', error.type);
    console.error('Message:', error.message);
});
```

#### `'input'`

The WebAssembly bridge registers `ReadLine` as a host function. Call it
with parentheses as `ReadLine()` in the script. Each call
reads one string from the current instance's console. The callback receives
an empty prompt because `ReadLine()` takes no arguments. The returned string
is used as supplied, including whitespace or an empty string.

`init({ onInput })` and `on('input', callback)` set the same listener.
The most recent registration applies even to previously compiled programs.
Register the listener before the first read. Compilation never requests input.

**Callback signature:** `(prompt: string) => string`

**Example:**
```javascript
const lines = ['hello', ''];
await dws.init({
    onInput() {
        if (!lines.length) throw new Error('No more lines');
        return lines.shift();
    },
});
const result = dws.eval("PrintLn(ReadLine()); PrintLn(ReadLine());");
if (result instanceof Error) throw result;
if (!result.success) throw result.error;
console.log(JSON.stringify(result.output)); // "hello\n\n"
```

`run()` and `eval()` execute synchronously. A missing listener, an exception
or a non-string return value causes the read to fail. This includes every
Promise, even when it has already resolved. A script can handle the
failure with `on E: EHost do`. An unhandled failure gives
`success: false`, a `RuntimeError` in `result.error` and any output produced
before the read. For asynchronous input, collect the lines before running
the program and serve them from a queue as above.

### Types

Use the [package declarations](../../npm/typescript/index.d.ts) for the
complete signatures. A program is an instance-bound handle. A result always
has `output` and `executionTime` in milliseconds. If `success` is false, it
also has an `error`. The output can include text printed before a failure.

## Examples

### Basic Hello World

```javascript
const dws = new DWScript();
await dws.init();

const result = dws.eval('PrintLn("Hello, World!");');
console.log(result.output); // "Hello, World!\n"
```

### Compile Once, Run Multiple Times

```javascript
const program = dws.compile(`
    var i: Integer;
    for i := 1 to 5 do
        PrintLn(IntToStr(i));
`);

if (program instanceof Error) throw program;
try {
    for (let i = 0; i < 3; i++) {
        const result = dws.run(program);
        if (result instanceof Error) throw result;
        if (!result.success) throw result.error;
        console.log(result.output);
    }
} finally {
    dws.release(program);
}
```

### With Output Callback

```javascript
await dws.init({
    onOutput: (text) => {
        document.getElementById('output').innerText += text;
    }
});

dws.eval(`
    var x: Integer;
    for x := 1 to 10 do
        PrintLn('Number: ' + IntToStr(x));
`);
```

### Event-Based Architecture

```javascript
class DWScriptRunner {
    constructor() {
        this.dws = new DWScript();
        if (this.dws instanceof Error) throw this.dws;
        this.setupEventHandlers();
    }

    async init() {
        await this.dws.init();
    }

    setupEventHandlers() {
        this.dws.on('output', (text) => {
            this.handleOutput(text);
        });

        this.dws.on('error', (error) => {
            this.handleError(error);
        });
    }

    handleOutput(text) {
        const outputEl = document.getElementById('output');
        outputEl.innerText += text;
    }

    handleError(error) {
        console.error('DWScript error:', error);
        document.getElementById('output').innerText += error.message;
    }

    run(code) {
        const result = this.dws.eval(code);
        if (result instanceof Error) this.handleError(result);
        return result;
    }

    dispose() {
        this.dws.dispose();
    }
}

// Usage
const runner = new DWScriptRunner();
await runner.init();
runner.run('PrintLn("Hello from DWScript!");');
```

## Error Handling

Check `value instanceof Error` before inspecting a synchronous result.
For `run` and `eval`, also check `value.success`. Each error has a message
and a string `type`.

| Operation | How failures reach the caller |
|---|---|
| `new DWScript()` | Returns an `InitializationError` |
| `init(options)` | Rejects its promise with `ArgumentError` or `InternalError` |
| `compile(source)` | Returns `CompileError` for a script or `ArgumentError` for bad input |
| `run(program)` | Returns `ArgumentError` or `ProgramError` for invalid handles. Runtime failures are in `result.error` |
| `eval(source)` | Returns `ArgumentError` for bad input. Script failures are in `result.error` as `CompileError` or `RuntimeError` |
| `release(program)` | Returns `ArgumentError` or `ProgramError` |
| `on(event, callback)`, `setFileSystem(fs)` | Return `ArgumentError` |
| Any synchronous instance method, including `version()` and `dispose()` | A recovered internal panic returns `InternalError` directly |

The npm factory rejects when the runtime fails to start, the constructor
fails or instance initialization rejects. A failed instance initialization
leaves the shared runtime available and the loader disposes the unpublished
instance. See [runtime retries](../../npm/README.md#runtime-options).

### Compilation errors

A `CompileError` includes the source and the compiler's full message.
When the compiler supplies a location, `line` and `column` identify the first
positioned error, skipping hints and warnings. Both start at one.
Columns count Unicode code points. A runtime message may contain a
location in its text. Only rely on numeric fields when present.

```javascript
const program = dws.compile("var x: Integer := 'not a number';");
if (program instanceof Error && program.type === 'CompileError') {
    console.error(program.line, program.column, program.message);
}
```

### Execution errors

```javascript
const result = dws.eval("PrintLn('before'); raise Exception.Create('stop');");
if (result instanceof Error) {
    console.error(result.type, result.message);
} else if (!result.success) {
    console.log(result.output);
    console.error(result.error.type, result.error.message);
}
```

### Using Error Events

```javascript
dws.on('error', (error) => {
    // Log to analytics
    analytics.logError({
        type: error.type,
        message: error.message,
        timestamp: new Date()
    });

    // Show user-friendly message
    if (error.type === 'RuntimeError') {
        showNotification('Program execution failed', 'error');
    }
});
```

## Performance

### Benchmark Results

Typical performance metrics (varies by program complexity):

- **Initialization**: < 100ms
- **Compilation**: 1-5ms for simple programs
- **Execution**: 50-80% of native Go performance

### Best Practices

1. **Compile Once, Run Many Times**
   ```javascript
   // Good: Compile once
   const program = dws.compile(code);
   if (program instanceof Error) throw program;
   for (let i = 0; i < 1000; i++) {
       dws.run(program);
   }
   dws.release(program);

   // Bad: Compile every time
   for (let i = 0; i < 1000; i++) {
       dws.eval(code);
   }
   ```

2. **Dispose When Done**
   ```javascript
   const dws = new DWScript();
   await dws.init();
   // ... use dws ...
   dws.dispose(); // Clean up resources
   ```

3. **Batch Output**
   ```javascript
   let outputBuffer = '';
   dws.on('output', (text) => {
       outputBuffer += text;
   });

   // Update UI in batches
   setInterval(() => {
       if (outputBuffer) {
           document.getElementById('output').innerText += outputBuffer;
           outputBuffer = '';
       }
   }, 100);
   ```

## Browser Compatibility

### Supported Browsers

- ✅ Chrome/Chromium 57+
- ✅ Firefox 52+
- ✅ Safari 11+
- ✅ Edge 16+

### Required Features

- WebAssembly support
- ES6 Promises
- `async/await` (or use Babel for older browsers)

### Checking Support

```javascript
if (!WebAssembly) {
    alert('Your browser does not support WebAssembly');
} else {
    // Load DWScript
}
```

## See Also

- [Build Documentation](BUILD.md) - How to build the WASM module
- [Examples](../../examples/wasm/) - Full example applications
- [DWScript Language Reference](https://www.delphitools.info/dwscript/) - Language documentation

## Troubleshooting

### WASM Module Fails to Load

**Problem:** `fetch('dwscript.wasm')` fails with CORS error

**Solution:** Serve files from a web server, not `file://` protocol
```bash
python3 -m http.server 8080
# or
npx http-server
```

### Memory Leaks

**Problem:** Browser memory usage grows over time

Call `release(program)` for each compiled program you finish using.
Call `dispose()` when done with the DWScript instance.
```javascript
const dws = new DWScript();
// ... use it ...
dws.dispose(); // Important!
```

### Slow Execution

**Problem:** Programs run slower than expected

**Solution:**
1. Use `compile()` + `run()` instead of `eval()` for repeated execution
2. Check browser console for errors
3. Profile using browser DevTools

### TypeScript Support

The npm package includes [TypeScript declarations](../../npm/typescript/index.d.ts).
Narrow the return value first, then the script outcome and the error type.

```typescript
import createDWScript from '@cwbudde/dwscript';

const dws = await createDWScript();
const result = dws.eval("var x: Integer := 'oops';");
if (result instanceof Error) {
    console.error(result.type, result.message);
} else if (result.success) {
    console.log(result.output);
} else if (result.error.type === 'CompileError') {
    console.error(result.error.line, result.error.column, result.error.source);
} else {
    console.error(result.error.message);
}
dws.dispose();
```
