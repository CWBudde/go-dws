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

All backends share **one target-neutral mid-level IR** that is lowered from the analyzed AST.
No backend walks the AST itself.

```plain
Source → frontend (lexer, parser, semantic analyzer) → frontend.Result
       → lowering → IR → verifier
                      ├→ JavaScript emitter
                      ├→ WebAssembly emitter
                      └→ LLVM emitter
```

Why not one AST walker per backend: three walkers would each implement the language decisions
listed above, and would drift apart, as the bytecode VM did when it became a fork of the
evaluator with its own values and builtins.
With a shared IR they are lowered once, verified once and covered by one set of golden tests.
The cost is that the IR package and the lowering (PLAN 1.2 and 1.3) must exist before the
first JavaScript output runs.

The [archived Stage 11 design](../archive/CodeGenTODO.md) (its "MIR") is design input for the
IR. Its task list and numbering are not used.

## IR scope

- **Explicit**: every call names its resolved target (routine, overload, method slot or
  interface method), every implicit conversion, implicit call and default argument is spelled
  out, and every variable has a resolved type.
- **Structured into a control-flow graph** of basic blocks per routine, with exception regions
  for `try`/`except`/`finally`.
- **Target-neutral**: no JavaScript, WebAssembly or LLVM concepts. Memory management
  (reference counting, as in [`refcounting-design.md`](refcounting-design.md)) is expressed as
  IR operations, and a backend whose host has a garbage collector may drop them.
- **Checkable**: a verifier rejects malformed IR, and a readable text dump is the format for
  golden tests.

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
PLAN 1.3 records the analyzer's choice in `SemanticInfo` before it lowers overloaded calls.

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

## Open follow-up decisions

Each is decided and recorded on its own:

- PLAN 2.4: the string model of generated JavaScript (UTF-16 strings versus the interpreter's
  [UTF-8 decision](string-encoding.md)).
- PLAN 3.1: the WebAssembly target model (WasmGC or linear memory with its own runtime), the host
  interface and the test runtime.
- PLAN 4.1: the LLVM toolchain (`github.com/llir/llvm` or CGo bindings), the CI tools and the
  language of the runtime library.
