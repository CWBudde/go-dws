# go-dws — Work Plan

Open work only. Finished work is written up in [`docs/history/`](docs/history/) and git keeps
the rest. Reference material is indexed in [`docs/README.md`](docs/README.md).

The interpreter has reached the [v1.0 compatibility target](docs/decisions/v1-compatibility-target.md)
in both fixture runners. Current numbers: [`TEST_STATUS.md`](testdata/fixtures/TEST_STATUS.md),
floors: [`baselines.json`](testdata/fixtures/baselines.json). Language work reopens when a new
failing fixture or user report names a specific gap, under the
[acceptance rules](docs/decisions/v1-compatibility-target.md#accepting-work).

The open work below adds compiler backends. Group 1 unblocks the others. Groups 3 and 4 can run
in parallel with group 2 once group 1 is in place. The archived
[Stage 11 backlog](docs/archive/CodeGenTODO.md) and [JS codegen notes](docs/archive/CodeGenJSGoal.md)
are design input; their task numbering is not used.

The AST evaluator stays the reference: a backend is correct when it prints what the evaluator
prints for the same fixture.

---

## 1. Shared backend groundwork

- [x] 1.1 Decide the backend architecture and record it in `docs/decisions/compiler-backends.md`.
  (2026-12-24, [#477](https://github.com/CWBudde/go-dws/pull/477)) — [decided](docs/decisions/compiler-backends.md): one shared IR lowered from
  `frontend.Result` and `SemanticInfo`, no dependency on `internal/interp` or the bytecode VM.
  - A shared, target-neutral mid-level IR lowered from the analyzed AST (archived Stage 11.1)
    versus one AST walker per backend. Three backends favour the shared IR.
  - Which semantic information the lowering reads: the frontend result and `SemanticInfo`, not
    evaluator runtime structures.
  - How backends relate to the [bytecode VM](docs/decisions/bytecode-vm.md), which stays
    experimental and is not a backend base.
- [ ] 1.2 IR package: type system, instructions and control-flow graph, builder API, verifier,
  human-readable dump. Golden tests for dumps.
- [ ] 1.3 Lower the analyzed AST to the IR for the execution suites, starting with SimpleScripts.
  The verifier must accept every lowered fixture; track which constructs are not lowered yet.
  - Record the analyzer's overload selection in `SemanticInfo` before lowering overloaded
    calls; today the choice is not stored and the evaluator selects again at run time
    ([lowering input](docs/decisions/compiler-backends.md#lowering-input)).
- [ ] 1.4 Backend fixture runner.
  - Compile a category through a backend, run the result and score it like `cmd/fixture-report`,
    with per-backend expectation lookup (JS: `.jstxt`, then `.txt`; other backends: `.txt`).
  - Per-backend floors in CI, kept separate from the interpreter's `baselines.json`.
  - CLI: a `--target` for `dwscript compile` (today it writes bytecode `.dwc` only).

## 2. JavaScript backend

- [ ] 2.1 Emitter MVP: expressions, control flow, routines, unit initialization and a minimal
  runtime; readable output (indentation, source identifiers, reserved-word mangling). Run the
  output with Node.js in tests.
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
- [ ] 2.4 Decide the string model for generated JS. JS strings are UTF-16, which differs from the
  interpreter's [UTF-8 decision](docs/decisions/string-encoding.md); record which `.jstxt`
  expectations follow from that.

## 3. WebAssembly backend

Compiles DWScript to WebAssembly modules. This is separate from [`pkg/wasm`](docs/wasm/BUILD.md),
which runs the interpreter itself in the browser.

- [ ] 3.1 Decide the target model: WasmGC versus linear memory with an own runtime (reference
  counting as in [`refcounting-design.md`](docs/decisions/refcounting-design.md)); host interface
  (WASI or JS imports); the runtime used in tests (a Go-embedded runtime keeps `go test`
  self-contained).
- [ ] 3.2 Emitter MVP from the IR, run in tests through the runtime chosen in 3.1.
- [ ] 3.3 Score on the folder list from 2.2 against `.txt` until each folder reaches ≥90 %.

## 4. LLVM backend

- [ ] 4.1 Decide the toolchain: `github.com/llir/llvm` (pure Go, emits IR text) versus CGo
  bindings to the LLVM C API; which LLVM tools CI installs; runtime library language.
- [ ] 4.2 Runtime library: strings, dynamic arrays, objects and vtables, interfaces, reference
  counting and exceptions.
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
