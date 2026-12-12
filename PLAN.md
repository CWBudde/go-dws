# go-dws — Work Plan

Work is split into phases → tasks → subtasks. Keep completed tasks checked while their
subphase is open, so progress stays visible. When the whole subphase closes, remove its
checklist and retain the write-up in `docs/history/progress-log-<date>.md`. The completed
1.3 checklist is retained as a Phase 1 milestone checkpoint. Documentation index:
[`docs/README.md`](docs/README.md).

## Where to start

1. **Close small, related diagnostic gaps.** Start with the four one-line FOR failures (1.8),
   then the trailing arguments (4.2) and duplicate interface (3.2). Verify each group separately.
2. **Tackle method checks (3.1)** starting with the two missing final diagnostics.
   Consolidate property resolution (2.2) before extending it.
3. **Work by fixture family across phases.** Use 4.5 to pick the next small suite. ArrayPass
   needs one more stable pass for 90% (5.2b). Phase numbers indicate where each task is tracked.

### Compatibility snapshot · 2026-12-12

After the [unit ordering fix](docs/history/progress-log-2026-12.md), the CLI and Go
harness agree on **1,450 of 1,795** scored in-scope fixtures (345 failed, 26 skipped).
BuildScripts gained five stable passes.

| Suite | Floor / scored | More passes for 90% | Remaining failures at floor |
| --- | ---: | ---: | ---: |
| FailureScripts | 337 / 529 | 140 | 192 |
| BuildScripts | 12 / 49 | 33 | 37 |
| Memory | 7 / 13 | 5 | 6 |
| ArrayPass | 103 / 115 | 1 | 12 |
| SimpleScripts | 400 / 443 | 0 | 43 |

The eleven remaining `*Fail` suites (4.3–4.5) need 51 of their 55 failures fixed to
reach 90% in each. Across all categories that means **230 additional stable passes**
in the right suites. Exact diagnostic parity is a separate, higher target.

Of the **247** compile-only failures, 85 differ by one line and 32 produce no diagnostics.
The one-line and empty sets overlap. A line edit can mean a missing check, a misplaced stop or a wrong
anchor. The classifier's `Sole` column counts diagnostics-only failures with one shape on that
side of the diff. Use the distance list for one-line failures.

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

**Legend** · [ ] open · [x] done · ⏸️ gated · ⚠️ measure first · S hours · M days · L week+.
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

The former origin-based backlog is split into 1.5–1.8 below. Eight merged batches
(PRs #449–#456) shipped work that is now checked under its owning subphase. Earlier history entries
keep their original “Phase 1.5” labels; their scope and validation remain the evidence.

Use the checkboxes below as the progress record. Phase 2.1 landed in
[#474](https://github.com/CWBudde/go-dws/pull/474). The remaining unmeasured helper
and default-argument contexts need a failing fixture before implementation.

### 1.5 Declaration and intrinsic diagnostics — M remaining

Owners: parser declaration recovery, `internal/semantic/analyze_classes*.go`,
default-expression validation, and intrinsic argument checkers.

- [x] `Swap` data-argument and type diagnostics ([#449](https://github.com/CWBudde/go-dws/pull/449)).
  - [x] Validate writable data arguments, canonical type pairs, and one-argument punctuation.
  - [x] Preserve valid field/array storage and reject immutable/temporary storage (`swap1`, `swap2`).
- [x] Immutable assignment diagnostics ([#449](https://github.com/CWBudde/go-dws/pull/449)).
  - [x] Use the left-side assignment sentence for read-only bindings and class constants.
- [x] Property accessors and operator declarations ([#450](https://github.com/CWBudde/go-dws/pull/450)).
  - [x] Match missing accessor names, getter/setter signatures, and measured anchors.
  - [x] Preserve invalid operator recovery and validate global operator bindings.
- [x] Class, record, and helper member headers ([#451](https://github.com/CWBudde/go-dws/pull/451)).
  - [x] Match header/END compiler stops and retain earlier declaration diagnostics.
  - [x] Preserve record field recovery and helper visibility diagnostic ordering.
- [ ] ⚠️ Check for intrinsic gaps beyond 4.2, including zero/excess `Swap` arguments and
  delimiter recovery. Keep `swap1` and `swap2` passing. Route measured `Assert` and `Inc`
  failures to 4.2.
- [ ] ⚠️ Find method, record or helper defaults that bypass constant, type or modifier
  validation. Use the passing regular-routine `params1` as a control.

### 1.6 Member and helper call diagnostics — M per remaining batch

Owners: `internal/semantic/analyze_function_calls.go`, `analyze_method_calls.go`,
`analyze_helpers.go`, shared member argument checking, and frontend acceptance tests.
Pin complete diagnostic lists through `frontend.Compile`, including recovery types.

- [x] Class-member and constructor calls ([#453](https://github.com/CWBudde/go-dws/pull/453)).
  - [x] Match explicit/implicit Self and named inherited count/overload diagnostics.
  - [x] Check supplied types before count and preserve child errors, anchors, and recovery.
- [x] Parenthesized native record calls ([#454](https://github.com/CWBudde/go-dws/pull/454)).
  - [x] Cover instance/class/metatype receivers, implicit Self, and recursive Result aliases.
  - [x] Preserve receiver-shifted numbering, overload policy, and all supplied child errors.
- [x] Direct parenthesized native interface calls ([#455](https://github.com/CWBudde/go-dws/pull/455)).
  - [x] Match count/type ordering and anchors for inherited and expression receivers.
  - [x] Preserve contextual nil/[] arguments and result types during recovery (21 cases).
- [x] Parenthesized receiver-helper calls ([#456](https://github.com/CWBudde/go-dws/pull/456)).
  - [x] Cover primitive/record/class/interface targets and implicit Self fallback.
  - [x] Preserve selected instance/class/static receiver roles and diagnostic ordering (70 cases).
- [x] Remaining helper call contexts (both subtasks complete).
  - [x] Match explicit helper-name calls and helper-body bound routine calls;
    preserve the existing overload-candidate policy (see the October progress log).
  - [x] Distinguish bare invocation from routine references, including grouped helper callees;
    preserve receiver capture and selected reference declarations (66 compile cases, 13 run cases).
- [ ] Helper overload selection.
  - [x] Measure candidate selection independently from selected-signature argument checking
    ([pinned-source audit](docs/architecture/helper-overload-measurement-2026-10.md)).
  - [x] Honor a lone `overload` declaration and anchor failed matches at the member;
    a found helper owns its failure, without an inaccessible-member fallback.
  - [x] Retain recoverable child diagnostics before outer no-match errors, declaration-case
    hints, and independent receiver eligibility errors (63 compile cases, 4 run controls).
  - [x] Keep checked runtime execution on the selected declaration through receiver,
    explicit-name, and helper-body calls; unchecked dispatch ranks signatures instead of arity
    ([#462](https://github.com/CWBudde/go-dws/pull/462)).
  - [x] Prepare arguments using the selected declaration's lazy/var flags, preserving
    static Variant selection and once-only receiver/ordinary-argument evaluation.
  - [x] Preserve empty child/grandchild helpers' inherited overload sets and declaring
    storage owner; retain local-name hiding for the parent-helper extension.
  - [x] Capture lexical helper-body and function-helper declaration identity, including
    shared helper labels and strict aliases; retain first-helper precedence within a target.
  - [ ] ⚠️ Find upstream cases that distinguish receiver ownership, ties, Variant
    ranking or common argument expectations in mixed and inherited overload sets.
    Separate target-class inheritance from the parent-helper extension.
- [ ] Use `BuildScripts/helper_test4` (5.2a) to check imported helper availability.
  Confirm the failing lookup before changing target selection.
- [ ] ⚠️ Measure remaining call contexts before extending argument checking.
  - Check metaclass helper targets, bare and grouped record/interface calls and
    lexical noncallable shadows against existing Result-alias behavior.
  - Check multiline child error order and excess implicit calls before outer errors.
  - Separate unnamed inherited calls from the lexical-parent issue in inherited
    class methods on grandchildren. Check synthetic parameterless constructors
    against inherited constructors with defaults.
- [ ] Member diagnostics (one line each except `enums`, which differs by two).
  - [ ] Member vs. method sentence (`class_var_scope1`, `enums_alias`), `Unknown name
    "TMyEnum.meBug"` without a stop (`enums`), `No parameters expected`
    (`string_builtin_methods1`), `Class method or constructor expected` for an instance field
    read by a class property (`class_property3`).
  - [ ] Inherited lookup through the implicit `TObject` parent: `Method "X" not found in
    ancestor class` (`inherited4`, `inherited6`).

### 1.7 Default arguments and writable storage — M per remaining batch

Owners: semantic signatures, helper/interface declarations, and runtime call/storage
handling in `internal/interp/evaluator`. Runtime defaults must use declaration scope.
Declaration-validation prerequisites live in 1.5; call diagnostic context lives in 1.6.

- [x] Regular-routine default declarations ([#449](https://github.com/CWBudde/go-dws/pull/449)).
  - [x] Validate default modifiers, constantness, type compatibility, and anchors (`params1`).
  - [x] Preserve valid aggregate/pure-call defaults and required rejected parameters.
- [x] Native record omitted-default execution ([#454](https://github.com/CWBudde/go-dws/pull/454)).
  - [x] Retain defaults through inline/out-of-line and overloaded record signatures.
  - [x] Resolve lexical/record constants at declaration scope and evaluate supplied arguments once.
- [x] Regular var arguments and Self recovery ([#452](https://github.com/CWBudde/go-dws/pull/452)).
  - [x] Close `passing_const_var`, `passing_const_var2`, `const_param2`, and `self_not_writable`.
  - [x] Validate `Inc`/`Dec` argument zero and retain mutable field/array/property/JSON storage.
- [ ] ⚠️ Identify calls missing helper or interface defaults. Trace the signature
  through inheritance and check omitted arguments against declaration scope.
- [ ] ⚠️ Compare var checks and receiver-shifted anchors across methods, inherited
  calls, constructors, helpers and function pointers. Preserve read-only bindings.
- [ ] ⚠️ Establish upstream writable routine-reference behavior and required runtime
  slots before changing the rejection of `@Routine`.

### 1.8 Statements and remaining diagnostic vocabulary — S per measured shape

Use the first divergent line to distinguish a missing check from a wording or
position change. Start with the FOR group in `analyze_statements.go`.

- [ ] Remaining parser shapes after #474.
  - [ ] Audit remaining punctuation and type sentences; coordinate overlapping Phase 2 work.
  - [ ] Distance 1: `Unexpected "else"` (`else_unexpected2`), `End of block expected` at EOF (`for_empty`), `String expected`
    (`external2`), lexer number sentences (`binary_literal2`, `for_var_error4`).
- [ ] Unknown statement types and failed inference.
  - [ ] Check `Type expected` in `array_static_bounds` and `class_operator4` (see also 2.3).
  - [x] Reject valueless variable initializers with the ordinary no-return diagnostic;
    preserve inferred scanner lookahead, typed declaration-name anchors and declaration
    recovery (2.1 prerequisite; [#466](https://github.com/CWBudde/go-dws/pull/466)).
  - [ ] Match `Type could not be inferenced` in `nil_type_inference` (six lines).
- [ ] FOR loop-variable stops from upstream `ReadForTo`: `For loop control variable must be
  simple local variable`, `Integer expected` and `Variable expected` at the `:=`; the stop
  also cuts the `Empty FOR loop` hint (`for_var_usage3`, `for_var_usage4`, `for_loopvar1`; 1 each).
- [ ] `for_step` (distance 1) needs `Integer expected` at 4:20. Preserve `Expression expected`
  at 6:20. Constant-folded positivity belongs to the [unscored optimized expectation](testdata/fixtures/README.md#expected-output-variants-that-are-not-scored).
- [ ] Break/Continue/Exit diagnostics.
  - [ ] Match `break_continue` and `break_in_finally` with finally nesting explicit.
  - [ ] Match `exit_result6` while preserving compiler-stop behavior.
- [ ] Match circular inheritance diagnostics in `class_loop` and `class_circular`.
  Phase 3 owns declaration, forward and implementation checks.
- [ ] Other semantic, frontend, lexer, and shared error-builder sites.
  - [ ] Close incompatible-type pairs in `coalesce`, `in_typecheck1`, and `property_default1`;
    the named former task 1.2 fixtures are closed.
  - [ ] `case_typecheck`: drop the spurious Integer-vs-Float label error that upstream accepts.
  - [ ] Anchor-only distance-1 gaps, message already right: `property_error7`,
    `record_recursive2`, `resourcestring1`/`3`, `loop_infinite`,
    `InnerClassesFail/sub_outside_scope`.
- [ ] Match unary numeric operand errors in `neg_type` and `plus_non_numeric` (six extra
  lines across two fixtures). Reclassify before opening a further vocabulary batch.
  The ten forward-signature lines affect only `declaration_mismatch1` and
  `declaration_mismatch2` (3.3). Route undeclared methods to 3.2.
- [ ] Inspect remaining one-line differences in `method2`, `exit_result2`, `inherited1`,
  `new_array`, `not_untyped`, `class_operator1`/`2`, `class_const1` and
  `HelpersFail/helper_error2`. Check the first divergent diagnostic before changing wording.

---

## Phase 2 — Frontend structure and parser recovery

The [October review](docs/history/progress-log-2026-10.md#2026-10-09--phase-2-restructured-plan-review)
explains the split. The compile-stop model is in place. Parser recovery can proceed
independently of property resolution. Keep new property contexts parked (2.4).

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
`static_methods` remains a [known divergence](docs/decisions/known-divergences.md#fixtures-that-cannot-pass-as-written);
former tails without fixture demand remain parked there.

### 2.2 Property-access consolidation — M (refactor, no new behaviour)

Upstream `ReadPropertyExpr` resolves the symbol before consuming compatibility brackets.
Here the parser has already chosen the AST shape. Keep those shapes and converge at
resolution. No new per-context files in the analyzer or evaluator.

- [ ] Route method calls, calls, inherited access and both index-over-call paths through
  one resolver. Normalize receiver, optional parentheses with positions, bracket groups
  and access mode. Remove duplicate case hints, `Not a method` stops, compatibility hints,
  write-only and object-reference checks from the semantic property files.
- [ ] Replace the four property maps in `pkg/ast/metadata.go` with one resolved binding
  carrying the descriptor, accessor owner, receiver, indices and selected declaration as
  applicable. Migrate producers and consumers together. Keep declaration identity and
  source positions intact.
- [ ] Execute checked reads from that binding. Remove `implicit_property_read.go`,
  `inherited_property_read.go` and `indexed_property_compat.go` after migrating callers.
  Preserve single receiver evaluation and the unchecked lookup fallback.
- [ ] Replace the `"__helper_receiver:"+T` type-name channel with explicit receiver metadata.
  Verify helper dispatch and shadowing independently.

For each step compare the failure sets and run existing semantic and evaluator tests.
Keep `property_reintroduce1`/`2`, `SimpleScripts/property_reintroduce` and
`SimpleScripts/inherited1`/`inherited5` passing. Preserve existing writes. New write
forms and unrelated overload rules are outside this refactor.

### 2.3 Fixture-backed parser gaps — S each

Both runners confirm twelve gains from [#472](https://github.com/CWBudde/go-dws/pull/472) on top of #474.

- [x] Property index `var`/`const` modes (`array_params1`/`2`) and `property_description1`.
- [x] PropertyExpressionsFail accessor recovery (`missing_reader_bracket`,
  `null_read_expression`, `null_write_expression`).
- [x] Directive and declaration recovery (`export`, `end_implementation1`, `conditionals2.1`,
  `FailureScripts/include_expr`, `include_incorrect`).
- [x] Verify `SimpleScripts/enum_to_integer` through execution.

**Independent checks** (line distance in parentheses)

- [ ] `special_funcs2` (1) needs `Invalid Operands` at 1:12 for `low(PrintLn(''))`.
  Preserve the case hint at 1:8.
- [ ] `open_array` (2) needs `Type expected` at 3:18 and 5:53 for variable and result
  types. Preserve alias and parameter forms and the unused-result hint.
- [ ] `Dot "." expected` where the parser must know `TTest` is a class (`method_implem6`, 2).
- [ ] `unexpected "@"` in the remaining contexts (`dyn_array3`, `field_init1`, `func_ptr6`, 2
  each). `SetOfFail/invalid_operand` already passes.
- [ ] `Field has already been set` (`const_record2`, 3) and `Constant expression expected`
  (`const_record3`, 3) in record constants.
- [ ] Attribute `"]"` anchored at the `[`, plus `Dangling attribute declaration`
  (`attribute_incorrect2`, 3).
- [ ] `interface helper for T` (`HelpersFail/mixed_helper`, 3; together with 4.3).
- [ ] `OF OBJECT expected` and legacy hints (`legacy_proc_of_object`, 9).
- [ ] An empty `()` group is `Expression expected`, not an empty array literal
  (`member_of_void1`, 1). Use `null_read_expression` as a passing control.

**Owned elsewhere:**
- `special_funcs3` (`Name "X" is reserved`) is in 3.2.
- `special_funcs4` (`Inc(i, )`) is in 4.2.

### 2.4 Parked: no fixture demands it

See also [`known-divergences.md`](docs/decisions/known-divergences.md#behaviour-without-a-fixture-that-demands-it).
Each reopens only with new evidence (a fixture, a user report, or an upstream test), and only
after 2.2:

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
  a read-only property assignment. No fixture measures it:
  `expr_write_readonly_property` fails for an unrelated reason, `write (expr)` parsing.

---

## Phase 3 — Declaration and class diagnostics

Counts below are missing lines (distinct fixtures) from the in-scope CLI report.
A fixture may need more than one shape.

### 3.1 Method implementation tracking — M

`Method "X" of class "Y" not implemented` occurs 34 times across 13 failures.

- [ ] Start with `new_class3` and `constructor_no_name` (one line each). Check which
  declarations survive recovery and when earlier errors suppress the end-of-program
  checks in `analyzer.go`. Report reached methods in declaration order. Preserve true
  compile stops and avoid extra lines in `inherited3` and `method_implem6`.
- [ ] Unblock parsing of the `flags` parameter in `OverloadsFail/overloads_not_implem`.
  Verify the four expected `Match` entries. Track implementation per declared overload
  instead of clearing a whole `ClassType.ForwardedMethods` name. Compare upstream
  `TStructuredTypeSymbol.CheckMethodsImplemented` and test a partially implemented set.
- [ ] Recheck `OverloadsFail/hide_virtual` and `overload_missing` with 3.3. Separate
  `record_missing_imple` from class checks. Reclassify remaining fixtures before
  extending tracking to helpers.

### 3.2 Declaration shapes — S each

- [ ] `Name "X" already exists` 17 (10), including `params2` and `InterfacesFail/interface_redefine`.
- [ ] `Name "X" is reserved` 6 (2), `classname_already_exists` and `special_funcs3`.
  Preserve allowed dotted methods.
- [ ] `Class reference expected` 6 (6). Start with `new_class2`/`4`/`5` and
  `class_operator5` (one line each). Recheck `new_class1` and `HelpersFail/mixed_helper`.
- [x] Reject a non-interface in the class interface list (`class_error4`,
  [#474](https://github.com/CWBudde/go-dws/pull/474)).
- [ ] `class_error5` needs the duplicate `IInterface` error at 1:41 before `Name expected` at 1:51.
- [ ] `Previous declaration of class was not "partial"` (`partial_class2`), and the type-end stop
  before `already declared` (`unit_prefix4`).
- [ ] `Class "X" isn't defined completely` 9 (7), and the `Interface` variant 4 (3).
- [ ] `There is already a field with name "X"` 6 (3).
- [ ] `"X" is not a method of class "Y"` 7 (4), including `method_implem2`.

### 3.3 Overload and forward rules — M

- [ ] M Overloads differing only in return type are ambiguous (`overload_simple`).
- [ ] M Method overload hiding, visibility, `no overloaded version declared`
  (`meth_overload_simple`, `meth_overload_hide`, `meth_private_public`, `overload_missing`).
- [ ] S Forward/implementation mismatch wording (`Declaration should be…`,
  `Value-parameter expected`, default-value mismatch): `declaration_mismatch1`/`2`,
  `default_params2` (needs a constant-folded comparison of two default-value expressions in
  `mergeDefaultValues`).
- [ ] S Analyze a routine's body even when its declaration fails the overload check
  (`forwards_unit`, `IntToHex` error on line 23), and drop its spurious
  `Unit name does not match file name` warning.
- [ ] S `@IntToStr` is ambiguous (`func_ptr_constant_ambiguous`), and an inline method body
  must not see a field declared after it (`method_implem`).
- [ ] S `Preconditions must be defined in the root method only` (`contracts_precondition`).
  Until then the runtime evaluates every `require` in the chain, root-most first.

---

## Phase 4 — Missing validations

DWScript reports something; go-dws compiles clean or says something else. Mostly
single-fixture work; the per-suite list is in
[`fail-suite-audit-2026-09.md`](docs/architecture/fail-suite-audit-2026-09.md).

### 4.1 Array diagnostics

- [x] Distinguish dynamic `const array of Variant` parameters from open `array of const`
  for argument checks ([`open_array2`](testdata/fixtures/FailureScripts/open_array2.txt),
  [semantic control](internal/semantic/call_argument_diagnostics_test.go)).
- [ ] Refactor the representation separately. Carry open-array intent in the signature
  and remove the declared-name comparison in `isOpenArrayOfConstParam`. Keep both
  call behaviors unchanged. Invalid declaration sites in `open_array` belong to 2.3.

### 4.2 Builtin-call checks — S each

- [ ] `internal_unsupported`: `Length`/`Low`/`High` want `Invalid argument type` (reuse the
  `Assigned` check); `Inc` wants `Integer expected`.
- [ ] `special_funcs4`, `default_params4`: `Expression expected` for an empty trailing argument
  (`Inc(i, )`, `Test(1, )`). Check `OverloadsFail/overload_param_missing` on the same path.
- [ ] `assign_untyped`: `Assignment's right-side-argument has no return type`, and
  `Cannot assign a value to the left-side argument` when assigning to a procedure name.
- [ ] `assert`, `enum_byname`: `Boolean expected` anchored at the argument, not the call;
  both need `String expected`. Preserve the final `")" expected` at 5:16 in `assert`.
- [ ] `lazy_func_ptr`: `Lazy parameter cannot be a function pointer`.
- [ ] `contracts_error2`: builtins must resolve inside a `require` clause.
- [ ] `default_func1` must accept `Default(Integer)` and `Default(123)` and reject
  only `Default()` at 3:18. ⚠️ Measure alias, lowercase and variable forms separately.
- [ ] ⚠️ Reproduce the upstream [SizeOf test](testdata/fixtures/UCornerCasesTests.pas#L2573-L2583)
  through the real compile/run path (integer, string, two-slot array yield `112`).
  Establish a scored target before extending parenthesized calls.

### 4.3 HelpersFail — five failures

- [ ] Retain the `for` token on `ast.HelperDecl` and check helper kinds. Verify all five
  anchors across `helper_of_delegate` and `mixed_helper` (the latter needs 2.3).
- [ ] Check `Parameters expected` in `function_helper` and both invalid type uses
  in `helper_as_type`. The one-line `helper_error2` gap belongs to 1.8.

### 4.4 Other FailureScripts validations — S each

- [ ] `class_const4`: `Constant Instruction - has no effect` as an **error** on a class-const
  declaration.
- [ ] `enum_flags_overflow`: per-element position on `ast.EnumValue`.
- [ ] `case_error6`: a void case selector gives `Expression expected` at `of` and skips the
  label checks (upstream `ReadCase`).
- [ ] Calling a type name: `Function expected` for a procedural type (`func_ptr2`,
  `invalid_cast3`; upstream `CreateSimpleFuncExpr`), `Expression expected` for an empty cast
  (`invalid_cast`, `invalid_cast2`).
- [ ] `const_3`: `Invalid const type "procedure T"` at the type token.
- [ ] `property_write5`: a write-only property followed by `.` or `[` stops with `Constant
  expression expected` (upstream `ReadPropertyExpr`). After 2.2.
- [ ] `contracts_old` (`Function or value expected`), `func_ptr_local` (local routine as a
  delegate), `enum_scoped2` (`Flags enumerations cannot have user values`).
- [ ] Remaining silent FailureScripts fixtures from the audit; distance 1: `class_var_dyn1`/`2`,
  `external3`, `sealed`, `string_set`, `method1`, `method_implem7`.
- [ ] Other silent failures include `method_implem8`, `ord`, `property_compound`,
  `readonly_field` (two lines each), `proc_with_result` (three) and
  `constructor_on_instance` (four). Check property paths after 2.2.

### 4.5 Per-suite checks — one family at a time

Start with the listed examples. Rerun the whole category after each family and close
its checkbox at zero failures. Reuse earlier fixes before adding suite-specific checks.

- [ ] InterfacesFail (9). Start with `interface_inheritence1` (implementing a derived
  interface does not declare its base), `implement_interface1`, `intf_forwarded_not_implem1`,
  `method_decl_syntax1` and `partial_declaration2`.
- [ ] OverloadsFail (11). Check `func_ptr_overload`, then revisit after 3.1, 3.3 and 4.2.
- [ ] GenericsFail (7). Start with `array1-2`. Check positional substitution against
  `implem_mismatch1` (`T expected but u found` for the out-of-line parameter name).
- [ ] PropertyExpressionsFail (4). Check `interface_property_auto_field`, `read_self`,
  `expr_write_readonly_property` and `external_class`.
- [ ] JSONConnectorFail (6). Start with `coalesce_typ` and isolate silent checks.
- [ ] LambdaFail (6). Separate `no_arrow` and `no_begin` from capture and scope checks.
- [ ] OperatorOverloadFail (2). Compare `operator_overload5` and `operator_overload6`.
- [ ] AssociativeFail (2). Handle `delete` and `syntax1` independently.
- [ ] AttributesFail (2). Check name resolution in `attribute_incorrect1` alongside 2.3's
  `attribute_incorrect2` recovery.
- [ ] InnerClassesFail (1). Verify the `sub_outside_scope` anchor from 1.8.

---

## Phase 5 — Execution suites

### 5.1 Triage — completed 2026-12-12

The CLI comparison below groups the first observed mismatches across the four failing
execution suites.
Treat the descriptions as starting points. Recheck full output after the first fix.

### 5.2a BuildScripts — 37 failures

- [x] Stabilize initialization and reverse finalization in `init_order1`–`5` and preserve
  `init_order6` ([verification](docs/history/progress-log-2026-12.md)).
- [ ] **Driver output.** `ctx_main` and `scope_isolation` produce the right diagnostic but
  lack the `Errors >>>>` header. Compare harness and CLI framing before editing semantics.
- [ ] **Cycles.** Distinguish the illegal cycle in `circular_dependency1` from legal
  dependencies in `circular_dependency2`, `circular_dependency3`, `cross_dependency1`,
  `cross_dependency2`, `cross_dependency3`, `cross_dependency4`,
  `helper_test2` and `helper_test3`.
  Recheck `ImplementInWrongUnit` after loading succeeds.
- [ ] **Unit discovery.** Match direct and transitive missing-unit diagnostics in
  `missing_unit1`, `missing_unit2` and `unit_namespace_error2`. Check filename case before resolving
  overloads in `overload_scope_simple` and `overload_scope_chain`.
- [ ] **Names and aliases.** Parse dotted headers in `unit_alias_deprecated`,
  `unit_namespace1` and `unit_namespace_error1`. Resolve qualified names in
  `dotted_test`, `unit_prefix` and `empty_test`. Anchor `InvalidDottedName` at the dot.
- [ ] **Unit diagnostics.** Keep source filenames and recovery order in `sections_test`,
  `use_unfinished_directive`, `simple2` and `subproc_in_implementation`.
- [ ] **Exports and storage.** Resolve missing declarations in `UnitMain`,
  `UnitWithImplemVarMain` and `partial_class`. Check variable identity in `implem_variable`
  and read-only resources in `resourcestring`.
- [ ] **Scope.** Check visibility in both directions (`scope_to_main`, `scope_to_unit`),
  dispatch in `scope_class` and imported helper lookup in `helper_test4` (1.6).

### 5.2b ArrayPass — 12 failures

- [ ] Compare nil and routine identity for `in` in `array_in_func_ptr` and
  `array_in_func_ptr2`. Each misses one output line.
- [ ] Restore the conversion error for `array_insert_var_in_float` (one line).
- [ ] Check search results in `array_index_of` and `array_index_of_static`.
- [ ] Separate parsing in `array_add_subclass` from type compatibility in
  `array_assign_subclass`, `dynamic_array_assign` and callback typing in `array_map`.
- [ ] Check enum bounds in `array_static_enum_index` alongside `SimpleScripts/const_array4`.
- [ ] Trace runtime element typing in `array_of_metaclass` and write-only property
  handling in `array_properties2` (after 2.2).

### 5.2c SimpleScripts — 43 failures

- [ ] **One-line output gaps.** Preserve the blank line in `print_multi_args`, resolve
  `EDelphi` in `exception_scoping` and trace the missing `hello` in
  `clear_ref_in_constructor assignment` and `clear_ref_in_destructor`.
- [ ] **Declarations.** Check visibility and class receivers in `class_scoping1`,
  `class_self`, `oop` and `static_class_array`. Compare hints in `nested_declarations`
  and `ifthenelse_optimize3`.
- [ ] **Constructors.** Check overload hints and abstract construction in
  `constructor_overload`, `inherited_constructor` and `new_class2`. Trace runtime
  receivers in `virtual_constructor` and `virtual_constructor2` and nil assignment in `nil_meta_parameter`.
- [ ] **Properties after 2.2.** Check class storage in `class_const_as_prop`,
  `class_var_as_prop` and `class_property`. Separate parsing in `property_of_as` from
  receiver and name lookup in `property_sub_default`, `method_with_name_of_prop`
  and `var_param_rec_method`.
- [ ] **Callable values.** Investigate invocation before member access or argument
  checking in `default_parameters` and `exception_nested_call2`. Check operand typing
  in `func_ptr_field_no_param` and duplicate declarations in `func_ptr_property`.
- [ ] **Parsing and constants.** Inspect `++` recovery in `plus_plus_minus_minus`, name
  parsing in `ifthenelse_optimize2`, and constant evaluation in `consts_expr`.
  Check `Defined` in `defined` and integer `Low` in `for_step_overflow`.
- [ ] **Conversions.** Trace Variant handling in `ord`, `variants_casts`,
  `variants_is_bool` and `variants_strict`. Check argument coercion in `params_autocast`,
  addition in `class_operator3` and cast severity in `oop_is_as`.
- Also counted here are `const_array4` (5.2b) and three [known divergences](docs/decisions/known-divergences.md)
  (`for_in_str`, `for_in_str2`, `SimpleScripts/include_expr`). Keep those three parked.

### 5.2d Memory — six failures

This dependency belongs before the Phase 6 gate. Without it Memory stays at 7/13.
The target is upstream script output. GC timing and Delphi leak counters stay excluded.

- [ ] Reproduce the host setup in [UMemoryTests.pas](testdata/fixtures/UMemoryTests.pas) for both runners. Register
  `TExposedClass` in the fixture environment and verify `external` first.
- [ ] Check host cleanup (`OnCleanUp`) and reference behavior in `external_selfref`,
  `external_cycle` and `external_bidicycle`.
- [ ] Verify constructor exceptions with `TExposedBoomClass` and the exposed base
  in `external_constructor_exception` and `external_constructor_exception2`.

### 5.3 Measurement before dispatch changes

- [ ] ⚠️ Find a failing call where an expected type breaks an argument-ranking tie.
  Keep `OverloadsFail/overload_simple` ambiguous (3.3). Return type is outside
  `types.SignaturesEqual`. If upstream evidence requires a tie-break, record the
  chosen declaration in `ast.SemanticInfo` for checked execution. Verify the evaluator
  executes that declaration, since `ResolveOverloadMultiple` has no expected-type input.
- [ ] ⚠️ Locate corpus failures for direct record function-pointer calls (`R.Stored()`,
  `R.Factory()`) and record methods shadowing `Ord`. The current `SimpleScripts/ord`
  failure involves a Variant. Keep these contexts separate from that fix.

---

## Phase 6 — Gated

Gate closed. Every scored in-scope category must reach **≥80%** in both runners
(`5 × passed ≥ 4 × scored`). This is a review threshold. Explicit exclusions remain
in force unless their decision documents change.

- ⏸️ **Bytecode VM decision.** Kept in tree, unmaintained, opt-in and labeled experimental
  (`run --bytecode`, `dwscript compile`, `pkg/dwscript.CompileModeBytecode`). Decide delete vs.
  rebuild; a rebuild must use `internal/builtins` and `internal/interp/runtime` values, not the
  current fork. See [`bytecode-vm.md`](docs/decisions/bytecode-vm.md).
- ⏸️ Host-library bindings (DB, Crypto, COM, Graphics, Web, Tabular, TimeSeries, DOM, Linq):
  [`out-of-scope.md`](docs/decisions/out-of-scope.md).
- ⏸️ Sandbox / capabilities model (`AllowFileRead`, `AllowHTTP`, memory/time limits): design in
  [`out-of-scope.md`](docs/decisions/out-of-scope.md).
- ⏸️ Compiler backends (Go/AOT, JavaScript, LLVM, WebAssembly AOT): backlog in
  `docs/archive/CodeGenTODO.md`, `docs/archive/CodeGenJSGoal.md`.
- ⏸️ AST-driven formatter: [`formatter-style-guide.md`](docs/decisions/formatter-style-guide.md),
  [`formatter-ast-audit.md`](docs/decisions/formatter-ast-audit.md).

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
