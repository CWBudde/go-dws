# go-dws — Work Plan

Open work only. Finished work is written up in [`docs/history/`](docs/history/) and git keeps
the rest. Reference material is indexed in [`docs/README.md`](docs/README.md).

The interpreter has reached the [v1.0 compatibility target](docs/decisions/v1-compatibility-target.md)
in both fixture runners. Current numbers: [`TEST_STATUS.md`](testdata/fixtures/TEST_STATUS.md),
floors: [`baselines.json`](testdata/fixtures/baselines.json). Language work reopens when a new
failing fixture or user report names a specific gap, under the
[acceptance rules](docs/decisions/v1-compatibility-target.md#accepting-work).

The open work below adds compiler backends; the design is recorded in
[`compiler-backends.md`](docs/decisions/compiler-backends.md). Group 1 unblocks the others.
Once it is in place, groups 2, 3 and 4 run in parallel. The archived
[Stage 11 backlog](docs/archive/CodeGenTODO.md) and [JS codegen notes](docs/archive/CodeGenJSGoal.md)
are design input; their task numbering is not used.

The AST evaluator stays the reference: a backend is correct when it prints what the evaluator
prints for the same fixture.

---

## 1. Shared backend groundwork

- [x] 1.1 Decide the backend architecture and record it in `docs/decisions/compiler-backends.md`.
  (2026-12-24, [#477](https://github.com/CWBudde/go-dws/pull/477)) — [decided](docs/decisions/compiler-backends.md): one shared IR in SSA form,
  lowered from `frontend.Result` and `SemanticInfo`, no dependency on `internal/interp` or the
  bytecode VM.
  - A shared, target-neutral mid-level IR lowered from the analyzed AST (archived Stage 11.1)
    versus one AST walker per backend. Three backends favour the shared IR.
  - Which semantic information the lowering reads: the frontend result and `SemanticInfo`, not
    evaluator runtime structures.
  - How backends relate to the [bytecode VM](docs/decisions/bytecode-vm.md), which stays
    experimental and is not a backend base.
- [ ] 1.2 IR package in SSA form: type system, instructions, basic blocks and control-flow graph
  with phi nodes, exception regions, builder API, verifier (types, dominance, phi operands),
  human-readable dump. Golden tests for dumps.
- [ ] 1.3 Lower the analyzed AST to the IR for the execution suites, starting with SimpleScripts.
  The verifier must accept every lowered fixture; track which constructs are not lowered yet.
  - Store the analyzer's overload selection per call in `SemanticInfo` before lowering
    overloaded calls; today the choice is not stored and the evaluator selects again at run time
    ([lowering input](docs/decisions/compiler-backends.md#lowering-input)).
  - Selection stays static, as upstream. List the fixtures where the evaluator's run-time
    choice (from argument value types) differs from the analyzer's, and pin and fix each as an
    evaluator divergence instead of adding run-time overload dispatch to the IR.
- [ ] 1.4 Backend fixture runner.
  - Compile a category through a backend, run the result and score it like `cmd/fixture-report`,
    with per-backend expectation lookup (JS: `.jstxt`, then `.txt`; other backends: `.txt`).
  - Per-backend floors in CI, kept separate from the interpreter's `baselines.json`.
  - CLI: a `--target` for `dwscript compile` (today it writes bytecode `.dwc` only).
- [ ] 1.5 Structured control flow for JS and WebAssembly: a shared pass that leaves SSA (phi
  nodes become variable copies) and recovers `if`, loops, `break`/`continue` and `try` regions
  from the CFG (relooper or stackifier), with a fallback for irreducible flow. Golden tests on
  the lowered fixtures from 1.3. LLVM consumes the SSA CFG directly and does not need it.

## 2. JavaScript backend

- [ ] 2.1 Emitter MVP from the structured output of 1.5: expressions, control flow, routines,
  unit initialization and a minimal runtime; readable output (indentation, source identifiers,
  reserved-word mangling). Run the output with Node.js in tests.
- [ ] 2.2 Score against upstream's JS codegen corpus. `testdata/fixtures/UJSCodeGenTests.pas`
  compiles these folders and compares the program output to `.jstxt`, falling back to `.txt`:
  Algorithms, SimpleScripts, ArrayPass, AssociativePass, BuildScripts (`.dws` drivers),
  InterfacesPass, InnerClassesPass, OverloadsPass, HelpersPass, LambdaPass,
  PropertyExpressionsPass, SetOfPass, FunctionsMath, FunctionsString, FunctionsTime,
  FunctionsVariant. It drops `array_element_var`, defines the conditionals `CONDITION` and
  `JS_CODEGEN` and uses pedantic hints. Use the non-optimized configuration
  (`.jstxt`, not `.optimized.jstxt`), as the interpreter does.
- [ ] 2.3 Feature coverage until each folder in 2.2 reaches ≥90 %: records, arrays, classes and
  inheritance, interfaces, enums and sets, exceptions, properties, lambdas and helpers
  (archived Stage 11.3 lists the mapping questions).
- [ ] 2.4 Generated JS uses native JS strings (UTF-16, as upstream; decided in
  [compiler-backends.md](docs/decisions/compiler-backends.md#backend-decisions)). Record in
  `known-divergences.md` which fixtures print differently from the interpreter's
  [UTF-8 strings](docs/decisions/string-encoding.md) on non-ASCII text, once 2.2 measures them.

## 3. WebAssembly backend

Compiles DWScript to WebAssembly modules. This is separate from [`pkg/wasm`](docs/wasm/BUILD.md),
which runs the interpreter itself in the browser.

- [x] 3.1 Decide the target model. (2026-12-24) —
  [decided](docs/decisions/compiler-backends.md#backend-decisions): WasmGC, host access through
  JS imports, modules run with Node.js in tests.
- [ ] 3.2 Emitter MVP from the structured output of 1.5, emitting WasmGC types; a JS host shim
  for output and builtins; run in tests with Node.js.
- [ ] 3.3 Score on the folder list from 2.2 against `.txt` until each folder reaches ≥90 %.

## 4. LLVM backend

- [ ] 4.1 Toolchain. Decided: `github.com/llir/llvm` emits IR text, and the runtime library is
  written in Go ([backend decisions](docs/decisions/compiler-backends.md#backend-decisions)).
  Open: how the Go runtime is built and linked with the emitted IR (TinyGo to LLVM bitcode or
  objects, or the gc toolchain with `-buildmode=c-archive`), and which LLVM tools CI installs.
- [ ] 4.2 Runtime library in Go: strings, dynamic arrays, objects and vtables, interfaces,
  reference counting and exceptions.
- [ ] 4.3 Emit IR from the shared IR, link native executables and score on the folder list
  from 2.2 against `.txt` until each folder reaches ≥90 %.

---

## Parked

Behaviour without a fixture that demands it, with what would reopen each, is listed in
[`known-divergences.md`](docs/decisions/known-divergences.md#behaviour-without-a-fixture-that-demands-it).

## Later / out of scope

- [Bytecode VM](docs/decisions/bytecode-vm.md): experimental, opt-in, unmaintained. Deleting or
  rebuilding it needs a separate owner decision.
- [Host-library bindings and the capabilities model](docs/decisions/out-of-scope.md).
- JS filter scripts (`JSFilterScripts`, `JSFilterScriptsFail`, `HTMLFilterScripts`: `<%pas2js %>`
  blocks) and upstream's optimized, smart-linked and obfuscated JS variants. These come after
  group 2.
- Formatter: the [style guide](docs/decisions/formatter-style-guide.md) and
  [AST audit](docs/decisions/formatter-ast-audit.md) are design inputs; a formatter needs its own
  tests for preserving comments and directives.
