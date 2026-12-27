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
[`compiler-backends.md`](docs/decisions/compiler-backends.md). Group 1 provides the shared
compiler infrastructure for groups 2, 3 and 4. The archived
[Stage 11 backlog](docs/archive/CodeGenTODO.md) and [JS codegen notes](docs/archive/CodeGenJSGoal.md)
are design input; their task numbering is not used.

The AST evaluator stays the reference for backend comparisons. When a review case exposes an
evaluator bug, pin the intended result first and use the corrected behavior for backend tests.

---

## 1. Shared backend groundwork

Completed 2026-12-25. [PR #553](https://github.com/CWBudde/go-dws/pull/553)
closed 1.5. See the [Phase 1 history](docs/history/progress-log-2026-12.md#phase-1-shared-backend-groundwork)
and the [backend design](docs/decisions/compiler-backends.md).

## 2. JavaScript backend

- [x] 2.1 **Emit standalone JavaScript from structured IR.**
  (2026-12-25, [#554](https://github.com/CWBudde/go-dws/pull/554)) — `compile --target js` supports scalar expressions,
  structured control flow, routines, writable arguments and unit initialization.
  [Node.js tests and usage](docs/decisions/compiler-backends.md#javascript-output).
- [x] 2.2 **Score generated JavaScript on the non-optimized upstream corpus.**
  (2026-12-25, [#556](https://github.com/CWBudde/go-dws/pull/556)) — The [16 folders and initial scores](docs/decisions/compiler-backends.md#javascript-fixture-scores)
  cover 975 cases. CI protects 127 executions and 13 compiler diagnostics.
  Run `go run ./cmd/backend-report --target js --corpus --check`.
- [ ] 2.3 Reach at least 90% in **each** of the 16 JavaScript folders.
  - [x] 2.3a **Lower and execute the feature set from Stage 11.3.**
    (2026-12-25, [#561](https://github.com/CWBudde/go-dws/pull/561)) — 938 of 975 match, up from 140. See the [per-folder
    scores and remaining cases](docs/decisions/compiler-backends.md#feature-coverage-for-plan-23).
    - [x] Lower typed array and record storage, indexing, fields and iteration.
      Preserve static bounds, dynamic aliases, value copies and writable references.
    - [x] Implement checked built-in calls for math, text, dates and Variants.
      Verify their signatures, numeric widths, Unicode behavior and errors.
    - [x] Support enum ordinals, sets, associative arrays and their operators.
    - [x] Resolve class, interface and helper dispatch, properties, constructors,
      finalizers, ownership and inherited calls in shared IR.
    - [x] Lower exception handling, callbacks and captured environments.
    - [x] Check the 90% threshold per folder using integer counts. Keep individual
      passing names protected and inspect every residual failure.
  - [ ] 2.3b **Reconcile the remaining two thresholds with the upstream expectations.**
    - [ ] InterfacesPass needs 30/33. All five lifetime overrides omit the
      required destructor output. Preserve observable cleanup on every target.
    - [ ] FunctionsVariant needs 9/10. Resolve the conflicting representations
      of nil interfaces, populated interfaces and parsed JSON null without
      selecting output according to the test name or expected file.
    - [ ] Rerun the unmodified corpus and raise each floor after verification.
- [x] 2.4 **Measure non-ASCII output with native UTF-16 JavaScript strings.**
  (2026-12-25, [#562](https://github.com/CWBudde/go-dws/pull/562)) — The [five fixture differences](docs/decisions/known-divergences.md#non-ascii-output-in-generated-javascript)
  cover indexing, length, case conversion and French collation.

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

- [x] 4.1 **Link llir modules with a reusable Go archive.**
  (2026-12-25, [#565](https://github.com/CWBudde/go-dws/pull/565)) — The [native toolchain](docs/decisions/compiler-backends.md#native-toolchain)
  uses Go's `-buildmode=c-archive` and Clang on Linux/amd64. CI links and runs two programs
  with Clang 18 from a compiler built with cgo disabled.
- [x] 4.2 **Link the native Go runtime.**
  (2026-12-25, [#566](https://github.com/CWBudde/go-dws/pull/566)) — The [runtime](docs/decisions/compiler-backends.md#native-runtime)
  provides UTF-16 strings, shared arrays, object and interface dispatch, deterministic
  destruction and typed exceptions. CI calls compiled destructors from Go.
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
| [6](#6-types-units-and-generics) | Sound calls, unit contracts and bounded specialization | Completed 2026-12-25 |
| [7](#7-source-integrity-and-compilation) | Safe formatting and consistent diagnostics | Completed 2026-12-25 |
| [8](#8-go-embedding-and-host-services) | Isolated executions, typed FFI and reliable host I/O | Completed 2026-12-25 |
| [9](#9-wasm-interpreter-and-npm) | Instance ownership and JavaScript contracts | Completed 2026-12-25 |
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

- [x] 5.12 **P1 · Preserve exported unit storage in the evaluator.**
  (2026-12-25, [#555](https://github.com/CWBudde/go-dws/pull/555)) — Public variables keep their declaring unit across import
  orders, lifecycle blocks, caller shadowing, assignment and writable calls.
  The shared `storage/unit` test checks two runs on the API, CLI, IR and JS.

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

### Interface lifetime

- [x] 5.13 **P1 · Balance the lifetime of initialized interfaces.**
  (2026-12-25, [#568](https://github.com/CWBudde/go-dws/pull/568)) — Each binding owns one reference. Calls, casts, writable
  aliases and aggregate stores keep objects alive through their last use.
  Automatic and explicit destructors share the evaluator method scope.
  Tests cover late host releases, cycles and reentrant writes. See the
  [lifetime guide](docs/guide/interfaces-guide.md#interface-variables-and-lifetime).
- [x] 5.14 **P1 · Release references when a routine raises.**
  (2026-12-25, [#569](https://github.com/CWBudde/go-dws/pull/569)) — Owned locals, failed results and value arguments release
  on every exit. The exception owns its object through cleanup. API and
  CLI tests cover handler aliases, replacement errors, unit finalization
  and recursion limits. Escaped captures are tracked in 5.16.
- [x] 5.15 **P1 · Keep a boxed interface alive through its final Variant owner.**
  (2026-12-25, [#570](https://github.com/CWBudde/go-dws/pull/570)) — [Variant owners](docs/guide/variant.md#holding-an-interface-in-a-variant)
  release on clear, overwrite and scope exit. Repeated checked and unchecked
  runs cover returns, exceptions, snapshots, aliases and failed conversions.
- [ ] 5.16 **P1 · Keep captured variables alive after a scope exits.**
  A saved closure can still read an argument or a caught exception after
  its scope releases the object. Preserve live shared variables through
  the final closure reference on normal and exceptional exits. Check
  writes by sibling closures, shadowing, unrelated locals and cycles.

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

Completed 2026-12-25. [PR #523](https://github.com/CWBudde/go-dws/pull/523)
closed 6.7. See the [seven completed tasks](https://github.com/CWBudde/go-dws/blob/65055fabe1c3ac6a3845c94fa7d7d763a56f803d/PLAN.md#6-types-units-and-generics)
and the [regression tests for 6.1–6.7](docs/history/progress-log-2026-12.md#review-regressions-by-item).

## 7. Source integrity and compilation

Completed 2026-12-25. [PR #530](https://github.com/CWBudde/go-dws/pull/530)
closed 7.14. See the [sixteen completed tasks](https://github.com/CWBudde/go-dws/blob/65055fabe1c3ac6a3845c94fa7d7d763a56f803d/PLAN.md#7-source-integrity-and-compilation),
the [regression tests for 7.1–7.16](docs/history/progress-log-2026-12.md#review-regressions-by-item)
and the [compilation modes guide](docs/guide/error-messages.md#choosing-a-compilation-mode).

## 8. Go embedding and host services

Completed 2026-12-25. [PR #515](https://github.com/CWBudde/go-dws/pull/515)
closed 8.11 and 8.12. See the [Phase 8 history](docs/history/progress-log-2026-12.md#phase-8-go-embedding-and-host-services)
and [embedding guide](docs/guide/ffi.md).

## 9. WASM interpreter and npm

Completed 2026-12-25. [PR #537](https://github.com/CWBudde/go-dws/pull/537)
closed 9.6 with synchronous input through the WASM interpreter bridge.
See the [Phase 9 history](docs/history/progress-log-2026-12.md#phase-9-wasm-interpreter-and-npm)
and [JavaScript API](docs/wasm/API.md). Group 3 tracks generated WebAssembly separately.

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
- [x] 10.7 **P1 · Add WASM and Node integration CI.**
  (2026-12-25, [#538](https://github.com/CWBudde/go-dws/pull/538)) — [`test-wasm`](https://github.com/CWBudde/go-dws/actions/runs/51734994978/job/159932603442)
  runs the WASM packages, the engine test and five Node suites.
  Running the workflow steps locally also confirmed that
  an intentionally failing assertion fails the job and no checked-in binary is overwritten.
- [x] 10.8 **P2 · Test equivalent operations together.**
  (2026-12-25, [#539](https://github.com/CWBudde/go-dws/pull/539)) — `TestOperationEquivalence` checks 13 cases on both
  paths, including partial output, file contents and repeat runs. The
  [guide](docs/guide/error-messages.md#comparing-go-api-and-cli-results) explains flags
  and host facilities. Run the same applicable cases against future backends through 1.4.
- [x] 10.9 **P2 · Add bounded Go fuzz tests.**
  (2026-12-25, [#540](https://github.com/CWBudde/go-dws/pull/540)) — Five [fuzz targets](CONTRIBUTING.md#bounded-fuzz-tests)
  cover lexer ranges, formatting, collection bounds, JSON numbers and generic
  expansion. Each passed a 30-second mutation run. Keep future minimized
  regressions as deterministic seeds.
- [x] 10.13 **P2 · Verify CLI expiration timing.**
  (2026-12-25, [#541](https://github.com/CWBudde/go-dws/pull/541)) — Reproduced early expiration during a 5 ms host delay.
  [Both runners](testdata/fixtures/README.md#expiration-fixture-clock) now
  run `inc_expire` on a private platform clock and store. This keeps
  normal CLI time, upstream scripts, expectations and thresholds intact.
- [x] 10.14 **P2 · Restore 32-bit test builds.**
  (2026-12-25, [#542](https://github.com/CWBudde/go-dws/pull/542)) — Both packages build. Constant folding and the focused
  execution checks pass on both architectures. See 10.16–10.19 for separate
  interpreter failures. To compare the full suites run
  `GOARCH=386 CGO_ENABLED=0 go test ./internal/semantic ./internal/interp`
  and repeat on amd64. Record any remaining architecture-specific differences.
- [x] 10.15 **P2 · Isolate the FFI file operations test.**
  (2026-12-25, [#547](https://github.com/CWBudde/go-dws/pull/547)) — `TestFFIRealGoFunctions/FileOperations` gets its file name
  from a registered Go function backed by `t.TempDir()`. The checked script
  still verifies creation, contents and removal.
  Run two uncached copies concurrently and verify they use separate paths.
- [x] 10.10 **P2 · Verify the complete review set.**
  (2026-12-25, [#548](https://github.com/CWBudde/go-dws/pull/548)) — The clean integration of #516–547 on #515 passed both
  fixture gates, the race job and the WASM bridge checks. See the [regression
  map and results](docs/history/progress-log-2026-12.md#2026-12-25--review-verification-plan-1010).
  The [combined check through #572](docs/history/progress-log-2026-12.md#combined-verification-through-pr-572)
  covers the 80 review items, the 10.18 follow-up, all three compiler targets
  and the fixes for the ten findings raised on the PRs.
  Checklists stay visible while the individual PRs are open. To repeat the
  integration checks, run the following from the combined checkout.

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
- [x] 10.17 **P1 · Preserve wide loop operands and membership.**
  (2026-12-25, [#544](https://github.com/CWBudde/go-dws/pull/544)) — [Loop bounds and set membership](docs/guide/control-flow.md#integer-bounds-and-steps)
  pass at both Integer limits on Linux 386 and amd64.
- [x] 10.18 **P1 · Preserve flag enum ordinals on 386.**
  (2026-12-25, [#545](https://github.com/CWBudde/go-dws/pull/545)) — [Flag declarations](docs/guide/enums.md#flag-enumerations),
  bindings and execution preserve bits 0–62. All 386 fixture results match amd64.
- [x] 10.19 **P2 · Reconcile the remaining 386 results.**
  (2026-12-25, [#546](https://github.com/CWBudde/go-dws/pull/546)) — `TestUnsignedWordMembership` and `TestBuiltinExp_BasicUsage`
  verify the [cross-platform results](docs/history/progress-log-2026-12.md#2026-12-25--386-and-amd64-parity-plan-1019).
  Both complete packages pass and all fixture identities agree.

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
