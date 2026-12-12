# go-dws — Work Plan

Work is split into phases → tasks → subtasks. Keep completed tasks checked while their
subphase is open, so progress stays visible. When the whole subphase closes, remove its
checklist and retain the write-up in `docs/history/progress-log-<date>.md`. The completed
1.3 checklist is retained as a Phase 1 milestone checkpoint. Documentation index:
[`docs/README.md`](docs/README.md).

## Where to start

1. **Check numeric Variant conversions (5.2c).** In `variants_casts`,
   `FloatToStr(v)` accepts `'123.5'` but stops on `'12,35'` at 42:9.
   Keep the conversion local to Variants and verify the final two zeros.
2. **Check Variant truth tests and string concatenation (5.2c).** In
   `variants_is_bool`, Null already gives the wrong result before the first
   Float stops execution. Test those paths independently.

### Compatibility snapshot · 2026-12-12

Both runners agree on **1,779 of 1,795** scored in-scope fixtures, with 16 failures
and 26 skips. The [December comparison](docs/history/progress-log-2026-12.md)
found 322 new passes since the trailing comma fix and no lost passes.
The combined pass rate is 99.1%. Only LambdaFail remains below 90%.

| Suite | Floor / scored | More passes for 90% | Remaining failures at floor |
| --- | ---: | ---: | ---: |
| FailureScripts | 525 / 529 | 0 | 4 |
| BuildScripts | 49 / 49 | 0 | 0 |
| [Memory](docs/history/progress-log-2026-12.md#memory-fixture-host) | 13 / 13 | 0 | 0 |
| LambdaFail | 1 / 6 | 5 | 5 |
| ArrayPass | 115 / 115 | 0 | 0 |
| SimpleScripts | 436 / 443 | 0 | 7 |

LambdaFail needs all five remaining passes to reach 90%. These tests conflict
with supported language extensions (4.5). Keep them scored while the
compatibility policy stands. Exact diagnostic parity remains a separate goal.

Of **9** compile-only failures, 3 differ by one line and 4 produce no diagnostics.
The sets overlap. Use the classifier's distance list to find one-line failures.
Its `Sole` column counts diagnostics-only failures with one shape on that side of the diff.
All nine remaining compile-only cases are tracked as compatibility decisions
in 2.1, 4.2, 4.4 and 4.5. Keep them scored while working on execution.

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

The original backlog was split into 1.5–1.8. PRs #449–#456 are recorded under
their owning subphases. Earlier history entries keep their original “Phase 1.5”
labels.

Use the checkboxes below as the progress record. Phase 2.1 landed in
[#474](https://github.com/CWBudde/go-dws/pull/474). The remaining unmeasured helper
and default-argument contexts need a failing fixture before implementation.

### 1.5 Declaration and intrinsic diagnostics — completed 2026-12-12

The [declaration review](docs/history/progress-log-2026-12.md#parameter-groups-and-default-validation)
covers `Swap`, immutable assignments, member headers, operator declarations and
the four required defaults in `default_params1`. Record, helper, interface and
routine-pointer declarations still accept some invalid default expressions.
The measurement is complete. Reopen validation with a scored example.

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
`static_methods` remains a [known divergence](docs/decisions/known-divergences.md#fixtures-that-cannot-pass-as-written);
former tails without fixture demand remain parked there.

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
  a read-only property assignment. No fixture measures it:
  `expr_write_readonly_property` fails for an unrelated reason, `write (expr)` parsing.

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

## Phase 4 — Missing validations

DWScript reports something; go-dws compiles clean or says something else. Mostly
single-fixture work; the per-suite list is in
[`fail-suite-audit-2026-09.md`](docs/architecture/fail-suite-audit-2026-09.md).

### 4.1 Array diagnostics — completed 2026-12-12

[Append diagnostics and open-array signatures](docs/history/progress-log-2026-12.md#array-appends-and-helper-receivers)
now pass both runners. The analyzer distinguishes a literal `array of const`
parameter from a `const` dynamic Variant array without reading diagnostic names.
The `open_array` and `open_array2` controls still pass.

### 4.2 Call and builtin checks — S each

- [x] Check `Length`, `Low`, `High` and `Inc` operands (`internal_unsupported`).
- [x] Report `Expression expected` at the closing parenthesis after a trailing comma in
  `special_funcs4`, `default_params4` and `OverloadsFail/overload_param_missing`
  ([verification](docs/history/progress-log-2026-12.md)).
- [x] Check both sides of an assignment involving untyped procedures (`assign_untyped`).
- [x] Check `assert` and `enum_byname` argument types, positions and final punctuation stops.
- [x] [Check class arguments passed by reference](docs/history/progress-log-2026-12.md#default-constructors-property-visibility-and-reference-arguments)
  in `var_object`. Keep value and const widening and accept type aliases.
- [x] Distinguish bare class properties from writable fields in
  `passing_prop_var` and `passing_prop_var2`. Preserve the member error
  before the argument error for both direct and method-backed readers.
- [x] Match `lazy` assignment positions, both nested `Inc` errors and the
  stop at a second parameter modifier.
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

### 4.3 HelpersFail — completed 2026-12-12

[HelpersFail passes 18/18 and HelpersPass passes 27/27](docs/history/progress-log-2026-12.md#helper-targets-and-json-connectors).
The compiler checks target kinds, delegate aliases, missing receiver
parameters and helper names used as types.

### 4.4 Other FailureScripts validations — S each

- [x] Reject an empty inferred array constant in a named class (`class_const4`).
- [x] [Report both repeated names](docs/history/progress-log-2026-12.md#enum-elements-ranges-arrays-and-class-properties)
  in `enums4` at their identifiers. Preserve
  lookup across distinct enum types in `enums9` and `enums10`.
- [x] Stop at the comma after an incomplete range in `dotdot`.
- [x] Check the explicit dynamic array initializer and open array parameter
  diagnostic positions in `const_array3`.
- [x] Report both uses of an instance field through a class reference in
  `class_property2`. Preserve the constant and class variable controls.
- [x] [Report a non-integer string index](docs/history/progress-log-2026-12.md#string-indexing-conditional-nil-and-record-getters)
  at the closing bracket and preserve the later missing bracket in `string_get`.
- [x] Reject string element writes through a temporary or constant record
  in `record_string_field`. Preserve the unused result hint and writable fields.
- [x] Match both incompatible nil branches in `ifthenelse_expression4`.
  Preserve nil with compatible reference types.
- [x] Diagnose the incompatible getter and missing fields in `record_empty`.
  Keep the later missing member error and valid method-only record extension.
- [x] [Report invalid `abstract`](docs/history/progress-log-2026-12.md#class-methods-and-unit-interfaces) on `Dummy2` before listing all three
  unimplemented methods in `missing_member1`. Exclude the virtual abstract method.
- [x] Distinguish an abstract ancestor call from a missing inherited name
  at the two semicolons in `inherited2`.
- [x] Resolve inherited `ClassType` and report the missing default property
  once at the opening bracket in `inherited7`.
- [x] Check the first ancestor as a class in `class_error7`. Keep the second
  name error and recover to the missing operator procedure.
- [x] Reject both inline and out-of-line method bodies in a unit interface
  in `interface_implementation`. Preserve the following declarations.
- [x] Report the missing override target at the method name before the
  later parser stop in `virtual2`.
- [x] Report `Object expected` for both Boolean right operands in
  `in_operator5`. Preserve the two empty-block hints.
- [x] Check the two name positions in `nested_type2`. Preserve the
  duplicate type error before the missing name.
- [x] Keep both duplicate-name errors in `var_block1`. Resolve the
  assignment with the recovered types and anchor the unused hint at 5:4.
- [x] Distinguish a hidden global, an ambiguous nested local and a duplicate
  global loop variable in `for_var_overwrite1`.
- [x] Keep the final statement in an unterminated loop body and report
  the missing block end at the last semicolon in `for_var_usage5`.
- [x] Report both unknown class names in `missing_class1`. Preserve the
  constructor-on-instance warning between them.
- [x] Check nested class, field and type names in `class_duplicate_subtype`.
  Preserve the ambiguity hint before both duplicate-name errors.
- [x] [Recover an anonymous class initializer](docs/history/progress-log-2026-12.md#incomplete-blocks-and-class-declarations)
  in `class_nested`. Consume the inner body before diagnosing the missing outer member.
- [x] Report the duplicate default at 4:26 and the invalid procedure modifier
  at 10:24 in `default_constructor`. Allow a subclass to set its own default.
- [x] Anchor all three `property_promotion` errors on the member names.
  Preserve valid promotions and inherited access after a rejected demotion.
- [x] In `var_ambiguous_in_scope`, report duplicate names on lines 5 and 11,
  ambiguity on lines 19 and 32, and unused variables in scope-exit order.
  Keep the nested routine `Proc5` out of the unused-variable list.
- [x] Report all six warnings for unrelated classes in `is_always_false`.
  Preserve the twelve empty-branch hints in source order.
- [x] Report invalid and unknown targets at 1:20 and 2:20 in `class_of`.
  Preserve both missing-name and semicolon diagnostics at 3:20.
- [x] In `class_deprecated`, warn at the field, result, property and variable
  colons in declaration order. Keep all later class-use warnings.
- [x] Interleave each `inttostr` casing hint with its missing terminator in
  `missing_semi1`, including the final error at 2:24.
- [x] [Recover missing routine semicolons](docs/history/progress-log-2026-12.md#class-types-and-missing-semicolons)
  in `proc_semi_warning`. Warn at all four body starts and keep local
  declarations in scope.
- [x] In `ifthenelse_expression3`, report the invalid argument combination
  at 1:10. Check the void branches on lines 5 and 7 before the assignment errors.
- [x] In `operator1`, report the missing expression at 4:17, invalid operands
  at 3:6 and missing `THEN` at 4:26 in that order.
- [x] In `implements_error`, check the interface operand before the object
  at 6:14. Retain all three empty-branch hints.
- [x] [Check both array range bounds](docs/history/progress-log-2026-12.md#conditional-expressions-ranges-and-method-directives)
  in `array_range1`. Accept an endpoint distance of 1,024 in either direction.
- [x] Report both invalid enum initializers before the missing name in
  `enums2`. Preserve the Boolean and character extensions.
- [x] In `external_overload`, permit the script subclass and report both the
  prohibited overload and the missing implementation.
- [x] In `reintroduce`, resolve the nearest inherited name and retain all five
  unimplemented methods after the two invalid directives.
- [x] In `virtual1`, check the nonvirtual override at 12:17 and the four
  overlap warnings. Match all eight signature and method-kind errors on
  lines 30–41 before the fatal directive at 44:3.
- [x] In `final`, reject three uses without `override`, retain the overlap
  warning and reject attempts to override a final method on lines 22 and 29.
- [x] [Preserve the static class checks](docs/history/progress-log-2026-12.md#override-checks-and-compiler-directives)
  in `static_class1`, including both constructor checks and six missing bodies.
- [x] Emit all four `duplicate_uses` hints. Preserve file-backed units that
  share a name with an implicit unit.
- [x] Retain all six `switch_invalid2` diagnostics, including the final
  balance error at the unclosed directive.
- [x] Share the upstream include directory in both runners and warn on the
  second spelling in `include_once`. Keep ordinary includes repeatable.
- [x] Check flag values and overflow at the enum element (`enum_scoped2`, `enum_flags_overflow`).
- [x] Stop label checks for a void selector and report the error at `of` (`case_error6`).
- [x] Diagnose procedural type calls and empty casts (`func_ptr2`, `invalid_cast` through
  `invalid_cast3`), invalid constant types (`const_3`) and invalid `old` operands (`contracts_old`).
- [x] Match `class_var_dyn1`/`2`, `external3`, `sealed`, `string_set`, `method1` and `method_implem7`.
- [x] [Match `cast_string` and `cast_base_type`](docs/history/progress-log-2026-12.md#class-storage-property-recovery-and-casts).
  Keep Integer and Float formatting through `String` and recover the target type
  after a scalar cast error. Stop on a Variant-to-record cast.
- [x] Check local delegate usage. An initializer and an explicit routine address
  count as references. Preserve the hint for an unused uninitialized pointer.
- [ ] ⏸️ `func_ptr_local` expects only a local delegate rejection at 12:23.
  [Existing closure support](docs/decisions/known-divergences.md#supported-extensions)
  requires the assignment to work. Revisit if closure policy changes.
- [x] [Stop at a write-only receiver](docs/history/progress-log-2026-12.md#class-storage-property-recovery-and-casts)
  before `.` or `[` in a statement target (`property_write5`). Preserve the original
  accessor diagnostics in `property_error1` and `property_read3`.
- [x] [Report both property name collisions](docs/history/progress-log-2026-12.md#property-declarations-unused-reads-and-excess-arguments) with a class constant and class
  variable before the missing colon in `property_error11`.
- [x] Validate external property declarations at the directive
  (`external_property`). Check for a missing type and excess parameters.
- [x] Recover after a nonconstant index directive in `property_error2` and
  check the indexed getter and setter kinds independently.
- [x] Check unused default and named property instructions in `property_unused`
  and the unused class-qualified read in `const_expr_1`.
  Preserve the field control and both unimplemented method errors.
- [x] Check arity and overload ordering for `IntToBin` and `StrToInt` in
  `func_toomanyargs`. Keep the other three call diagnostics unchanged.
- [x] Reject inline and out-of-line bodies for abstract methods
  ([`method_implem8`](docs/history/progress-log-2026-12.md#inline-fields-abstract-methods-and-conversion-addresses)).
  Check `empty` bodies and preserve concrete overloads and overrides.
- [x] [Reject invalid Ord operands](docs/history/progress-log-2026-12.md#ordinal-values-fields-and-constructor-receivers)
  and preserve ordinary calls to record methods named `Ord`.
- [x] Check readonly field writers and assignment outside the declaring
  constructor (`readonly_field`).
- [x] Diagnose procedure result types at the colon (`proc_with_result`).
- [x] Warn on explicit and implicit constructor calls on existing objects
  outside constructors (`constructor_on_instance`).
- [ ] ⏸️ `property_compound` expects two errors for combined property writes.
  [Existing execution tests](docs/decisions/known-divergences.md#supported-extensions)
  require these writes to work. Keep it scored and revisit if compatibility policy changes.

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
- [x] [OverloadsFail passes 14/14](docs/history/progress-log-2026-12.md#overload-diagnostics-and-recovery).
  In `overload_proc_value`, reject both the valueless call and procedure
  address for Variant overloads. Preserve ordinary Variant arguments.
- [x] [GenericsFail passes 8/8](docs/history/progress-log-2026-12.md#generic-diagnostics-and-array-dimensions).
  Check arity, constraints, method headers and operator specialization. Keep all
  23 GenericsPass fixtures passing.
- [x] Match `PropertyExpressionsFail/interface_property_auto_field` and `read_self`.
- [x] [PropertyExpressionsFail passes 10/10](docs/history/progress-log-2026-12.md#property-writers-and-grouped-receivers).
  Reject expression accessors in `external_class` and preserve writer diagnostics
  through recovery in `expr_write_readonly_property`.
- [x] Widen mixed JSON coalescing to Variant (`JSONConnectorFail/coalesce_typ`).
- [x] [JSONConnectorFail passes 9/9](docs/history/progress-log-2026-12.md#helper-targets-and-json-connectors).
  Check method signatures in `add_error`, `parameters_check` and `extend`,
  static class use in `create_static` and compound writes in `plus_assign_field`.
  All 82 JSONConnectorPass cases pass.
- [x] Reject a valueless arrow expression in `LambdaFail/no_arrow`. All six
  LambdaPass controls still pass.
- [ ] ⏸️ LambdaFail (5). The [supported lambda forms](docs/decisions/known-divergences.md#supported-extensions)
  conflict with `no_begin`, `global_ref`, `no_capture`, `no_local_func` and the
  capture errors in `invalid_expression`. Keep them scored. The latter also
  needs anonymous function syntax before its final malformed expression.
- [x] [OperatorOverloadFail passes 6/6](docs/history/progress-log-2026-12.md#static-bounds-inference-and-operator-scope).
  Recover missing bindings in `operator_overload5` and check duplicate signatures
  in their declaring scope in `operator_overload6`.
- [x] Check key types for `AssociativeFail/delete`.
- [x] AssociativeFail passes 4/4. Keep the invalid bound at the comma and
  the expression stop at the closing bracket (`syntax1`).
- [x] [AttributesFail passes 2/2](docs/history/progress-log-2026-12.md#record-constants-attributes-and-callable-values).
  Check attribute constructors and inheritance, then recover malformed declarations.
- [x] InnerClassesFail complete (`sub_outside_scope`, 1.8).

---

## Phase 5 — Execution suites

### 5.1 Triage — completed 2026-12-12

The CLI comparison below groups the first observed mismatches across the three
remaining execution suites. Recheck full output after the first fix.

### 5.2a BuildScripts — completed 2026-12-12

Both runners pass all 49 scored drivers. Two remain skipped. The
[December log](docs/history/progress-log-2026-12.md#unit-dependency-cycles-and-helper-lookup)
records the final ten cases and repeat checks.

### 5.2b ArrayPass — completed 2026-12-12

Both runners pass all 115 fixtures. [Grouped assignment targets and indexed
getters](docs/history/progress-log-2026-12.md#property-writers-and-grouped-receivers)
close `array_properties2`. See also [array appends and helper receivers](docs/history/progress-log-2026-12.md#array-appends-and-helper-receivers).

### 5.2c SimpleScripts — 7 failures

- [x] Preserve the blank line in `print_multi_args` and allow `Index` as a loop variable
  in `static_class_array`.
- [x] [Register `EDelphi` and preserve handler scope](docs/history/progress-log-2026-12.md#exception-scope-and-object-lifetimes)
  in `exception_scoping`.
- [x] Release discarded object results and finalize program variables after
  units (`clear_ref_in_constructor assignment` and `clear_ref_in_destructor`).
- [x] Preserve both shadowing hints in `nested_declarations` at 16:7 and
  24:7. Check the output of both loops against the fixture.
- [x] Allow the same-unit member accesses in `class_scoping1` while keeping
  its unit name warning. Guard against widening access across units.
- [x] [Preserve class receivers](docs/history/progress-log-2026-12.md#block-scope-class-receivers-and-casts)
  in `class_self`. Pass the dynamic class to virtual calls through `Self`.
- [x] Bind abbreviated method implementations to their declared parameters
  and check inherited calls in `oop`.
- [x] Keep both ambiguity hints in `ifthenelse_optimize3`. Restore the outer
  constant after each branch and verify every printed value.
- [x] Warn on unrelated `is` operands in `oop_is_as`. Catch failed `as` casts
  at runtime and preserve nonvirtual calls through the cast's static type.
- [x] [Remove spurious constructor overload hints](docs/history/progress-log-2026-12.md#constructor-overrides-and-operand-diagnostics) in `inherited_constructor`
  and `new_class2`. Keep the default constructor and inherited field behavior.
- [x] Resolve the abstract constructor override in `constructor_overload`.
  Preserve the virtual overlap warning and overload hint on separate declarations.
- [x] [Preserve constructor receivers](docs/history/progress-log-2026-12.md#ordinal-values-fields-and-constructor-receivers)
  in `virtual_constructor` and `virtual_constructor2`. Accept `nil_meta_parameter` (5.2b).
- [x] Assign fields and properties through a grouped cast in `property_of_as` (5.2b).
- [x] [Resolve class storage and virtual accessors](docs/history/progress-log-2026-12.md#class-storage-property-recovery-and-casts)
  in `class_const_as_prop`, `class_var_as_prop` and `class_property`.
- [x] [Resolve `TSub.Prop`](docs/history/progress-log-2026-12.md#property-lookup-and-string-parameters) as a method when it hides the base property.
  Preserve reads through base references and casts in `method_with_name_of_prop`.
- [x] Resolve the implicit setter in `var_param_rec_method`. The two
  assignments should print 12 and 24.
- [x] Check default property lookup in `property_sub_default`.
- [x] Preserve the bound receiver when assigning a parameterless method to a
  callable property (`func_ptr_field_no_param`). Invoke factories exactly once.
- [x] [Invoke constructors with default arguments](docs/history/progress-log-2026-12.md#declarations-implicit-calls-and-operators)
  before member access in `default_parameters`. Evaluate the receiver once.
- [x] Pass the result of `Test1` to `StrToInt` in `exception_nested_call2`.
  Preserve the exception at 3:32 and both caller frames. SimpleScripts
  disables symbol dictionary hints, including the unused result hint.
- [x] In `func_ptr_property`, end the variable block before the assignment
  at 31:1. Keep the casing hint at 33:7 and both lines of event output.
- [x] [Fold `Trunc`](docs/history/progress-log-2026-12.md#constant-rounding-loop-variables-and-defined) for constant numeric arguments in `consts_expr`.
  Preserve the neighboring `Round` call and reject nonconstant arguments.
- [x] Check adjacent unary and binary signs in `plus_plus_minus_minus`.
  Match all four ambiguity warnings and keep spaced signs unambiguous.
- [ ] Trace nonvirtual property access on a nil receiver in
  `ifthenelse_optimize2`. Parsing succeeds. Execution stops at the indexed
  getter in `t.P[1].S` at 16:3, before the setter runs.
- [x] Distinguish runtime `Defined`, final `ConditionalDefined` and point-of-use
  `{$IF Defined(...)}` in `defined`.
- [x] Resolve Integer `Low` and `High` by type in `for_step_overflow`. Verify
  all 42 iterations and leave the operand unevaluated.
- [x] Unwrap Variant values in `ord` and round floating-point payloads.
- [x] Convert numeric Variants at String parameter boundaries in `params_autocast`.
  Keep the original argument numeric for the caller.
- [ ] Accept both decimal separators in numeric Variant conversions in
  `variants_casts`. Check `IntToStr` for Null and False and reject malformed input.
- [ ] In `variants_is_bool`, make `Null is False` true. Check Undefined, zero,
  nonzero numbers and strings. Preserve the Float labels at 18:23 when
  concatenating a String with a numeric Variant.
- [ ] Distinguish `=`, `==` and `===` in `variants_strict`. Check tokenization,
  semantic analysis and evaluation for Integer, Float and String pairs,
  including all three self-comparisons.
- [x] In `class_operator3`, check `Field+=str[i]` at 15:7. The first call
  should print `12`. The string and empty calls should both print `12abc`.
- [x] Resolve named enum bounds in `const_array4` (5.2b).
- Also counted here are three [known divergences](docs/decisions/known-divergences.md)
  (`for_in_str`, `for_in_str2`, `SimpleScripts/include_expr`). Keep those three parked.

### 5.2d Memory — complete

[All 13 scripts pass in both runners](docs/history/progress-log-2026-12.md#memory-fixture-host).
The shared host covers external object lifetimes and throwing constructors.
The gate compares script output independently of GC timing and Delphi leak counters.

### 5.3 Measurement before dispatch changes

- [ ] ⚠️ Find a failing call where an expected type breaks an argument-ranking tie.
  Keep the passing ambiguity test `OverloadsFail/overload_simple` (3.3). Return type is outside
  `types.SignaturesEqual`. If upstream evidence requires a tie-break, record the
  chosen declaration in `ast.SemanticInfo` for checked execution. Verify the evaluator
  executes that declaration, since `ResolveOverloadMultiple` has no expected-type input.
- [ ] ⚠️ Locate corpus failures for direct record function-pointer calls (`R.Stored()`,
  `R.Factory()`) and record methods shadowing `Ord`. The Variant case in
  `SimpleScripts/ord` passes independently. Keep the record method control
  in [ord_test.go](internal/frontend/ord_test.go).

---

## Phase 6 — Gated

Gate closed. LambdaFail needs four more passes to reach 5/6. Every scored in-scope category must reach **≥80%** in both runners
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
