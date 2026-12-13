# go-dws — Work Plan

Work is split into phases → tasks → subtasks. Keep completed tasks checked while their
subphase is open, so progress stays visible. When the whole subphase closes, remove its
checklist and retain the write-up in `docs/history/progress-log-<date>.md`. The completed
1.3 checklist is retained as a Phase 1 milestone checkpoint. Documentation index:
[`docs/README.md`](docs/README.md).

## v1.0 compatibility review · 2026-12-13

- [x] Both runners exceed 90% in all 39 scored in-scope categories.
- [x] All scored in-scope compile-only fixtures match their expected diagnostics.
- [x] Review Phase 6 scope and retain the documented exclusions.

Both fixture runners enable [DWScript compatibility](docs/history/progress-log-2026-12.md#dwscript-compatibility-checks)
for every category. They agree on **1,793 of 1,795** scored in-scope fixtures
(99.9%), with 26 skips. The two failures are `SimpleScripts/for_in_str` and
`for_in_str2`. Both remain scored under the [UTF-8 decision](docs/decisions/string-encoding.md).
The full corpus includes excluded host suites and has a [separate score](testdata/fixtures/TEST_STATUS.md).

| Suite | Passed / scored |
| --- | ---: |
| FailureScripts | 529 / 529 |
| LambdaFail | 6 / 6 |
| BuildScripts | 49 / 49 |
| [Memory](docs/history/progress-log-2026-12.md#memory-fixture-host) | 13 / 13 |
| ArrayPass | 115 / 115 |
| SimpleScripts | 441 / 443 |

Ordinary CLI and Go API use keeps the extensions enabled by default.
Without compatibility checks the same corpus passes 1,785 of 1,795.
Keep comparing failing names when updating floors. Reopen language work
when a new failure or user report identifies a specific gap.

### v1.0 goals and completion rules

- Reach **≥90% per scored in-scope category** in both runners, comparing fixture names
  as well as counts. Use integer counts (`10 × passed ≥ 9 × scored`). Exclude skips and
  [host-library suites](docs/decisions/out-of-scope.md) as defined by
  `cmd/fixture-report/main.go`. AutoFormat and External have no scored fixtures.
- Pursue exact diagnostics for FailureScripts and all in-scope `*Fail` suites.
  [Documented divergences](docs/decisions/known-divergences.md) remain visible in scores.
  Reopen only on new evidence.
- Keep one production type model, evaluator and compile pipeline. Label experimental
  API and CLI modes explicitly. CI enforces per-category pass-count floors in
  [baselines.json](testdata/fixtures/baselines.json). A swap within a category can escape it.
- **Behavior changes** start with a named failing fixture or measured shape. Pin the
  failure through the real compile/run path first. Close when the named fixtures pass
  with the complete expected output in both runners and no new failures. New contexts
  without evidence stay parked. **Refactors** require unchanged behavior, passing
  real-path controls and removal of the specified duplication.
- **Measurement** ends with named targets or a documented reason to park. Unnamed
  contexts in 1.5–1.7 are measurement only. A passing control alone cannot justify
  expanding a feature. Keep completed entries concise and link the PR or evidence.
- Ratchet stable gains with `just fixture-update`. Inspect the diff for unrelated changes
  and repeat any inconsistent results before accepting it. See
  [fixture workflow](testdata/fixtures/README.md#working-on-a-failing-fixture) and
  [full-corpus status](testdata/fixtures/TEST_STATUS.md).

Unqualified diagnostic fixtures are in FailureScripts unless the section names another suite.

---

## Phase 1 — Diagnostic vocabulary

Use the [September worklist](docs/architecture/fail-shape-worklist-2026-09.md) to locate
emitting sites. Regenerate shapes before choosing a batch. Check severity, position,
order and recovery alongside wording.

### 1.3 `Cannot assign "X" to "Y"` — completed

This completed checklist is retained as a Phase 1 milestone checkpoint. Details and validation:
[`September progress log`](docs/history/progress-log-2026-09.md) and
[`October progress log`](docs/history/progress-log-2026-10.md).

- [x] For-in assignment diagnostics.
  - [x] Anchor related-class narrowing at `do` (`for_in_subclass`).
  - [x] Report `Cannot assign` for narrowing; retain type pairs for unrelated
    classes (`for_in1`, `for_error4`).
- [x] Scalar/interface assignment anchors and field-backed properties.
  - [x] Use RHS positions for ordinary scalar/interface mismatches (`assign_error`,
    `coalesce_class`, `assign_obj_from_intf`, `interface_inheritence2`).
  - [x] Treat field-backed writers as assignments; preserve method-backed setter
    argument diagnostics, including inherited and implicit `Self` paths.
- [x] Class-to-interface assignment wording (`assign_intf_from_obj`,
  `assign_intf_from_intf`): conversion sentence at `:=`, using the declared source type.
- [x] Multidimensional allocation diagnostics (`multi_dim_dyn_array1`).
  - [x] Check every dimension and retain the nested array type during recovery.
  - [x] Anchor allocation mismatches at `[`, including after whitespace/comments
    and through field/property/indexed assignment paths.
- [x] Array constructors and constant recovery.
  - [x] Preserve constructor types and assignment anchors (`array_assign_error3`).
  - [x] Accept empty constant constructors for typed dynamic arrays without
    weakening element-type invariance or sharing mutable constant storage.
  - [x] Check RHS types after read-only constant-array writes; preserve bounds and
    parser recovery (`array_const`).
- [x] Compound operator diagnostics (`assign_op_incompatible`).
  - [x] Validate both operand types and report `Incompatible operands` at the operator.
  - [x] Retain the additional assignment mismatch where recovery requires it.
  - [x] Preserve RHS assignment conversion for registered operators; stop after
    missing class operators and retain function-name operator dispatch.
  - [x] Convert numeric Variant operands before execution; preserve targets and
    original exceptions when conversion raises, without repeating the converter.
- [x] Routine-pointer assignment recovery (`func_ptr1`).
  - [x] Keep accepted references; read rejected bare routines as calls.
  - [x] Preserve call-result types after arity errors and report valueless RHS assignments.
  - [x] Report pointer-target operand/type errors in the expected child-first order.
  - [x] Invoke named and pointer factories once through assignments and typed
    initializers, including var/lazy parameters; preserve returned references,
    original exceptions and destinations without caching lazy reads.
  - [x] Retain dynamic-array slot diagnostics through implicit array factories
    and preserve compound-call recovery.
  - [x] Preserve exceptions through forwarded lazy expressions and stop coalesce
    fallback after a raised supplier.
- [x] M Enum binding (`enums9`, `enums10`).
  - [x] Keep enumeration mismatch anchors at `:=` (compile-path regression test).
  - [x] Match duplicate-preserving, sorted local lookup by midpoint: `enums9`
    selects `TEnum1.Hello`, while `enums10` selects `TEnum2.Hello`.
  - [x] Register source types, aliases, routines and unit entries in source order;
    include the program's `Default`, `Internal` and `System` entries without
    counting their builtin members or synthetic runtime bindings as local entries.
  - [x] Record immutable enum-constant bindings per expression, including source
    scope snapshots for deferred bodies, so runtime lookup cannot change them.
  - [x] Retain qualified values, element deprecation metadata, case-insensitive
    duplicates and lexical shadowing in the analyzer and evaluator.
- [x] M Cast diagnostics and recovery.
  - [x] Preserve invalid RHS expressions and recover cast result types (`as_error`).
  - [x] Match object/class-reference checks and metaclass cast types (`object_relops`).
  - [x] Preserve AS anchors and compiler stops without spurious later diagnostics.
- [x] M Record metatypes (`record_meta`).
  - [x] Distinguish record type values and aliases from record instances in semantic typing.
  - [x] Preserve record static-member/helper dispatch through inferred metatype values.
  - [x] Canonicalize runtime record aliases and classify metatypes consistently in
    language-type and overload resolution, with deliberate helper receiver typing.
  - [x] Reject instance-to-metatype assignments at the supplying expression.
- [x] M Anonymous routine return types and JSON autoboxing (`JSONConnectorFail/autobox`).
  - [x] Parse nested callable return types with correct spans and recovery.
  - [x] Resolve nested signatures recursively from the AST, including parameter
    modifiers and ownership of nested `of object` suffixes.
  - [x] Implicitly invoke the outer callable once; preserve compatible references
    and avoid invoking a callable returned by that call a second time.
  - [x] Reject routine/class-reference boxing with the expected type names and anchors.
- [x] Final callable integration review.
  - [x] Apply the same factory/reference selection to active unit-qualified
    routines, preserving lexical shadows and returned-type JSON diagnostics.
  - [x] Capture receivers once when member-array indexing falls back from
    indexed-property lookup, including nested arrays and supplier exceptions;
    retain grouped indices for intermediate record default properties.

### Diagnostic progress: former Phase 1.5

The original backlog was split into 1.5–1.8. PRs #449–#456 are recorded under
their owning subphases. Earlier history entries keep their original “Phase 1.5”
labels.

Phase 2.1 landed in [#474](https://github.com/CWBudde/go-dws/pull/474).
For the remaining call contexts, record a failing source and verify the
upstream rule before changing behavior.

### 1.5 Declaration and intrinsic diagnostics — completed 2026-12-12

The [declaration review](docs/history/progress-log-2026-12.md#parameter-groups-and-default-validation)
covers `Swap`, immutable assignments, member headers, operator declarations and
the four required defaults in `default_params1`. Section 1.7 added checks for
constant interface defaults. Full validation of declaration modifiers and
default expressions across callable types remains parked pending a scored case.

### 1.6 Member and helper call diagnostics — completed 2026-12-12

[Member lookup and bare calls](docs/history/progress-log-2026-12.md#member-lookup-and-bare-calls)
close the remaining recursive, grouped and metaclass cases. See also
[inherited dispatch](docs/history/progress-log-2026-12.md#member-call-measurement-and-inherited-class-methods)
and the [helper overload audit](docs/architecture/helper-overload-measurement-2026-10.md).
Retain the current helper overload policy until fixtures distinguish mixed
receiver roles, inheritance, Variant ranking or common argument expectations.

### 1.7 Default arguments and writable storage — completed 2026-12-12

Regular routine defaults, native record defaults and regular `var` arguments
shipped in [#449](https://github.com/CWBudde/go-dws/pull/449),
[#454](https://github.com/CWBudde/go-dws/pull/454) and
[#452](https://github.com/CWBudde/go-dws/pull/452). The
[December checks for `05d0c19a`](docs/history/progress-log-2026-12.md#writable-arguments-and-declaration-scope)
cover writable storage in member, helper, pointer and inherited calls,
temporary routine references, and helper and interface defaults resolved
in declaration scope. See the [original probes](docs/history/progress-log-2026-12.md#default-and-writable-argument-probes)
for the failing examples.

### 1.8 Statements and remaining diagnostic vocabulary — completed 2026-12-12

[Property defaults, membership lists and repeat warnings](docs/history/progress-log-2026-12.md#property-defaults-membership-lists-and-repeat-warnings)
close the remaining cases. Both repeat-loop expectations now match the pinned
upstream files. Earlier inference, loop transfer, declaration and expression
checks are recorded in the [December log](docs/history/progress-log-2026-12.md).

---

## Phase 2 — Frontend structure and parser recovery

The [October review](docs/history/progress-log-2026-10.md#2026-10-09--phase-2-restructured-plan-review)
explains the split. The compile-stop model, property read consolidation and
fixture-backed parser recovery are complete. Keep new property contexts parked (2.4).

Unit loading now checks interface dependencies separately. The frontend publishes
interfaces before checking mutually dependent implementations. Acyclic units
retain their initialization order (5.2a).

### 2.1 Compile-stop model — completed

Completed in [#474](https://github.com/CWBudde/go-dws/pull/474). The parser retains
reached prefixes, the analyzer raises real stops, and the frontend cuts later diagnostics
per source. The last carrier fixes keep the handler check in `try_except1` and the interface
check in `class_error4`; class aliases are accepted in typed handlers.

Measured yield was **10 stable gains** and one variable result.
- `missing_parenthesis1`, `block_unfinished2`, `except_error4`, `except_error5`, `enums8`,
  `params3`, `class_cast`, `try_except1` and `class_error4` in FailureScripts (320 → 329).
- `HelpersFail/strict`.
- `BuildScripts/init_order4`, which became stable in 5.2a and is counted there.

Design, current mechanisms and broader unmeasured targets:
[`compile-stops.md`](docs/architecture/compile-stops.md). Shipped behavior and verification:
[October progress log](docs/history/progress-log-2026-10.md#2026-10-10--retained-try-and-class-header-checks-plan-21).
The [static property stop](docs/history/progress-log-2026-12.md#static-property-stop)
closes `static_methods`. Other cases without fixture demand remain parked.

### 2.2 Property-access consolidation — completed 2026-12-12

[Checked property reads](docs/history/progress-log-2026-12.md#checked-property-reads)
share one resolver, one semantic binding and one evaluator entry point for
explicit, implicit and inherited compatibility reads. The
[static helper receiver](docs/history/progress-log-2026-12.md#array-appends-and-helper-receivers)
also lives in semantic metadata. The fixture failure sets are unchanged.
Existing writes and unchecked lookup retain their previous behavior.

### 2.3 Fixture-backed parser gaps — completed 2026-12-12

The parser handles property index modes and accessor recovery, directives,
local method headers, grouped expressions, record constants, attributes and
legacy procedure modifiers. [Interface helper declarations](docs/history/progress-log-2026-12.md#helper-targets-and-json-connectors)
close the final gap. See also [#472](https://github.com/CWBudde/go-dws/pull/472).

### 2.4 Parked: no fixture demands it

See also [`known-divergences.md`](docs/decisions/known-divergences.md#behaviour-without-a-fixture-that-demands-it).
Each reopens only with new evidence (a fixture, a user report, or an upstream test).

- Reintroduced-property compatibility-bracket contexts beyond what has shipped:
  explicit, unqualified and inherited scalar reads, and named and unqualified indexed reads.
  Preserve named inherited indexed reads from #472.
  Parked:
  - bare `Prop[i]`;
  - `Obj()[i]` and other default-property postfixes;
  - `index` directive combined with index parameters;
  - `F.Prop()[i]` function-pointer receivers;
  - writes;
  - function-valued properties;
  - unchecked execution;
  - visibility promotions and generic specialisations;
  - helper-property precedence and deprecation ordering;
  - private-access/static/write-only call-ordering alignment.
- Qualified builtin calls through `Internal`/`System` (`Internal.Abs(-3)`) and method-call
  syntax on those qualifiers.
- The follow-up diagnostic upstream reports inside `begin…end` for a value left unconsumed after
  a read-only property assignment. The passing `expr_write_readonly_property`
  covers [expression setters](docs/history/progress-log-2026-12.md#property-writers-and-grouped-receivers)
  and does not exercise this block context.

---

## Phase 3 — Declaration and class diagnostics — completed 2026-12-12

The three checklists are closed. Remaining diagnostic families are tracked in Phases 2 and 4.

### 3.1 Method implementation tracking — completed 2026-12-12

Class and record methods now track individual overloads in declaration order.
See the [completion summary](docs/history/progress-log-2026-12.md#record-methods-and-external-declarations)
and [regression tests](internal/frontend/method_completion_test.go). Helpers
still track names. Require a failing helper overload before extending this.

### 3.2 Declaration shapes — completed 2026-12-12

The [December summary](docs/history/progress-log-2026-12.md#partial-classes-and-member-collisions)
covers class and interface declarations, partial continuations, repeated
overrides and member conflicts. The
[member tests](internal/frontend/partial_members_test.go) check the order of
recovered errors and outstanding method declarations.

### 3.3 Overload and forward rules — completed 2026-12-12

Both runners pass all 14 OverloadsFail and 39 OverloadsPass cases. The
[December summary](docs/history/progress-log-2026-12.md#ordinary-forward-diagnostics-and-defaults)
records the completed checks, including ordinary forward headers and scalar
defaults. Exact matching of explicit overloads outside those fixtures and
composite default comparisons remain unverified.

---

## Phase 4 — Validation complete

See the [original suite audit](docs/architecture/fail-suite-audit-2026-09.md)
and [December progress log](docs/history/progress-log-2026-12.md).

### 4.1 Array diagnostics — completed 2026-12-12

[Append diagnostics and open-array signatures](docs/history/progress-log-2026-12.md#array-appends-and-helper-receivers)
now pass both runners. The analyzer distinguishes a literal `array of const`
parameter from a `const` dynamic Variant array without reading diagnostic names.
The `open_array` and `open_array2` controls still pass.

### 4.2 Call and builtin checks — completed 2026-12-13

[Lazy callback invocation](docs/history/progress-log-2026-12.md#lazy-callback-invocation)
remains available by default. [Compatibility checks](docs/history/progress-log-2026-12.md#dwscript-compatibility-checks)
reject lazy routine pointers in `lazy_func_ptr` and preserve all three hints.
The [SizeOf measurement](testdata/fixtures/UCornerCasesTests.pas#L2573-L2583)
found no scored use. The CLI stops at line 1, column 7 where upstream
prints `112`. Reopen on a scored example.

### 4.3 HelpersFail — completed 2026-12-12

[HelpersFail passes 18/18 and HelpersPass passes 27/27](docs/history/progress-log-2026-12.md#helper-targets-and-json-connectors).
The compiler checks target kinds, delegate aliases, missing receiver
parameters and helper names used as types.

### 4.4 Other FailureScripts validations — completed 2026-12-13

[Local delegates and compound property writes](docs/history/progress-log-2026-12.md#dwscript-compatibility-checks)
close `func_ptr_local` and `property_compound`. Both runners pass 529/529.

### 4.5 Per-suite checks — completed 2026-12-13

[Lambda capture and statement-body checks](docs/history/progress-log-2026-12.md#dwscript-compatibility-checks)
bring LambdaFail to 6/6. All six LambdaPass cases still pass.
Every scored in-scope `*Fail` suite now matches its expected diagnostics.

---

## Phase 5 — Execution suites

### 5.1 Triage — completed 2026-12-12

Both runners now agree on all remaining execution failures. Only the two
documented SimpleScripts divergences remain. Use the commands below to
verify each batch against the same fixture names.

### 5.2a BuildScripts — completed 2026-12-12

Both runners pass all 49 scored drivers. Two remain skipped. The
[December log](docs/history/progress-log-2026-12.md#unit-dependency-cycles-and-helper-lookup)
records the final ten cases and repeat checks.

### 5.2b ArrayPass — completed 2026-12-12

Both runners pass all 115 fixtures. [Grouped assignment targets and indexed
getters](docs/history/progress-log-2026-12.md#property-writers-and-grouped-receivers)
close `array_properties2`. See also [array appends and helper receivers](docs/history/progress-log-2026-12.md#array-appends-and-helper-receivers).

### 5.2c SimpleScripts — active fixes completed 2026-12-12

Both runners pass 441 of 443. [Include expressions](docs/history/progress-log-2026-12.md#include-expressions)
close `include_expr` after the [Variant and property fixes](docs/history/progress-log-2026-12.md#variant-conversions-equality-and-nil-accessors).
The two [string iteration divergences](docs/decisions/known-divergences.md#fixtures-that-cannot-pass-as-written)
remain scored under the UTF-8 decision.

### 5.2d Memory — complete

[All 13 scripts pass in both runners](docs/history/progress-log-2026-12.md#memory-fixture-host).
The shared host covers external object lifetimes and throwing constructors.
The gate compares script output independently of GC timing and Delphi leak counters.

### 5.3 Dispatch measurement — completed 2026-12-12

The [dispatch audit](docs/history/progress-log-2026-12.md#dispatch-measurement)
found no remaining in-scope failure involving a record callable field, a record
method shadowing `Ord` or overload selection by result type. The pinned compiler
uses an expected routine signature when taking a reference. Ordinary calls rank
arguments without a result-type tie-break. Reopen on a named failure.

---

## Phase 6 — Scope reviewed 2026-12-13

Both runners cleared the 80% review threshold in every scored in-scope
category. The review leaves these projects outside the v1.0 compatibility work.

- Keep the [bytecode VM](docs/decisions/bytecode-vm.md) experimental, opt-in and
  unmaintained. It still duplicates runtime values and builtins. Deletion or
  a rebuild would require a separate owner decision.
- Keep [host-library bindings and the capabilities model](docs/decisions/out-of-scope.md)
  outside the language target. The two remaining failures concern string iteration.
- Keep additional compiler backends archived in [CodeGenTODO](docs/archive/CodeGenTODO.md)
  and [CodeGenJSGoal](docs/archive/CodeGenJSGoal.md).
- Retain the formatter [style guide](docs/decisions/formatter-style-guide.md)
  and [AST audit](docs/decisions/formatter-ast-audit.md) as design inputs.
  A formatter needs its own tests for preserving comments and directives.

---

## Reproducing the numbers

```bash
just fixture-report                                      # CLI ground truth (rebuilds bin/dwscript first)
just fixture-report --in-scope --classify --list-fails   # distance-to-passing per failure
just fixture-report --category SimpleScripts --list-fails
go test -count=1 ./internal/interp -run TestDWScriptFixtures -v   # Go harness (what CI gates on)
FIXTURE_LIST_FAILS=1 go test -count=1 ./internal/interp -run TestDWScriptFixtures -v
just fixture-report --in-scope --classify --shape-fixtures --shape-top 0
FIXTURE_LIST_FAILS=1 go test -count=12 ./internal/interp -run '^TestDWScriptFixtures$/^BuildScripts$' -v
just fixture-report --category BuildScripts --list-fails # repeat and compare names
just fixture-update                                      # regenerate TEST_STATUS.md, ratchet baselines
```
