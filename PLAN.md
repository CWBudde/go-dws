# go-dws — Work Plan

Open work only. Finished work is written up in [`docs/history/`](docs/history/) and git keeps
the rest. Reference material is indexed in [`docs/README.md`](docs/README.md).

The interpreter has reached the [v1.0 compatibility target](docs/decisions/v1-compatibility-target.md)
in both fixture runners. Current numbers: [`TEST_STATUS.md`](testdata/fixtures/TEST_STATUS.md),
floors: [`baselines.json`](testdata/fixtures/baselines.json). Language work reopens when a new
failing fixture or user report names a specific gap, under the
[acceptance rules](docs/decisions/v1-compatibility-target.md#accepting-work).

## How to read this plan

The [review follow-up](#review-follow-up) covers correctness, source preservation, embedding
and verification. Groups 5–10 have their own implementation order. Their numbering preserves
the existing backend task IDs. Start with the critical defects and the CLI test bottleneck.

Groups 1–4 add compiler backends. The design is recorded in
[`compiler-backends.md`](docs/decisions/compiler-backends.md). Group 1 unblocks the others.
Once it is in place, groups 2, 3 and 4 run in parallel. The archived
[Stage 11 backlog](docs/archive/CodeGenTODO.md) and [JS codegen notes](docs/archive/CodeGenJSGoal.md)
are design input; their task numbering is not used.

The AST evaluator stays the reference for backend comparisons. When a review case exposes an
evaluator bug, pin the intended result first and use the corrected behavior for backend tests.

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
- [x] 1.2 Shared SSA graph, builder, verifier and dump.
  (2026-12-25, [#549](https://github.com/CWBudde/go-dws/pull/549)) — [`internal/ir`](internal/ir/) checks typed instructions, ownership,
  normal and exceptional control flow, dominance and phi inputs. Five golden
  dumps cover branches, loops, cleanup, calls, storage and literals. See
  [building and checking SSA](docs/decisions/compiler-backends.md#building-and-checking-ssa).
- [x] 1.3 Lower checked programs to verified SSA.
  (2026-12-25, [#550](https://github.com/CWBudde/go-dws/pull/550)) — [Lowering](docs/decisions/compiler-backends.md#lowering-checked-programs)
  verifies 163 scored execution fixtures, including 109 SimpleScripts. The
  corpus test tracks the first unsupported construct per source and guards
  verified paths. The evaluator and lowering use the analyzer's static
  overload bindings. See the [dispatch comparison](docs/history/progress-log-2026-12.md#2026-12-25--checked-programs-and-static-overloads-plan-13).
- [x] 1.4 Backend fixture runner and `compile --target ir`.
  (2026-12-25, [#551](https://github.com/CWBudde/go-dws/pull/551)) — [Run the backend checks](docs/decisions/compiler-backends.md#running-backend-fixtures).
  Six IR suites protect 126 passing executions and 13 matching frontend
  diagnostics by name. Shared operation tests report the unit and file
  gaps independently of fixture scores.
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

## Review follow-up

The 2026-12-24 review found failures outside the upstream corpus. The goal is to preserve
program meaning across compilation, execution, formatting and host APIs. The review's numbered
findings appear as R1–R27. Later findings are identified by topic.

| Phase | Deliverable | Start and dependencies |
| --- | --- | --- |
| [5](#5-execution-correctness) | Correct bindings, comparisons, control flow and bounds | Start immediately |
| [6](#6-types-units-and-generics) | Sound calls, unit contracts and bounded specialization | Parallel with 5, share call tests |
| [7](#7-source-integrity-and-compilation) | Safe formatting and consistent diagnostics | Protect writes first, then extend supported cases |
| [8](#8-go-embedding-and-host-services) | Isolated executions, typed FFI and reliable host I/O | Completed 2026-12-25 |
| [9](#9-wasm-interpreter-and-npm) | Instance ownership and JavaScript contracts | Independent of backend 3, coordinate with 8 |
| [10](#10-regression-tests-and-ci) | Faster tests and stronger regression detection | Start 10.1 now, add checks alongside each fix |

**Priorities.** P0 covers crashes, unbounded work, silent corruption and broken isolation.
P1 covers other high-impact correctness and integration failures. P2 covers reliability,
coverage and tooling gaps. P3 covers polish and low-priority contract corrections. Within a
phase, respect explicit prerequisites before priority order. A task marked *verify* starts
from a source inspection concern. Record the actual result before changing behavior.

**Completion rules for every task**

1. Add a named regression in the owning package first. Use the real public compile/run,
   formatting or host path for the reported input. Run the focused test with
   `go test -count=1 -run '^TestName$' ./path/to/package` and record the failing observation.
   Include a passing control. For *verify* tasks, retain a passing control if no defect exists.
2. Fix the owning implementation and rerun the focused test and phase checks. Test valid and
   rejected cases, including exact output, diagnostics, mutation and exit status where relevant.
   Keep the [evaluator boundaries](docs/architecture/interp-evaluator-steady-state.md) intact.
3. For language changes run `just fixture-check` and `just fixture-report --in-scope --list-fails`.
   Compare fixture identities in both runners before and after the change.
   Keep [intentional divergences](docs/decisions/known-divergences.md) visible. Use
   `just fixture-update` only for confirmed stable gains, following the
   [acceptance rules](docs/decisions/v1-compatibility-target.md#accepting-work).
4. Update affected examples, GoDoc and guides in the same change. Record the result in
   `docs/history/`, link the PR beside the checked task and retire the checklist when its
   group closes. Keep build caches and temporary files off the project drive.

## 5. Execution correctness

[Runtime fixes and regression results](docs/history/progress-log-2026-12.md#2026-12-24--critical-runtime-fixes)
cover 5.1, 5.2, 5.4, 5.5 and 5.7 ([#480](https://github.com/CWBudde/go-dws/pull/480)).

### Bindings and equality — ✅ DONE (2026-12-25)

- [x] 5.1 **P0 · R1 · Resolve routine names lexically.** In
  `internal/interp/runtime/execution_context.go` and `internal/interp/evaluator/user_function_helpers.go`,
  trace declaration, call and identifier lookup through `UnitEnv`. Bind program routines to
  their declaration environment. With global `i=7`, caller-local `i=8` and a global procedure
  assigning `i:=9`, the caller must print 8 and the program 9. Cover recursion, nested captures,
  methods and unit routines, including a second execution of the same compiled program.
- [x] 5.2 **P0 · R2 · Preserve object identity in array operations.** Compare two distinct
  instances of the same class with identical display strings. For `[a]`, searching for `b`
  must return −1, membership must be false and removal must leave `a` intact. Check a true
  alias as well. Replace the display-string fallback used by `runtime/helpers.go` and reconcile
  `IndexOf`, `Contains` and `Remove` in `evaluator/array_helpers.go` under `internal/interp/`.
- [x] 5.3 **P1 · R23, R24 · Share language equality across call paths.**
  (2026-12-25, [#516](https://github.com/CWBudde/go-dws/pull/516)) — `TestLanguageEquality` checks object identity across Variant boxing,
  interface views, casts and array operations. Both searches find Blue at index 1.
  Enum declarations, nil, mixed numbers, scalar conversions and overloads have controls.

### Exceptions and control flow — ✅ DONE (2026-12-25)

- [x] 5.4 **P0 · R6 · Stop counted loops on pending exceptions.** In
  `internal/interp/evaluator/visitor_statements.go`, check the outcome after every body execution.
  Increment a counter then raise on iteration one of three. Both `to` and `downto` must enter
  the handler with counter 1. Include explicit steps, nested loops and a host callback counter.
- [x] 5.5 **P0 · R7 · Propagate handler and cleanup failures.** In the same visitor, capture
  results from `finally`, typed handlers and `except ... else`. A variable-zero division in
  each must reach an outer handler. A new cleanup exception supersedes the pending exception,
  normal cleanup preserves it, and bare re-raise restores the correct exception object.
- [x] 5.6 **P1 · Consolidate statement outcomes.**
  (2026-12-25, [#517](https://github.com/CWBudde/go-dws/pull/517)) — Shared checks stop blocks, loops and calls on failure.
  `TestStatementOutcomes` covers six outcomes through nested cleanup in five loop forms.
  The [control-flow guide](docs/guide/control-flow.md#statement-outcomes) describes
  when the caller resumes and how failures interact with pending transfers.
- [x] 5.10 **P1 · Preserve class variable writes before a runtime failure.**
  (2026-12-25, [#518](https://github.com/CWBudde/go-dws/pull/518)) — `TestClassVariableWrites` checks earlier assignments after explicit
  raises and division errors, nested calls, inheritance and shadowed parameters.

### Bounds and data representation

- [x] 5.11 **P0 · Prevent host panics on casts of an empty Variant.**
  (2026-12-25, [#552](https://github.com/CWBudde/go-dws/pull/552)) — `TestEmptyVariantCasts` covers explicit and implicit
  conversions, typed storage, reassignment, nested failures and
  [empty and null values](docs/guide/dwscript-features.md#variant-functions).

- [x] 5.7 **P0 · R8 · Bound slice arithmetic.** Fix `internal/builtins/array.go` and
  `internal/interp/evaluator/{string_helpers,array_helpers}.go`. Validate the start and compare
  the count with remaining length before adding or narrowing. Both forms of
  `Copy('abcd',2,High(Integer))` must return `bcd`. Deleting from index 1 with the same count
  leaves only the first element of a two-element dynamic array. Cover array copy, empty inputs,
  zero, negative and extreme indices, including nonzero lower bounds. No Go panic may escape.
- [x] 5.8 **P1 · R22 · Use consistent string positions.**
  (2026-12-25, [#519](https://github.com/CWBudde/go-dws/pull/519)) — `TestPosCharacterPositions` checks both forms of `Pos` against
  `Copy` for repeated, absent and supplementary characters. The first `b` in
  `äbc` is at position 2 with or without offset 1, as specified by the
  [string model](docs/decisions/string-encoding.md).
- [x] 5.9 **P2 · R25 · Preserve JSON number types.**
  (2026-12-25, [#520](https://github.com/CWBudde/go-dws/pull/520)) — `TestJSONNumberRange` covers the parser and public engine.
  Out-of-range exponents raise a JSON parse error even in nested arrays and objects.
  Exact integers, finite floats and quoted numbers retain their types.

Run `go test -count=1 ./internal/interp/... ./internal/builtins ./internal/jsonvalue ./pkg/dwscript`.

## 6. Types, units and generics

[Type and generic fixes and regression results](docs/history/progress-log-2026-12.md#2026-12-24--critical-type-and-generic-fixes)
cover 6.1, 6.2, 6.4 and 6.5 ([#482](https://github.com/CWBudde/go-dws/pull/482)).

### Writable arguments and unit contracts — ✅ DONE (2026-12-25)

- [x] 6.1 **P0 · R3 · Check writable storage compatibility.** In
  `internal/semantic/{analyze_function_calls,var_arguments}.go`, reject passing an Integer
  variable to `P(var v: Float)` before execution. Keep ordinary value widening valid. Test
  variants, aliases, class hierarchies, array elements, methods, overloaded calls and delegates.
  Assert that a rejected call cannot change the caller's value or runtime type.
- [x] 6.2 **P0 · R4 · Validate complete unit signatures.** In
  `internal/semantic/unit_analyzer.go`, compare parameter modes alongside resolved types,
  parameter order and result types. An interface declaring `P(x: Integer)` and implementation
  declaring `P(var x: Integer)` must fail even when the caller passes a variable. Pin the
  constant-mutation case `const n=1; P(n)`. Check both mismatch directions for var, const
  and lazy parameters and valid overloaded implementations.
- [x] 6.3 **P1 · R20 · Match each unit implementation once.**
  (2026-12-25, [#521](https://github.com/CWBudde/go-dws/pull/521)) — `TestUnitImplementationOnce` checks that an imported unit reports
  the duplicate at its second body and a missing overload at its own declaration.
  Distinct overloads and private routines remain valid.

### Generic specialization — ✅ DONE (2026-12-25)

- [x] 6.4 **P0 · R5 · Substitute only bound type parameters.** In
  `internal/generics/clone.go`, distinguish type references from fields, locals, method names
  and qualified identifiers. For `TBox<Integer>` accessing `o.T` with `o.T=7` and
  `o.Integer=12`, require 7. Cover nested scopes, case variants and out-of-line methods.
  Verify that a second specialization leaves the original template unchanged.
- [x] 6.5 **P0 · R11 · Bound expanding specializations.** In
  `internal/generics/monomorph.go`, distinguish repeated keys from continually growing type
  arguments such as `TG<T>` containing `TG<TG<T>>`. Choose and document depth and total-work
  bounds using valid corpus measurements. Exercise small test limits in a bounded subprocess.
  Require a positioned diagnostic, deterministic termination and successful compilation of
  ordinary self-references and finite nesting. Do not rely on the runtime recursion limit.
- [x] 6.6 **P1 · R19 · Reject duplicate templates before replacement.**
  (2026-12-25, [#522](https://github.com/CWBudde/go-dws/pull/522)) — `TestGenericTemplateScope` checks the second identifier
  before specialization, including case variants and uses between declarations.
  Separate scopes keep their own template bindings.
- [x] 6.7 **P1 · R21 · Specialize templates in units.**
  (2026-12-25, [#523](https://github.com/CWBudde/go-dws/pull/523)) — `TestUnitGenericTemplates` checks private and exported
  templates, repeated imports, same-named private types, method scope,
  dependency order and repeated execution with type checking on and off.

Run `go test -count=1 ./internal/semantic ./internal/generics ./internal/units ./internal/frontend ./pkg/dwscript ./cmd/dwscript/cmd`.

## 7. Source integrity and compilation

### Protect source files first

- [x] 7.1 **P0 · R9 · Prevent destructive writes.** Refuse unsafe in-place formatting
  before opening the file for writing. Preserve the original bytes on rejection.
  [#483](https://github.com/CWBudde/go-dws/pull/483)
- [x] 7.2 **P2 · R17 · Report recursive formatting failures.** Continue through sibling
  files, return errors to the CLI and honor diff and list modes on stdin.
  [#483](https://github.com/CWBudde/go-dws/pull/483)

### Lexical diagnostics and source positions — ✅ DONE (2026-12-25)

- [x] 7.3 **P1 · R12 · Preserve independent diagnostics.** Distinguish sources, include
  occurrences, severity, kind and position while suppressing parser replays.
  [#484](https://github.com/CWBudde/go-dws/pull/484)
- [x] 7.4 **P1 · R13 · Evaluate complete conditional constants.** Evaluate supported
  expressions and prior constants in full. Diagnose unsupported values on use.
  [#484](https://github.com/CWBudde/go-dws/pull/484)
- [x] 7.5 **P1 · R14 · Distinguish embedded NUL from EOF.** Reject raw NUL at its
  source position across run, compile-only, public Parse and formatting. Keep `#0` valid.
  [#484](https://github.com/CWBudde/go-dws/pull/484)
- [x] 7.6 **P2 · R18 · Record physical token ends.** Preserve original byte spans and
  rune columns through lookahead, decoding, multiline strings and partial AST recovery.
  [#485](https://github.com/CWBudde/go-dws/pull/485)
- [x] 7.15 **P2 · Verify compound type spans.**
  (2026-12-25, [#531](https://github.com/CWBudde/go-dws/pull/531)) — `TestParse_CompoundTypeSpans` checks the complete
  name. `TestCompile_QualifiedTypeDiagnosticPosition` checks the original
  diagnostic location for constructors and array allocations.
  `TestTypeAnnotation_UnicodeEnd` distinguishes UTF-8 bytes from columns.

### Formatter round trips — ✅ DONE (2026-12-25)

Use the [style guide](docs/decisions/formatter-style-guide.md) and
[AST audit](docs/decisions/formatter-ast-audit.md) as historical inputs. Check the current
`pkg/ast` structures before adding metadata. Extend 7.1's supported cases only after the
corresponding preservation tests pass.

- [x] 7.7 **P0 · R9 · Preserve directives, includes and comments.** Keep comments,
  nested directives, includes and inactive branches between their original tokens.
  Verify both TEST configurations and refuse unsupported expression includes.
  [#486](https://github.com/CWBudde/go-dws/pull/486)
- [x] 7.8 **P0 · R9 · Preserve expression grouping.** Retain infix negation and
  explicit parentheses. Group constructed operands by precedence and associativity.
  All three styles preserve the result of `1 not in [0,2]`.
  [#487](https://github.com/CWBudde/go-dws/pull/487)
- [x] 7.9 **P1 · R15 · Encode string literals safely.**
  (2026-12-25, [#524](https://github.com/CWBudde/go-dws/pull/524)) — `TestStringLiteralRoundTrip` checks the decoded string,
  second formatting and runtime output in all three styles. Write mode
  preserves embedded zero bytes as `#0` and still rejects raw NUL input.
- [x] 7.10 **P1 · R16 · Preserve token separators.**
  (2026-12-25, [#525](https://github.com/CWBudde/go-dws/pull/525)) — `TestCompactTokenSeparators` checks parsing, stable
  printing and execution. `TestFmtWrite` writes the compact `if` program
  twice and runs it, producing `1`. Unsafe rewrites still fail validation.
- [x] 7.11 **P1 · Enforce round-trip tests.**
  (2026-12-25, [#526](https://github.com/CWBudde/go-dws/pull/526)) — `TestProgramRoundTrip` and `TestFormatRoundTrip` compare
  the reparsed expressions, execution and second formatting in every style.
  CLI tests cover previews, trivia, recursive writes and rejected files.

### CLI compilation paths — ✅ DONE (2026-12-25)

- [x] 7.12 **P1 · Reject fatal diagnostics before bytecode emission.**
  (2026-12-25, [#527](https://github.com/CWBudde/go-dws/pull/527)) — `TestCompileFatalDiagnostics` checks matching locations
  for fatal input, including a valid prefix, and verifies that compilation
  neither creates nor replaces an artifact after a frontend failure.
- [x] 7.13 **P1 · Keep semantic checks enabled for unit programs.**
  (2026-12-25, [#528](https://github.com/CWBudde/go-dws/pull/528)) — `TestCompileScript_UnitSemantics` checks signature
  mismatches, valid bytecode execution, explicit skipping and unsupported
  lowering. Bytecode preparation reuses the analyzed unit trees.
- [x] 7.16 **P1 · Reject unsafe routine calls during bytecode compilation.**
  (2026-12-25, [#529](https://github.com/CWBudde/go-dws/pull/529)) — `TestBytecodeUnsafeRoutineCalls` checks that unsupported
  routine calls fail before any output or artifact write. Explicit
  top-level calls, builtins and shadowing retain their existing behavior.
- [x] 7.14 **P2 · Document compilation modes.**
  (2026-12-25, [#530](https://github.com/CWBudde/go-dws/pull/530)) — [Compilation modes](docs/guide/error-messages.md#choosing-a-compilation-mode)
  compares the Go API and CLI. `TestCompilationModes` covers shared
  diagnostics, partial ASTs, conditional includes, unit initialization,
  hints and loading a saved program after its source changes.

Run `go test -count=1 ./internal/lexer ./internal/parser ./internal/frontend ./pkg/ast ./pkg/printer ./cmd/dwscript ./cmd/dwscript/cmd ./internal/bytecode`.

## 8. Go embedding and host services

Completed 2026-12-25. [PR #515](https://github.com/CWBudde/go-dws/pull/515)
closed 8.11 and 8.12. See the [Phase 8 history](docs/history/progress-log-2026-12.md#phase-8-go-embedding-and-host-services)
and [embedding guide](docs/guide/ffi.md).

## 9. WASM interpreter and npm

This phase covers the existing Go interpreter bridge in `pkg/wasm` and `npm/`. Group 3
tracks generated WebAssembly separately.

### Instance ownership and resource lifetime

- [x] 9.1 **P0 · Validate program ownership.** Require the original handle from
  the compiling instance. Node tests check that invalid handles trigger neither
  filesystem writes nor output callbacks, even when two instances reuse an ID.
  [#490](https://github.com/CWBudde/go-dws/pull/490)
- [ ] 9.2 **P1 · Preserve the default virtual filesystem.** Resolve the default platform
  once per engine across `pkg/dwscript/dwscript.go`, `internal/interp/new.go` and
  `internal/interp/contracts/platform_wasm.go`. In a Go-on-WASM test, write sample.txt through
  `Engine.FS()`, check Exists, then read it from a script in two successive runs. A second
  engine must have independent storage. Verify explicit JS filesystem installation and reset.
- [ ] 9.3 **P2 · Release individual compiled programs.** Extend the handle lifecycle from 9.1
  with an explicit release operation in Go, JS and `npm/typescript/index.d.ts`. After repeated
  compile/release cycles, assert the live registry returns to its initial size. Reject stale
  handles, keep other programs usable and test repeated release and whole-instance disposal.

### Startup, errors and callbacks

- [ ] 9.4 **P2 · Allow initialization retries.** In `npm/loader.js`, clear failed runtime
  initialization state. Simulate a rejected first instantiation followed by success without
  the testing reset helper. Concurrent callers must share one attempt and receive the same
  outcome. Verify a later call reuses the successful runtime.
- [ ] 9.5 **P2 · Align JavaScript errors and TypeScript declarations.** In `pkg/wasm/api.go`,
  `pkg/wasm/utils.go` and `npm/typescript/index.d.ts`, distinguish compile, runtime, argument
  and program-handle errors. Malformed source must retain CompileError through compile and
  eval. Define the failure shape for each public method, including recovered panics and
  rejected initialization. Test callbacks, returned errors, source positions and TypeScript
  narrowing. Update `npm/README.md` and affected playground consumers.
- [ ] 9.6 **P2 · Verify input callbacks end to end.** Trace registration through
  `pkg/wasm/callbacks.go` and `pkg/platform/wasm/platform.go` to console reads. Exercise both
  registration forms, strings, empty input, absent callbacks, promises and rejection in Node.
  Document and type the supported behavior. If synchronous execution cannot honor promises,
  reject unsupported input clearly and correct the declarations. Prevent silent empty input
  and blocked execution.

Run `just wasm-test-unit` and the new Go-on-WASM engine tests. Build the current interpreter
with `GOOS=js GOARCH=wasm go build -o /tmp/go-dws-review.wasm ./cmd/dwscript-wasm` and run the
Node integration suite from 10.7 against that binary using the matching Go runtime glue.

## 10. Regression tests and CI

### Test execution and fixture accounting — ✅ DONE (2026-12-24)

- [x] 10.1 **P1 · Build the CLI once per integration test process.** TestMain
  builds in a private temporary directory. Two measured project-drive runs used
  distinct paths, cleaned up and preserved the project binary.
  [#493](https://github.com/CWBudde/go-dws/pull/493)
- [x] 10.2 **P1 · Detect fixture identity swaps.** The interpreter checks 1,793
  passing filenames alongside 61 category floors. An equal-count swap exits 1
  and names both changes. Tests cover skips, renames and deterministic updates.
  [#494](https://github.com/CWBudde/go-dws/pull/494)
- [x] 10.3 **P1 · Detect missing coverage.** The harness checks 2,041 sources,
  including failures and skips. Missing suites stay selectable. New suites and
  intentional removals require [explicit registration](testdata/fixtures/README.md#registering-a-suite-or-changing-coverage).
  [#495](https://github.com/CWBudde/go-dws/pull/495)
- [x] 10.4 **P3 · Report honest percentages.** The CLI and generated status
  share one decimal place for partial scores, reserve 100% for exact completion
  and show N/A for unscored suites. All 61 rows and the total agree.
  [#497](https://github.com/CWBudde/go-dws/pull/497)
- [x] 10.5 **P2 · Review skipped tests.** Real scripts cover the six class and
  four property stubs. The interface harness requires successful parsing and
  verifies silence for the five declaration scripts without output files.
  [#496](https://github.com/CWBudde/go-dws/pull/496)
- [x] 10.11 **P2 · Verify skipped CLI array cases.** Copy, Search, Reverse and
  Sort now require successful execution and exact, independently verified output.
  All four execution and four parsing cases run without skips.
  [#498](https://github.com/CWBudde/go-dws/pull/498)
- [x] 10.12 **P3 · Check abnormal CLI test exits.** The first launch builds
  the shared CLI. Invalid selections exit 1 without building or leaving files.
  Build failures emit one diagnostic and fail the suite.
  [#499](https://github.com/CWBudde/go-dws/pull/499)

### Cross-path checks and automation

- [x] 10.6 **P1 · Exercise public concurrency in CI.** Reproduced the shared-options
  race before 8.1. All six tests from 8.1–8.3 passed ten focused race runs and the
  [CI race job](https://github.com/CWBudde/go-dws/actions/runs/51629677261/job/159585872422)
  on [#500](https://github.com/CWBudde/go-dws/pull/500).
- [ ] 10.7 **P1 · Add WASM and Node integration CI.** Extend `.github/workflows/test.yml`
  with a job using the repository Go version and Node. Run the WASM packages, the targeted
  engine test from 9.2, `just wasm-smoke` and a Node suite for 9.1 and 9.3–9.6 using
  `build/wasm/smoke-fs.mjs` as a model. Keep the launch environment within Go's limit. Verify
  an intentionally failing assertion fails the job and no checked-in binary is overwritten.
- [x] 10.8 **P2 · Test equivalent operations together.**
  (2026-12-25, [#539](https://github.com/CWBudde/go-dws/pull/539)) — `TestOperationEquivalence` checks 13 cases on both
  paths, including partial output, file contents and repeat runs. The
  [guide](docs/guide/error-messages.md#comparing-go-api-and-cli-results) explains flags
  and host facilities. Run the same applicable cases against future backends through 1.4.
- [ ] 10.9 **P2 · Add bounded Go fuzz tests.** Seed lexer and printer cases from 7.3–7.10,
  collection boundaries from 5.7, JSON numbers from 5.9 and generic nesting from 6.5.
  Check termination, valid source ranges, successful reparse for supported formatting and
  absence of host panics. Bound source size and expansion work, isolate potentially hanging
  probes and avoid executing arbitrary generated scripts. Run each target with
  `go test -run '^$' -fuzz '^FuzzName$' -fuzztime=30s ./path/to/package` and retain minimized
  regressions as deterministic seeds.
- [ ] 10.13 **P2 · Verify CLI expiration timing.** During 10.12 an in-scope
  report lost `FunctionsGlobalVars/inc_expire` once. The full report and ten
  category reruns passed. Compare both runners under a controlled host delay
  before the first `Sleep`. Coordinate with 8.10 on clock injection and keep
  normal CLI time, upstream scripts, expectations and thresholds intact.
- [x] 10.14 **P2 · Restore 32-bit test builds.**
  (2026-12-25, [#542](https://github.com/CWBudde/go-dws/pull/542)) — Both packages build. Constant folding and the focused
  execution checks pass on both architectures. See 10.16–10.19 for separate
  interpreter failures. To compare the full suites run
  `GOARCH=386 CGO_ENABLED=0 go test ./internal/semantic ./internal/interp`
  and repeat on amd64. Record any remaining architecture-specific differences.
- [ ] 10.15 **P2 · Isolate the FFI file operations test.** The `FileOperations`
  subtest of `TestFFIRealGoFunctions` writes and removes `/tmp/ffi_test_file.txt`.
  Two runs can interfere or overwrite an unrelated file. Use a private path under
  `t.TempDir()` and keep the checked script's create, read and removal assertions.
  Run two uncached copies concurrently and verify they use separate paths.
- [ ] 10.10 **P2 · Verify the complete review set.** Map each closed item to its named test
  and PR in the progress log. From a clean checkout run the commands below, the phase 9
  bridge checks and the CI race job. Report newly failing names, remaining skips, exact
  scored totals and documented divergences separately. Recheck public docs against behavior.

```bash
go vet ./...
go test -count=1 ./...
go test -count=1 -v ./internal/interp -run '^TestDWScriptFixtures$'
go run ./cmd/fixture-report --in-scope --list-fails
just test-unit
just wasm-test-unit
just wasm-smoke
```

### 32-bit runtime failures exposed by 10.14

For each item run its named reproducer on Linux 386 and amd64 with
`CGO_ENABLED=0`. Keep the same fixtures, expected output and pass floors.
Compare remaining failures to the [10.14 results](docs/history/progress-log-2026-12.md#2026-12-25--integer-constant-width-plan-1014).

- [x] 10.16 **P0 · Bound substring slices before narrowing.**
  (2026-12-25, [#543](https://github.com/CWBudde/go-dws/pull/543)) — `TestSubstringBounds` checks the [string functions](docs/guide/builtins.md#substring-bounds)
  on 386 and amd64. Both affected fixtures pass again.
- [ ] 10.17 **P1 · Preserve wide loop operands and membership.** Resolve
  `TestForStepOverflow`, `SimpleScripts/for_step_overflow` and
  `SimpleScripts/in_integer_operator2`. Keep Integer bounds, step validation,
  iteration and comparison full-width. Verify both directions at the limits
  and retain ordinal loop behavior.
- [ ] 10.18 **P1 · Preserve flag enum ordinals on 386.** In
  `SimpleScripts/enum_flags1` the flag value 4294967296 prints as zero.
  Check declaration, binding and execution through the highest supported
  flag. Preserve the existing overflow diagnostic and ordinary enum behavior.
- [ ] 10.19 **P2 · Reconcile the remaining 386 results.** Check
  `Algorithms/aes_encryption` for platform-dependent interpreter behavior
  and `TestBuiltinExp_BasicUsage` for a one-ULP difference at 1.5.
  Verify numeric accuracy on both targets and rerun the complete semantic
  and interpreter packages without exclusions.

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
- Broader formatter style work remains separate. Group 7 covers safety and preservation in the
  existing formatter.
