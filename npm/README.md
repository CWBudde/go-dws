# @cwbudde/dwscript

Official npm package for the DWScript interpreter compiled to WebAssembly. It bundles the Go → WASM build (`dwscript.wasm` + `wasm_exec.js`) together with a compact loader that works in both browsers and Node.js runtimes.

## Installation

```bash
npm install @cwbudde/dwscript
# or
pnpm add @cwbudde/dwscript
yarn add @cwbudde/dwscript
```

The package ships the following public files:

```
index.js          # ESM entry (exports helpers + default async factory)
index.cjs         # CommonJS bridge that proxies to the ESM loader
loader.js         # Runtime/bootstrap helper (ESM)
dwscript.wasm     # Prebuilt WebAssembly binary (rebuilt at pack time, see below)
wasm_exec.js      # Official Go WASM runtime support file
typescript/       # TypeScript declarations
examples/         # Usage samples (Node.js, React, Vue, vanilla)
```

## Quick Start (Browser)

```javascript
import { createDWScript } from '@cwbudde/dwscript';

async function run() {
  // Loads wasm_exec.js, dwscript.wasm, runs Go runtime, and calls DWScript.init()
  const dws = await createDWScript();
  try {
    const result = dws.eval('PrintLn("Hello from DWScript!");');
    if (result instanceof Error) throw result;
    if (!result.success) throw result.error;
    console.log(result.output);
  } finally {
    dws.dispose();
  }
}

run().catch(console.error);
```

Add the wasm asset to your bundler's asset pipeline. Most modern bundlers understand `new URL('./dwscript.wasm', import.meta.url)` automatically because that is what the loader uses internally. If you host the WASM file elsewhere, pass a `runtime.wasmURL` option (see below).

## Quick Start (Node.js ≥ 18)

The default export and the named `createDWScript` export refer to the
same factory. Both share the runtime with the CommonJS entry point.
Each factory call creates a separate interpreter instance.

```javascript
import createDWScript from '@cwbudde/dwscript';

const dws = await createDWScript();
const program = dws.compile('PrintLn("Node + DWScript");');
if (program instanceof Error) throw program;
try {
    const result = dws.run(program);
    if (result instanceof Error) throw result;
    if (!result.success) throw result.error;
    console.log(result.output);
} finally {
    dws.release(program);
}
```

On Node.js, the loader reads the bundled `dwscript.wasm` via `node:fs/promises`.
A remote WASM URL requires `fetch`. The Go runtime also requires global
`crypto.getRandomValues`, `performance.now`, `TextEncoder` and `TextDecoder`.
Provide any missing globals before importing the package.

## CommonJS Usage

```javascript
const { createDWScript } = require('@cwbudde/dwscript');

(async () => {
  const dws = await createDWScript();
  try {
    const result = dws.eval('PrintLn("CommonJS ready");');
    if (result instanceof Error) throw result;
    if (!result.success) throw result.error;
    console.log(result.output);
  } finally {
    dws.dispose();
  }
})().catch(console.error);
```

> **Note**: The CommonJS bridge wraps the ESM loader internally, so helper functions return Promises.

## API Surface

The Go runtime exposes a `DWScript` class that mirrors the JavaScript API described in `docs/wasm/API.md`. The npm loader keeps that surface intact and adds a few helper utilities.

### Helper exports

| Export | Type | Description |
| ------ | ---- | ----------- |
| `createDWScript(options?)` | `Promise<DWScript>` | Loads the runtime (if needed), creates a new `DWScript` instance, and calls `init()` unless `autoInit=false` |
| `ensureRuntimeReady(options?)` | `Promise<{ go, instance }>` | Boots the Go WASM runtime. Useful if you want to defer `new DWScript()` until later |
| `getDWScriptClass()` | `DWScript` constructor | Returns the global constructor registered by the Go binary |
| `isRuntimeInitialized()` | `boolean` | Whether the runtime already booted |
| `resetRuntimeForTesting()` | `void` | Clears the cached runtime handle (primarily for automated tests) |
| `version` | `string` | Package version (`0.1.0`) |

### DWScript instance

Once created, the `DWScript` instance supports the same methods documented in the Go project:

- `init(options?: { onOutput, onError, onInput, fs })` resolves to `null`
- `compile(source: string)` → `{ id, success: true }` or an `Error`
- `run(program)` → `{ success, output, executionTime, error? }`
- `release(program)` drops one compiled program and returns `null` on success
- `eval(source: string)` → same as `run`
- `on(event, callback)` for `output`, `error`, `input` returns `null` on success
- `setFileSystem(fs)` installs a host filesystem (synchronous methods only; see
  `docs/wasm/API.md`), returns `null` or an `ArgumentError`
- `version()` returns `{ version, build: 'wasm', platform: 'javascript' }`
- `dispose()` cleans up callbacks and Go handles and returns `null`

Keep the original `compile()` result for repeated `run()` calls on the same instance.
The numeric ID is local to that instance. Copies, unknown IDs and handles from
another instance return a `ProgramError`. A malformed ID returns an `ArgumentError`.
Both `run()` and `release()` return these errors directly. Check
`result instanceof Error` before using an execution result. Rejected handles
do not run a script or fire output callbacks.

The instance keeps compiled programs alive even if you drop the JavaScript
variable. Call `release(program)` after its final run. Running or releasing
that handle again returns `ProgramError`. Other handles remain usable.
Call `dispose()` once when you are finished with the instance to release
all remaining programs and callbacks.

TypeScript definitions live in `typescript/index.d.ts` and describe the helper options, runtime handles, and VFS interface.

### Reading input

The WASM bridge provides `ReadLine()` to scripts. Supply a synchronous
function through `initOptions.onInput`, `dws.init({ onInput })` or
`dws.on('input', callback)`. Each read uses the latest callback on this
instance, including when you rerun a compiled program. The prompt argument
is always `""`. An empty string is valid input.

```javascript
import createDWScript from '@cwbudde/dwscript';

const dws = await createDWScript({ initOptions: { onInput: () => 'Ada' } });
try {
    const result = dws.eval("PrintLn('Hello, ' + ReadLine());");
    if (result instanceof Error) throw result;
    if (!result.success) throw result.error;
    console.log(result.output); // "Hello, Ada\n"
} finally {
    dws.dispose();
}
```

Read failures surface as script errors. If the callback is missing, throws
or returns a non-string, an unhandled failure produces a `RuntimeError` in
`result.error`. Both execution methods run synchronously, so even resolved
Promises fail immediately. Fetch asynchronous input before running the script.

### Handling errors

The factory rejects if the runtime, constructor or instance initialization
fails. Calling `init()` directly also returns a promise. Invalid options
reject with `ArgumentError`. A recovered panic rejects with `InternalError`.
When calling `new DWScript()` directly, check for a returned `InitializationError`.

For synchronous methods check `value instanceof Error` first. Invalid
arguments return `ArgumentError`, and recovered internal failures return
`InternalError`. A failed `compile()` returns a `CompileError` directly.
For `run()` and `eval()`, check `success` next. Script failures preserve
the output produced so far and the elapsed milliseconds.

```typescript
const result = dws.eval(source);
if (result instanceof Error) {
    console.error(result.type, result.message);
} else if (result.success) {
    console.log(result.output);
} else if (result.error.type === 'CompileError') {
    console.error(result.error.line, result.error.column, result.error.message);
} else {
    console.error(result.error.type, result.error.message);
}
```

`eval()` can report either a `CompileError` or a `RuntimeError` in
`result.error`. A compiled program can report only a `RuntimeError` there.
Compilation errors include the source and, when available, the one-based
line and column of the first error. Columns count Unicode code points.

`onError` and `on('error', callback)` register the same listener. For a
failed script it receives the returned error object once, including for
`compile()`. Use one reporting path to avoid printing the message twice.
Argument and handle errors do not invoke this listener.
If an output listener throws after a successful script, the caller gets an
`InternalError`. If the script failed, exceptions from either listener
leave the script error and partial output intact.

## Runtime Options

Pass runtime options directly to `ensureRuntimeReady(options)` or use
`createDWScript({ runtime: options })`.

```javascript
await ensureRuntimeReady({
  wasmURL: 'https://cdn.example.com/dwscript.wasm',
  readyDelay: 100, // wait longer before resolving to let Go finish booting
  fetchOptions: { credentials: 'include' },
  wasmBinary: await fetch('/custom/dws.wasm').then((res) => res.arrayBuffer()),
});
```

- `wasmURL`: Absolute or relative URL for the WASM binary. Defaults to the bundled `dwscript.wasm`.
- `wasmBinary`: Preloaded bytes or `WebAssembly.Module`. Skips network/file I/O entirely.
- `fetchOptions` applies to browser downloads and is passed to custom `instantiate` hooks. The default Node.js loader ignores it.
- `readyDelay`: Milliseconds to wait after calling `go.run()`. Defaults to `50` to give Go time to register `DWScript` globally.
- `instantiate`: Optional hook to fully customize how the WebAssembly module is instantiated.

Concurrent callers share the first caller's startup attempt and options.
If instantiation fails or Go exits before the runtime is ready, callers
receive the same rejection. A later call can retry with new options.
You do not need to call `resetRuntimeForTesting()` between attempts.

After startup, calls reuse the running Go runtime and ignore additional
runtime options. Each `createDWScript()` call still creates a separate
interpreter. A failure during an individual interpreter's `init()` leaves
the shared runtime available.

## Examples

Ready-to-run snippets live in `examples/`:

- `examples/node.js` – Basic Node.js script reading DWScript output
- `examples/react.jsx` – React hook that compiles + runs code from a textarea
- `examples/vue.js` – Vue 3 component with two-way binding
- `examples/vanilla.html` – Minimal HTML page that loads the package via a bundler entry

Feel free to copy these into your project or adapt them as integration tests.

## Bundler Tips

1. **WASM asset** – Ensure your bundler copies `dwscript.wasm`. For Vite/Rollup you can add:
   ```javascript
   // vite.config.js
   export default {
     assetsInclude: ['**/*.wasm'],
   };
   ```
2. **Top-level await** – The loader avoids TLA so it works in older bundlers. Use the async helpers instead of relying on side effects.
3. **Tree shaking** – Only `wasm_exec.js` is marked as having side effects. The rest of the helpers can be tree-shaken if unused.
4. **Workers** – Because the loader relies on Go's `wasm_exec.js`, you can use it inside Web Workers by bundling the same files and calling `createDWScript()` in the worker context.

## Publishing & CI

To test the package entry points from the repository root, build a temporary
module with the matching Go runtime glue. The smoke test imports the package
by name and exercises both ES modules and CommonJS in an isolated directory.

```sh
(
    set -e
    wasm_file=$(mktemp)
    trap 'rm -f "$wasm_file"' EXIT
    GOOS=js GOARCH=wasm go build -o "$wasm_file" ./cmd/dwscript-wasm
    node build/wasm/smoke-npm.mjs "$wasm_file" "$(go env GOROOT)/lib/wasm/wasm_exec.js"
)
```

This package is meant to be published via the `npm-publish.yml` GitHub Actions workflow (see repo root). The workflow builds the WASM binary, copies it into `npm/`, and runs `npm publish --provenance` when a release tag is pushed.

### The bundled `dwscript.wasm` is a build output

`npm/dwscript.wasm` is tracked for convenience, but it is generated from the Go sources in this repository and is authoritative only for the commit that produced it. Any commit touching the interpreter or the WASM bridge leaves it behind.

So that nobody ships a stale binary, the package has a `prepare` script (`scripts/prepare-wasm.mjs`) that rebuilds `dwscript.wasm` and `wasm_exec.js` from source whenever the repository is reachable next to the package. npm runs it for exactly the cases that bypass the release workflow:

- `npm pack` and `npm publish` from a checkout
- installing the package as a Git dependency

Those runs need Go 1.24+ on `PATH`; the script fails with an explanatory message rather than packaging the tracked binary. Installs from the npm registry never run `prepare`, so ordinary consumers are unaffected, and the script no-ops when the Go sources are absent. Set `DWSCRIPT_SKIP_WASM_BUILD=1` to force it to keep the tracked binary.

## License

MIT © Christian Budde
