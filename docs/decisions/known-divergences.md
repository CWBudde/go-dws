# Known divergences and declined work

Behaviour where go-dws deliberately does not match an upstream fixture, and work that was measured
and declined. Each entry states why and what would reopen it. Scope-level exclusions (host
libraries, COM, databases, …) are in [`out-of-scope.md`](out-of-scope.md); the string model is in
[`string-encoding.md`](string-encoding.md); the bytecode VM is in [`bytecode-vm.md`](bytecode-vm.md).

## Fixtures that cannot pass as written

| Fixture | Why | Reopen when |
| --- | --- | --- |
| `SimpleScripts/for_in_str`, `for_in_str2` | The interpreter counts code points when indexing and measuring strings. See the [JavaScript comparison](#non-ascii-output-in-generated-javascript). | Never, by design. |
| `Memory/*` leak assertions | Upstream checks `exec.ObjectCount = 0` and external-object counts, i.e. DWScript's reference counting, at a point where Go's GC has not necessarily run. Only "compiles and prints nothing" is portable. | Never, by design. |

The [static property stop](../history/progress-log-2026-12.md#static-property-stop)
resolved `static_methods`. Both runners now supply the logical source
name used by [include expressions](../history/progress-log-2026-12.md#include-expressions).

## Non-ASCII output in generated JavaScript

The [JavaScript target](compiler-backends.md#javascript-output) uses native
UTF-16 strings. The [interpreter](string-encoding.md) stores UTF-8 and counts
Unicode code points. Both iterate whole code points in `for … in`. They
differ when an operation measures or indexes the resulting string.

| Fixture | Interpreter | Generated JavaScript |
| --- | --- | --- |
| [SimpleScripts/for_in_str](../../testdata/fixtures/SimpleScripts/for_in_str.pas) | Indexing the three characters gives hexadecimal ordinals `1D538 003B1 1D516`. | Indexing the five code units gives `0D835 0DD38 003B1 0D835 0DD16`. |
| [SimpleScripts/for_in_str2](../../testdata/fixtures/SimpleScripts/for_in_str2.pas) | The four iterated strings have lengths `1 1 1 1`. | The lengths are `2 1 1 2`. The two supplementary characters each occupy a surrogate pair. |
| [FunctionsString/chr](../../testdata/fixtures/FunctionsString/chr.pas) | Only `B` prints. The script explicitly checks for one code point per supplementary character. | Five length checks and one concatenation check print their `bug` lines before `B`. Two supplementary characters occupy four code units. |

The two loop fixtures match the JavaScript expectations. The adapted
`chr` script has only a [UTF-8 expectation](../../testdata/fixtures/FunctionsString/chr.txt),
so it remains a JavaScript failure. No measured fixture differed solely
because of `Copy`, although its offsets and count also use code units in JS.

Two more fixtures differ on accented text because of library behavior.
Each engine matches its own expected output.

| Fixture | Interpreter | Generated JavaScript |
| --- | --- | --- |
| [FunctionsString/case](../../testdata/fixtures/FunctionsString/case.pas) | `ASCIIUpperCase` changes ASCII letters only and prints `HELLO éRIC!`. | Native uppercasing also changes `é`, giving `HELLO ÉRIC!`. |
| [FunctionsString/compare_locale](../../testdata/fixtures/FunctionsString/compare_locale.pas) | The French comparison of `côte` and `coté` returns `-1` under the interpreter's French accent ordering. | Node's `localeCompare` returns `1` for that pair with locale `fr`. |

Five of the 31 stdout differences involved non-ASCII text. The comparison
on 2026-12-25 used program output before diagnostic envelopes in the
[16 folders](compiler-backends.md#javascript-fixture-scores). Of 975
drivers, 957 ran on both engines. The upstream `js` fixture
frontend rejected 18, including 17 expected compiler diagnostics.
Recheck collation when Node or its locale data changes. Revisit the other
entries if the string model or target-specific expectations change.
The [production JavaScript report](compiler-backends.md#production-javascript-for-plan-23b)
measures DWScript expectations separately on all 975 drivers.

To compare a fixture from the repository root, substitute any path above.

```sh
src=testdata/fixtures/SimpleScripts/for_in_str.pas
out=$(mktemp -d)
go run ./cmd/dwscript run "$src" > "$out/interpreter"
go run ./cmd/dwscript compile --target js -o "$out/check.js" "$src"
node "$out/check.js" > "$out/javascript"
diff -u "$out/interpreter" "$out/javascript"
```

## Supported extensions

The following extensions are enabled by default. Both fixture runners opt
into [DWScript compatibility](../history/progress-log-2026-12.md#dwscript-compatibility-checks)
for every script. All eight affected compile-only fixtures now pass.

- **Lazy callbacks.** Compatibility mode rejects the routine pointer declaration
  in `FailureScripts/lazy_func_ptr`. Default [callback](../../internal/interp/lazy_callback_test.go)
  and [factory](../../internal/interp/routine_pointer_assignment_recovery_test.go)
  tests cover repeated reads, forwarding and exception propagation.
- **Compound property assignments.** Compatibility mode rejects scalar and
  indexed writes in `FailureScripts/property_compound`. Default behavior retains
  [scalar dispatch](../../internal/interp/compound_receiver_test.go) and
  [single evaluation of indexed targets](../../internal/interp/compound_index_once_test.go).
- **Local delegates and captures.** Compatibility mode applies restrictions
  corresponding to disabled `coAllowClosures` in `FailureScripts/func_ptr_local`
  and LambdaFail's `global_ref`, `no_capture`, `no_local_func` and
  `invalid_expression`. The default supports [capture by reference](../guide/lambdas.md#closures-and-variable-capture)
  and [returned callbacks](../../internal/interp/routine_pointer_assignment_recovery_test.go).
- **Statement lambdas.** In compatibility mode a nested block needs its own
  terminator before the lambda's `end` (`LambdaFail/no_begin`). The default
  accepts the [single-block form](../guide/lambdas.md#procedure-lambda).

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
  - Checked property reads share one resolver, semantic binding and evaluator entry point.
    Reopen parked contexts on new evidence.
- Inherited constructor sets can be ambiguous when a synthetic parameterless constructor competes
  with an all-optional signature (candidate policy; see the
  [error-message guide](../guide/error-messages.md)).
- Record indexed properties beyond declarations: caller references, expression accessors,
  forwarding and receiver capture at run time (see the [records guide](../guide/records.md)).
- Qualified builtin calls through `Internal`/`System` (`Internal.Abs(-3)`), and method-call
  syntax on those qualifiers.
- After a write to a read-only property inside `begin…end`, upstream reports a follow-up
  diagnostic for the value left unconsumed; go-dws reports only `Cannot set a value for a
  read-only property`. `PropertyExpressionsFail/expr_write_readonly_property` covers
  expression setters and does not exercise this block context.
- Full validation of declaration modifiers and default expressions across all callable types.
  Regular routine, native record, helper and interface defaults are checked.
- Helper overloads: the overload policy is unchanged until fixtures distinguish mixed receiver
  roles, inheritance, Variant ranking or common argument expectations (see the
  [helper overload measurement](../architecture/helper-overload-measurement-2026-10.md)).
  Outstanding helper method bodies are tracked by name (`HelperType.ForwardedMethods`), while
  class and record methods are tracked per overload in declaration order.
- Exact matching of explicit overloads outside OverloadsFail/OverloadsPass, and comparison of
  composite (non-scalar) defaults between forward and implementing declarations.
- `SizeOf`: upstream expresses sizes in Variant slots (`UCornerCasesTests.pas`, the `SizeOf`
  test prints `112`); go-dws has no `SizeOf` and stops with `Unknown name "SizeOf"` at line 1,
  column 7 of that script. No scored fixture uses it.
- Overload selection by result type. Ordinary calls rank arguments with no result-type
  tie-break; taking a routine reference uses the expected routine signature, as the pinned
  upstream compiler does. No in-scope failure involves a record callable field or a record
  method shadowing `Ord` either.
- Truncated-call recovery tails, measured against the truncated-call carrier. No fixture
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

- Clearing source `// TODO` markers as a task in itself: a marker becomes work only under the
  [acceptance rules](v1-compatibility-target.md#accepting-work).
- Converting panics to errors: panics are not used for control flow.
- Splitting `visitor_statements.go` / `visitor_declarations.go` by size alone: each is one
  cohesive dispatch.
