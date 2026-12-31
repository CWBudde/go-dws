# Helper overload candidate measurement — October 2026

This note records the source evidence for the first candidate-selection batch for
member and helper call diagnostics. The acceptance matrix describes intended compile diagnostics;
verification results belong in the progress log. It does not establish complete
helper overload compatibility or runtime dispatch parity.

## Pinned source and provenance

The reference is DWScript commit
[`1dbf8a90329cc3f2638516e89c0668f916c1ddb9`](https://github.com/EricGrange/DWScript/tree/1dbf8a90329cc3f2638516e89c0668f916c1ddb9).
The locally inspected source files were checked against the Git blob hashes in
the saved recursive tree for that commit:

| Source | Git blob SHA |
| --- | --- |
| `Source/dwsCompiler.pas` | `cffe42f756f8f0a44eeae0e045d6bb2bbe7878b4` |
| `Source/dwsSymbols.pas` | `b10f40daf7130fc62c2bf5edf36d51d2c4e142fe` |
| `Source/dwsExprs.pas` | `4cd954122252e5a4b4e505acc4eed7a88b35fe84` |
| `Source/dwsCompilerUtils.pas` | `73f667cbf1050fff6415c24f8012640b2983b384` |

The compiler copy `/tmp/phase15-dwsCompiler.pas` matches this pin. The older
`/tmp/go-dws-13-pointer-upstream-compiler.pas` does not match it; its line numbers
must not be used as the pinned compiler evidence.

## Candidate selection and selected-signature checking

`ReadTypeHelper` first chooses a helper that supplies the member, minimizing
receiver-to-target distance and stopping at an exact target. It does not pool
same-name members from all applicable helpers.
[Source: helper lookup](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L14827-L14839).

The looked-up method's `IsOverloaded` flag chooses the overload path, even when
only one marked declaration is visible. An unmarked singleton proceeds directly
to argument checking. Consequently, a marked singleton with wrong types or
counts reports no matching overload, rather than the ordinary argument-type or
count diagnostic.
[Source: helper overload dispatch](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L14904-L14906).

`CollectMethodOverloads` gathers visible same-name methods from the declaring
structure. It can walk parents while the last encountered method is overloaded,
and excludes parent methods already represented by a child method. There is no
instance/class/static filter in this collector. Helpers use `ReadMethOverloaded`;
the native `ReadStaticMethOverloaded` filtering path is separate.
[Source: collection and call paths](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7251-L7328).

For parenthesized calls, arguments are read before ranking. Successful ranking
changes the function symbol and then checks the selected signature. Failed
ranking emits one no-overload diagnostic at the member's script position, returns an error
expression of `AnyType`, and skips selected-signature checking. Finding a helper
but failing to select an overload therefore does not justify another
inaccessible-member diagnostic.
[Source: failure and recovery](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7522-L7527),
[source: read, select, check](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7669-L7679).

## Receiver ownership and mixed sets

| Helper method | Upstream parameter role |
| --- | --- |
| Instance method | `Self` has the helper target type |
| Nonstatic class method for a class or record | `Self` has the target's metatype |
| Class method for a primitive or interface | No `Self` parameter |
| Static class method | No `Self` parameter |

These roles follow `THelperSymbol.CreateSelfParameter`; `SetIsStatic` removes any
previous Self parameter.
[Source: helper Self](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L9652-L9673),
[source: static removal](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L4939-L4947).

For homogeneous instance sets, the bound receiver participates as argument zero;
an explicit helper-name call writes that receiver as its first argument. For
mixed sets, upstream constructs the argument list using the initially looked-up
method: `TOverloadedExpr` inserts the receiver only when that method starts with
`Self`. Ranking then compares every candidate against this same argument list.
The initial helper-member read may also convert an object receiver to a metatype.
[Source: overloaded expression](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsExprs.pas#L7551-L7574),
[source: receiver conversion](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L14871-L14902).

The initial method cannot be assumed to be the first source declaration: member
lookup uses a sorted table and binary search, and sorting can exchange equal-name
entries. Mixed receiver roles require separate concrete measurements; ranking
only the written arguments against signatures with Self removed is insufficient
to describe upstream behavior.
[Source: symbol lookup](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L6966-L7002),
[source: sorting](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L7043-L7073).

## Recoverable children and declaration order

The argument reader continues through recoverable child errors before outer
ranking. A common parameter expectation is available only when all candidates
support that position with compatible expected types.
[Source: argument reading](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7732-L7801),
[source: common expectation](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsExprs.pas#L7998-L8014).

For outer overloads `Take(Integer, String)` and `Take(String, Integer)`, consider
`Take(Inner(true), Other(true))`: `Inner` is a marked singleton Integer function
expecting Integer; `Other` is an ordinary Integer function expecting Integer.
The source-derived order is Inner no-overload, Other argument-type error, then
Take no-overload. Inner recovers as AnyType; both outer candidates reject it.
Ranking asks the parameter type whether it accepts the argument type, so
AnyType's permissive compatibility in the opposite direction does not help.
Error-expression skipping applies only after successful ranking.
[Source: ranking direction](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7363-L7368),
[source: ordinary type compatibility](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L6203-L6207),
[source: Integer compatibility](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L6243-L6249),
[source: AnyType compatibility](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L8928-L8931),
[source: error-expression skip](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompilerUtils.pas#L683-L708).

Unknown identifiers are a separate recovery case: the pinned compiler calls
`AddCompilerStop`, so reading every later child is not established for them.
[Source: unknown-name stop](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L4918-L4922).
Inline bodies are compiled immediately after their method is added, before later
declarations; the existing `HelpersFail/helper_overload_error` fixture covers this
boundary.
[Source: inline body timing](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L3860-L3874).

## Bounded acceptance matrix

The compile acceptance assertions live in
[helper_overload_candidates_test.go](../../internal/frontend/helper_overload_candidates_test.go).
Verification results are recorded in the October progress log.

| Context | Candidate cases | Expected boundary |
| --- | --- | --- |
| Primitive, record, class, interface receivers | Marked singleton: valid, short, excess, wrong type | Valid selects; failures report one no-overload at the member |
| The same receivers | Two homogeneous instance overloads: valid, short, no-match | Selection and rejection occur before selected-signature checking |
| Singleton and multiple-candidate receiver calls | `[]` and `nil` | Preserve contextual array/reference arguments |
| Explicit helper name | Marked singleton: valid, short, wrong supplied/receiver type | Written Self participates in candidate matching |
| Bound helper-body call | Marked singleton: short, wrong type | Use the visible lexical declaration set |
| Receiver, explicit helper, bound body | Nested recoverable no-match plus failing ordinary sibling | Both child errors precede the enclosing no-overload |
| Receiver and explicit helper | Successful selection with a failing ordinary child | Emit that child diagnostic once |

## Ranking questions from the October measurement

The [December measurements](../history/progress-log-2026-12.md#156-helper-receivers-and-declaration-ownership)
cover mixed owners, inheritance, imported helpers, conversion costs, tied
helper candidates and callback context. The original questions follow.

The first batch does not replace the shared Go overload-ranking policy. Upstream
uses Variant-to-Integer cost 256 versus cost 1 for other compatible Variant
promotions, and boxing into Variant costs 128. It also favors deeper declaring
structures on equal parameter scores; a final tie produces an ambiguity hint
and retains the first ranked candidate. Go's shared resolver has different
weights and reports unresolved ties as errors. These require further measurements.
[Source: Variant ranking](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7375-L7385),
[source: boxing and ties](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7449-L7495).

Further work includes mixed instance/class/static sets, metaclass helper targets, imported-helper
availability, and contextual arguments across multiple differing signatures.
Go's `helper(ParentHelper)` syntax also needs its own extension contract: the
pinned `ReadHelperDecl` requires `for` immediately and does not parse a parent
helper. Helpers applicable through target-class inheritance can be measured
against this pin; parent-helper syntax cannot be presented as pinned support.
[Source: helper declaration grammar](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L10429-L10441).

## Runtime execution follow-up

The candidate-measurement batch recorded these two execution defects. The execution
follow-up fixes both, with compiled acceptance tests in
[helper_overload_execution_compiled_test.go](../../internal/interp/helper_overload_execution_compiled_test.go)
and inherited metadata checks in
[helper_metadata_test.go](../../internal/interp/runtime/helper_metadata_test.go).

```pascal
type H = helper for Integer
 function Pick(v: Integer): String; overload; begin Result := 'integer'; end;
 function Pick(v: String): String; overload; begin Result := 'string'; end;
end;
var item: Integer;
PrintLn(item.Pick('x'));       // string; previously integer
PrintLn(H.Pick(item, 'x'));    // string
```

Checked receiver, explicit-name and helper-body calls now retain the compiler's
declaring helper and original overload slot. Out-of-line implementations replace
that slot in place. Argument preparation uses that declaration's flags before any
argument evaluation; static Variant selection and lazy forcing are preserved.
Calls without compiler metadata rank signatures from runtime types instead of
choosing the first matching arity. This fallback does not establish unchecked lazy
call parity or revise the shared overload-ranking policy.

The port's parent-helper extension previously collapsed an inherited runtime
overload set to the parent's primary (last) method when the child had no own set:

```pascal
type H = helper for Integer
 function Pick(v: Integer): Integer; overload; begin Result := 11; end;
 function Pick(v: String): Integer; overload; begin Result := 12; end;
end;
type J = helper(H) for Integer end;
var item: Integer;
PrintLn(item.Pick(1));       // 11; previously 12
PrintLn(J.Pick(item, 1));    // 11; previously 12
PrintLn(H.Pick(item, 1));    // 11
```

`internal/interp/runtime/helper_metadata.go` now recurses through
`GetMethodOverloads`, preserving the parent's complete set and owner. Tests cover
an empty grandchild, local-name hiding, and inherited methods mutating parent
storage when a child has a same-named class variable. Agreement on the Integer
candidate is a port-extension correctness requirement; it is not evidence of
upstream parent-helper syntax support.

Direct call analysis now retains the established first-declared helper precedence
within one target tier; descendants can hide ancestors and alias-specific tiers
retain priority. The existing `HelpersPass/helper_precedence` fixture and compiled
controls pin that behavior. A failed match stays with that candidate owner. Bound
body calls retain their lexical owner and visible signatures, even when another
helper supplies the same member. Function helpers with a shared label retain their
source declaration identity, since their synthetic names alone are not unique.
Receiver eligibility checks use the same owner as candidate selection.

The runtime matrix has 23 compiled cases spanning primitive, record, class and
interface receivers in both declaration orders; explicit-name and bound calls;
static Variant, lazy/var arguments, receiver/argument side effects, class/static
roles, inline visibility, out-of-line bodies, strict aliases, and owner collisions.
One unchecked execution control and two compile diagnostic cases pin fallback and
ownership rejection. For the later results see the
[helper ranking cases](../../internal/testutil/equivalence/helper_ranking.go)
and [argument checks](../../internal/testutil/equivalence/helper_arguments.go).
