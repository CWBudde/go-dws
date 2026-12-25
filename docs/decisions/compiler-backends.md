# Compiler Backends

**Status:** Adopted. Implementation is open work in [`PLAN.md`](../../PLAN.md) groups 1–4.

## Context

go-dws will compile DWScript to three targets: JavaScript, WebAssembly and native code through
LLVM. Today the AST evaluator is the only production engine. The
[bytecode VM](bytecode-vm.md) is experimental and unmaintained. No code generator exists.

Every target has to make the same language decisions: overload selection, implicit calls of
parameterless routines, property reads and writes, helper receivers, default parameters,
by-reference parameters, unit-qualified names and compile-time conditionals. The evaluator
resolves several of these at run time. A compiler has to fix all of them before it emits
anything.

## Decision

All backends share **one target-neutral mid-level IR in SSA form** that is lowered from the
analyzed AST. No backend walks the AST itself.

```plain
Source → frontend (lexer, parser, semantic analyzer) → frontend.Result
       → lowering → SSA IR → verifier
                          ├→ structuring (out of SSA, control-flow recovery)
                          │     ├→ JavaScript emitter
                          │     └→ WebAssembly emitter
                          └→ LLVM emitter
```

Why not one AST walker per backend: three walkers would each implement the language decisions
listed above, and would drift apart, as the bytecode VM did when it became a fork of the
evaluator with its own values and builtins.
With a shared IR they are lowered once, verified once and covered by one set of golden tests.
The cost is that the IR package and the lowering (PLAN 1.2 and 1.3) must exist before the
first JavaScript output runs. After that, the three backends are developed in parallel.

The [archived Stage 11 design](../archive/CodeGenTODO.md) (its "MIR") is design input for the
IR. Its task list and numbering are not used.

## IR scope

- **Explicit**: every call names its resolved target (routine, overload, method slot or
  interface method), every implicit conversion, implicit call and default argument is spelled
  out, and every variable has a resolved type.
- **SSA control-flow graph**: basic blocks per routine, values in static single assignment
  form with phi nodes, and exception regions for `try`/`except`/`finally`. LLVM consumes this
  form directly.
- **Structuring for JS and WebAssembly**: neither has `goto`, so one shared pass leaves SSA
  (phi nodes become variable copies) and recovers `if`, loops, `break`/`continue` and `try`
  from the graph (relooper or stackifier), with a fallback for irreducible flow. Both emitters
  read its output, not the raw CFG.
- **Target-neutral**: no JavaScript, WebAssembly or LLVM concepts. Memory management
  (reference counting, as in [`refcounting-design.md`](refcounting-design.md)) is expressed as
  IR operations. A backend whose host has a garbage collector may drop only bookkeeping without
  an observable effect. When the last reference to an object is released, the runtime calls
  its `Destroy` (`internal/interp/runtime/refcount.go`), so every backend keeps that release
  and its destructor call at the same point, also on JavaScript and WasmGC.
- **Checkable**: a verifier rejects malformed IR (types, dominance, phi operands), and a
  readable text dump is the format for golden tests.

## Lowering input

The lowering reads only the frontend's result:

- `frontend.Result` (`internal/frontend/result.go`): `Program`, `SemanticInfo`, `UnitRegistry`
  and the diagnostics. Lowering runs only when the result has no fatal diagnostics.
- `*ast.SemanticInfo` (`pkg/ast/metadata.go`): the resolved types, enum element bindings,
  property-read bindings, implicit record writers, resolved indexed properties, callable-read
  kinds (implicit call, method reference, method member), helper receivers, unit routines and
  receivers, default-namespace reads, conditional defines and folded predicates.
- The type model in `internal/types`.

It does **not** read `internal/interp` or its runtime structures. Where `SemanticInfo` does not
record a decision, the semantic analyzer is extended to record it. The lowering does not repeat
the analysis.

A known gap of this kind: `SemanticInfo` does not record which overload a call selects.
`internal/semantic/overload_resolution.go` resolves overloads for diagnostics, and the
evaluator selects again at run time (`internal/interp/evaluator/overload_resolution.go`).
The analyzer stores its selection per call in `SemanticInfo` (PLAN 1.3) before overloaded
calls are lowered.

Overload selection in the IR is static, as in upstream DWScript, which resolves overloads at
compile time from the declared argument types. Virtual methods are the only run-time dispatch.
The evaluator selects some overloads from the run-time types of the argument values (for
example an object's actual class). Where its choice differs from the analyzer's, the
difference is an evaluator divergence: it is pinned against upstream and fixed in the
evaluator, and the IR gets no run-time overload dispatch.

## Relation to the bytecode VM and `pkg/wasm`

- The bytecode VM is not a backend base. The IR does not depend on `internal/bytecode`, and
  the VM keeps the status set out in [`bytecode-vm.md`](bytecode-vm.md).
- `dwscript compile` writes bytecode `.dwc` files today. It keeps that as its default until the
  backend fixture runner (PLAN 1.4) adds a `--target` option.
- [`pkg/wasm`](../wasm/BUILD.md) compiles the interpreter itself to WebAssembly for the
  browser. The WebAssembly backend compiles DWScript programs to modules and shares no code
  with it.

## Consequences for the backends

- A backend is correct when its compiled program prints what the evaluator prints for the same
  fixture (JavaScript: `.jstxt`, then `.txt`; the other backends: `.txt`).
- Backends consume verified IR only. A construct the lowering cannot handle yet is reported as
  "not lowered", never emitted partially.
- Backend fixture floors are kept separate from the interpreter's
  [`baselines.json`](../../testdata/fixtures/baselines.json).

## Backend decisions

- **JavaScript strings** (PLAN 2.4): generated code uses native JS strings, which are UTF-16 as
  in upstream DWScript and its `.jstxt` expectations. On non-ASCII text, `Length`, indexing and
  `Copy` can therefore differ from the interpreter's [UTF-8 strings](string-encoding.md). Such
  fixtures are recorded as backend divergences, not worked around in the runtime.
- **WebAssembly** (PLAN 3.1): modules use WasmGC, so objects, strings and arrays are managed by
  the engine and no allocator is shipped. Host access (output, time, builtins that need the
  host) goes through JS imports. Tests run modules with Node.js, which the JavaScript backend
  needs anyway.
- **LLVM** (PLAN 4.1): IR text is emitted with `github.com/llir/llvm`, so the compiler builds
  without CGo. The runtime library (strings, dynamic arrays, objects, interfaces, reference
  counting, exceptions) is written in Go. Use the standard Go compiler's
  `-buildmode=c-archive` and Clang as the [native linker driver](#native-toolchain).

## Native toolchain

The initial target is Linux on amd64. The [toolchain package](../../internal/backend/llvm/toolchain/)
has two build steps. The compiler constructs an `llir/llvm` module in Go.
It can run with `CGO_ENABLED=0`. A separate Go build enables cgo for a
runtime package with a small exported C ABI. This keeps Go's garbage
collector, standard library and compiler available to the runtime without
requiring a second Go toolchain.

1. `BuildRuntime` builds an archive and its C header in a private directory.
   The caller keeps that directory alive and can reuse the archive across
   independent links. C ABI declarations must match the generated header.
   Keep Go-managed references in the runtime and exchange fixed-width
   integers or handles across calls.
2. `Archive.Link` writes `program.ll` to a new directory and invokes Clang
   with the IR, archive and system libraries. Clang handles code generation,
   startup objects and the system linker. The result is a native executable
   with the Go runtime linked in. It still uses system libraries. The caller
   owns all build directories and can inspect the IR on a failed link.

The [CI job](../../.github/workflows/test-llvm.yaml) installs Clang 18 and
the system build tools on Ubuntu 24.04. A developer with Go and Clang on
`PATH` can run the same integration test from the repository root.

```sh
CGO_ENABLED=0 go test -count=1 -tags=llvm -v ./internal/backend/llvm/...
```

The test emits two modules, links them against one small test archive,
then executes both outside the build directory. It verifies a signed
integer larger than 2⁵³ in both directions and checks that a missing
entry point produces a link diagnostic. Ordinary Go tests cover argument
validation and cancellation without requiring Clang.

## Native runtime

The compiler embeds [Go runtime sources](../../internal/backend/llvm/rt/)
and the [C archive entry points](../../internal/backend/llvm/bridge/).
`llvm.BuildRuntime` extracts them into a private module with the standard
library and the shared identifier comparison. It disables workspace
discovery, so a script's directory cannot supply the runtime. Only
the build requires Go and Clang.

Each executable runs one program on a single thread. At startup it supplies
the ABI version, type layouts, globals, routine signatures, virtual slots
and a callback into its compiled functions. The runtime validates these
declarations before allocating globals. Method lookup uses the signature
and slot on the most derived class, then walks its parents. A class and its
interface views share the same object and reference count.

The [LLVM declarations](../../internal/backend/llvm/abi.go) use 32-bit
indices and 64-bit words. Integers and floating-point values cross as raw
bits. All other references use temporary handles into a table of Go roots.
Zero is nil. A routine reserves a slot for each reference-valued definition
and reuses it on each loop iteration. Phi inputs move together. On return
the caller gets a fresh binding and the callee's slots are cleared. Native
code may borrow an argument buffer for a synchronous callback only.

Strings use UTF-16 code units, including unpaired surrogates. Records and
static arrays copy by value. Dynamic arrays share storage and element
addresses follow the current index through resizes. Go reclaims memory.
Explicit retain and release operations separately govern DWScript
destructors. The last release invokes the nearest destructor and releases
owned fields even when it raises. The runtime keeps a pending exception
until the compiled handler takes it. Rethrowing preserves the original
object and position. An unhandled exception yields exit code 1 and a
JSON diagnostic on standard error.

Typed handlers use class IDs for script-defined exceptions. For built-in
faults they look up the class name without regard to case and follow its
declared ancestors in each unit. A root `Exception` handler catches a built-in
fault if the program omitted its concrete class from the layout. A
recursion error reports the caller's position at the rejected call.

An owning field or array element acquires and stores its replacement
before releasing the old value. This lets a destructor resize the array,
assign the same field again or raise an exception without leaving a stale
write behind. An inline assignment publishes every leaf before calling
any destructor. Each cleanup keeps the list of releases still due, even
when a callback changes the underlying storage.

The initial limits are 1,024 nested script calls, 1,024 levels of inline
layout and 1,048,576 cells per array, instance or global storage area.
Nested inline cells count toward the allocation limit. A native frame may
use up to 1,048,576 temporary slots with an aggregate root limit of about
four million. Programs raising an allocation or recursion error can catch
it in script code. Invalid static layouts fail initialization.

`TestNativeABI` compares the LLVM function types with every exported Go
signature. `TestRuntimeLink` links two modules with the production archive.
Both recover from an invalid index, raise and inspect a typed exception,
then shrink an array of interfaces to invoke a compiled destructor. One
rethrows the original bounds exception. The
test checks stdout including a NUL and a supplementary character, exit
status and the source location on stderr.
