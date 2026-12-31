# Known divergences and declined work

This page distinguishes deliberate differences, verified behaviour and open
language questions. See [host-library scope](out-of-scope.md), the
[string model](string-encoding.md) and the [bytecode VM](bytecode-vm.md)
for their separate compatibility decisions.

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

The two in-scope failures above concern strings. The cases below come from
upstream unit tests, smaller examples and earlier reports. Use the
[measurement rules](../../PLAN.md#working-rules) before changing language
behaviour. A passing control alone gives no reason to widen a feature.

### Working controls

- **Early class construction.** In both modes go-dws [predeclares class names](../../internal/semantic/class_construction.go).
  The [construction checks](../../internal/frontend/early_construction_test.go)
  use the completed virtual methods while keeping source-order member lookup.
  A [class-reference variable](../guide/dwscript-features.md#classes) selects
  the target at runtime. go-dws checks that target for all constructors.
  The pin explicitly checks [virtual constructors](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsMethodExprs.pas#L706-L717)
  and omits the check in [static allocation](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsMethodExprs.pas#L658-L672).

- **Routine variables and nil.** [The comparison tests](../../internal/frontend/callback_nil_test.go)
  distinguish a call from an assignment check. The [guide](../guide/lambdas.md#testing-whether-a-callback-is-assigned)
  covers return types and operand order. This measurement leaves comparisons
  between two callable variables and stored interface values unchanged.

- **Integer subranges.** The pinned compiler rejects `type T = 1..10;` at
  the type declaration. The [go-dws extension](../guide/dwscript-features.md#type-aliases-and-subranges)
  checks the declared bounds at compile time and values at run time.
  The extension applies to the AST evaluator in both language modes.

- **Class invariants.** The pinned compiler reads `Invariants` as a field
  name. The [go-dws parser](../guide/contracts.md#class-invariants) preserves
  a separate clause in the AST for source tools. The evaluator ignores the
  clause and lowering rejects the class.

- **Record type values.** [Name and visibility checks](../../internal/frontend/record_meta_test.go)
  cover aliases and qualified names. The [runtime test](../../pkg/dwscript/record_meta_test.go)
  assigns an alias to `m` and increments `m.Count`. Reading `R.Count` prints 1
  on each run of the same program.
- **Generic constraints.** [Specialization checks](../../internal/frontend/generic_constraints_test.go)
  already reject unrelated classes in `GenericsFail/constraint1`. Specializing
  `T: TObject` with `Integer` also produces a type error.
- **Set iteration.** [Loop checking](../../internal/semantic/analyze_for_in.go)
  compares a declared variable with the element type. A `String` variable
  iterating over a set of enumeration `T` gets `Incompatible types: "String" and "T"`.
  [for_in_set](../../testdata/fixtures/SetOfPass/for_in_set.pas) covers valid iteration.
- **Call selection.** [Ordinary overloads](../history/progress-log-2026-12.md#dispatch-measurement)
  rank arguments without a result-type tie-break. A routine reference can supply
  an expected signature. A record's [own `Ord` method](../../internal/frontend/ord_test.go)
  accepts a Float. A record field holding a doubling function returns 6 for `r.cb(3)`.
- **Callable signatures.** Each [helper overload](../guide/helpers.md#overloaded-implementations)
  needs its own body or exemption. The [Phase 15 checks](../history/progress-log-2026-12.md#phase-15-callable-signatures-and-overloads)
  cover declaration matching, inherited constructors, defaults, helper
  selection and [stored callbacks](../guide/lambdas.md#calling-a-stored-callback).
- **Indexed records and property calls.** The [Phase 16 checks](../history/progress-log-2026-12.md#phase-16-indexed-records-and-property-calls)
  cover [record indices](../guide/records.md#indexed-property-declarations),
  grouped and chained reads, assignment through `reintroduce` properties,
  returning callbacks and declaration hiding. The three `property_reintroduce`
  fixtures and both property expression suites pass.
- **Qualified builtins.** [Unit-local lookup](../guide/error-messages.md#qualified-builtins)
  accepts `Internal.Abs` and `Default.PrintLn`. It rejects `System.Abs` and
  unit-qualified compiler specials before reading their arguments, even
  for [incomplete calls](../../internal/frontend/truncated_call_test.go).
- **Interrupted calls.** [Nested DebugBreak](../../internal/frontend/debugbreak_test.go)
  keeps reached hints. [Malformed property reads](../../internal/frontend/property_interruption_test.go)
  distinguish the recoverable missing closer from the enclosing reader's diagnostic.
- **Read-only writes.** [The statement list](../guide/error-messages.md#read-only-property-writes)
  diagnoses the first unread value token at script scope, inside a block
  and in a routine body. A semicolon can finish the rejected assignment.
- **Private record fields.** [Usage tracking](../../internal/frontend/private_fields_test.go)
  distinguishes each field declaration from shadowing names, property
  parameters, fields in other units and class variables.
- **Private-member diagnostics.** A recoverable error leaves the
  [dictionary walk](../../internal/frontend/private_timing_test.go) enabled.
  A compiler stop skips it. The field hint in
  `OverloadsFail/overloads_not_implem` precedes all six missing bodies.
  [Interface matching](../../internal/frontend/private_methods_test.go)
  exempts the implementing overload only.

### Open comparisons

- **Untyped overloaded references.** When `Fn` and `Pick` each have Integer
  and String alternatives and `Pick` expects different callback signatures,
  go-dws rejects `n.Pick(@Fn)`. The [pinned source](../history/progress-log-2026-12.md#157-helper-ranking-and-argument-context)
  leaves the selected global overload uncertain for this input. Give
  `@Fn` a [typed callback variable](../guide/helpers.md#choosing-an-overload)
  before calling `Pick`.
- **Static inherited access.** In a static method, `inherited Prop[i]` and
  `inherited Prop()[i]` still fail. The [pinned source](../history/progress-log-2026-12.md#168-property-declaration-visibility)
  leaves the upstream diagnostic uncertain. The [inherited access tests](../../internal/frontend/property_inherited_indexed_test.go)
  cover both forms with a receiver.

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
