# Known divergences and declined work

Behaviour where go-dws deliberately does not match an upstream fixture, and work that was measured
and declined. Each entry states why and what would reopen it. Scope-level exclusions (host
libraries, COM, databases, …) are in [`out-of-scope.md`](out-of-scope.md); the string model is in
[`string-encoding.md`](string-encoding.md); the bytecode VM is in [`bytecode-vm.md`](bytecode-vm.md).

## Fixtures that cannot pass as written

| Fixture | Why | Reopen when |
| --- | --- | --- |
| `SimpleScripts/for_in_str`, `for_in_str2` | UTF-16 surrogate iteration; go-dws strings are UTF-8. See [`string-encoding.md`](string-encoding.md). | Never, by design. |
| `Memory/*` leak assertions | Upstream checks `exec.ObjectCount = 0` and external-object counts, i.e. DWScript's reference counting, at a point where Go's GC has not necessarily run. Only "compiles and prints nothing" is portable. | Never, by design. |

The [static property stop](../history/progress-log-2026-12.md#static-property-stop)
resolved `static_methods`. Both runners now supply the logical source
name used by [include expressions](../history/progress-log-2026-12.md#include-expressions).

## Supported extensions

- **Lazy callbacks.** `FailureScripts/lazy_func_ptr` expects the declaration
  of a lazy routine pointer to fail. The [execution tests](../../internal/interp/lazy_callback_test.go)
  require callback invocation, forwarding and repeated reads. The
  [factory tests](../../internal/interp/routine_pointer_assignment_recovery_test.go)
  also require delayed suppliers and exception propagation. Both runners
  retain the three case hints and lack only the declaration error.
  Revisit if the compiler gains a mode that rejects lazy routine pointers.

- **Compound property assignments.** `FailureScripts/property_compound`
  expects errors for both scalar and indexed `+=`. DWScript's
  `ReadPropertyWriteExpr` rejects combined assignment before selecting
  the writer. go-dws tests require [scalar dispatch](../../internal/interp/compound_receiver_test.go)
  and [single evaluation of indexed targets](../../internal/interp/compound_index_once_test.go).
  Keep this failure scored. Revisit if the project adopts a mode that rejects
  compound property writes.

- **Local delegates.** `FailureScripts/func_ptr_local` expects a compiler error
  for assigning a nested routine to a procedure variable. DWScript's
  `WrapUpFunctionRead` rejects that conversion when `coAllowClosures` is disabled.
  go-dws supports local references and returned callbacks in the same compile
  pipeline. [Execution tests](../../internal/interp/routine_pointer_assignment_recovery_test.go)
  require both to work. The fixture stays scored as a failure. Revisit if the
  project adopts a configurable closure policy.

- **Lambda captures and statement bodies.** `LambdaFail/global_ref`,
  `no_capture`, `no_local_func` and the first two errors in `invalid_expression`
  require DWScript's closure restrictions. The pinned compiler checks these
  when `coAllowClosures` is disabled. go-dws supports
  [capture by reference](../guide/lambdas.md#closures-and-variable-capture),
  including mutation and nested capture, as covered by the
  [execution tests](../../internal/interp/lambda_test.go). Revisit those
  expectations if a configurable closure policy is adopted. The [anonymous function and malformed operand](../history/progress-log-2026-12.md#anonymous-functions-and-arrow-results)
  in `invalid_expression` now match. Only the two capture errors remain.
  `LambdaFail/no_begin` expects another `end` after a statement lambda
  containing a `begin … end` block. go-dws also accepts the documented
  [single-block form](../guide/lambdas.md#procedure-lambda). Revisit if the
  syntax policy changes. All five failures remain in the score.

- **Helper inheritance.** `helper(ParentHelper) for T` and
  `record helper(ParentHelper) for T` remain supported as deliberate extensions.
  Existing parser and runtime tests cover inherited methods, overrides, properties,
  and multilevel inheritance. Removing this syntax would break existing go-dws
  programs; its unsupported upstream shape is therefore excluded from diagnostic
  parity work. See [Helpers](../guide/helpers.md#helper-inheritance).
  Reopen only if the compatibility policy changes or new compatibility requirements
  require a separate strict mode.

## Behaviour without a fixture that demands it

Each was measured against the corpus and has zero fixture yield. Reopen only on new evidence (a
fixture, a user report, or an upstream test).

- Unused-private hints for record fields and class vars (no usage tracking).
- Record-type metaclass member access via the type name.
- Class invariants: parsed into `ClassDecl.Invariants`, never evaluated.
- Type-parameter constraints `<T: TObject>`: parsed, ignored.
- Function-pointer `= nil` comparison still reports "operator = requires comparable types".
- A for-in loop variable is not checked against a set's element type.
- Subrange bounds are not checked at compile time; no fixture declares a subrange type.
- Reintroduced-property compatibility brackets (`Prop()`) beyond the shipped read contexts.
  - Shipped: explicit, unqualified and named-inherited scalar reads; named and unqualified
    indexed reads. [Named inherited indexed reads](../../internal/frontend/property_inherited_indexed_test.go)
    shipped in [#472](https://github.com/CWBudde/go-dws/pull/472).
  - Only three fixtures use `property … reintroduce` (`property_reintroduce1`/`2`,
    `SimpleScripts/property_reintroduce`), and all three pass.
  - Parked: bare `Prop[i]`; `Obj()[i]` and other default-property postfixes; `index` directive
    combined with index parameters; `F.Prop()[i]`; writes; function-valued properties;
    unchecked execution; visibility promotions and generic specialisations; helper-property
    precedence and deprecation ordering; private-access/static/write-only call ordering.
  - The resolver consolidation is complete (PLAN 2.2). Reopen parked contexts on new evidence.
- Qualified builtin calls through `Internal`/`System` (`Internal.Abs(-3)`), and method-call
  syntax on those qualifiers.
- Former PLAN 2.1 tails, measured against the truncated-call carrier (October 2026). No fixture
  contains these shapes:
  - `Default.Low(;` reports the parser's `Expression expected` at the `;`. Upstream stops
    earlier with `Unknown name "Default.Low"` at the member token, as the completed
    `Default.Low(Integer)` already does. The enumeration-type form of the same shape
    (`TElement.low(;`, `FailureScripts/enums8`) is fixed.
  - `PrintLn(debugbreak(;` drops the pedantic casing hint for `debugbreak` and reports only
    `")" expected`. The top-level `debugbreak(;` keeps it, and `FailureScripts/debugbreak`
    passes.
  - Nonempty and EOF recovery after reintroduced-property brackets. `t.Prop2(1;` reports two
    `")" expected` errors without the compatibility hint, and `t.Prop2(` at EOF reports
    `";" expected` before `")" expected`. The shipped `t.Prop2(;` recovery passes
    (`property_reintroduce1`/`2`).

## Known analyzer limitations

- **Source-order abstract checks.** `var c := TC.Create;` written *before* the abstract ancestor's
  declaration misses the abstract-instantiation error, because class checks run in source order.
  The multi-pass design in [`../architecture/semantic-passes.md`](../architecture/semantic-passes.md)
  would fix it; nothing currently requires it.
- **Unused-private hints** depend on when errors are reported.
  [The collector](../../internal/semantic/unused_warnings.go) suppresses field
  and name-based method hints after an error. `OverloadsFail/overloads_not_implem`
  passes because the field hint precedes six missing-body errors.

## Hint configuration

Case-mismatch hint parity is pursued only for categories whose upstream runner configuration is
verified (see "Evidence for case-mismatch hint settings" in
[`../../testdata/fixtures/README.md`](../../testdata/fixtures/README.md)). For any other category,
recover the runner configuration first.

## Refactors not worth doing

Measured and declined:

- Clearing source `// TODO` markers as a task in itself: the real ones are tracked in `PLAN.md`.
- Converting panics to errors: panics are not used for control flow.
- Splitting `visitor_statements.go` / `visitor_declarations.go` by size alone: each is one
  cohesive dispatch.
