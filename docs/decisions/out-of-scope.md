# Out-of-Scope Features for go-dws

This document describes the limits of the language port and the
responsibilities that stay with the host. Last updated 2026-12-30.

---

## Philosophy

go-dws aims to be a **faithful port of the DWScript language** while adapting to Go's ecosystem and philosophy. However, certain features from the original DWScript are:

1. **Platform-specific** and not portable to Go
2. **Dependent on host-specific access controls**
3. **Not relevant** to scripting use cases
4. **Better served** by Go ecosystem libraries

This document lists such features and explains why they're excluded.

---

## Explicitly Out of Scope

### 1. COM/OLE Integration

**Feature**: COM Connector, OLE automation

**Why Out of Scope**:
- Windows-specific technology
- go-dws targets cross-platform use (Linux, macOS, Windows, WASM)
- COM relies on Windows registry and DLLs
- Modern Go applications use REST/gRPC for inter-process communication

**Alternative**:
- Use Go's FFI to call into Windows COM if absolutely needed
- Prefer platform-agnostic IPC mechanisms (HTTP, gRPC, message queues)

**Test Evidence**: `COMConnector/`, `COMConnectorFailure/`

---

### 2. Inline Assembly

**Feature**: `asm` blocks with NASM syntax

**Why Out of Scope**:
- Platform and architecture specific (x86/x64)
- Breaks portability (can't run on ARM, WASM, etc.)
- Go doesn't support inline assembly
- Modern CPUs and compilers make hand-optimized assembly rarely necessary

**Alternative**:
- Implement performance-critical code in Go
- If absolutely needed, use CGo to call assembly functions
- Rely on Go compiler optimizations (which are excellent)

Inside a [page script](../guide/templates.md#browser-scripts), `asm` embeds
JavaScript for the browser. Native inline assembly remains outside the port.

---

### 3. Full upstream file library

The compatibility target excludes the full upstream `FunctionsFile`
library, including directory operations. Two text file built-ins are
available through the [platform filesystem](../../README.md#filesystem-access).
`LoadTextFromFile(path)` reads a file. `SaveTextToFile(path, text)` creates
a file or replaces its contents.

**Native builds use the host filesystem by default.** Scripts can read and
overwrite files with the permissions of the host process. WASM builds
default to an in-memory filesystem. To restrict these built-ins, supply a
platform with a restricted filesystem through `dwscript.WithPlatform`.

**Test Evidence**: `FunctionsFile/`

---

### 4. Database Connectivity

**Feature**: Direct database access (SQL queries, connections)

**Why Out of Scope**:
- Security: Direct DB access allows:
  - SQL injection attacks
  - Unauthorized data access
  - Schema manipulation
  - Connection exhaustion
- Go ecosystem has excellent database libraries
- Scripts shouldn't manage connection pools

**Alternative**:
- Provide **controlled** data access via FFI
- Expose domain-specific query methods from Go
- Use repository pattern: Go provides safe queries, scripts use results

**Example Safe Pattern**:
```go
// Go provides controlled data access
script.RegisterFunction("GetUser", func(id int) User {
    // Host validates permissions, sanitizes input
    return db.GetUserByID(id)
})
```

**Test Evidence**: `DataBaseLib/`

---

### 5. Graphics/GUI Libraries

**Feature**: 2D graphics primitives, canvas operations, UI controls

**Why Out of Scope**:
- Use case specific (not general scripting)
- Go has its own GUI libraries (fyne, gio, etc.)
- Performance: Graphics should be in native code
- Portability: Different UI frameworks per platform

**Alternative**:
- If scripting UI behavior, expose UI operations via FFI
- Let Go code handle rendering, script handles logic
- Consider declarative UI (script defines UI, Go renders)

**Test Evidence**: `GraphicsLib/`, `Model3D/`

---

### 6. RTTI Direct Connectivity

**Feature**: Direct access to Delphi's Runtime Type Information system

**Why Out of Scope**:
- Delphi-specific reflection system
- Go has its own `reflect` package with different capabilities
- RTTI was used for Delphi<->DWScript integration
- Not applicable to Go<->DWScript integration

**Alternative**:
- Use Go's `reflect` package for type introspection in FFI layer
- Provide minimal RTTI for script types (TypeOf, class name, etc.)
- Design explicit type bridges rather than automatic reflection

---

### 7. Platform-Specific Libraries

**Features**:
- System info library (CPU model, OS version, etc.)
- Windows registry access
- Platform-specific APIs

**Why Out of Scope**:
- Breaks cross-platform goal
- Information leakage security concern
- Scripts shouldn't depend on platform details

**Alternative**:
- Provide minimal, safe platform info if needed (OS type, Go version)
- Abstract platform differences in Go code
- Design portable script APIs

**Test Evidence**: `SystemInfoLib/`

---

## Conditionally Out of Scope

These features *could* be added later if there's strong demand, but are currently not prioritized:

### 8. Running JavaScript inside the Go host

The [template compiler](../guide/templates.md) translates `<%pas2js … %>`
to JavaScript. Page bindings, callbacks and embedded JavaScript execute in
the browser. Embedding a JS engine in the Go host and providing general
browser or host-library bindings remain outside the scope of this feature.

The [filter checks](../../testdata/fixtures/README.md#template-filter-checks)
run trusted `JSFilterScripts` in Chromium and compare `JSFilterScriptsFail`
at compile time. Chromium is a test dependency.

---

### 9. General HTML parsing and web scraping

`HTMLFilterScripts` covers rendering trusted local templates. Server-side
`<?pas … ?>` and `<?pas= … ?>` blocks use the AST evaluator. Remote content
retrieval, web scraping, a Go-side HTML DOM and the upstream `DOMParser`
library remain outside scope. An application can supply its own services
through [registered Go functions](../guide/ffi.md#registering-functions).

---

### 10. Advanced Math Libraries

**Features**:
- Complex number arithmetic
- 3D vector/matrix operations
- Statistical functions
- BigInteger (arbitrary precision)

**Why Deferred**:
- Specialized use cases
- Go has `math/big`, `math/cmplx` for these
- Performance-critical, better in Go

**Possible Future**: Expose specific operations via FFI if needed

**Test Evidence**: `FunctionsMathComplex/`, `FunctionsMath3D/`, `BigInteger/`

---

### 11. Time Series / Tabular Data

**Features**: Time series operations, tabular data manipulation

**Why Deferred**:
- Domain-specific (data science)
- Go has better libraries (gonum, gota)
- Scripts manipulating large datasets is inefficient

**Possible Future**: Expose data operations via FFI

**Test Evidence**: `TimeSeriesLib/`, `TabularLib/`

---

## Language features and host libraries

- Generic types and lambdas are supported. See [known divergences](known-divergences.md)
  for compatibility details.
- The host suites `Linq`, `LinqJSON` and `DelegateLib` are outside the target.
- Both `AttributesFail` scripts match the expected diagnostics.
  [Attribute reflection and attachment](../guide/dwscript-features.md#attributes) remain incomplete.
- [JSON parsing and serialization](../guide/json-type-mapping.md) are built in.
- [Go host functions](../guide/ffi.md#registering-functions) registered with
  `Engine.RegisterFunction` are available to scripts without an `external`
  declaration. The upstream `External` fixture requires its own host setup.

---

## Security Model

The default native engine lets scripts access files. Restrict the platform
filesystem for the text file built-ins and review every registered Go
function separately. A callback that calls `os.ReadFile` directly bypasses
the platform filesystem.

### Capabilities Model (Future)

A future capability API could let a host grant individual permissions.

---

## Rationale Summary

| Feature Category | Reason Out of Scope |
|------------------|---------------------|
| COM/OLE | Windows-specific, use modern IPC |
| Inline Assembly | Platform-specific, not portable |
| Full upstream file library | Host-specific file access policy |
| Database Access | Security risk, connection management |
| Graphics/GUI | Use case specific, performance |
| RTTI Connector | Delphi-specific, use Go reflect |
| Platform APIs | Portability, information leakage |

---

## How to Provide "Out of Scope" Features

Use [`Engine.RegisterFunction`](../guide/ffi.md#registering-functions) to
expose specific operations from a Go library. Register the functions
before compiling the script. Check access to any files or services inside
the Go callback.

To provide an in-memory filesystem for the built-ins, pass a
`platform.Platform` whose `FS()` returns that filesystem.
The [platform tests](../../pkg/dwscript/platform_test.go) show a working example.

```go
engine, err := dwscript.New(dwscript.WithPlatform(myPlatform))
```

---

## Conclusion

These exclusions are **intentional design decisions** to keep go-dws:

✅ **Configurable** - Hosts select the filesystem and register Go functions
✅ **Portable** - Runs on any platform Go supports
✅ **Maintainable** - Focus on core language features
✅ **Flexible** - Host app provides platform-specific features via FFI

Features are only excluded when they:
- Compromise security
- Break portability
- Are better served by Go ecosystem
- Are too platform-specific

For most scripting use cases, the in-scope features + FFI provide everything needed.

---

**Document Status**: ✅ Complete - Task 8.239v finished
