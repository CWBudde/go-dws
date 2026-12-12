# go-dws — Work Plan

Work is split into phases → tasks → subtasks. Keep completed tasks checked while their
subphase is open, so progress stays visible. When the whole subphase closes, remove its
checklist and retain the write-up in `docs/history/progress-log-<date>.md`. The completed
1.3 checklist is retained as a Phase 1 milestone checkpoint. Documentation index:
[`docs/README.md`](docs/README.md).

## Where to start

1. **Separate interface and implementation dependencies (5.2a).** All ten
   remaining BuildScripts drivers encounter cycles. Start with the illegal
   interface loop in `circular_dependency1`, then publish interfaces before
   checking mutually dependent implementations. Verify both import orders.
2. **Check overload visibility (3.3).** Compare the remaining `meth_overload_simple`
   and `meth_private_public` cases with the passing hiding and override controls.

### Compatibility snapshot · 2026-12-12

Both runners agree on **1,590 of 1,795** scored in-scope fixtures, with 205 failures
and 26 skips. The [December comparison](docs/history/progress-log-2026-12.md)
found 133 new passes since the trailing comma fix and no lost passes.

| Suite | Floor / scored | More passes for 90% | Remaining failures at floor |
| --- | ---: | ---: | ---: |
| FailureScripts | 423 / 529 | 54 | 106 |
| BuildScripts | 39 / 49 | 6 | 10 |
| Memory | 7 / 13 | 5 | 6 |
| ArrayPass | 108 / 115 | 0 | 7 |
| SimpleScripts | 402 / 443 | 0 | 41 |

Nine `*Fail` suites still have failures (4.3–4.5). They need 32 of their 35 failures
fixed to reach 90% in each. Across all categories that means **97 additional stable
passes** in the right suites. Exact diagnostic parity remains a separate goal.

Of **141** compile-only failures, 10 differ by one line and 19 produce no diagnostics.
The sets overlap. Use the classifier's distance list to find one-line failures.
Its `Sole` column counts diagnostics-only failures with one shape on that side of the diff.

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
- [x] Measure zero and excess `Swap` arguments and delimiter recovery. The only
  compile-only fixture exercising standalone `Swap` is `FailureScripts/swap1`,
  which passes. Park further wording changes until a scored case requires them.
  See the [CLI probes](docs/history/progress-log-2026-12.md) and 4.2.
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
- [x] Import public helpers in declaration order. Preserve the declared type and
  folded value of helper constants (`BuildScripts/helper_test4`, 5.2a).
  [Visibility controls](docs/history/progress-log-2026-12.md) cover private,
  transitive and later imports.
- [ ] ⚠️ Measure remaining call contexts before extending argument checking.
  - Check metaclass helper targets, bare and grouped record/interface calls and
    lexical noncallable shadows against existing Result-alias behavior.
  - Check multiline child error order and excess implicit calls before outer errors.
  - Separate unnamed inherited calls from the lexical-parent issue in inherited
    class methods on grandchildren. Check synthetic parameterless constructors
    against inherited constructors with defaults.
- [x] Match member and method errors for class variables, enum names and aliases,
  string pseudo-members and a class property using an instance method
  (`class_var_scope1`, `enums`, `enums_alias`, `string_builtin_methods1`, `class_property3`).
- [x] Diagnose missing inherited methods through the implicit `TObject` parent
  (`inherited4`, `inherited6`).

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
position change. See the [December results](docs/history/progress-log-2026-12.md)
for verified changes across phases 1–5.

- [x] Match misplaced `else`, EOF, external names and malformed binary and decimal
  literals (`else_unexpected2`, `for_empty`, `external2`, `binary_literal1`/`2`, `for_var_error4`).
- [ ] Unknown statement types and failed inference.
  - [x] Match `Type expected` in `class_operator4`.
  - [ ] In `array_static_bounds`, distinguish nonconstant from nonordinal bounds,
    anchor both ends of a range and retain the missing element type diagnostic.
  - [x] Reject valueless variable initializers with the ordinary no-return diagnostic;
    preserve inferred scanner lookahead, typed declaration-name anchors and declaration
    recovery (2.1 prerequisite; [#466](https://github.com/CWBudde/go-dws/pull/466)).
  - [ ] Match `Type could not be inferenced` in `nil_type_inference` (six lines).
- [x] Stop at `:=` for invalid FOR control variables in `for_var_usage3`, `for_var_usage4`
  and `for_loopvar1`. Suppress the empty-loop hint and later diagnostics.
- [x] Report `Integer expected` at 4:20 in `for_step` and preserve `Expression expected`
  at 6:20 ([verification](docs/history/progress-log-2026-12.md)). Constant-folded positivity
  belongs to the [unscored optimized expectation](testdata/fixtures/README.md#expected-output-variants-that-are-not-scored).
- [x] Validate loop transfers across `finally`, preserve nested loops and check
  procedure and function exits (`break_continue`, `break_in_finally`, `exit_result2`/`6`).
- [x] Report circular inheritance in `class_loop` and `class_circular`.
- [x] Accept mixed numeric case labels (`case_typecheck`). Check unary numeric
  operands in `neg_type` and `plus_non_numeric`.
- [x] Correct anchors in `property_error7`, `record_recursive2`, `resourcestring1`/`3`
  and `InnerClassesFail/sub_outside_scope`.
- [x] Match `method2`, `inherited1`, `new_array`, `not_untyped`, `in_operator3`,
  `class_operator1`/`2`, `class_const1`/`2`, `class_field_type` and `HelpersFail/helper_error2`.
- [ ] Check incompatible types and recovery in `coalesce`, `in_typecheck1` and
  `property_default1`. Forward signature diagnostics belong to 3.3.
- [ ] ⏸️ Resolve the conflicting repeat-loop warning positions in `loop_infinite`
  and `infinite_loop` only with new evidence. Preserve the passing control.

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

**Independent checks**

- [x] Preserve the case hint before `Invalid Operands` in `special_funcs2`.
- [x] Reject open arrays as variable and result types while preserving aliases,
  parameters and the unused-result hint (`open_array`).
- [x] Reject unexpected `@` in `dyn_array3`, `field_init1` and `func_ptr6`.
- [x] Reject empty grouped expressions (`member_of_void1`) and preserve `null_read_expression`.
- [ ] Match the missing dot after a class name in `method_implem6` and recheck 3.1.

- [ ] `Field has already been set` (`const_record2`, 3) and `Constant expression expected`
  (`const_record3`, 3) in record constants.
- [ ] Attribute `"]"` anchored at the `[`, plus `Dangling attribute declaration`
  (`attribute_incorrect2`, 3).
- [ ] `interface helper for T` (`HelpersFail/mixed_helper`, 3; together with 4.3).
- [ ] `OF OBJECT expected` and legacy hints (`legacy_proc_of_object`, 9).
**Owned elsewhere:**
- `special_funcs3` (`Name "X" is reserved`) is in 3.2.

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

One fixture can expose several declaration errors. Check the full output after each change.

### 3.1 Method implementation tracking — M

- [x] Report reached declarations in source order after recoverable arity errors
  (`new_class3`, `constructor_no_name`). Preserve compiler stops.
- [x] A dot in expression position stops before method completion (`inherited3`).
- [x] Parse `flags` in parameter and expression positions. Report each outstanding
  declaration separately, including all four `Match` overloads in
  `OverloadsFail/overloads_not_implem`. Cover partial implementations, constructors,
  abstract siblings and implementations supplied out of order
  ([tests](internal/frontend/method_completion_test.go)).
- [x] Warn on virtual method hiding and retain both completion errors
  (`OverloadsFail/hide_virtual`). An interface match alone does not supply a body.
- [ ] Recheck `method_implem6` after the missing-dot stop in 2.3. The current
  semicolon diagnostic still allows a spurious missing implementation.
- [ ] Track record prototypes independently. In `record_missing_imple`, diagnose
  the undeclared `Field` implementation, then report missing `Test` and `Dummy`.
  Helpers still track names. Require a failing helper overload before extending this.

### 3.2 Declaration shapes — S each

- [x] Diagnose duplicate interfaces by resolved identity and preserve the later
  `Name expected` (`class_error5`). Reject non-interface entries (`class_error4`,
  [#474](https://github.com/CWBudde/go-dws/pull/474)).
- [x] Match redeclared, partial and unimplemented interface diagnostics (4.5).
- [x] Match class reference errors in `new_class1`/`2`/`4`/`5` and `class_operator5`.
- [x] Check partial declarations and type-end recovery (`partial_class2`, `unit_prefix4`).
- [x] Diagnose undeclared implementations including inherited or implicit constructors,
  and reject nested method implementations (`class_missing_decl`, `method_implem2`/`7`).
- [ ] Separate duplicate names (`params2`) from reserved names (`classname_already_exists`,
  `special_funcs3`). Preserve allowed dotted methods.
- [ ] Track incomplete classes and duplicate fields separately. Recheck remaining
  method signature mismatches against 3.1 and helper targets against 4.3.

### 3.3 Overload and forward rules — M

- [ ] M Overloads differing only in return type are ambiguous (`overload_simple`).
- [x] Stop collecting inherited overloads at a plain method for explicit and
  implicit calls (`meth_overload_hide` in OverloadsFail and OverloadsPass, `00be56e3`).
- [ ] M Method overload visibility, `no overloaded version declared`
  (`meth_overload_simple`, `meth_private_public`).
- [ ] M `overload_missing` only produces the line 11 directive error. Restore the
  earlier declaration hint, then recover through the mismatched implementations
  on lines 15 and 19 before checking which declaration still lacks a body.
- [ ] S Forward/implementation mismatch wording (`Declaration should be…`,
  `Value-parameter expected`, default-value mismatch): `declaration_mismatch1`/`2`,
  `default_params2` (needs a constant-folded comparison of two default-value expressions in
  `mergeDefaultValues`).
- [ ] S Analyze a routine's body even when its declaration fails the overload check
  (`forwards_unit`, `IntToHex` error on line 23), and drop its spurious
  `Unit name does not match file name` warning.
- [ ] S `@IntToStr` is ambiguous (`func_ptr_constant_ambiguous`), and an inline method body
  must not see a field declared after it (`method_implem`).
- [x] Reject preconditions on overrides while checking the conditions (`contracts_precondition`).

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

### 4.2 Call and builtin checks — S each

- [x] Check `Length`, `Low`, `High` and `Inc` operands (`internal_unsupported`).
- [x] Report `Expression expected` at the closing parenthesis after a trailing comma in
  `special_funcs4`, `default_params4` and `OverloadsFail/overload_param_missing`
  ([verification](docs/history/progress-log-2026-12.md)).
- [x] Check both sides of an assignment involving untyped procedures (`assign_untyped`).
- [x] Check `assert` and `enum_byname` argument types, positions and final punctuation stops.
- [ ] ⏸️ Resolve the conflict between `lazy_func_ptr` and the lazy factory behavior
  covered in 1.3. Upstream rejects all lazy routine pointers. Applying that rule
  breaks checked factory calls, exception propagation and coalescing. Preserve
  those controls until the compatibility policy is settled.
- [x] Resolve builtins inside a `require` clause (`contracts_error2`).
- [x] Allow types and expressions in `Default` without evaluating the argument.
  Reject `Default()` at the closing parenthesis (`default_func1`).
- [x] Measure the upstream [SizeOf test](testdata/fixtures/UCornerCasesTests.pas#L2573-L2583)
  through the CLI. Compilation stops at `SizeOf` on line 1, column 7. Upstream
  prints `112` for an integer, string and two-element array. No scored script
  uses it. Park implementation until there is a scored target.

### 4.3 HelpersFail — four failures

- [ ] Retain the `for` token on `ast.HelperDecl` and check helper kinds. Verify all five
  anchors across `helper_of_delegate` and `mixed_helper` (the latter needs 2.3).
- [ ] Check `Parameters expected` in `function_helper` and both invalid type uses
  in `helper_as_type`. The `helper_error2` fix is recorded in 1.8.

### 4.4 Other FailureScripts validations — S each

- [x] Reject an empty inferred array constant in a named class (`class_const4`).
- [x] Check flag values and overflow at the enum element (`enum_scoped2`, `enum_flags_overflow`).
- [x] Stop label checks for a void selector and report the error at `of` (`case_error6`).
- [x] Diagnose procedural type calls and empty casts (`func_ptr2`, `invalid_cast` through
  `invalid_cast3`), invalid constant types (`const_3`) and invalid `old` operands (`contracts_old`).
- [x] Match `class_var_dyn1`/`2`, `external3`, `sealed`, `string_set`, `method1` and `method_implem7`.
- [ ] Check `cast_string` alongside `cast_base_type`. The upstream String cast accepts
  String and Variant. Existing go-dws tests also require Integer and Float conversion
  in [typecast_test.go](internal/interp/typecast_test.go). Establish which conversions
  to retain before changing `isValidCast`.
- [ ] Check local routine capture and delegate conversion in `func_ptr_local`.
- [ ] After 2.2, stop at a write-only property followed by `.` or `[` in `property_write5`.
- [ ] Other silent failures include `method_implem8`, `ord`, `property_compound`,
  `readonly_field` (two lines each), `proc_with_result` (three) and
  `constructor_on_instance` (four). Check property paths after 2.2.

### 4.5 Per-suite checks — one family at a time

Start with the listed examples. Rerun the whole category after each family and close
its checkbox at zero failures. Reuse earlier fixes before adding suite-specific checks.

- [x] InterfacesFail now passes inheritance, implementation, redeclaration, both
  unimplemented forwards, method syntax and partial declaration checks.
- [x] Retain interface methods with unknown parameter names for accessor
  validation (`InterfacesFail/method_decl_error1`).
- [x] InterfacesFail passes 19/19. An active unfinished conditional in
  `method_decl_error2` stops at 3:32. Skipped branches still require a closing brace (`b6c4bae0`).
- [x] Match `OverloadsFail/func_ptr_overload`, `hide_virtual` and `overloads_not_implem`.
- [ ] OverloadsFail (6). Check `overload_proc_value` separately from the five
  declaration, visibility and unit cases in 3.3.
- [ ] GenericsFail (7). Start with `array1-2`. Check positional substitution against
  `implem_mismatch1` (`T expected but u found` for the out-of-line parameter name).
- [x] Match `PropertyExpressionsFail/interface_property_auto_field` and `read_self`.
- [ ] PropertyExpressionsFail (2). Check `expr_write_readonly_property` and `external_class` after 2.2.
- [x] Widen mixed JSON coalescing to Variant (`JSONConnectorFail/coalesce_typ`).
- [ ] JSONConnectorFail (5). Check method signatures in `add_error` and `parameters_check`
  separately from `create_static`, `extend` and `plus_assign_field`.
- [ ] LambdaFail (6). Separate `no_arrow` and `no_begin` from capture and scope checks.
- [ ] OperatorOverloadFail (2). Compare `operator_overload5` and `operator_overload6`.
- [x] Check key types for `AssociativeFail/delete`.
- [ ] AssociativeFail (1). Trace malformed array bounds in `syntax1` alongside 1.8.
- [ ] AttributesFail (2). Check name resolution in `attribute_incorrect1` alongside 2.3's
  `attribute_incorrect2` recovery.
- [x] InnerClassesFail complete (`sub_outside_scope`, 1.8).

---

## Phase 5 — Execution suites

### 5.1 Triage — completed 2026-12-12

The CLI comparison below groups the first observed mismatches across the four failing
execution suites.
Treat the descriptions as starting points. Recheck full output after the first fix.

### 5.2a BuildScripts — 10 failures

- [x] Stabilize initialization and reverse finalization in `init_order1`–`5` and preserve
  `init_order6` ([verification](docs/history/progress-log-2026-12.md)).
- [x] Include the errors-only envelope in both runners for failed driver compilations
  (`ctx_main`, `scope_isolation`, commit `15a04e21`).
- [ ] Report the closing interface import in `circular_dependency1` at
  `CircularC` line 5, column 6. Keep incomplete units out of the cache.
- [ ] Publish interfaces before checking implementation imports. Exercise the
  mutual implementation uses in `circular_dependency2` and `circular_dependency3`.
- [ ] Resolve a public ancestor across a mixed interface/implementation cycle
  in `cross_dependency1`–`4`. Check both import orders and each single-unit driver.
- [ ] Recheck helper visibility in `helper_test2` and `helper_test3` once the
  mixed cycle loads. Preserve the existing `helper_test1` and `helper_test4` passes.
- [ ] Recheck the misplaced implementation header in `ImplementInWrongUnit`
  once the two implementations can import each other.
- [x] Trace direct and transitive missing units. The old loader exposed local paths
  and returned on the first failure.
- [x] **Unit discovery.** Report direct and nested missing imports at their
  source tokens, in traversal order. Keep incomplete units out of the registry
  and cache (`missing_unit1`, `missing_unit2`, `unit_namespace_error2`, `b6c4bae0`).
- [x] Verify mixed-case file discovery in `overload_scope_simple` and
  `overload_scope_chain`. Both now reach semantic analysis.
- [x] Keep each private `Test(String)` overload local to its implementing unit.
  `ExecB` and `ExecC` call their own bodies in `overload_scope_simple`.
- [x] Combine directly imported public overloads. Keep A's parameterless routine
  hidden in `overload_scope_chain` and report the failed call at line 9.
- [x] Report `Name expected` after a dot in `InvalidDottedName`
  ([verification](docs/history/progress-log-2026-12.md)).
- [x] Accept contextual identifiers such as `Empty` in unit headers and imports
  (`empty_test`).
- [x] Parse namespace headers and reach the later unknown import in
  `unit_namespace_error1`.
- [x] Re-export public dependencies of namespace units while keeping ordinary
  transitive imports private. Preserve the deprecation warning at the import
  (`unit_namespace1`, `unit_alias_deprecated`).
- [x] Resolve dotted unit receivers and qualified class names, constructors,
  casts and ancestors (`dotted_test`, `unit_namespace1`, `unit_prefix`).
  [Verification and shadowing controls](docs/history/progress-log-2026-12.md).
- [x] Preserve the first import spelling for case hints in `overload_scope_chain`
  and `subproc_in_implementation`. Parse local routines before `begin` in explicit
  unit implementations.
- [x] Load dependencies when the main source is a unit (`UnitMain`,
  `UnitWithImplemVarMain`). Render the implicit forward hint with its unit
  filename (`simple2`, `UnitMain`).
- [x] Resolve public, private and builtin calls in their declaration scopes
  (`scope_to_main`, `scope_to_unit`, [verification](docs/history/progress-log-2026-12.md)).
- [x] Report misplaced statements and the second implementation section before
  the outstanding forward in `sections_test`.
- [x] Preserve the unfinished switch and its unit filename before the driver's
  unknown name in `use_unfinished_directive`
  ([recovery and cache checks](docs/history/progress-log-2026-12.md)).
- [x] Keep grouped resource strings visible to initialization and report writes
  at the identifier in `resourcestring` ([verification](docs/history/progress-log-2026-12.md)).
- [x] Publish the merged class when the interface declares its own continuation
  in `partial_class`. Keep ordinary transitive imports hidden.
- [x] Isolate implementation variables per unit and execution in `implem_variable`.
  Preserve the declaring unit's private class and receiver identity for instance
  and class calls in `scope_class` ([verification](docs/history/progress-log-2026-12.md)).
- [x] Resolve both uses of `TMyArray.Hello` in `helper_test4` (1.6).

### 5.2b ArrayPass — seven failures

- [x] Compare nil and routine identity for `in` in `array_in_func_ptr` and `array_in_func_ptr2`.
- [x] Convert Variant inputs before modifying a Float array (`array_insert_var_in_float`).
- [x] Respect declared bounds and starting positions in `array_index_of` and `array_index_of_static`.
- [ ] Separate parsing in `array_add_subclass` from type compatibility in
  `array_assign_subclass`, `dynamic_array_assign` and callback typing in `array_map`.
- [ ] Check enum bounds in `array_static_enum_index` alongside `SimpleScripts/const_array4`.
- [ ] Trace runtime element typing in `array_of_metaclass` and write-only property
  handling in `array_properties2` (after 2.2).

### 5.2c SimpleScripts — 41 failures

- [x] Preserve the blank line in `print_multi_args` and allow `Index` as a loop variable
  in `static_class_array`.
- [ ] Resolve `EDelphi` in `exception_scoping` and trace the missing `hello` in
  `clear_ref_in_constructor assignment` and `clear_ref_in_destructor`.
- [ ] **Declarations.** Check visibility and class receivers in `class_scoping1`,
  `class_self` and `oop`. Compare hints in `nested_declarations`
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
