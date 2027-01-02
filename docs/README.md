# go-dws documentation index

See [the work plan](../PLAN.md) for phase results and scope boundaries.
This directory explains the language, the code and the decisions behind it.

| Directory | What goes there | Maintained? |
| --- | --- | --- |
| [`guide/`](#guide-language-features) | User-facing reference for DWScript features as implemented in go-dws | yes |
| [`architecture/`](#architecture-how-the-code-is-built) | How the packages fit together, boundaries, audits | yes |
| [`decisions/`](#decisions-adrs-and-scope) | Architecture decision records and scope decisions | yes |
| [`wasm/`](#wasm) | Building and using the WebAssembly target and playground | yes |
| [`history/`](history/README.md) | Completed-work log and dated snapshots | no (append-only) |
| [`archive/`](archive/README.md) | Superseded notes, kept for their reasoning | no |

## Where the numbers come from

Status figures are generated, never hand-edited:

- `testdata/fixtures/TEST_STATUS.md` — per-category pass/fail from the Go harness (`just fixture-update`).
- `testdata/fixtures/baselines.json` — the per-category floor CI enforces.
- [Fixture inventories](../testdata/fixtures/README.md#checking-interpreter-regressions) — CI checks recorded passes and source filenames as well as counts.
- `just fixture-report` — end-to-end CLI numbers (`cmd/fixture-report`; rebuilds `bin/dwscript`, refuses a stale one).
- [`just host-check`](guide/host-units.md#inventory) — offline comparisons for the optional host libraries.
- [`just filter-check`](../testdata/fixtures/README.md#template-filter-checks) — template driver results for HTML, browser JavaScript in two profiles and compiler diagnostics.

## Guide (language features)

| File | Covers |
| --- | --- |
| [`guide/dwscript-features.md`](guide/dwscript-features.md) | Catalog of every upstream DWScript feature (the parity target list) |
| [`guide/builtins.md`](guide/builtins.md) | Built-in functions reference (`Format`, string/math/conversion helpers) |
| [`guide/control-flow.md`](guide/control-flow.md) | `break`, `continue`, `exit` semantics |
| [`guide/date-time.md`](guide/date-time.md) | `TDateTime`, `DateTimeZone`, `FormatSettings`, format specifiers |
| [`guide/exceptions.md`](guide/exceptions.md) | `try`/`except`/`finally`, `raise`, exception classes |
| [`guide/contracts.md`](guide/contracts.md) | `require`/`ensure`/`old` design-by-contract |
| [`guide/enums.md`](guide/enums.md) | Enumerated types, ordinals, scoped enums |
| [`guide/records.md`](guide/records.md) | Record instances, record type values, class members and helpers |
| [`guide/variant.md`](guide/variant.md) | Variant type semantics and `VarType` codes |
| [`guide/host-capabilities.md`](guide/host-capabilities.md) | Compile-time and runtime services for Go embedders |
| [`guide/host-units.md`](guide/host-units.md) | Optional host libraries and their offline fixture inventory |
| [`guide/global-vars.md`](guide/global-vars.md) | Process-wide global variables and global queues |
| [`guide/helpers.md`](guide/helpers.md) | Type helpers (`helper for`) |
| [`guide/interfaces-guide.md`](guide/interfaces-guide.md) | Interfaces: declaration, implementation, casting, external |
| [`guide/lambdas.md`](guide/lambdas.md) | Lambdas, anonymous methods, closures |
| [`guide/operators.md`](guide/operators.md) | Operator overloading behavior mirrored from upstream |
| [`guide/json-type-mapping.md`](guide/json-type-mapping.md) | JSON ↔ DWScript type mapping and [in-memory queries](guide/json-type-mapping.md#in-memory-json-queries) |
| [`guide/encoders.md`](guide/encoders.md) | EncodingLib encoder classes (Base64, Base32, hex, UTF-8/16, URL, HTML) |
| [`guide/error-messages.md`](guide/error-messages.md) | Error message format, positions, stack traces; DWScript wire format appendix |
| [`guide/ffi-guide.md`](guide/ffi-guide.md) | Foreign function interface quick start |
| [`guide/ffi.md`](guide/ffi.md) | Full FFI reference |
| [`guide/javascript.md`](guide/javascript.md) | Standalone JavaScript and upstream compiler profiles |
| [`guide/pascal-outlines.md`](guide/pascal-outlines.md) | Pascal source outlines and parse-only checks |
| [`guide/templates.md`](guide/templates.md) | Trusted HTML templates, includes and browser JavaScript |

## Architecture (how the code is built)

| File | Covers |
| --- | --- |
| [`architecture/interp-evaluator-steady-state.md`](architecture/interp-evaluator-steady-state.md) | **Canonical.** Package roles for `interp`/`evaluator`/`runtime`/`types`/`contracts`, ownership rules, allowed `interp` responsibilities (appendices A–C) |
| [`architecture/interp-evaluator-boundary.md`](architecture/interp-evaluator-boundary.md) | The one-way import rule `interp` ↛ `evaluator` and its single exception |
| [`architecture/audit-2026-09.md`](architecture/audit-2026-09.md) | Measured September 2026 architecture audit: sizes, dead code, import graph, type-system triplication, two compile pipelines, ranked refactoring candidates |
| [`architecture/fail-suite-audit-2026-09.md`](architecture/fail-suite-audit-2026-09.md) | Measured audit of the `*Fail` suites: every `*Fail` fixture diffed against its expectation — distance-to-passing, message-shape inventories, the invented-vocabulary list, the one-line near-misses |
| [`architecture/fail-shape-worklist-2026-09.md`](architecture/fail-shape-worklist-2026-09.md) | The whole tail of that audit's inventories: every `*Fail` message shape with the fixtures it blocks, and each spurious shape's emitting site, grouped by origin |
| [`architecture/pass-suite-audit-2026-09.md`](architecture/pass-suite-audit-2026-09.md) | Measured audit of the execution suites: the same for the suites that *run* a program — why 111 of 151 failures are one fault reported twice, and what the execution suites are actually missing |
| [`architecture/execution-suite-triage-2026-09.md`](architecture/execution-suite-triage-2026-09.md) | E10a/E10b: remaining math and small execution-suite blockers, runner corrections, ownership and exclusions |
| [`architecture/compile-stops.md`](architecture/compile-stops.md) | Compile stops: upstream's `AddCompilerStop` → `ECompileError` model, go-dws's five current stop mechanisms, the target model and its invariants |
| [`architecture/implicit-self-resolution.md`](architecture/implicit-self-resolution.md) | How identifiers and implicit `Self` resolve inside methods |
| [`architecture/token-cursor.md`](architecture/token-cursor.md) | Parser token-cursor design |
| [`architecture/comment-preservation.md`](architecture/comment-preservation.md) | Lexer/AST comment and trivia preservation |
| [`architecture/semantic-passes.md`](architecture/semantic-passes.md) | **Superseded design**: a multi-pass analyzer that was never implemented; kept as design input (see `decisions/known-divergences.md`) |
| [`architecture/benchmarking.md`](architecture/benchmarking.md) | Running benchmarks and profiling with pprof |
| [`architecture/ident-migration-guide.md`](architecture/ident-migration-guide.md) | Why and how to use `pkg/ident` for case-insensitive identifiers (see also `../pkg/ident/README.md`) |

## Decisions (ADRs and scope)

| File | Decision |
| --- | --- |
| [`decisions/v1-compatibility-target.md`](decisions/v1-compatibility-target.md) | The v1.0 compatibility target, its scope, the acceptance rules for new work and what lies outside it |
| [`decisions/out-of-scope.md`](decisions/out-of-scope.md) | Host responsibilities, excluded fixture categories and optional library checks |
| [`decisions/known-divergences.md`](decisions/known-divergences.md) | Intentional differences, working controls, open language comparisons and declined refactors |
| [`decisions/string-encoding.md`](decisions/string-encoding.md) | UTF-8-native strings (intentional divergence from UTF-16 upstream) |
| [`decisions/refcounting-design.md`](decisions/refcounting-design.md) | Reference counting for interface/object lifetimes in the runtime |
| [`decisions/var-parameters-design.md`](decisions/var-parameters-design.md) | By-reference parameters; appendix on type-alias transparency for arrays |
| [`decisions/delphi-to-go-mapping.md`](decisions/delphi-to-go-mapping.md) | How Delphi OOP concepts map onto Go structures |
| [`decisions/visitor-pattern.md`](decisions/visitor-pattern.md) | Generated type-safe AST visitor over reflection |
| [`decisions/compiler-backends.md`](decisions/compiler-backends.md) | Compiler backends (JS, WebAssembly, LLVM): one SSA IR from the analyzed AST, structuring for JS/WASM, per-backend decisions |
| [`decisions/bytecode-vm.md`](decisions/bytecode-vm.md) | Experimental bytecode VM and migration contract |
| [`decisions/formatter-style-guide.md`](decisions/formatter-style-guide.md) | Formatter profiles, source preservation, upstream examples and regression checks |
| [`decisions/formatter-ast-audit.md`](decisions/formatter-ast-audit.md) | Source positions, missing AST boundaries and formatter token checks |

## WASM

| File | Covers |
| --- | --- |
| [`wasm/BUILD.md`](wasm/BUILD.md) | Building the WebAssembly target |
| [`wasm/API.md`](wasm/API.md) | JavaScript API of the WASM module |
| [`wasm/PLAYGROUND.md`](wasm/PLAYGROUND.md) | The web playground |

## History and archive

- [`history/README.md`](history/README.md) — index of completed-work records. The most useful files are
  [`history/progress-log-2026-07.md`](history/progress-log-2026-07.md) (root causes and fixture names
  for everything closed in July 2026) and [`history/progress-log-2026-09.md`](history/progress-log-2026-09.md)
  (Phase 1 tooling: one pipeline, harness-mode CLI flags). [`history/CODEBASE_REVIEW_2026-07.md`](history/CODEBASE_REVIEW_2026-07.md)
  is the measured review that set the current priorities.
- [`archive/README.md`](archive/README.md) — superseded designs, audits, and parked backlogs
  (`CodeGenTODO.md`, bytecode VM design notes, adapter/EvalNode migration notes, fixture-failure analyses).

## Documentation outside `docs/`

| File | Covers |
| --- | --- |
| [`../README.md`](../README.md) | User-facing overview, embedding API, CLI |
| [`../AGENTS.md`](../AGENTS.md) | Repository guidelines for contributors and AI agents (`CLAUDE.md` and `GEMINI.md` include it) |
| [`../CONTRIBUTING.md`](../CONTRIBUTING.md) | Contribution workflow, parser conventions |
| [`../goal.md`](../goal.md) | Original 2025 porting charter (historical) |
| [`../testdata/fixtures/README.md`](../testdata/fixtures/README.md) | The imported DWScript fixture corpus, category by category |
| [`../pkg/ident/README.md`](../pkg/ident/README.md) | Case-insensitive identifier utilities |
| [`../internal/interp/errors/README.md`](../internal/interp/errors/README.md) | Runtime error types |
| [`../internal/interp/evaluator/USAGE_EXAMPLES.md`](../internal/interp/evaluator/USAGE_EXAMPLES.md) | Evaluator usage examples |
| [`../scripts/README.md`](../scripts/README.md) | Helper scripts |
| [`../examples/README.md`](../examples/README.md) | Embedding examples |
| [`../playground/README.md`](../playground/README.md) | Playground development |
| [`../npm/README.md`](../npm/README.md) | NPM package |

## Conventions

- A doc in `guide/`, `architecture/`, or `decisions/` must describe the code as it is. If it stops
  being true, fix it or move it to `archive/` with a banner.
- Completed work is written up once in `history/progress-log-<date>.md`. Keep its
  checked task in `PLAN.md` while the group is open; remove the checklist when
  the whole group closes.
- Do not hand-edit status numbers anywhere; link to the generated files instead.
