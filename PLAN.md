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

## Review follow-up

The 2026-12-24 review found failures outside the upstream corpus. The goal is to preserve
program meaning across compilation, execution, formatting and host APIs. The review's numbered
findings appear as R1–R27. Later findings are identified by topic.

| Phase | Deliverable | Start and dependencies |
| --- | --- | --- |
| [5](#5-execution-correctness) | Correct bindings, comparisons, control flow and bounds | Start immediately |
| [6](#6-types-units-and-generics) | Sound calls, unit contracts and bounded specialization | Parallel with 5, share call tests |
| [7](#7-source-integrity-and-compilation) | Safe formatting and consistent diagnostics | Protect writes first, then extend supported cases |
| [8](#8-go-embedding-and-host-services) | Isolated executions, typed FFI and reliable host I/O | Start isolation immediately, use 6.1 for FFI |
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

### Bindings and equality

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
- [ ] 5.3 **P1 · R23, R24 · Share language equality across call paths.** After 5.2, use the
  same identity and value rules in `internal/builtins/array.go` and
  `internal/interp/evaluator/binary_ops.go`. Distinct objects must stay unequal when boxed as
  variants. For `[Red, Blue]`, global and method searches for Blue must yield 1 and membership
  true. Include nil, same-object aliases, distinct enum types and mixed numeric controls.
  Preserve documented operator overloads and variant conversions.

### Exceptions and control flow

- [x] 5.4 **P0 · R6 · Stop counted loops on pending exceptions.** In
  `internal/interp/evaluator/visitor_statements.go`, check the outcome after every body execution.
  Increment a counter then raise on iteration one of three. Both `to` and `downto` must enter
  the handler with counter 1. Include explicit steps, nested loops and a host callback counter.
- [x] 5.5 **P0 · R7 · Propagate handler and cleanup failures.** In the same visitor, capture
  results from `finally`, typed handlers and `except ... else`. A variable-zero division in
  each must reach an outer handler. A new cleanup exception supersedes the pending exception,
  normal cleanup preserves it, and bare re-raise restores the correct exception object.
- [ ] 5.6 **P1 · Consolidate statement outcomes.** After 5.4–5.5, document how returned errors,
  pending exceptions, break, continue, exit and ordinary values interact. Share the checks
  across blocks, counted loops, `for-in`, `while`, `repeat` and routine exits. Table-test each
  signal crossing a nested `try/finally`, checking that cleanup runs once and no subsequent
  statement executes after a terminal outcome. Keep Go error conversion at the engine boundary.

### Bounds and data representation

- [x] 5.7 **P0 · R8 · Bound slice arithmetic.** Fix `internal/builtins/array.go` and
  `internal/interp/evaluator/{string_helpers,array_helpers}.go`. Validate the start and compare
  the count with remaining length before adding or narrowing. Both forms of
  `Copy('abcd',2,High(Integer))` must return `bcd`. Deleting from index 1 with the same count
  leaves only the first element of a two-element dynamic array. Cover array copy, empty inputs,
  zero, negative and extreme indices, including nonzero lower bounds. No Go panic may escape.
- [ ] 5.8 **P1 · R22 · Use consistent string positions.** In
  `internal/builtins/strings_basic.go`, make both forms of `Pos('b','äbc')` with omitted
  offset or offset 1 return 2. Passing that index to `Copy` must return `b`. Check repeated
  matches, no match and supplementary characters against the
  [string model](docs/decisions/string-encoding.md).
- [ ] 5.9 **P2 · R25 · Preserve JSON number types.** In `internal/jsonvalue/parse.go`, propagate
  conversion failures for out-of-range numbers through the public JSON error path. Parsing
  `[1e400]` must never produce `["1e400"]`. Cover finite exponents, both int64 boundaries,
  negative overflow and an explicitly quoted number that must stay a string.

Run `go test -count=1 ./internal/interp/... ./internal/builtins ./internal/jsonvalue ./pkg/dwscript`.

## 6. Types, units and generics

[Type and generic fixes and regression results](docs/history/progress-log-2026-12.md#2026-12-24--critical-type-and-generic-fixes)
cover 6.1, 6.2, 6.4 and 6.5 ([#482](https://github.com/CWBudde/go-dws/pull/482)).

### Writable arguments and unit contracts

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
- [ ] 6.3 **P1 · R20 · Match each unit implementation once.** Track matched headers during
  overload resolution. Two bodies for one exported procedure must report the duplicate at the
  second body. Include missing bodies, valid distinct overloads and private routines as controls.

### Generic specialization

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
- [ ] 6.6 **P1 · R19 · Reject duplicate templates before replacement.** Detect duplicate names
  in the same scope during collection, including case variants. A second `TBox<T>` changing
  field `V` from T to String must fail at the declaration even if the first use precedes it.
  Cover independent scopes and valid specializations of the same template.
- [ ] 6.7 **P1 · R21 · Specialize templates in units.** In `internal/frontend/units.go` and
  `internal/generics/monomorph.go`, traverse both sections of `UnitDeclaration` with correct
  visibility and dependency order. A private `TBox<T>` instantiated as `TBox<Integer>` in an
  exported routine must print 5 just as the standalone script does. Test exported templates,
  duplicate imports, same-named private templates in two units and initialization order.

Run `go test -count=1 ./internal/semantic ./internal/generics ./internal/units ./internal/frontend ./pkg/dwscript ./cmd/dwscript/cmd`.

## 7. Source integrity and compilation

### Protect source files first

- [ ] 7.1 **P0 · R9 · Prevent destructive writes.** In `cmd/dwscript/cmd/fmt.go`, refuse
  in-place output for constructs that cannot yet be preserved. Detect them before preprocessing
  discards source. Require an actionable diagnostic and byte-identical input on rejection,
  parse failure or failed validation. Exercise `-w` on temporary copies containing comments,
  includes, inactive branches, malformed strings and unsupported syntax. Update CLI help to
  describe the full risk. Keep ordinary supported files usable.
- [ ] 7.2 **P2 · R17 · Report recursive formatting failures.** Accumulate per-file errors in
  `processDirectory` while visiting the remaining files. A directory containing only
  `var i := ;` must make `fmt -r -d` exit nonzero. Test mixed directories, unchanged files and
  stdin. Make diff and list behavior on stdin explicit and test their exit codes.

### Lexical diagnostics and source positions

- [ ] 7.3 **P1 · R12 · Preserve independent diagnostics.** In `internal/lexer/diagnostics.go`,
  distinguish source, include occurrence, severity, kind and position when suppressing replayed
  diagnostics. Include a warning and an error with identical text at line 1 in separate files.
  Both must survive, compilation must fail and the script must produce no output. Rewinding
  the parser across one directive must still emit it only once.
- [ ] 7.4 **P1 · R13 · Evaluate complete conditional constants.** Replace first-integer
  tracking in `internal/lexer/directives.go` with complete evaluation for supported constant
  expressions. For `const N=1+1`, the `{$IF N=1}` branch must be inactive and N must print 2.
  Test `1_000`, signs, precedence and references to prior constants. Diagnose unsupported
  forms with a position instead of silently choosing a branch.
- [ ] 7.5 **P1 · R14 · Distinguish embedded NUL from EOF.** In `internal/lexer/lexer.go`,
  test two print statements separated by a raw zero byte. Reject invalid input at the byte
  or consume it according to the lexical rules. Never accept a truncated prefix. Cover run,
  compile-only, public Parse and formatting. Keep the legal `#0` string escape working.
- [ ] 7.6 **P2 · R18 · Record physical token ends.** In `internal/lexer/lexer.go`,
  `pkg/token/` and `internal/parser/parser.go`, capture source extents before decoding.
  Through `Engine.Parse` and `ast.Inspect`, assert that byte slices recover the complete
  identifier `é`, quoted literal `'abc'`, doubled quotes and multiline literals. Check end
  line and column after LF and CRLF, and preserve partial ASTs on syntax errors.

### Formatter round trips

Use the [style guide](docs/decisions/formatter-style-guide.md) and
[AST audit](docs/decisions/formatter-ast-audit.md) as historical inputs. Check the current
`pkg/ast` structures before adding metadata. Extend 7.1's supported cases only after the
corresponding preservation tests pass.

- [ ] 7.7 **P0 · R9 · Preserve directives, includes and comments.** After 7.6, retain original
  conditional branches, nested directives, include text and leading, trailing and inline
  comments through formatting. Run the same formatted driver with TEST defined and undefined.
  Both configurations must match their respective original output and include effects.
  Keep unsupported forms protected by 7.1.
- [ ] 7.8 **P0 · R9 · Preserve expression grouping.** In `pkg/printer/dwscript.go`, emit
  parentheses according to precedence and associativity, including synthesized unary operands.
  `PrintLn(1 not in [0,2])` must stay True. Cover nested comparisons, subtraction, division,
  unary operators and explicit grouping in every supported style.
- [ ] 7.9 **P1 · R15 · Encode string literals safely.** In `pkg/printer/printer.go`,
  round-trip `'say "hi"'`, doubled apostrophes, empty strings, Unicode, newlines and
  `'a'#0'b'`. Reparse to identical values without writing raw NUL into the source.
- [ ] 7.10 **P1 · R16 · Preserve token separators.** In both printer files, ensure compact
  output cannot join keywords, identifiers, literals or adjacent operators. Reparse and run
  `var i := 1; if i = 1 then PrintLn(i);` and require output 1.
- [ ] 7.11 **P1 · Enforce round-trip tests.** In `pkg/printer/` and
  `cmd/dwscript/cmd/fmt_test.go`, test detailed, compact and multiline output for stable
  second formatting, preserved trivia and equivalent parsed expressions. Execute deterministic
  cases before and after formatting. Include rejected writes, recursive traversal and preview
  modes. Use dedicated cases even when upstream AutoFormat has no scored expectation.

### CLI compilation paths

- [ ] 7.12 **P1 · Reject fatal diagnostics before bytecode emission.** Route
  `cmd/dwscript/cmd/compile.go` through the shared frontend used by `run.go`. For
  `PrintLn(1); {$FATAL 'stop'} PrintLn(2);`, require matching failure and location across
  compile, run, compile-only and Go Compile. Assert that no partial artifact is created and
  an existing output file remains unchanged. Include malformed literals and missing includes.
- [ ] 7.13 **P1 · Keep semantic checks enabled for unit programs.** Remove the automatic
  `hasUnits` bypass. Reuse analyzed unit metadata and 6.2's signature checks before preparing
  bytecode. Test an invalid unit, a valid supported unit and explicit skip-type-check behavior.
  Report unsupported lowering clearly. Keep the [experimental VM decision](docs/decisions/bytecode-vm.md)
  intact. Coordinate command options with 1.4.
- [ ] 7.14 **P2 · Document compilation modes.** Compare public Compile, Parse, native run,
  compile-only, formatter parsing, bytecode compile and precompiled execution. Record which
  stages each runs, including defines, includes, units, hints and type checking. Add parity
  tests in `cmd/dwscript/cmd/run_pipeline_test.go` for shared stages and explicit tests for
  deliberate differences such as partial AST recovery and loading an existing artifact.

Run `go test -count=1 ./internal/lexer ./internal/parser ./internal/frontend ./pkg/ast ./pkg/printer ./cmd/dwscript/cmd ./internal/bytecode`.

## 8. Go embedding and host services

### Per-execution ownership

- [ ] 8.1 **P0 · R10 · Isolate engine configuration.** In `pkg/dwscript/dwscript.go`, stop
  writing shared options in `runInterpreter` and `Eval`. Use per-run settings and buffers.
  Add a race test with four goroutines calling Eval ten times on one engine, separate programs
  and `io.Discard`. Repeat with nil output and distinct markers. Assert exact per-run results,
  no races and no cross-run output. Keep shared Program use outside the documented guarantee.
- [ ] 8.2 **P0 · R10 · Isolate FFI callback context.** In `pkg/dwscript/ffi.go` and
  `internal/interp/{function_calls,external_functions}.go`, remove per-call interpreter state
  from shared wrappers. Interleave two executions calling the same registered function and
  re-entering script callbacks. Each must observe only its own arguments, variables and errors.
- [ ] 8.3 **P1 · Verify remaining shared state.** Audit registry mutation, option slices,
  `SetOutput`, cached program metadata, host writers and callback lifetimes. Document which
  configuration operations require synchronization in `pkg/dwscript/doc.go`. Test all supported
  concurrent operations under the race detector and repeated sequential Run with fresh unit
  state after both successful and failed executions.

### Typed host calls

- [ ] 8.4 **P1 · Resolve registered functions during compilation.** Pass registered signatures
  from `pkg/dwscript` into `internal/frontend` and semantic lookup. A default engine registering
  `HostFn() int64` must compile and print 123 without disabling type checking. Cover methods,
  case-insensitive lookup, wrong arity, argument and return types, writable parameters from
  6.1 and variadics. Invalid calls must fail before invoking Go. Update `docs/guide/ffi-guide.md`.
- [ ] 8.5 **P1 · Marshal exact Go types.** Align registration in `pkg/dwscript/ffi.go` with
  `internal/interp/marshal.go`. Pass 5 to a parameter declared `type Units int64` and verify
  the exact Go type and returned value. Test named primitives, slices, map values, pointers,
  callbacks and variadic elements. Reject unsupported signatures at registration.
- [ ] 8.6 **P2 · Verify narrowing semantics.** Test each supported integer width at its limits
  and one step beyond. Define checked conversion behavior for arguments, callback results and
  writable parameters. Return a useful conversion error on unrepresentable inputs without
  invoking the host or partially updating references. Document the conversion table in
  `docs/guide/ffi.md`.
- [ ] 8.7 **P2 · Handle concrete Go errors.** In `handleReturnValues`, call reflection nil
  checks only for nil-capable kinds. Test a struct implementing error, an error interface,
  typed nil pointers, `(T,error)` and real host panics. Preserve the host error message as
  EHost without an internal reflection panic.

### Output, platform and documentation

- [ ] 8.8 **P2 · Specify per-run output.** Reconcile `pkg/dwscript/{options,dwscript,doc}.go`
  and examples. Decide and document default stdout forwarding, capture with nil and external
  writers and partial output on error. Test Run and Eval with default settings, a prefilled
  buffer, repeated prints of 1 then 2, and a non-buffer writer. A captured second result must
  never include earlier output or pre-existing bytes. Preserve caller-owned writer contents.
- [ ] 8.9 **P1 · Surface failed writes.** In `internal/interp/evaluator/context_methods.go`
  and the engine result path, propagate failures from Print and PrintLn. Test a writer returning
  `io.ErrClosedPipe`, a short writer and a failure after successful output. Require an error,
  unsuccessful result and the documented partial-output behavior from 8.8.
- [ ] 8.10 **P2 · R26, R27 · Use the installed clock and sleeper.** Route time reads in
  `internal/builtins/datetime_core.go` and delays in `globalvars_funcs.go` through the execution
  platform. With a fixed mid-1970 instant, require YearOf(Now) to yield 1970. Record requested
  positive delays without waiting and check zero and negative delays. Verify local and UTC
  conversions, existing fixture clock overrides and native defaults.
- [ ] 8.11 **P3 · Resolve WithTrace behavior.** Trace the option from `pkg/dwscript/options.go`
  through Run and Eval. Specify its supported modes, destination and separation from program
  output. Test enabled and disabled behavior. If tracing remains unsupported, document and
  deprecate the ineffective option explicitly while preserving source compatibility.
- [ ] 8.12 **P3 · Correct public Go documentation.** Align the minimum Go version in
  `pkg/dwscript/doc.go` with `go.mod`, distinguishing the module floor from the preferred
  toolchain. Check README and executable examples against 8.1–8.11 for concurrency, FFI,
  output, tracing and platform guarantees. Exercise the examples with default settings.

Run `go test -race -count=1 ./pkg/dwscript ./internal/interp/... ./internal/builtins ./pkg/platform/...`.

## 9. WASM interpreter and npm

This phase covers the existing Go interpreter bridge in `pkg/wasm` and `npm/`. Group 3
tracks generated WebAssembly separately.

### Instance ownership and resource lifetime

- [ ] 9.1 **P0 · Validate program ownership.** In `pkg/wasm/api.go`, bind compiled handles
  to their originating instance. Compile 42 in A and 10 in B as their first programs.
  `b.run(programFromA)` must fail without executing either script or firing output callbacks.
  Test valid handles, unknown IDs, malformed objects and disposed owners in Node.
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

### Test execution and fixture accounting

- [ ] 10.1 **P1 · Build the CLI once per integration test process.** In
  `cmd/dwscript/main_test.go`, provide a shared temporary executable through TestMain and
  migrate the repeated builds and hard-coded binary paths in `cmd/dwscript/*_test.go`.
  Preserve test exit status, clean up after the run and print compiler diagnostics on failure.
  Run `go test -count=1 ./cmd/dwscript` on the project drive twice. Verify one build per
  process, no writes to `bin/dwscript`, no shared temporary path between processes and no
  timeout increase. Record elapsed time with the filesystem and VCS settings held constant.
- [ ] 10.2 **P1 · Detect fixture identity swaps.** Extend `internal/interp/fixture_test.go`
  and the baseline update path to retain stable category and fixture identities alongside
  counts. Simulate one new pass and one regression in the same category. Fail on the lost
  pass and name both changes. Cover pass-to-skip, renames and deterministic sorted updates.
  Keep existing floors and separate backend expectations from 1.4.
- [ ] 10.3 **P1 · Detect missing coverage.** Compare expected and discovered categories in
  both directions, including empty directories, missing source files, missing baseline keys
  and legitimate newly added suites. Verify that deleting a previously passing category
  fails the normal gate. Keep focused runs usable and require an explicit baseline update
  for intentional removals. Document the procedure in `testdata/fixtures/README.md`.
- [ ] 10.4 **P3 · Report honest percentages.** In `cmd/fixture-report/main.go` and
  `internal/interp/fixture_test.go`, share the display rule for category and total scores.
  Test 1,793/1,795, 441/443, perfect scores, a single loss in a large suite and zero scored
  tests. Reserve 100% for exact completion, show unscored categories distinctly and keep
  integer threshold checks unchanged. Verify generated status and CLI output agree.
- [ ] 10.5 **P2 · Review skipped tests.** Inventory unconditional and parse-error skips in
  `internal/interp/class_test.go`, `internal/interp/evaluator/index_assignment_test.go` and
  `internal/interp/interface_reference_test.go`. Replace obsolete field-map and mock tests
  with real scripts or link equivalent active coverage before removing duplicates. Cover
  indexed, multi-index and default properties including errors. Parsing a required valid
  reference script must fail the test on regression. Document genuinely optional inputs.

### Cross-path checks and automation

- [ ] 10.6 **P1 · Exercise public concurrency in CI.** Ensure `.github/workflows/test-unit.yaml`
  runs 8.1–8.3 under `-race`. Verify with repeated focused runs using separate programs,
  synchronized host callbacks, failed executions and nil capture. Demonstrate that the
  original shared-options write is detected and supported usage is race-free after the fix.
- [ ] 10.7 **P1 · Add WASM and Node integration CI.** Extend `.github/workflows/test.yml`
  with a job using the repository Go version and Node. Run the WASM packages, the targeted
  engine test from 9.2, `just wasm-smoke` and a Node suite for 9.1 and 9.3–9.6 using
  `build/wasm/smoke-fs.mjs` as a model. Keep the launch environment within Go's limit. Verify
  an intentionally failing assertion fails the job and no checked-in binary is overwritten.
- [ ] 10.8 **P2 · Test equivalent operations together.** Add table-driven controls across
  global functions and methods, direct and boxed values, scripts and units, public API and
  CLI, and sequential executions. Reuse 5–9's cases and expected outcomes. Compare diagnostic
  phase, output, mutated state and success status. Document intentional differences in flags
  and host facilities. Run the same applicable cases against future backends through 1.4.
- [ ] 10.9 **P2 · Add bounded Go fuzz tests.** Seed lexer and printer cases from 7.3–7.10,
  collection boundaries from 5.7, JSON numbers from 5.9 and generic nesting from 6.5.
  Check termination, valid source ranges, successful reparse for supported formatting and
  absence of host panics. Bound source size and expansion work, isolate potentially hanging
  probes and avoid executing arbitrary generated scripts. Run each target with
  `go test -run '^$' -fuzz '^FuzzName$' -fuzztime=30s ./path/to/package` and retain minimized
  regressions as deterministic seeds.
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
