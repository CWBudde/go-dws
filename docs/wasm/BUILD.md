# Building DWScript for WebAssembly

This document describes how to build the DWScript interpreter for WebAssembly (WASM).

## Prerequisites

- **Go 1.24** or later with WebAssembly support (see [go.mod](../../go.mod))
- **Node.js** for the Go-on-WASM and JavaScript tests (CI uses Node 22)
- **just** command runner (`cargo install just` or `brew install just`)
- **bc** calculator (for size calculations, usually pre-installed)
- **wasm-opt** (optional, for optimization): `npm install -g binaryen`

## Quick Start

Run these commands from the repository root. The build script uses Bash and `bc`.

```bash
# Build the interpreter and copy Go's runtime support
just wasm

# Show the size of the current binary
just wasm-size

# Check compilation in a temporary location
just wasm-test

# Optionally rebuild with Binaryen's wasm-opt
just wasm-opt
```

Run `just wasm-clean` when you want to delete the build directory.

## Build Modes

`just wasm` defaults to `monolithic`. The build script also accepts
`modular` and `hybrid`. Each mode sets a different Go build tag.
No source files use those tags to select features or split the interpreter
into loadable modules. All three modes produce a single WASM module
and Go's JavaScript runtime.

## Build Outputs

After building, files are placed in `build/wasm/dist/`:

```
build/wasm/dist/
├── dwscript.wasm    # Compiled WASM binary
└── wasm_exec.js     # Go WASM runtime support
```

## Build Process Details

### Manual Build

If you want to build manually without `just`:

```bash
# Set environment for WASM target
export GOOS=js
export GOARCH=wasm

# Build the binary
go build -o dwscript.wasm ./cmd/dwscript-wasm

# Copy wasm_exec.js from Go distribution
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" .
```

### Build Script

The [build script](../../build/wasm/build.sh) sets `GOOS=js GOARCH=wasm`,
passes `-ldflags=-s` to strip debug symbols and copies `wasm_exec.js`
from the Go installation that built the module.

```bash
./build/wasm/build.sh monolithic

# Request optimization if wasm-opt is installed
OPTIMIZE=true ./build/wasm/build.sh
```

## Optimization

### Using wasm-opt

With Binaryen installed, the [optimization script](../../build/wasm/optimize.sh)
runs `wasm-opt -O3` and replaces the original binary only if the result
is smaller.

```bash
# Optimize during build
just wasm-opt

# Or optimize an existing build
just wasm-optimize build/wasm/dist/dwscript.wasm
```

### Size Monitoring

The build script warns if the binary exceeds 3 MiB (3,145,728 bytes).
The warning uses the size measured before optimization and does not
fail the build. Run `just wasm-size` to measure the file on disk after
any optimization.

## Testing the Build

### Compile-Only Test

Quick test that WASM compiles without errors:

```bash
just wasm-test
```

### Browser Test

After `just wasm`, save this page as `build/wasm/dist/index.html`
alongside `wasm_exec.js` and `dwscript.wasm`.

```html
<!DOCTYPE html>
<html>
<head>
    <meta charset="utf-8">
    <title>DWScript WASM Test</title>
</head>
<body>
    <h1>DWScript WASM</h1>
    <script src="wasm_exec.js"></script>
    <script type="module">
        const go = new Go();
        const { instance } = await WebAssembly.instantiateStreaming(
            fetch("dwscript.wasm"),
            go.importObject
        );
        go.run(instance);

        const dws = new DWScript();
        if (dws instanceof Error) throw dws;
        try {
            await dws.init();
            const result = dws.eval('PrintLn("Hello from WASM!");');
            if (result instanceof Error) throw result;
            if (!result.success) throw result.error;
            console.log(result.output);
        } finally {
            dws.dispose();
        }
    </script>
</body>
</html>
```

Start a local HTTP server from the repository root with either command.

```bash
# Using Python 3
python3 -m http.server 8080 --directory build/wasm/dist

# Using Node.js
npx http-server build/wasm/dist -p 8080
```

Then open http://localhost:8080 in your browser.

### Go and Node.js integration tests

Run these commands from the repository root with `go`, `node`, `npx` and `just`
on your path. The first two exercise the Go interpreter compiled to WebAssembly.

```bash
just wasm-test-unit
just wasm-smoke
just wasm-types
```

`wasm-test-unit` runs the Go tests in `pkg/wasm` and `pkg/platform/wasm`
under Node. It also runs `TestEngine_DefaultWASMFileSystem` separately in
`pkg/dwscript` to check the lifetime of each engine's virtual files.
Go 1.24 reserves less than 8 KiB for the combined arguments, environment
and their pointers. The recipe limits the environment passed to the test
launcher so a large CI environment cannot exhaust that space.

`wasm-smoke` builds the current interpreter in a temporary location and
uses the corresponding `wasm_exec.js` from the same Go installation.
The [Node suites](../../build/wasm/) cover filesystem switching,
program ownership and release, script errors, synchronous input, npm
package imports and startup retries. The npm checks use a temporary
package. Neither recipe requires `npm install` or replaces the tracked
`npm/dwscript.wasm` and `npm/wasm_exec.js` files.

`wasm-types` checks `npm/typescript/index.d.ts` against
[`api-types.test.ts`](../../build/wasm/api-types.test.ts). It needs no WASM
build. `npx` downloads a pinned TypeScript compiler into the npm cache.

The [WASM test job](../../.github/workflows/test-wasm.yaml) runs all three
recipes on code changes. A failed assertion in any suite fails the job.

## Troubleshooting

### Build fails with "undefined: js"

Make sure you're using the correct build tags:

```bash
GOOS=js GOARCH=wasm go build ./cmd/dwscript-wasm
```

### wasm_exec.js not found

The script searches multiple locations. If it still fails:

```bash
# Find wasm_exec.js manually
find $(go env GOROOT) -name "wasm_exec.js"

# Copy manually
cp /path/to/wasm_exec.js build/wasm/dist/
```

### Binary too large

Measure the current file with `just wasm-size` and try `just wasm-optimize`.
Use `wasm-objdump -h build/wasm/dist/dwscript.wasm` to inspect section sizes.

### WASM execution errors in browser

Check browser console for errors:

- **CORS errors**: Serve via HTTP server, not `file://`
- **Memory errors**: WASM needs sufficient memory
- **Module errors**: Ensure wasm_exec.js is loaded first

## Measuring performance

Use `just wasm-size` to check the file on disk. In the browser's Network
panel, compare the transferred bytes and download time for `dwscript.wasm`
on a fresh load and a cached reload.

Use `performance.now()` before instantiation and after `await dws.init()`
to measure startup. To separate compilation from execution, time
`dws.compile(source)` once and then time repeated `dws.run(program)`
calls with the same program and inputs. Check that each run succeeds
and produces the expected output. Record the browser, device and Go
version alongside your measurements.

## CI/CD Integration

Both publishing workflows run `just wasm` and use the files from
`build/wasm/dist/`.

- [Deploy Playground](../../.github/workflows/deploy-playground.yml) copies
  the build into `_site/wasm/` for GitHub Pages.
- [Publish DWScript npm package](../../.github/workflows/npm-publish.yml)
  copies `dwscript.wasm` and `wasm_exec.js` into `npm/` before publishing.

## Next Steps

- **Web Playground**: See `docs/wasm/PLAYGROUND.md`
- **NPM Package**: See `npm/README.md`
- **JavaScript API**: See `docs/wasm/API.md`

## References

- [Go WebAssembly Documentation](https://github.com/golang/go/wiki/WebAssembly)
- [Binaryen wasm-opt](https://github.com/WebAssembly/binaryen)
- [WebAssembly Specification](https://webassembly.github.io/spec/)
