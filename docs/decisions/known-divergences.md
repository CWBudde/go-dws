# Known divergences and declined work

Behaviour where go-dws deliberately does not match an upstream fixture, and work that was measured
and declined. Each entry states why and what would reopen it. Scope-level exclusions (host
libraries, COM, databases, …) are in [`out-of-scope.md`](out-of-scope.md); the string model is in
[`string-encoding.md`](string-encoding.md); the bytecode VM is in [`bytecode-vm.md`](bytecode-vm.md).

## Fixtures that cannot pass as written

| Fixture | Why | Reopen when |
| --- | --- | --- |
| `SimpleScripts/include_expr` (`{$I %FILE%}` value substitution) | The expected output hardcodes the Delphi runner's paths (`Test\include_expr.pas`, `*MainModule*`), and neither runner normalizes paths. `%FUNCTION%` is not knowable at lex time. | The harness normalizes paths. |
| `SimpleScripts/for_in_str`, `for_in_str2` | UTF-16 surrogate iteration; go-dws strings are UTF-8. See [`string-encoding.md`](string-encoding.md). | Never, by design. |
| `Memory/*` leak assertions | Upstream checks `exec.ObjectCount = 0` and external-object counts, i.e. DWScript's reference counting, at a point where Go's GC has not necessarily run. Only "compiles and prints nothing" is portable. | Never, by design. |
| `FailureScripts/static_methods` | Upstream's expectation omits the `Compile Error` line although `{$FATAL}` is present. The only difference from the three cases that do report it is that its `{$FATAL}` is not at column 1 — a 5/5 correlation with no plausible mechanism, so it is not encoded. | The upstream emit site explains it. |
| `FailureScripts/class_deprecated` (4 of 8 warnings) | For a declaration's type annotation (`FField : TBase`, `property O : TOther`, …) upstream anchors the deprecation warning two columns before the type name; every expression-position use anchors at the identifier. All samples are written `: T`, so "the colon" and "type name minus two" are indistinguishable. Implementing the colon reading threads a colon position through nine `warnDeprecatedResolvedType` call sites. | The upstream emit site settles which reading is right. |

## Supported extensions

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
  expectations if a configurable closure policy is adopted. The remaining
  anonymous function and expression diagnostics in `invalid_expression`
  are separate gaps.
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
    indexed reads. Named inherited indexed reads are in open PR #472 and remain parked until
    it merges.
  - Only three fixtures use `property … reintroduce` (`property_reintroduce1`/`2`,
    `SimpleScripts/property_reintroduce`), and all three pass.
  - Parked: bare `Prop[i]`; `Obj()[i]` and other default-property postfixes; `index` directive
    combined with index parameters; `F.Prop()[i]`; writes; function-valued properties;
    unchecked execution; visibility promotions and generic specialisations; helper-property
    precedence and deprecation ordering; private-access/static/write-only call ordering.
  - Reopen only after the property-resolver consolidation (PLAN 2.2).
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
- `ConditionalDefined(s)` always folds to `False`: `{$DEFINE}` symbols live in preprocessor state
  the analyzer cannot reach. Argument validation is complete.

## Known analyzer limitations

- **Source-order abstract checks.** `var c := TC.Create;` written *before* the abstract ancestor's
  declaration misses the abstract-instantiation error, because class checks run in source order.
  The multi-pass design in [`../architecture/semantic-passes.md`](../architecture/semantic-passes.md)
  would fix it; nothing currently requires it.
- **Unused-private hints next to a compile error** are suppressed wholesale
  (`internal/semantic/unused_warnings.go`). `OverloadsFail/overloads_not_implem` contradicts this
  but fails to parse for unrelated reasons; revisit once it parses.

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
