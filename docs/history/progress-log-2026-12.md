# Progress log — December 2026

## 2026-12-12 — Deterministic unit order (PLAN 5.2a)

BuildScripts passed 7–9 drivers across twelve harness runs. The registry seeded its
topological queue and built its dependent lists by iterating maps. Initialization
and finalization could therefore choose different orders for the same program.

The registry now preserves registration order across cache loads and execution
clones. Dependencies still initialize first. Units that become ready together
enter the queue in reverse registration order. Recomputing the order for the same
graph now gives the same sequence, so finalization reliably reverses initialization.

The engine regression test runs each compiled driver three times. It reproduced
the failures of `init_order1` through `init_order5` before the fix and also covers
the existing `init_order6` dependency chain. Registry tests cover independent units,
a diamond, re-registration and clone isolation.

Twelve CLI runs and twelve Go harness runs agreed on the same 12 passes and 37
failures in BuildScripts (two skipped). The full in-scope comparison agreed on
1,438 passes and 357 failures. The five ordering drivers were the only changed
results relative to the old floor. `just fixture-update` raised BuildScripts from
7 to 12 with all other category floors unchanged.

## 2026-12-12 — FOR header diagnostics (PLAN 1.8)

The frontend regression test reproduced three empty-loop hints in place of
compiler stops and a step error anchored at the start of the loop. The analyzer
now checks the control variable before reading either bound. It tracks routine
boundaries so nested blocks can use a local counter even when it shadows a global.
The step type error remains recoverable, preserving the later missing expression.

After #472 merged, both runners agreed on 1,450 passes before this change and
1,454 afterward. Only `FailureScripts/for_var_usage3`, `for_var_usage4`, `for_loopvar1`
and `for_step` changed. The FailureScripts floor rose from 337 to 341.

## 2026-12-12 — Missing trailing call arguments (PLAN 4.2)

The parser accepted a trailing comma in both ordinary argument lists and calls
whose first identifier could introduce a record field. Both paths now require
an expression after the comma. The compiler stops at the closing parenthesis
and retains completed arguments on the truncated call. Record literals still
accept trailing separators.

The CLI and Go harness agreed on 1,457 in-scope passes and 338 failures. Only
`FailureScripts/special_funcs4`, `FailureScripts/default_params4` and
`OverloadsFail/overload_param_missing` changed. The first fixture preserves the
earlier string diagnostic and suppresses the later directive error. The fixture
floors rose from 341 to 343 for FailureScripts and from 3 to 4 for OverloadsFail.

## 2026-12-12 — Diagnostic recovery, declarations and execution (PLAN 1.6–5.2)

The runner fix in `15a04e21` and language changes in `61557a46` raised 11 suite floors.
The CLI and Go harness agreed on the names of all 236 remaining in-scope
failures. Compared with `b002fb6a`, 102 fixtures moved from failing to passing
and none moved back. The in-scope score rose from 1,457 to 1,559 of 1,795.
The 26 skips and the upstream expected files are unchanged. The full harness
also counts host-library suites, bringing its denominator to 2,014.

| Suite | Before | After | Change |
| --- | ---: | ---: | ---: |
| FailureScripts | 343 | 422 | +79 |
| InterfacesFail | 10 | 17 | +7 |
| ArrayPass | 103 | 108 | +5 |
| BuildScripts | 12 | 14 | +2 |
| PropertyExpressionsFail | 6 | 8 | +2 |
| SimpleScripts | 400 | 402 | +2 |
| AssociativeFail | 2 | 3 | +1 |
| HelpersFail | 13 | 14 | +1 |
| InnerClassesFail | 0 | 1 | +1 |
| JSONConnectorFail | 3 | 4 | +1 |
| OverloadsFail | 4 | 5 | +1 |

### Compiler and evaluator changes

- The lexer accepts full-width binary literals and reports malformed numbers at
  the offending token. The parser preserves positions for operators, declaration
  names, argument separators and control statements. Recovery covers misplaced
  `else`, missing block ends, unexpected `@`, empty groups and missing type names.
  `Index` works as a loop variable outside property directives.
- Loop transfers respect routine and finally boundaries. Exit diagnostics
  distinguish procedures and functions. A void case selector stops label checks.
  Numeric case labels compare across integer and floating-point types.
- The analyzer checks unary operands, membership, constant types, open arrays,
  class variables, flag enum limits, enum alias members, casts and indexed string
  writes. Builtin argument checks preserve case hints and punctuation stops.
  Checked `Default(expr)` uses the resolved type without running the expression.
- Class checks cover cycles, sealed and partial declarations, class references,
  duplicate interfaces, property accessors and implicit ancestors. An inherited
  constructor is callable without declaring a local implementation. Method
  completion follows declaration order after recoverable arity errors. Overloads
  still share a completion key, tracked in 3.1.
- Interface checks distinguish forward declarations, redeclarations and missing
  implementations. A class must explicitly implement a base interface to claim it
  through a derived interface. Subclasses still inherit implemented interfaces.
- Contracts resolve builtins and class references, including `old TObject`.
  Overrides cannot introduce preconditions. Class callback calls evaluate their receiver once.
- Indexed records copy by value on initialization. Array membership recognizes
  nil and routine identity. Searches honor static
  bounds and object identity. Float insertion converts a Variant before shifting
  the array. Associative deletion checks the key type. Coalescing JSON with an
  ordinary scalar yields Variant, while two JSON branches preserve member access.
- Both runners now apply the upstream errors-only envelope to failed BuildScripts
  compilations (`15a04e21`). This accounts for `ctx_main` and `scope_isolation`.
  SimpleScripts gained `print_multi_args` and `static_class_array`.

### Verification and remaining work

Compare the CLI report from `go run ./cmd/fixture-report --cli <binary> --in-scope
--list-fails --classify` with `FIXTURE_LIST_FAILS=1 go test -count=1 ./internal/interp
-run '^TestDWScriptFixtures$' -v`. Two runs produced identical CLI reports across all 41 in-scope categories.
`just fixture-update` refreshed the status report and the suite floors.
`go test ./...` and `go vet ./...` passed. Race checks passed for the frontend,
semantic analyzer, evaluator, parser, lexer, type system and public DWScript API.

Applying the upstream ban on lazy function pointers broke four existing interpreter
test families covering lazy callback factories, repeated reads and exceptions.
The change was withdrawn and `lazy_func_ptr` remains open in 4.2.

The CLI probes used `var a := 1;` followed by one standalone call per script.
`Swap()` and `Swap(a, a, a)` report argument counts. `Swap(a,)` reports a missing
expression. `Swap(a a)` and `Swap(a` report a missing closing parenthesis.
No failing fixture exercises those calls. Running `SizeOfSpecial` from
`UCornerCasesTests.pas` through the CLI stops at the first call with
`Unknown name "SizeOf"`. The upstream slot-count example expects `112`,
but lies outside the scored scripts.

Eleven compile-only failures differ by one line. These include overloaded
routine selection, declaration visibility and property recovery. The conflicting
repeat-loop anchors still need evidence. The next implementation batch should
preserve declaration identity when matching an out-of-line method to one overload.

## 2026-12-12 — Class overload completion and interface recovery (PLAN 3.1, 4.5)

A class used to keep one pending entry per method name. Implementing one overload
cleared its siblings, and the final diagnostic could point at a different declaration.
The analyzer now retains the original name, position and method metadata for each
declaration. It checks each method's implementation and abstract status in declaration
order, following upstream `TCompositeTypeSymbol.CheckMethodsImplemented`. An early
setter diagnostic marks only the declarations it reports. Helper and record tracking
remain separate.

- `OverloadsFail/overloads_not_implem` now parses the `flags` parameter and reports
  the unused private field before six missing bodies, including four `Match` overloads.
- `OverloadsFail/hide_virtual` warns at the method name and then checks both classes.
- `FailureScripts/inherited3` stops at a dot where the argument expression should
  start, suppressing the later missing-body error.
- `InterfacesFail/method_decl_error1` reports unknown parameter types at their names.
  A recovery signature preserves arity so both property accessors can be checked.
  Implementing an interface still requires concrete method bodies.

Two comparisons across all 41 in-scope categories agreed on 1,563 passes,
232 failures and 26 skips. The four gains above are the only changes from
`b30c9344`. InterfacesFail reached 18/19, OverloadsFail 7/14 and FailureScripts
423/529. The latter is one pass short of the 80% gate despite rounding to 80%.

Verification included `go test ./...`, `go vet ./...`, `just fixture-update`
and `go test -count=1 -race ./internal/frontend ./internal/semantic ./internal/parser ./internal/types`.

### Remaining dependencies

`procedure Hello(s : {$if );` reproduces the remaining interface fixture's
failure without an interface. The unfinished directive consumes the remaining
source. Parser recovery stops at the colon and filters out the later directive
diagnostic. A fix needs to preserve the order of lexer and parser errors.

Direct missing units currently expose the search paths. In `missing_unit2`,
recursive loading returns on `DummyUnit` before reaching `Dummy`. The loader
needs the original import positions, source filenames and recovery across errors.

## 2026-12-12 — Import diagnostics, conditional stops and method hiding (5.2a, 4.5, 3.3)

The loader keeps each import token until its dependencies have loaded. Missing
units accumulate in source order across recursive calls. Search and read errors
retain their original cause. A failed dependency prevents registration and caching
of its importers. Exact spelling takes priority within each extension, followed
by a case-insensitive search. Both overload drivers now reach the private String
overload in `overloadB.pas`, which still fails semantic analysis.

BuildScripts gained `missing_unit1`, `missing_unit2`, `unit_namespace_error2`,
`empty_test` and `InvalidDottedName`. Unit names accept contextual identifiers
such as `Empty`. In the last case the parser had accepted an operator
as part of a unit name. It now stops on the token after the dot. Twelve runs
per runner agreed on the same 19 passes and 30 failures, with two skips.

InterfacesFail reached 19/19. In `method_decl_error2` the active conditional
stops on the unexpected closing parenthesis before the parser can diagnose
the truncated parameter list. A skipped branch still requires its closing brace.

OverloadsFail reached 8/14. For `meth_overload_hide`, the plain declaration
in the intermediate class hides the Float signature. The Integer and no-argument
calls still resolve. The OverloadsPass control exposes all three candidates.

Two full CLI and Go comparisons agreed on all 41 in-scope categories and
every failing name. The seven gains bring the scored result to 1,570/1,795
with 225 failures and 26 skips. The full harness recorded 1,570/2,014 with
27 skips. Only the three category floors above changed.

## 2026-12-12 — Namespace units and qualified receivers (PLAN 5.2a)

The parser accepts namespace units and either placement of the deprecation
directive around the header semicolon. The printer retains the modifier and
message. A namespace unit exposes its public dependencies when imported.
Tests cover nested and shared dependencies, private implementation imports,
ordinary units and the warning position at the importing name.

The analyzer selects the active unit for a dotted receiver and records that
choice for execution. A local declaration can shadow the prefix. Qualified
classes now work as constructor receivers, cast targets and ancestors.
String addition reads the results of parameterless functions on either side.

Two full CLI and Go comparisons agreed on all 41 in-scope categories and every
failure name. BuildScripts gained `unit_namespace_error1`, `unit_alias_deprecated`,
`unit_namespace1`, `dotted_test` and `unit_prefix`, reaching 24/49. No existing
pass was lost. Only the BuildScripts floor changed. The in-scope score is
1,575/1,795 with 220 failures and 26 skips. The full harness scored 1,575/2,014
with 27 skips.

Twelve additional BuildScripts comparisons matched by fixture name. The full
Go suite, go vet and race tests for the seven affected packages passed.
Lint reported zero new findings on changed lines. The repository-wide check
still stops at 1,262 findings.

## 2026-12-12 — Unit overloads, lexical scope and main sources (PLAN 5.2a)

The analyzer combines public overloads from direct imports. An implementation
can add a private overload, and the evaluator uses the selected body for
qualified and unqualified calls. A later private declaration cannot replace
a builtin or an imported routine selected at an earlier call site. Tests cover
both import orders and a public Variant overload competing with a private
String overload. The drivers `overload_scope_simple`, `overload_scope_chain`,
`scope_to_main` and `scope_to_unit` now match.

The compiler uses the first import spelling for case hints and preserves their
order against main-source diagnostics. The parser accepts nested routines in
the declaration part of an explicit implementation routine. This closes
`subproc_in_implementation`.

The CLI, embedding API, loader and frontend share import discovery for programs
and units. This closes `UnitWithImplemVarMain`, which previously passed only in
the Go harness after frontend loading was fixed. The forward hint in an imported
interface retains its filename in `UnitMain` and `simple2`.

Both full comparisons matched across 41 in-scope categories, including the
names of all 212 failures. All eight gains were in BuildScripts, now 32/49.
No passes were lost. The in-scope score reached 1,583/1,795 with 26 skips.
The full harness scored 1,583/2,014 with 27 skips.

The full Go suite, vet and race tests for eight affected packages passed after
restoring access to later private routines without a competing import and
preserving user overloads of builtins. Changed lines had zero lint findings.
The repository-wide lint check still reported 1,262 findings.

## 2026-12-12 — Grouped resource strings (PLAN 5.2a)

The parser wraps multiple resource strings in a declaration block. The analyzer
now shares the enclosing scope for that block and preserves the resource string
flag on each symbol. Writes point to the name. A control verifies that writes
to ordinary constants still point to the assignment operator.

Both full comparisons gained only `BuildScripts/resourcestring`, including
the unit-name warning and the assignment error at line 24, column 5. Twelve
more runs in each harness agreed on the remaining 16 names. The BuildScripts
floor rose to 33/49, bringing the in-scope result to 1,584/1,795 and the full
result to 1,584/2,014.

The full Go suite passed. Vet and race checks passed for the frontend and
semantic packages, and lint reported zero findings on changed lines.

## 2026-12-12 — Unit storage, class identity and partial exports (PLAN 5.2a)

Explicit implementations have their own environment for each execution.
The evaluator binds routine bodies, initialization and finalization to that
environment. The body survives the declaration copy made when binding a method.
The `implem_variable` driver now prints 20, 10, 20, 11, 0. A two-unit control
also checks a caller parameter, instance and class methods, finalization and
a second execution of the same compiled program.

Private classes have unit-specific registry keys and retain their source names
at runtime. In `scope_class`, the base unit constructs its private `TChild`.
Both its instance method and class method use the base implementation. The
driver still reaches the public child's overrides.

In `partial_class`, the second interface continues the imported class and now
exports it with both units' members. A facade that only imports the first unit
keeps the class hidden from the driver.

Two complete comparisons agreed on all 208 remaining in-scope failures.
The three gains raised BuildScripts to 36/49 and the overall results to
1,587/1,795 in scope and 1,587/2,014 across the full corpus. Twelve additional
BuildScripts runs in each harness matched by name. The full Go suite passed,
as did race tests and vet for five affected packages. Lint found no issues on
changed lines.

## 2026-12-12 — Imported helper constants (PLAN 1.6 and 5.2a)

`HelperUser.pas` failed at line 6 because the importing analyzer lacked
`HelperLib`'s public helper. Registering it exposed a second failure during
constant evaluation. The helper now retains the declared type and the value
folded in its original scope. Both the block constant and the class constant
can read `TMyArray.Hello`, and `helper_test4` prints `Hello`.

Embedding tests also cover an Integer helper whose String constant depends
on a unit constant, mixed-case access and string concatenation. Private
helpers, ordinary transitive imports and imports after a routine declaration
remain unavailable in that routine's source scope.

Both complete comparisons gained only `BuildScripts/helper_test4`. Twelve
more BuildScripts runs in each harness agreed on the 12 remaining failures.
The floor rose to 37/49, bringing the totals to 1,588/1,795 in scope and
1,588/2,014 across the full corpus. The full Go suite passed. Vet and race
tests passed for semantic analysis, types and the embedding API. Lint
reported zero issues on changed lines.

## 2026-12-12 — Recoverable unit diagnostics (PLAN 5.2a)

The frontend keeps source positions for unknown unit switches, including a
switch cut off at EOF. It emits these errors at the import, before later
driver diagnostics. In `use_unfinished_directive` the unknown DEF switch in
`UnfinishedDirective` precedes the unknown `!` in the main file. A nested
import test puts the two messages on different lines in reverse numeric order.

The parser diagnoses executable statements in explicit declaration sections
and continues past a duplicate implementation header. In `sections_test`
the six misplaced statements and the header error precede the missing
implementation of `Stuff`. A malformed resource string still stops at the
missing name, preserving the single diagnostic in `resourcestring2`.

Strict unit loads reject recovered units. The cache excludes those units
and their importers. Existing tests for explicit ERROR and FATAL directives,
malformed literals and valid routine bodies still pass.

The CLI reported circular dependencies for all ten remaining BuildScripts
drivers. Only `circular_dependency1` expects an interface cycle error.
The others need implementation imports resolved after publishing interfaces.

Two complete comparisons gained only `sections_test` and
`use_unfinished_directive`. Twelve additional BuildScripts comparisons in
each runner matched by name. The floor is 39/49, with 1,590/1,795 passing
in scope and 1,590/2,014 across the full corpus. The full Go suite passed.
Vet and race tests passed for the lexer, parser, unit registry and frontend.
Lint reported zero issues on changed lines.

## Unit dependency cycles and helper lookup

2026-12-12 · PLAN 5.2a completed

The loader validates interface imports after discovering the graph.
`circular_dependency1` reports the closing reference in `CircularC` at line 5,
column 6. A failed graph leaves no new registrations or cache entries.
A recovered source error also prevents strict reuse of its importers,
including peers reached through an implementation cycle. Clearing the
registry and loading either cached peer restores the whole graph.

The frontend publishes each interface before checking implementations that
need it. Both `circular_dependency2` and `circular_dependency3` run, as do
`cross_dependency1`–`4` with either import order or a single direct import.
Initialization preserves acyclic dependencies and interface prerequisites.
The evaluator resolves unrelated helpers in the caller's scope, so a
transitive dependency registered earlier no longer wins in `helper_test2`
and `helper_test3`.

In `ImplementInWrongUnit`, the warning and compiler stop point at the dot
after the imported class name. A regression test separates the dot from
the identifier with spaces. A locally continued partial class can still
implement its own methods.

Two complete CLI and Go comparisons gained exactly these ten drivers and
lost no passes. Twelve further BuildScripts runs per runner matched at
49/49 with two skips. Only the BuildScripts floor changed. The in-scope
total reached 1,600/1,795 and the full corpus reached 1,600/2,014.

The CLI's pretty output identifies the file containing the closing import
and omits the main script's unrelated source line. The final rebuilt CLI
and Go harness agreed by failure name across all 41 in-scope categories.
`go test ./...` passed. Vet and race checks passed for the affected packages,
and changed-line lint found no issues.

## Private method overloads

2026-12-12 · PLAN 3.3

The compiler now checks the visibility of each overload against its declaring
class before ranking conversions. When this narrows the candidates, argument
preparation and dispatch use the selected signature. A public Float method
can therefore accept an integer outside its class even when a private Integer
method would be an exact match. Calls within the class retain that exact match.

`OverloadsFail/meth_private_public` now reports both failed calls followed by
two unused-method hints at the private declarations. Disabling symbol
dictionary diagnostics preserves both errors. Tests cover two private overloads
with one used, interface dispatch, omitted parentheses, both declaration orders,
an inherited call, a class method, a nil receiver and a private var parameter.

Two complete CLI and Go comparisons agreed on all 194 in-scope failures.
The only gain was `OverloadsFail/meth_private_public`. OverloadsFail rose
to 9/14, OverloadsPass stayed at 39/39 and the totals reached 1,601/1,795
in scope and 1,601/2,014 across the full corpus.

The full Go suite passed. Vet and race checks passed for the frontend,
semantic analyzer, evaluator and embedding API. Changed-line lint was clean.

## Rejected overload bodies and anonymous compilation

2026-12-12 · PLAN 3.3

A missing overload directive leaves the rejected signature out of the symbol
table but retains its parameter and result types for body analysis. A regression
test calls that rejected signature from initialization and checks that the call
fails and both interface forwards remain unresolved. The compiler reports
`IntToHex` type mismatches at each argument using zero-based parameter numbers.
The internal builtin diagnostic expectations changed only for these messages.

Upstream `UScriptTests.pas` passes the filename for execution and only
`source.Text` for compilation failures. Both runners now compile the main
source anonymously in compile-only mode. They retain the source path for
relative imports and includes. The paired `forwards_unit` tests verify the
four errors in OverloadsFail and the filename warning in OverloadsPass.

Two full comparisons agreed on all 193 in-scope failures. The only gain was
`OverloadsFail/forwards_unit`, raising the suite to 10/14. OverloadsPass stayed
at 39/39 and BuildScripts at 49/49. Totals reached 1,602/1,795 in scope
and 1,602/2,014 across the full corpus.

The full Go suite passed. Vet and race checks passed for the CLI command
package, frontend, semantic analyzer and interpreter. Changed-line lint
reported zero issues.

## Overload diagnostics and recovery

Four fixtures closed the remaining OverloadsFail gaps in 3.3 and 4.5.

- `overload_proc_value` rejects a valueless procedure call and a procedure
  address when selecting a Variant overload. Typed callbacks remain valid.
- `overload_simple` reports ambiguity for signatures differing only by result,
  checks a duplicate body for unused results and points failed calls at the name.
- `meth_overload_simple` reports class and record conflicts at the declaration
  keyword and stops on a misplaced `overload` after `virtual`. The record
  error follows the ambiguous methods at `end`. The existing go-dws extension
  for valid method-only or static-only records remains in place.
- `overload_missing` restores the directive hint and checks implementations
  against the declared signatures. After a mismatch, the analyzer checks the
  body against the latest local declaration without replacing its signature.
  This preserves subsequent call diagnostics and missing-body checks.

Two repeat CLI and Go comparisons agreed on all 189 remaining in-scope
failures. Only these four cases changed from failing to passing. OverloadsFail
reached 14/14 and OverloadsPass stayed at 39/39. The updated floors match all
41 in-scope categories, with 1,606/1,795 passing in scope and 1,606/2,014
across the full scored corpus.

The full Go suite passed. Vet and race tests passed for the embedding API,
frontend, parser, semantic and types packages. Changed-line lint reported
zero issues. The embedding API retains the existing `Syntax Error` prefix
for missing overload directives.

## Strict arguments and duplicate routines

Two FailureScripts cases closed in 3.3. In `strict_parameter_type`, a single
routine now checks the original argument type before contextual conversion.
An Integer literal fails against `type Float` and `type Variant`. Ordinary
Float promotion and strict overload selection keep their existing behavior.

In `func_external`, the duplicate is the second implementation of `Deprec`.
The compiler reports the repeated name at 18:11 and checks both bodies,
preserving the warnings about `Dummy`. Duplicate class methods and overloads
retain their completed-header diagnostic. The change preserves go-dws support
for distinct signatures without an explicit initial overload directive,
including helper methods.

Both runners agreed twice on all 187 remaining failures with no lost passes.
FailureScripts reached 425/529. All 41 in-scope floors matched the comparison,
with 1,608/1,795 passing in scope and 1,608/2,014 across the full scored corpus.
Vet and race tests passed for the frontend, semantic analyzer and embedding
API. Changed-line lint reported zero issues.
The full Go suite passed with `go test ./...`.

## Inline fields, abstract methods and conversion addresses

Three FailureScripts cases closed in 3.3 and 4.4.

- `method_implem` retains the duplicate implementation diagnostic and reports
  the later field at 17:13. Inline bodies see earlier and inherited fields.
  Local classes defer their own bodies until their fields are registered.
  Qualified implementations retain the complete field list.
- `method_implem8` rejects inline and qualified implementations of abstract
  methods. Recovery checks the rejected body. Tests cover `empty`, a concrete
  sibling overload and a derived override.
- `func_ptr_constant_ambiguous` preserves the case hint and reports ambiguity
  at the read in `Assigned(p)`. The builtin registry distinguishes the overloads
  of `IntToStr`, `StrToInt` and `FloatToStr` from optional arguments. The CLI
  printed `5` and `101` through two typed callbacks from one inferred address.
  User-defined overloaded addresses remain separate work. Existing optional
  argument handling for `IntToHex`, `Pos` and `Trim` is unchanged.

Two CLI and Go comparisons agreed on all 184 remaining failures with no lost
passes. FailureScripts reached 428/529. All 41 in-scope floors matched, with
1,611/1,795 passing in scope and 1,611/2,014 across the full scored corpus.
Vet and race tests passed for the frontend, semantic analyzer, builtins,
types and embedding API.
The full Go suite passed and changed-line lint reported zero issues.

## Method headers and local delegates

Five FailureScripts fixtures closed in 2.3 and 3.1.

- `method_implem6` stops at the token after a local class name when the dot
  is absent. The semantic stop takes precedence over the parser's semicolon
  error at that position and suppresses outstanding method checks. Tests
  cover records, units, comments, line breaks and end of input.
- `method_implem4` and `declaration_mismatch3` check the class modifier and
  the declared keyword, including interchanged constructors and destructors.
- `method_implem5` and `nested_method` report a missing function type after
  an explicit parameter list. The checker retains the prototype's result
  scope and keeps diagnostics before a later nested implementation stop.
  A parameterless function with an abbreviated header inherits its declared
  return type in the runtime as well. A compiled execution test exercises
  both instance and class functions.

In 4.4, initializing a delegate and taking a routine's address now count as
references. An uninitialized variable still gets an unused hint. The expected
file for `func_ptr_local` contains only the rejection of a nested procedure.
The previous hint came from go-dws. Rejecting that assignment broke
`TestRoutinePointerAssignment_LocalReferencesAndFactories`, so the fixture
remains open under [local delegate compatibility](../decisions/known-divergences.md#supported-extensions).

Both runners agreed on 179 remaining failures with no lost passes. All 41
in-scope floors matched. FailureScripts reached 433/529. The combined total
of 1,616/1,795 passes crosses 90%, with ten suites still below their individual
thresholds. Across the full scored corpus, 1,616/2,014 pass.

The full Go suite passed. Vet and race checks passed for the parser, frontend,
semantic analyzer, types, interpreter, runtime and embedding API. Changed-line
lint reported zero issues.

## Ordinary forward diagnostics and defaults

The final three fixtures in 3.3 passed together with `params2` in 3.2.

- `declaration_mismatch2` distinguishes a parameter-count error from a
  parameter-name error. Both point to the first token after the signature.
- `declaration_mismatch1` checks the routine kind, result and parameter
  modes. The forward still binds after an error, so the body and subsequent
  calls see its original signature. A repeated `export` still stops compilation.
- `default_params2` rejects changed defaults for class methods and free
  routines. Checks compare folded scalar values and allow omission. An
  execution test verifies that a caller's local variable cannot rebind the
  constant in an omitted forward default. Explicit overload selection still
  permits renamed parameters. Composite and unevaluable defaults need
  separate evidence before extending comparison.
- `params2` reports repeated names across comma and semicolon groups, without
  dropping arguments or changing the signature seen by later calls.

This closes the 3.3 checklist. Earlier batches covered method hiding,
[private overloads](#private-method-overloads), [rejected bodies and anonymous
compilation](#rejected-overload-bodies-and-anonymous-compilation),
[ambiguity and recovery](#overload-diagnostics-and-recovery),
[strict arguments and duplicates](#strict-arguments-and-duplicate-routines),
[inline fields and conversion addresses](#inline-fields-abstract-methods-and-conversion-addresses)
and override preconditions (`contracts_precondition`). OverloadsFail remains
at 14/14 and OverloadsPass at 39/39.

Repeat CLI and Go comparisons agreed on all 175 remaining in-scope failures.
No passes were lost. All 41 category floors matched, including FailureScripts
at 437/529. The totals reached 1,620/1,795 in scope and 1,620/2,014 across
the full scored corpus.

The full Go suite passed. Vet and race checks passed for frontend, parser,
semantic analysis, AST, evaluator and embedding API packages. Changed-line
lint reported zero issues.

### Record methods and external declarations

- Closed 3.1 with `record_missing_imple`. Attempting to implement a field
  reports the error at the member name. The compiler then reports the missing
  `Test` and `Dummy` bodies at their declarations. Record methods join the
  class completion list in source order. A validated implementation resolves
  only the matching instance or static overload.
- Earlier 3.1 work covered recoverable arity errors, parser stops, constructors,
  `flags` parameters, partial and out-of-order overload implementations,
  abstract siblings, virtual hiding and interface matches. Method headers
  check the routine keyword, class modifier and explicit result annotations.
  The [frontend tests](../../internal/frontend/method_completion_test.go)
  cover the ordering and recovery rules.
- In 3.2, `class_external` now reports the invalid external method and the
  meaningless forward hint before the final `String expected` stop. Unit
  interfaces retain their implicit-forward hint.

Two runs of both fixture runners agreed on all 173 remaining failures.
These two new passes raised FailureScripts to 439/529, with no lost passes
across the 41 categories. The totals reached 1,622/1,795 in scope and
1,622/2,014 across the full scored corpus.

The full Go suite passed. Vet and race checks passed for the frontend,
parser, semantic analyzer, types, AST and embedding API. Changed-line lint
reported zero issues.

### Reserved names and class forwards

- Checked compilation now diagnoses reserved special names on variable,
  ordinary class field, class and standalone routine declarations
  (`special_funcs3`). The class diagnostic follows the field error at
  the closing `end`. Recovery retains bindings for subsequent expressions.
  Tests cover this separately from unchecked evaluation, which still
  supports lexical shadowing. Dotted methods and property names remain legal.
- Reserved class declarations leave built-in types available. Class and
  interface forwards share a source-ordered list. Repeated forwards retain
  their original identity and update the completion position. A duplicate
  definition reports at the start of its body (`classname_already_exists`).
- Access through an unfinished class reports the incomplete class before
  the missing member stop (`class_not_defined`). An unresolved ancestor
  produces both use-site and final errors (`missing_class2`). The port
  still accepts a parent completed later in the same program.

Repeated CLI and Go fixture comparisons agreed on all 169 remaining
failures. The four gains raised FailureScripts to 443/529. All 41 category
floors matched with no regressions. Totals reached 1,626/1,795 in scope
and 1,626/2,014 across the full scored corpus.

The full Go suite passed. Vet and race checks passed for the frontend,
parser, semantic analyzer, types, AST and embedding API. Changed-line lint
reported zero issues. Renaming reserved identifiers preserved the lambda
and unit examples' output and the inline-types example's existing diagnostics.

### Partial classes and member collisions

Six additional FailureScripts fixtures close the 3.2 checklist.

- `method_duplicate_override` retains both unimplemented declarations and
  gives the missing-overload hint at the second name. Qualified duplicate
  implementations still report an error.
- `member_duplicates` checks fields, properties and methods in source
  order. A conflict with an earlier method suppresses its missing-body
  diagnostic while unrelated declarations still need implementations.
- `partial_class1` and `partial_class3` keep checking members after an
  ancestor error, preserving the original parent and the later parser stop.
- `partial_class4` reads trailing `partial` after class modifiers, compares
  each part with the flags already in effect and checks external ancestry.
- `partial_class5` retains the earlier type on a name collision. The
  rejected forward declaration gets its own anonymous completion error.

Earlier 3.2 work checked duplicate and invalid interfaces
(`class_error4`, [#474](https://github.com/CWBudde/go-dws/pull/474),
and `class_error5`), partial and missing interface declarations, class
references (`new_class1`, `2`, `4`, `5` and `class_operator5`), type-end
recovery (`partial_class2` and `unit_prefix4`), undeclared and nested
implementations, [repeated parameters](#ordinary-forward-diagnostics-and-defaults),
[external declarations](#record-methods-and-external-declarations) and
[reserved names and class forwards](#reserved-names-and-class-forwards).

Repeat comparisons of both runners agreed on all 163 remaining failures
and all 41 category floors. No passes were lost. FailureScripts reached
449/529, with 1,632/1,795 in scope and 1,632/2,014 across the scored corpus.

The full Go suite passed. Vet passed for the frontend, parser, semantic
analyzer, interpreter, types, AST and embedding API. Race checks covered
the same packages, limited to partial continuation tests in the interpreter.
Changed-line lint reported zero issues.

### Generic diagnostics and array dimensions

- GenericsFail reached 8/8 and GenericsPass stayed at 23/23. The parser
  retains parameter constraints and the delimiters that anchor argument
  diagnostics. Specialization preserves compile-time checks in source order
  even when a template has no uses. The analyzer checks arity, duplicate
  names, invalid constraint names, class ancestry and record arguments.
- Out-of-line generic method headers compare names by position, report case
  hints and diagnose a duplicate implementation once across specializations.
  Failed class operator specialization reports at the concrete use before
  the enclosing assignment error in the template. The
  [constraint tests](../../internal/frontend/generic_constraints_test.go) and
  [method tests](../../internal/frontend/generic_method_headers_test.go)
  cover valid, invalid and unused declarations.
- Named and inline arrays now share dimension parsing. Each dimension can
  supply a bounded ordinal type or an explicit range. The analyzer retains
  earlier bound errors across a missing dimension. AssociativeFail reached
  4/4 with `syntax1`, while AssociativePass stayed at 27/27. The execution
  runners agree on `ArrayPass/array_static_enum_index` and
  `SimpleScripts/const_array4`.

Two full comparisons agreed on all 153 remaining in-scope failures. Ten
fixtures gained passes and none regressed. All 41 category floors matched.
ArrayPass reached 109/115 and SimpleScripts reached 403/443. Totals reached
1,642/1,795 in scope and 1,642/2,014 across the full scored corpus.

The full Go suite passed. Vet and race checks passed for the frontend,
parser, generics, evaluator, semantic analyzer, types, AST and embedding
API. Changed-line lint reported zero issues.

## Static bounds, inference and operator scope

- [Static array tests](../../internal/frontend/array_dimension_test.go) cover
  nonconstant variables, string literals, reversed ranges and missing element
  types. Named and inline arrays preserve the opening bracket, comma and range
  separator across comments and line breaks.
- [Nil inference tests](../../internal/frontend/nil_inference_test.go) cover all
  six errors in `nil_type_inference`. An inferred variable or field initialized
  with `nil` keeps its name for recovery. Explicit reference types accept
  `nil` through constant aliases.
- `coalesce` now matches all five errors. The analyzer rejects a procedure
  used as a scalar and checks class references before reporting an enclosing
  print argument error. Compatible routine pointers retain their types when
  forwarding a lazy factory. The eight SimpleScripts coalescing cases still pass.
- [Operator declaration tests](../../internal/frontend/property_operator_diagnostics_test.go)
  cover missing bindings and duplicates. Semantic lookup follows enclosing
  scopes. An operator inside a routine or block no longer conflicts with a
  later global declaration. The duplicate at line 18 of `operator_overload6`
  remains an error. Runtime dispatch still uses a global registry.

Both runners agreed on all 148 remaining failures in two comparisons. Five
fixtures gained passes and none regressed. FailureScripts reached 452/529,
OperatorOverloadFail reached 6/6 and OperatorOverloadPass stayed at 8/8.
All 41 in-scope category floors matched. Totals reached 1,647/1,795 in scope
and 1,647/2,014 across the full scored corpus.

The full Go suite passed after the lazy factory regression was fixed.
Vet and race tests passed for the frontend, parser, generics, evaluator,
semantic analyzer, types, AST and embedding API. Changed-line lint found
zero issues.

## Parameter groups and default validation

The last §1.5 measurement used the seven diagnostics in `params1` as a
control. Earlier work covered `Swap` and immutable assignments in
[#449](https://github.com/CWBudde/go-dws/pull/449), accessor and operator
checks in [#450](https://github.com/CWBudde/go-dws/pull/450), and member
headers in [#451](https://github.com/CWBudde/go-dws/pull/451). The standalone
`Swap` fixture passes. No scored failure calls for more arity wording changes.

CLI probes compiled six declaration forms with pedantic hints. Each rejected
defaults on lazy, var and const parameters. Ordinary routines and class
methods also rejected `a: Float = Random` and `a: Integer = f` with
`const f: Float = 1.5`. Records, Integer helpers, interfaces and routine
pointers accepted both invalid expressions. Keep those validation gaps
parked until a scored fixture calls for them. The execution failure in
`SimpleScripts/default_parameters` involves a chained call and remains in §5.

The scored declaration failure was `default_params1`. The shared named
parameter parser now follows upstream `ReadParams`. After the first equals
sign each later parameter group needs a default, even when the earlier
initializer was rejected. The compiler retains the signature and emits
one error per missing group. [Frontend tests](../../internal/frontend/required_default_test.go)
cover all four declaration forms in the fixture, grouped names, rejected
modifiers and valid trailing defaults. Function pointer name checks stay
in semantic analysis.

## Property defaults, membership lists and repeat warnings

The last §1.8 cases close the statement and expression work following the
earlier checks on declaration recovery, literal syntax, invalid loop transfers,
inference and operand types. The earlier cases include `helper_error2`,
`sub_outside_scope` and the [static bound and inference checks](#static-bounds-inference-and-operator-scope).

- `property_default1` now reports the type mismatch at the default keyword.
  A constant before the semicolon is independent of the indexed property
  marker after it. The compiler folds the value into property metadata.
  [The printer test](../../pkg/printer/property_description_test.go) checks
  both forms together with a description.
- `in_typecheck1`, `in_operator_order` and `case_range_typecheck` use the
  same condition checks. Each range produces a single comparison against
  the selector. [Execution tests](../../internal/interp/membership_list_test.go)
  cover mixed numeric comparisons, evaluation count and stopping at a match.
- Both [infinite_loop](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Test/FailureScripts/infinite_loop.txt)
  and [loop_infinite](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Test/FailureScripts/loop_infinite.txt)
  point to `until` in the pinned upstream revision. Local commit `1732d536`
  had moved two warnings to the condition. Restoring positions 6:7 and 35:1
  makes `infinite_loop.txt` byte-identical to import `bc2d7060`. The analyzer
  uses the retained keyword position even across a line break. Both scripts
  pass with their original expectations.

The CLI and Go runners agreed on the same 142 remaining failures in two runs.
All six gains were in FailureScripts, now at 458/529. No passes were lost.
All 41 in-scope floors matched. The totals are 1,653/1,795 in scope and
1,653/2,014 across the full scored corpus.

The full Go suite passed. Vet and race checks passed for the frontend,
parser, generics, evaluator, semantic analyzer, types, AST, embedding API
and printer. The membership execution tests also passed under the race
detector. Changed-line lint reported zero issues.

## Record constants, attributes and callable values

- The parser retains completed record fields before a stop. The analyzer
  checks each field in order and never registers a truncated constant.
  `const_record2` reports a duplicate before stopping on the unknown field.
  `const_record3` retains two errors before the missing colon. The
  [frontend tests](../../internal/frontend/type_punctuation_diagnostics_test.go)
  cover aliases, partial constants, numeric widening and intervening comments.
- AttributesFail reached 2/2. Type declarations accept successive bracketed
  constructors and abbreviated attribute names. The analyzer and runtime
  register `TCustomAttribute`. Missing brackets report at the opening
  bracket and dangling class attributes remain visible. These checks cover
  [declaration diagnostics](../../internal/frontend/attribute_diagnostics_test.go).
  Member attachment, reflection and printer support remain incomplete.
- `legacy_proc_of_object` matches all nine diagnostics. The parser reads
  `reference to` in callable type declarations and records the positions of
  both legacy modifiers. The frontend emits their hints in source order at
  the pedantic level.
- `SimpleScripts/func_ptr_field_no_param` now prints `passed` with its four
  expected hints. Semantic metadata distinguishes a bound method from a
  zero-argument call. [Execution tests](../../internal/interp/routine_pointer_assignment_recovery_test.go)
  verify the receiver survives assignment and a callback factory runs once
  at assignment time for ordinary and `of object` signatures.
- `LambdaFail/no_arrow` rejects a procedure call used as an arrow expression.
  All six LambdaPass cases still pass. The five remaining LambdaFail scripts
  stay scored, including the [documented extensions](../decisions/known-divergences.md#supported-extensions)
  for statement blocks, captures and local delegates. `invalid_expression`
  also needs anonymous function declarations and expression recovery.

Two final comparisons agreed on all 135 remaining in-scope failures. Seven
fixtures gained passes and none regressed. All 41 category floors matched.
FailureScripts reached 461/529 and SimpleScripts reached 404/443. The totals
are 1,660/1,795 in scope and 1,660/2,014 across the full scored corpus.

The full Go suite passed. Vet and race checks passed for the frontend,
parser, generics, evaluator, semantic analyzer, types, AST, embedding API
and printer. The routine pointer, closure and lambda interpreter tests
passed under the race detector. Changed-line lint found zero issues.
The existing identifier lookup chain has a documented complexity exemption.

## Helper targets and JSON connectors

This closes the fixture-backed parser gaps in §2.3 and the HelpersFail
checklist in §4.3. It also closes the JSONConnectorFail family in §4.5.

- The parser accepts `interface helper` and preserves the qualifier and
  `for` position. The source printer retains class, record, interface and
  strict qualifiers. `mixed_helper` and `helper_of_delegate` match all five
  errors at `for`, including an inline function type. Additional tests cover
  aliases, comments before the target, metaclasses and valid interfaces.
- `helper_as_type` reports invalid variable, target and parameter types at
  the offending identifiers. The rejected helper name remains available
  for diagnostics without registering its methods on Variant. In
  `function_helper`, a missing receiver is diagnosed at the helper directive.
- JSON connector calls check the signature after analyzing arguments.
  `add_error`, `parameters_check` and `extend` cover argument counts,
  permitted types and error order. Bare dynamic members remain accessible.
- `create_static` checks the sealed static JSON class separately from
  JSONVariant values. `plus_assign_field` rejects a compound field write
  while nested ordinary assignments still work.

HelpersFail reached 18/18 and JSONConnectorFail reached 9/9. HelpersPass
and JSONConnectorPass stayed at 27/27 and 82/82. The CLI and Go runners
agreed on all 126 remaining in-scope failures across 41 categories. Nine
fixtures gained passes and none regressed. The new totals are 1,669/1,795
in scope and 1,669/2,014 across the full scored corpus.

The full Go suite passed. Vet and race checks passed for the frontend,
parser, generics, evaluator, semantic analyzer, types, AST, embedding API
and printer. Helper and JSON interpreter tests passed under the race
detector. Changed-line lint found zero issues.

## Ordinal values, fields and constructor receivers

- The registry now constrains `Ord` to integer values and subranges,
  booleans, enums, strings and Variants. `FailureScripts/ord` reports both
  invalid operands at their source locations. The compatibility matrix
  records the new diagnostics for arrays, Float and JSONVariant. A record
  method named `Ord` keeps its own signature.
- `SimpleScripts/ord` reads boxed values. A floating-point Variant rounds
  ties to even. For strings the pinned `TOrdExpr` reads a WideChar and
  `TOrdStrExpr` combines surrogate pairs. A supplementary character in
  a Variant now has a regression test.
- `readonly_field` retains the field qualifier through parsing and printing.
  The analyzer checks the declaring class when validating constructor
  writes and rejects a readonly field used as a property writer.
- `proc_with_result` reports each colon on a procedure with a result
  type. The parser consumes the type to keep the body in sync. Existing
  semantic validation of constructor result types remains in place.
- `constructor_on_instance` warns outside constructor chaining. In
  `virtual_constructor2` the constructor returns its original instance.
  Cast receivers share method lookup with ordinary object receivers,
  fixing `virtual_constructor` and avoiding a second receiver evaluation.
- `ArrayPass/array_of_metaclass` checks each class reference against the
  declared bound. `SimpleScripts/nil_meta_parameter` accepts a nil entry.

Two CLI and Go runner comparisons agreed on all 117 remaining failures.
Nine passes were gained with no losses. All 41 in-scope floors match the
reports. FailureScripts reached 465/529, SimpleScripts 408/443 and ArrayPass
110/115. The totals are 1,678/1,795 in scope and 1,678/2,014 overall.

The full Go suite passed. Vet and race checks passed for builtins, frontend,
parser, generics, evaluator, semantic analysis, types, AST, embedding and
printer packages. The interpreter's constructor, ordinal, class method,
cast and readonly test selection passed under the race detector. Changed-line
lint reported zero issues.

## Array appends and helper receivers

This closes §4.1. The two remaining append diagnostics now match DWScript.
The array execution work in §5.2b leaves only `array_properties2` open.

- `array_plus_assign` checks the same element and sequence forms as
  `Add` and `Push`. Mismatches name the expected element and the actual
  operand at `+=`. A procedure on the right keeps its no-result diagnostic.
- `array_assign_add` reports the anonymous record argument mismatch first,
  then `Expression expected` after the call. Tests cover assignment to a
  scalar and an indexed slot and a user-defined function named `Add`.
- Routine signatures retain the open-array parameter flag independently
  of diagnostic spelling. Controls include forward declarations, aliases,
  mixed signatures and deliberately changed display names.
- A named metaclass in value position resolves to its bound class
  (`array_add_subclass`). Dynamic arrays of descendants can satisfy a
  base-class array parameter (`array_assign_subclass`). Existing strict
  and by-reference checks remain in place.
- `dynamic_array_assign` preserves enum identities and integer ordinals
  in typed constructors. A sparse enum alias round trip checks both
  directions. `array_map` selects the Integer signature for `Sqr` and
  passes the mapped values to a second callback. Float input still
  selects the Float signature.

The independent helper receiver step of §2.2 now stores the receiver type
on the member identifier in `ast.SemanticInfo`. Bare reads and explicit calls
share the evaluator lookup. Tests check alias identity, separate result
metadata and clearing. The pre-refactor report and two post-refactor reports
matched byte for byte. Other helper overload annotations remain separate.

The Go and CLI runners agreed on all 111 remaining failures and all 41
in-scope floors. Six fixtures gained passes and none regressed. ArrayPass
reached 114/115 and FailureScripts reached 467/529. The totals are
1,684/1,795 in scope and 1,684/2,014 across the full scored corpus.

The full Go suite passed. Vet and race checks passed for the builtin,
frontend, parser, generics, evaluator, semantic, types, AST, embedding and
printer packages. The interpreter's array, Sqr, enum, metaclass, helper
and shadowing tests passed under the race detector. Changed-line lint
reported zero issues.

## Checked property reads

§2.2 is complete. After lexical lookup, one resolver checks explicit,
implicit and inherited property reads. It retains the original punctuation
for diagnostics, including the closing parenthesis of a compatibility call.
Inherited write-only recovery still analyzes the remaining brackets.

The Go API in `pkg/ast` now uses `SemanticInfo.PropertyRead(expr)` and
`SetPropertyRead(expr, binding)` for all four former maps. Callers that
previously used the separate implicit, inherited or indexed methods should
use `PropertyReadBinding`. Its `Read` field carries the member expression,
`Mode` records receiver selection and `Indices` preserves the original
arguments. The declaration owner and the getter owner can differ.

The evaluator checks this binding before ordinary dispatch. Explicit
scalar reads retain member dispatch. Implicit scalar reads select the
runtime descriptor on the lexical owner for storage and recursion checks.
Indexed and inherited reads keep the selected accessor and dynamic Self.
The unchecked lookup path and property writes are unchanged.

A semantic test covers all six combinations of receiver and scalar or
indexed access. An evaluator test checks that index errors and exceptions
retain their identity through the visitor. Both fixture runners reproduced
the same 111 failures across 41 suites, with 1,684 of 1,795 passing. The
CLI reports matched byte for byte and the fixture floors did not change.

The full Go suite, targeted vet and race checks, and changed-line lint passed.

## Property writers and grouped receivers

- §4.5 PropertyExpressionsFail passes 10/10. In `external_class` each
  parenthesized accessor needs an anonymous method, which an external class
  cannot supply. Diagnostics point to the respective opening parentheses.
  Ordinary property aliases and external JSON names remain valid.
- `expr_write_readonly_property` checks the complete diagnostic sequence.
  A setter takes one instruction. A read-only target leaves the setter
  empty, a discarded class constant produces a hint and a warning, and a
  trailing binary operator remains available for delimiter recovery.
- §5.2b ArrayPass passes 115/115. In `array_properties2`, grouping the
  receiver no longer forces an assignment through the expression-statement
  parser. A named indexed getter can supply the object for a nested setter.
  Tests verify that the receiver, index and getter each run once. Read and
  compound access to write-only properties still fail.
- §5.2c `SimpleScripts/property_of_as` uses the same assignment path for a
  grouped class cast. It now writes both fields and properties. SimpleScripts
  passes 409/443.
- §4.4 `property_compound` remains scored. The upstream compiler rejects
  combined property assignments before choosing the setter. The Go tests
  require working compound property dispatch, including single evaluation
  of an indexed target. See [supported extensions](../decisions/known-divergences.md#supported-extensions).

Three comparisons of both runners agreed on all 107 remaining failures.
The CLI reports were identical. Four fixtures gained passes, none regressed
and `just fixture-update` changed only the three affected floors. That gives
1,688/1,795 in scope and 1,688/2,014 across the full scored corpus.

The full Go suite, targeted vet and race checks, and changed-line lint passed.

## Class storage, property recovery and casts

- §4.4 `property_write5` retains the receiver before a dangling dot.
  A write-only property used as the receiver of another statement target
  stops at the dot or bracket. Ordinary reads retain the write-only error.
  At EOF the missing-name diagnostic uses the last token. The controls
  also cover a semicolon, a comment before the dot and a right-hand read.
- `property_error1` anchors a missing writer at its identifier.
  `property_read3` retains the name of a field whose type failed to resolve.
  This distinguishes an incompatible reader from an absent field and avoids
  treating a failed declaration as a write-only property.
- `cast_string` and `cast_base_type` diagnose invalid scalar conversions at
  the operand and preserve the target type during recovery. Casting Variant
  to a record stops compilation. The builtin compatibility table now expects
  the Integer-from-String error. Numeric formatting with `String` remains
  available, as required by the Go interpreter tests.
- §5.2c `class_const_as_prop`, `class_var_as_prop` and `class_property`
  resolve the getter and setter independently. Shared storage uses its
  declaring class. Virtual accessors keep the dynamic receiver. A nil
  class-method setter receiver fails before evaluating the right-hand
  side. The instance-property test now accepts a class variable as backing
  storage. Controls cover mixed accessors, shadowed storage, inherited
  instance fields and unimplemented forwarded setters.

Both fixture runners agreed twice on the same 99 failures across all 41
in-scope suites. The two CLI reports matched byte for byte. Five new passes
in FailureScripts (472/529) and three in SimpleScripts (412/443) raised the
totals to 1,696/1,795 in scope and 1,696/2,014 across the full scored corpus.
No passes were lost. Only these two floors changed in `just fixture-update`.

The generated visitor explicitly skips the invalid expression's recovery
receiver. The full Go suite, targeted vet and race checks, and changed-line
lint passed.

## Property declarations, unused reads and excess arguments

- §4.4 `property_error11` preserves a property name when the colon is
  missing. The compiler reports collisions with earlier class constants
  and class variables in source order. Two class variables with the same
  name keep their existing duplicate declaration diagnostic.
- `external_property` checks the result type and parameter count at the
  property directive. Source printing preserves the optional host name.
- `property_error2` reports a nonconstant index and continues checking the
  getter and setter independently. For a valid declaration, method calls
  pass explicit indices first, then the constant integer index, then the
  setter value. Execution tests cover named and default access.
- `property_unused` and `const_expr_1` reject a standalone property read
  while retaining pending method diagnostics. Callable values, fields
  and properties used as receivers keep their existing behavior.
- `func_toomanyargs` reports excess arguments for `IntToBin` and failed
  overload selection for `StrToInt`. Errors in nested excess arguments
  precede the outer call diagnostic.

Two comparisons across all 41 in-scope suites produced identical CLI reports.
Both runners agreed on all 93 failing names. FailureScripts gained six
passes and reached 478/529 (90.4%). No other floor changed and no passes
were lost. The totals are 1,702/1,795 in scope and 1,702/2,014 overall.

The full Go suite, targeted race tests and vet, and changed-line lint passed.

## Memory fixture host

§5.2d is complete. Both runners now supply the two classes registered by
[UMemoryTests.pas](../../testdata/fixtures/UMemoryTests.pas). The CLI report
selects `--memory-test-host` only for Memory. The host declarations are
parsed separately so original fixture line numbers remain intact.

- `external`, `external_selfref`, `external_cycle` and `external_bidicycle`
  all run silently. Host tests count the real constructor calls, check
  explicit release and drop remaining host references at execution end.
  `KeepExternalRef` preserves the script reference through host cleanup.
- `external_constructor_exception` creates the external object before
  a script constructor raises. `external_constructor_exception2` exercises
  a Go error delivered as a catchable host exception three times directly
  and three times through an inherited constructor.
- Declared external routines now call registered host implementations with
  their prepared arguments. Unbound declarations keep their existing error.
  A `try` body containing a single variable declaration has its own scope.
  Its locals are out of scope before the handler or finalizer runs.

Both runners agreed twice on the same 87 failing names across 41 in-scope
suites. CLI reports were identical. Only Memory advanced, from 7/13 to
13/13. The totals reached 1,708/1,795 in scope and 1,708/2,014 overall.
The comparison covers script output. It does not measure Delphi leak counters
or rely on Go garbage collection timing.

The full Go suite, targeted race tests and vet, and changed-line lint passed.

## Exception scope and object lifetimes

§5.2c gained three SimpleScripts passes.

- `exception_scoping` resolves `EDelphi` in both the analyzer and the
  interpreter. Its two-string constructor sets the wrapped class name and
  message. A handler can shadow the outer variable without replacing it.
  The protected backing field and writable property follow the pinned
  [compiler declaration](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L15106).
- `clear_ref_in_constructor assignment` releases an unused object result.
  The result slot keeps the object alive through local cleanup. The caller
  can discard it or bind the returned object without an extra retain.
  Tests cover function-name assignment, `Exit(value)`, case-insensitive
  `Result`, aliases and explicit release.
- `clear_ref_in_destructor` runs the destructor when program bindings are
  released. The interpreter follows the upstream
  [finalization sequence](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsExprs.pas#L2131)
  and [reverse stack order](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsStack.pas#L268).
  The previous map-only cleanup missed program objects. The map key and
  bound helper tests now check the final destructor output too. The Memory
  host retains its own reference until shutdown, with one cleanup callback.

Both runners agreed on the same 84 failures across all 41 in-scope suites.
Repeated CLI reports matched byte for byte. Only SimpleScripts advanced,
from 412/443 to 415/443. No passes were lost. The totals are 1,711/1,795
in scope and 1,711/2,014 overall.

The full Go suite, targeted race tests and vet, and changed-line lint passed.

## Enum elements, ranges, arrays and class properties

- §4.4 `enums4` reports each repeated identifier at its own position.
  Duplicate detection uses the current enum's element table. Flag initializer
  errors precede duplicate names, even on separate lines. Each entry consumes
  its ordinal during recovery, including a duplicate before overflow.
- `dotdot` stops at the comma after an unfinished range. Calls, grouped
  expressions and index lists retain their missing-argument recovery.
- `const_array3` rejects a nonempty array constructor when a dynamic array
  constant would need a runtime conversion. The compiler retains the symbol
  for subsequent declarations. A reference to an open `array of const`
  parameter uses the initializer separator for the constant error. A
  `const` parameter of type `array of Variant` retains its use position.
  The enum binding execution test now uses a fixed-size constant and keeps
  its original ordinal assertion. Tests also cover inferred and empty
  constants, dynamic aliases and dynamic variable initializers.
- `class_property2` keeps the property type after an invalid field read via
  a class reference. The left side reports the continuation token, while
  the right side reports the property name. Both diagnostics survive.

Both runners agreed twice on all 80 failing names across 41 in-scope suites.
The CLI reports were identical. Only FailureScripts advanced, from 478/529
to 482/529. No passes were lost. The totals are 1,715/1,795 in scope and
1,715/2,014 overall.

The full Go suite, targeted race tests and vet, and changed-line lint passed.

## String indexing, conditional nil and record getters

Four §4.4 fixtures now match the pinned compiler.

- `string_get` reports a bad index at the closing bracket. Keeping the
  String result lets the parser's later missing bracket reach the user.
  The compiler accepts Integer and Variant indices. The CLI printed
  `b` for `'abc'` indexed by a Variant containing 2.
- `record_string_field` rejects character writes through record constants
  and temporary records. The writable storage check resolves implicit
  calls so `SimpleScripts/string_class_field_get_set` can still update
  the object returned by a function.
- `ifthenelse_expression4` reports incompatible nil branches in both
  orders and keeps the other branch's type for subsequent checks.
  Object and class references still accept nil.
- `record_empty` checks the result of a named zero-argument getter at
  the getter name. The fieldless record error follows at `end`, and the
  later missing member remains visible. Valid method-only records and
  indexed property diagnostics retain their existing behavior.

Two comparisons across 41 in-scope suites produced identical CLI reports.
Both runners agreed on all 76 failing names. Only FailureScripts advanced,
from 482/529 to 486/529, with no lost passes. The totals are 1,719/1,795
in scope and 1,719/2,014 overall.

The full Go suite, targeted race tests and vet passed. Changed-line lint reported no issues.

## Class methods and unit interfaces

Six §4.4 fixtures now match the pinned compiler.

- `missing_member1` reports a misplaced `abstract` and keeps the ordinary
  method in the implementation checklist. Virtual abstract methods remain
  exempt. Explicitly abstract classes retain the shorthand used by the
  project examples. An out-of-line implementation satisfies the recovered
  declaration.
- `virtual2` reports a missing override target at the method name before
  the parser stops on the next routine. Both parent declaration orders
  have coverage.
- `inherited2` uses the resolved override signature when checking a bare
  inherited call. The compiler distinguishes calls to abstract ancestors
  from calls that need an explicit name.
- `inherited7` resolves `ClassType` on TObject and stops at the opening
  bracket when the metaclass has no default property. Execution tests
  check the dynamic class on instance and class method calls.
- `class_error7` checks the first ancestor as a possible class or interface
  and accepts bare operator declarations. A missing procedure for the
  compound assignment operator stops compilation at the binding name.
- `interface_implementation` reports inline and qualified method bodies
  in the unit interface, then resumes parsing. The private variable test
  now declares its method bodies in the implementation section. The enum
  scope test checks the public binding in an interface field initializer
  before a private enum introduces the same element name.

Both comparisons agreed on all 70 failing names across 41 in-scope suites.
The CLI reports were identical. FailureScripts advanced from 486/529 to
492/529, with no lost passes. The totals are 1,725/1,795 in scope and
1,725/2,014 overall.

The full Go suite, targeted race tests and vet passed. Changed-line lint
reported no issues.

## Constructor overrides and operand diagnostics

Three SimpleScripts fixtures now pass in §5.2c.

- `inherited_constructor` and `new_class2` keep their original output.
  The compiler marks implicit parameterless constructors as synthesized
  during lookup and inheritance. Overriding a single declared signature
  no longer produces an extra overload hint. The real overload set in
  `OverloadsPass/overload_override` still produces its hint.
- `constructor_overload` checks abstract constructors by parameter list
  across the inheritance chain. An overload that hides a virtual
  constructor produces the warning at the name. The later override
  produces the expected hint. Both `new` and explicit calls run, printing
  `True`, `1`, `2`, `False`, `1`, `2` on separate lines. Regression tests
  cover partial and complete overrides and a further descendant.

Two §4.4 fixtures now pass. In `in_operator5`, the compiler reports
`Object expected` for the computed right operands and preserves both
empty-block hints. Tests distinguish folded constants and variables.
In `nested_type2`, the duplicate record diagnostic points at the written
type name and the invalid field name points at the second dot of `..`.

Two comparisons across all 41 in-scope suites produced identical CLI
reports. Both runners agreed on all 65 failing names. SimpleScripts
advanced to 418/443 and FailureScripts to 494/529. No passes were lost.
The totals are 1,730/1,795 in scope and 1,730/2,014 overall.

The full Go suite, targeted race tests and vet passed. Changed-line lint
reported no issues.

## Property lookup and String parameters

Four more SimpleScripts fixtures pass in §5.2c.

- `method_with_name_of_prop` uses the declared receiver to choose a
  method hiding an inherited property. The evaluator preserves that choice
  without selecting a specific overload prematurely. Reads through a base
  variable or cast still select the property. Checks include a method with
  a different result type and a class method hiding a class property.
- `var_param_rec_method` resolves property writers in inline record methods.
  The two assignments print 12 and 24. A local variable shadows the property,
  which in turn shadows an outer variable. Read-only and incompatible writes
  remain errors.
- `property_sub_default` selects both a named indexer and the default
  property on a member result. Receiver, index and value run in order.
  A nonvirtual setter may run with nil Self. A virtual call or a field
  access on nil still fails.
- `params_autocast` converts boxed scalars passed to String parameters.
  The two concatenations print 22 and 33. Tests include a const alias
  and confirm that the original Variant retains numeric addition.

Both runners agreed twice on all 61 failing names across 41 in-scope
suites. The CLI reports were identical. SimpleScripts advanced from
418/443 to 422/443 with no lost passes. The totals are 1,734/1,795 in
scope and 1,734/2,014 overall.

The full Go suite, targeted race tests and vet passed. Changed-line lint
reported no issues.

## Constant rounding, loop variables and Defined

Three §5.2c SimpleScripts fixtures and two §4.4 FailureScripts fixtures
now pass.

- `consts_expr` folds `Trunc(1024 / 5)` to 204 and `Round(1024 / 5)`
  to 205. Signed Float constants keep their fractional parts until the
  rounding operation. Ties round to even as they do at runtime. Integer
  operands retain full precision and variables remain invalid in constants.
- `for_step_overflow` prints all 42 expected lines on the native 64-bit
  build. An Integer expression supplies its type to `Low` and `High`
  without running any call used as their operand. Loop ordinals still
  use native Go integers, so this check does not establish 32-bit behavior.
- `defined` distinguishes a conditional directive at its source position
  from the program's final conditional symbols. `ConditionalDefined` can
  take a literal or a String variable. The CLI returned true for
  `ConditionalDefined('host')` with `--define HOST`. In script expressions,
  `Defined` is false for an empty or cleared Variant and true for Null.
- `var_block1` checks each name when registering its declaration. Recovery
  retains the new type and position, including the unused-variable hint.
- `for_var_overwrite1` checks the surrounding scope before introducing
  the iterator. Tests cover routine boundaries, parameters, nested blocks,
  numeric loops and `for-in`. The existing class assignment control now
  uses a fresh loop name and keeps the original duplicate as a separate case.

Both runners agreed twice on all 56 failing names across 41 in-scope
suites. The CLI reports were identical. FailureScripts advanced to 496/529
and SimpleScripts to 425/443. No passes were lost. The totals are
1,739/1,795 in scope and 1,739/2,014 overall.

The full Go suite, targeted race tests and vet passed. Changed-line lint
reported no issues.

## Incomplete blocks and class declarations

Four more FailureScripts cases match the reference compiler in PLAN 4.4.

- `for_var_usage5` keeps the casing hint and control-variable warning before
  the missing block end. Nested blocks stop once at the last token. The
  tests distinguish writes through `Inc`, `Dec` and a user-defined `var`
  parameter from reads of a loop variable.
- `missing_class1` reports the missing ancestor at its name. Falling back
  to `TObject` preserves the constructor warning before the second unknown
  name and keeps the class's own fields available.
- `class_duplicate_subtype` reports an ambiguous nested name and two
  collisions in source order. A nested forward can still be completed
  inside its owner. The final forward check covers program-level classes.
- `class_nested` consumes the anonymous class body before reporting an
  invalid constant initializer. An explicit nested type remains legal.

Two comparisons of the Go and CLI runners produced the same 52 remaining
failures across 41 in-scope suites. No passes were lost. FailureScripts
rose from 496/529 to 500/529. The totals are 1,743/1,795 in scope and
1,743/2,014 overall. Targeted race tests, vet and changed-line lint passed.
The full Go suite passed with `go test ./...`.

## Default constructors, property visibility and reference arguments

Six FailureScripts cases now pass in PLAN 4.2 and 4.4.

- `default_constructor` reports both errors at the respective `default`
  keywords before the fatal directive. Constructor lookup walks ancestors
  without copying the inherited choice into a subclass. A CLI check of a
  partial subclass with its own default printed `42`.
- `property_promotion` distinguishes a missing member from a visible
  non-property. Equal or wider visibility preserves inherited accessors.
  A rejected demotion leaves the base property readable.
- `var_object` requires matching class types for reference parameters.
  Tests cover aliases, ordinary value and const arguments, member calls,
  procedure pointers and a temporary of the wrong class.
- `lazy` reports writes at the parameter name, preserves inner and outer
  reference errors in evaluation order and stops at a second modifier.
- `passing_prop_var` and `passing_prop_var2` distinguish class fields from
  properties. The compiler reports the missing assignment at the property
  and then the argument's lack of writable storage. The existing constant
  reader test now checks both diagnostics. The interpreter still supports
  captured field-backed properties on freshly constructed objects. Tests
  cover both constructor spellings and an unrelated field with the same
  name as a constructor.

Two final comparisons of the CLI and Go runners agreed on all 46 remaining
failures across 41 in-scope suites. No passes were lost. FailureScripts
rose to 506/529, with 1,749/1,795 passing in scope and 1,749/2,014 overall.
The full Go suite, targeted race tests, vet and changed-line lint passed.
Generating the AST visitor in a temporary directory produced an identical file.

## Block scope, class receivers and casts

Eight fixtures now pass in PLAN 4.4 and 5.2c.

- `var_ambiguous_in_scope` and `nested_declarations` share the variable-name
  checks used by inline loop variables. A routine boundary ends the search
  for shadowed locals. Parameters remain local throughout the routine.
  Nested procedure declarations no longer trigger unused-variable hints.
- `ifthenelse_optimize3` retains both ambiguity hints. The branch-local
  `b` no longer replaces the Boolean constant `B` in later conditions.
  The parser marks statement blocks with local bindings. Routine bodies
  retain their call frames. Tests cover nested writes and an interface
  surviving block exit through assignment, `Result` and `Exit`.
- `class_scoping1` retains its unit name warning. Classes in the same
  named unit can use each other's private and protected members. Tests
  distinguish a script, a free routine, an imported peer and a descendant.
- `class_self` checks the dynamic class of a nonstatic class method's
  receiver. Static declarations still reject `Self`.
- `oop` binds abbreviated method headers to a single non-overloaded
  prototype. Tests cover parameter modes, omitted defaults, virtual and
  inherited calls and the explicit empty parameter list.
- `is_always_false` and `oop_is_as` distinguish an unrelated class test
  from a checked object cast. The [compiler](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L11155)
  warns for `is`. The [object cast](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsConvExprs.pas#L693)
  accepts nil and checks a non-nil instance at runtime. The previous
  compile-error control now checks a direct conversion. Separate runtime
  tests cover the exception and method dispatch through a grouped cast.

Two comparisons of the CLI and Go runners agreed on all 38 remaining
failures across 41 in-scope suites. No passes were lost. FailureScripts
rose to 508/529 and SimpleScripts to 431/443. The totals are 1,757/1,795
in scope and 1,757/2,014 overall. Generating the AST visitor in a temporary
directory produced an identical file.
The full Go suite, targeted race tests, vet and changed-line lint passed.

## Class types and missing semicolons

Four more FailureScripts cases now match the reference diagnostics in §4.4.

- `class_of` distinguishes a non-class type from an unknown name and
  recovers with `TObject`. A missing target at the end of the fixture
  produces both errors at 3:20.
- `class_deprecated` preserves the colon before each named type, including
  across comments and line breaks. Consecutive class member warnings follow
  source order. The later use warnings and missing implementation stay intact.
- `missing_semi1` places initializer hints before their respective missing
  terminators, including the final error at the last real token.
- `proc_semi_warning` warns at the first body token on lines 2, 6, 20 and
  25. Local variables and constants stay in scope. An undeclared method
  retains its missing-semicolon error.

Both runners gained all four passes and lost none. FailureScripts reached
512/529. The totals are 1,761/1,795 in scope and 1,761/2,014 overall.
The generated AST visitor remained identical in a temporary directory.
The CLI package exceeded the default ten-minute test timeout. The full
suite passed with `go test -timeout 20m ./...`. Targeted race tests,
vet on the affected packages and changed-line lint also passed.

## Conditional expressions, ranges and method directives

Seven FailureScripts cases now match in §4.4.

- `ifthenelse_expression3` and `operator1` preserve diagnostics from the
  [conditional branches](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L12047)
  before an assignment or comparison fails. A missing statement `then`
  stops after the condition. Tests cover multiline initializers and
  assignments. The first comparison caught a regression in
  SimpleScripts/`ifthenelse_expression4`. Explicit procedure addresses
  remain callable values and its four calls still produce the expected output.
- `implements_error` accepts expression targets in the parser, validates
  both operands and retains all three empty-branch hints. The AST visitor
  and printer handle the new operand. The evaluator skips it for a nil
  receiver. Tests cover an interface-valued factory and its side effects.
- `enums2` distinguishes a nonconstant initializer from a Float, including
  a typed Float with an integer payload. The parser preserves earlier
  elements when an invalid name stops the declaration. Boolean and
  single-character ordinal extensions remain available.
- `array_range1` checks both endpoints before comparing their types and
  enforces the [1,024 distance limit](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L8026)
  in either direction. Constant evaluation handles shifts and enum values.
  The shift by 32 was verified on a 64-bit host only.
- `external_overload` follows the [class inheritance rule](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L5746).
  Script subclasses of external classes cannot declare overloads. Tests
  cover parents declared before and after the child and a further descendant.
- `reintroduce` checks the nearest inherited name. Invalid directives
  leave the method prototypes available for the missing-body checks.
  The embedding tests also require shadowing a reintroduced property or
  its getter. That extension preserves inherited reads of the original
  descriptor.

Both runners agreed on all 27 remaining failures in 41 in-scope suites.
No passes were lost. FailureScripts reached 519/529 and the totals are
1,768/1,795 in scope and 1,768/2,014 overall. A fresh AST visitor matched
the checked-in file. The full suite passed with `go test -timeout 25m ./...`.
Targeted race tests, vet on affected packages and changed-line lint passed.

## Override checks and compiler directives

Six more FailureScripts cases match both runners in §4.4.

- `virtual1` checks the inherited method name, then the routine kind,
  class or instance status, result and parameters in
  [ReadMethodDecl order](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L3774).
  Tests cover parents declared later. The reference checks parameter
  names too. go-dws retains positional matching for renamed parameters,
  as required by the inherited contract and indexed property tests.
- `final` preserves the directive in the AST, printer and method metadata.
  Tests include a grandchild overriding through an intermediate class.
  Both fixtures end with `{$FATAL}`. Its compiler stop now suppresses
  pending implementation checks, including for a malformed argument.
  `{$ERROR}` still permits those checks.
- `static_class1` rejects instance declarations on a static class and its
  descendant. The receiver and constructor owner checks both survive
  diagnostic deduplication. Abstract class calls and six missing bodies
  retain their respective positions.
- `duplicate_uses` distinguishes a repeat in one clause from a name already
  in the interface. Explicit references to System, Internal and Default
  can use the existing implicit units. A matching source file takes
  precedence, including for a qualified call through Default.
- `switch_invalid2` checks symbol names and distinguishes non-Boolean from
  nonconstant conditions. A malformed condition leaves its body active
  for recovery. The balance check follows the body. Detection of variables
  in directives uses the lexer's existing file-scope declaration tracking.
- `include_once` uses the [shared include directory](../../testdata/fixtures/UScriptTests.pas#L126)
  in both runners. The CLI accepts `run --include-dir DIR`. A repeated
  spelling that differs only in case produces a warning before filesystem
  lookup. Tests cover disabled warnings, plain includes and lexer rewind.

Both runners agreed on all 21 remaining failures across 41 in-scope
suites. No passes were lost. FailureScripts reached 525/529. The totals
are 1,774/1,795 in scope and 1,774/2,014 overall. The generated visitor
matched the checked-in file. The full suite passed with
`go test -timeout 25m ./...`. Targeted race tests including contracts,
vet on affected packages and changed-line lint also passed.

### Declarations, implicit calls and operators

Five SimpleScripts cases now pass under PLAN §5.2c.

- `func_ptr_property` assigns to the existing variable after a typed declaration.
  The parser uses the enclosing declaration section to decide whether another
  inferred declaration may follow. The event fires and the casing hint stays
  at 33:7. A block test also checks assignment to an outer variable.
- `default_parameters` invokes a constructor before member access when every
  parameter has a default. Field reads and method calls see one new instance.
- `exception_nested_call2` passes the result of `Test1` to `StrToInt`. The
  exception retains both caller frames. Tests cover explicit addresses,
  single evaluation and suppression of later arguments on failure.
- `class_operator3` reads elements through an `array of const` parameter as
  Variants. The caller retains its typed storage. Ordinary String append
  still rejects an Integer.
- `plus_plus_minus_minus` treats paired signs
  (`++` or `--`) as unary plus or addition. The original tokens give
  all four warnings their upstream positions. Spaced signs stay separate.

Two comparisons of the Go and CLI runners agreed on all 16 remaining failures
across 41 in-scope suites. SimpleScripts rose from 431 to 436 of 443. No passes
were lost. The totals are 1,779/1,795 in scope and 1,779/2,014 overall.
The full suite passed with `go test -timeout 25m ./...`. Targeted race tests,
vet on the selected packages and changed-line lint passed. The generated
visitor matched the checked-in file.

### Dispatch measurement

For PLAN §5.3, the Go and CLI reports at `5aabaa71` agreed on 16 failing
in-scope files. None declared overloads. Only `FailureScripts/static_methods`
declared a record. Its members are an Integer field and two procedures.
No failing script calls a record function pointer or a record method named
`Ord`. The control in [ord_test.go](../../internal/frontend/ord_test.go) checks
a Float argument accepted by a record's own method.

The [pinned call reader](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7669-L7700)
passes nil as the expected signature for an ordinary call. A routine reference
can supply an expected parameter list. [ResolveOverload](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7340-L7496)
ranks argument conversions, checks omitted defaults and favors deeper methods
on equal distance. A remaining tie produces a hint. There is no result-type
tie-break to implement. `OverloadsFail/overload_simple` still checks ambiguous
declarations. Both dispatch proposals are parked.

### Default and writable argument probes

The following PLAN §1.7 measurements used the CLI built from `5aabaa71`.

- Declare `function ReadIt(x: Integer = D): Integer` with global `D = 7`.
  Use an Integer helper or an interface implemented by a method returning
  `x` without its own default. Call from a procedure declaring `D = 42`.
  Repeat with literal 7, with an empty child interface and with an empty
  child helper. All eight omitted calls report `More arguments expected`.
  All eight calls supplying 9 print 9. Both [helper](../../internal/semantic/analyze_helpers.go)
  and [interface](../../internal/semantic/analyze_interfaces.go) signature
  builders omit defaults. The [upstream checker](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompilerUtils.pas#L664-L673)
  supplies a typed constant from the declared parameter.
- Call `Take(var x: Integer)` with body `Inc(x)` on `const n = 3` and
  `var n := 3`. Ordinary routines reject the constant. An instance method,
  a constructor, bound and explicit Integer helpers and a procedure pointer
  all print 4 for both bindings. A derived method calling `inherited Take(n)`
  prints 3 for both. [checkVarArgument](../../internal/semantic/var_arguments.go)
  checks storage in regular calls. A syntactic lvalue check alone misses constants.
- With Boolean in place of Integer, `obj.Take(n)` on a class reports argument
  0 at the argument. On an Integer helper it reports argument 1 at `Take`,
  moving to the second argument when present. Explicit `H.Take(obj, n)`
  reports argument 1 at `n`. The [upstream argument loop](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompilerUtils.pas#L683-L728)
  indexes written positions by parameter number and falls back to the call.
- With `F = function: Integer`, `Take(var v: F)` rejects `Take(@Get)` in
  go-dws. In the pinned compiler [ReadAt](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L11828-L11855)
  reads a routine reference. [TFuncRefExpr](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsExprs.pas#L1101-L1123)
  inherits [writable data](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsExprs.pas#L4416-L4419)
  and [allocates one temporary slot](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsExprs.pas#L5751-L5755).
  The default compiler options matter here. A variables-only option adds
  an extra restriction. The Go evaluator needs a per-call reference before
  relaxing the existing [rejection test](../../internal/frontend/var_argument_diagnostics_test.go).

### Variant conversions, equality and nil accessors

Commit `b321f259` closes the final four active PLAN §5.2c cases.

- `variants_casts` accepts a decimal comma or point when a Variant supplies
  a Float argument. A Null Variant supplies numeric zero. The caller retains
  its original value. Mixed and repeated separators raise catchable errors.
- `variants_is_bool` treats Null as false. String concatenation precedes
  numeric promotion when a Variant contains a Float, in either operand order.
- `variants_strict` compares values for `=` and `==`. For `===`, compare
  the stored types before comparing the values. Enum and integer subrange
  payloads use the integer representation. Each operand runs once.
- `ifthenelse_optimize2` executes nonvirtual indexed getters and scalar
  setters with nil Self. Tests cover named and default properties, evaluation
  order, field dereferences in accessor bodies and virtual dispatch.

SimpleScripts reached 440/443. Three documented execution divergences and
nine compile-only cases remain scored. Both runners agree on 1,783/1,795
in scope, with no lost passes. The full corpus stands at 1,783/2,014.

### Member call measurement and inherited class methods

PLAN §1.6 covered the following call contexts through the CLI.

- A search for both `helper` and `overload` in the fixture Pascal files
  found four scripts and a host unit with unrelated examples. The
  `array_helper` and `class_function_overload` sets differ by arity.
  `helper_as_overload` selects vector or scalar addition.
  `helper_overload_error` checks declaration order. None mixes receiver
  roles within one overload set or distinguishes inherited owners, Variant
  rankings, ties or common argument expectations. The existing
  [Go controls](../../internal/interp/helper_overload_execution_compiled_test.go)
  for `helper(H)` cover a go-dws extension. Inheritance of the target class
  is separate. Retain the [measured policy](../architecture/helper-overload-measurement-2026-10.md).
- With `function ReadIt(v: Integer): Integer`, `obj.ReadIt(2)` returns 2
  for both a record and an interface. `PrintLn(obj.ReadIt)` fails at
  runtime for the record and prints a bound method for the interface.
  Both reject `(obj.ReadIt)(2)` and `(obj.ReadIt)(True)` with `Not a method`.
  Two multiline Boolean child mismatches precede the outer excess-argument
  diagnostic in source order. A bare excess `obj.ReadIt` produces only
  the outer error. Verify the reference behavior before changing recovery.
- A recursive `ReadIt(v-1)` within the function body reaches its base case
  for a record. In a class the analyzer calls `ReadIt` a nonfunction.
  Conversely a local Integer named `Take` blocks `Take(2)` in a class and
  falls through to the record method in a record.
- A class helper for `T` handles a class reference's `meta.Echo(2)`. A
  helper declared for `M = class of T` reports `Class method or constructor
  expected`. An inherited constructor with default 7 prints 7, 7 and 8 for
  `C.Create`, `C.Create()` and `C.Create(8)` through two empty subclasses.
- Calling `B.Run` directly reached `A.Run`, but calling the same override
  through grandchild `C` recursed until the configured limit. Both
  `inherited` and `inherited Run` now search above the declaring class B (commit `50907a50`).
  [The regression test](../../internal/interp/inherited_class_type_test.go)
  checks both call forms and both dynamic receivers.

The combined changes passed `go test -timeout 25m ./...`, targeted race
tests, the complete fixture test under the race detector, vet on affected
packages and changed-line lint. Repeated comparisons agreed on all
remaining failures across the 41 in-scope suites.

### Writable arguments and declaration scope

The [December call probes](#default-and-writable-argument-probes) now have
regression tests for all seven remaining PLAN §1.7 tasks.

- An instance method, a constructor, bound and explicit helpers, a procedure
  pointer and an inherited method all reject `const n = 3` passed by reference.
  The corresponding mutable controls increment 3 to 4. The shared storage
  check preserves the parameter's spelling, zero-based position and the
  receiver offset for bound helpers. Tests also cover `new`, a read-only
  parameter, an implicit receiver and a returned procedure pointer.
- Inherited calls capture storage before dispatch. The selected signature
  distinguishes an override from its ancestor. Tests cover forwarding a
  reference through a grandchild, an indexed argument evaluated once,
  overloaded calls, class methods and constructors.
- Passing `@Get` to a compatible `var` routine parameter allocates a temporary
  slot. Two occurrences in the same call remain independent. Passing a
  callback variable instead preserves reassignment, and subsequent calls
  through the parameter use its current value.
- A helper or interface method with default `D = 7` receives 7 even inside
  a caller declaring `D = 42`. Supplying 9 overrides the default.
  Both direct and inherited signatures retain their defaults. Helper tests
  cover explicit calls, equal-arity overloads, shadowed helper constants
  and out-of-line implementations. Interface tests cover an implementation
  with no default, a different default, a preceding reference parameter
  and single evaluation of a receiver and supplied argument.

Commit `05d0c19a` passed all 28 CLI probe checks, including exact diagnostic
positions. The CLI report was byte-identical to the previous report. The Go
runner agreed on every failing name across all 41 in-scope suites. The
baseline remains 1,783/1,795. Verification included `go test -timeout 25m ./...`,
targeted race tests including the fixture runner, vet on all six affected
packages and changed-line lint.

## Member lookup and bare calls

The last three §1.6 checks cover cases beyond the scored fixtures.

- Only the synthetic method result alias allows a call to look past a
  noncallable binding. A recursive call uses ordinary member argument
  checks. The alias remains writable. A local Integer hides a method.
- Bare record and interface members use zero arguments in value contexts.
  A grouped call then checks whether the result is callable. The tests
  cover missing and excess arguments, child diagnostics, record defaults
  and a bound interface callback. Record dispatch reuses the receiver.
- A helper for `class of T` takes precedence over a helper for `T` on a
  class reference. An instance method on the former fails the receiver
  check even when the latter offers a class method of the same name.

The [pinned compiler](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas)
covers lexical lookup in `ReadName`, grouping in `ReadSymbol`, implicit calls
in `WrapUpFunctionRead` and receiver selection in `ReadTypeHelper`.
Both runners still pass 1,783/1,795. The CLI report is unchanged.

## Static property stop

The [pinned compiler's ReadName](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L4997-L5024)
reports a recoverable field error when Self is absent or a metaclass.
An implicit property with no Self stops compilation.
[SetIsStatic](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L4939-L4947)
clears Self. This explains why `FailureScripts/static_methods` reports both
the field on line 22 and the property on line 23, then omits the fatal
directive on line 26. The directive's indentation is irrelevant.

Six frontend checks cover reads and writes in static and ordinary class
methods. Both runners gained only `static_methods`, reaching 1,784/1,795.
`just fixture-update` raised the FailureScripts floor from 525 to 526.

Verification for this fix and §1.6 (`c9e95654`) included the full
`go test -timeout 25m ./...` suite, targeted race tests including the
fixture runner, vet across six packages and lint on changed lines.

## Include expressions

The lexer already substituted lines and dates. It now keeps the requested
include name separate from the canonical resolver path. The frontend passes
the logical main filename independently of the source path. Both execution
harnesses mirror `UScriptTests.pas` lines 151 and 200 by supplying
`Test\` followed by the basename. Ordinary file runs keep the supplied path.

The parser converts the deferred `%FUNCTION%` token to a string literal in
the enclosing routine, preserving scope through nested declarations and
lookahead. Tests cover main code, local declarations, inline and qualified
methods, helpers, records, nested includes and lexer rewind.

Both runners gained only `SimpleScripts/include_expr`. They agree on all
ten remaining failures and 1,785/1,795 passes. `just fixture-update`
raised the SimpleScripts floor from 440 to 441.

Verification included `go test -timeout 25m ./...`, targeted race tests,
vet on the affected packages and changed-line lint. The final CLI report
matched the first successful comparison byte for byte.

## Anonymous functions and arrow results

On 2026-12-13, §4.5 reached the malformed operand in
`LambdaFail/invalid_expression`. The [reference compiler](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L11693-L11759)
reads an anonymous function as a routine and gives an arrow expression
the expected result type. The parser now accepts an unnamed function with
typed parameters and an explicit result in expression position. It consumes
one closing `end` and both source printers preserve the function signature.

The range token at the start of an operand stops compilation on the second
dot, matching the tokenizer's `caDotDot` position. A truncated arrow body
no longer generates a spurious Void result error. Inferred returns count as
uses of Result. `invalid_expression` now reports just the expected expression
error at 23:24. Its other two expected errors require disabling captures.

A reduced `no_local_func` calls a captured local function before and after the
outer procedure returns. Both calls print 456. A callback factory test checks
that the target result type controls invocation and that returning a callback
does not run it prematurely.

Both runners retain 1,785/1,795 and the same ten failing names. Six of eight
compile-only mismatches now produce no diagnostics. The pass floors are unchanged.

The variadic array test now requires inline functions to parse and type-check.
The evaluator retains their checked signatures so a typed array can store
and invoke both functions. CLI checks with anonymous functions and arrow
lambdas both printed 6 and 4. Verification included `go test -timeout 45m ./...`,
targeted race tests including the fixture runner, vet across seven packages
and changed-line lint.

## Lazy callback invocation

On 2026-12-13, §4.2 removed the last unexpected diagnostic from the scored
comparison. A matching procedure stays a reference. A bare factory returning
the requested callback records its implicit call inside the delayed expression.
Both bare and parenthesized invocations read the current callback. Tests cover
direct and forwarded arguments, rebinding, supplier exceptions, incompatible
signatures and callbacks with arguments.

Executing `FailureScripts/lazy_func_ptr` prints two greetings each for
the variable, named procedure and explicit address. Compilation retains
all three case hints. Only the upstream ban on the declaration differs.
The ten failing names and 1,785/1,795 score are unchanged. Of the eight
compile-only failures, six emit no diagnostics and two emit a subset of
the expected lines. The classifier finds five missing diagnostic shapes
and zero unexpected ones.

All 41 in-scope pass counts matched the checked-in floors. Verification
included `go test -timeout 55m ./...`, targeted race tests including the
fixture runner, vet across four packages and changed-line lint.

## DWScript compatibility checks

On 2026-12-13 the last eight compile-only differences closed in PLAN.md
4.2, 4.4 and 4.5. The CLI exposes `run --dwscript-compatibility` and the
Go API exposes `dwscript.WithDWScriptCompatibility(true)`. The setting follows
the main program into imported units. Both fixture runners opt in uniformly.
Normal use retains the existing extensions. Semantic checks require type
checking. The [reference compiler](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas)
provides the declaration, property, closure and statement-list rules.

- `lazy_func_ptr` rejects a lazy callable once per shared type annotation
  and retains the three case hints. Tests cover aliases, grouped parameters,
  routine types, methods, helpers and ordinary lazy arguments.
- `property_compound` diagnoses both property writes. Tests distinguish
  indexed properties from writes into arrays returned by properties.
- `func_ptr_local` rejects a nested routine as a delegate. Tests retain direct
  calls, addresses of global routines and shadowing inside nested blocks.
- `global_ref`, `no_capture`, `no_local_func` and `invalid_expression`
  diagnose captures and local routine references in lambda bodies.
  `no_begin` requires a closing `end` after the nested statement block.

With compatibility disabled, both runners reproduced the original ten
failing names and 1,785 passes. With it enabled, the Go harness and
`fixture-report --in-scope --list-fails --classify` agreed on 1,793/1,795
with 26 skips. The eight gains bring the increase since the trailing comma
fix to 336. All 641 scored compile-only fixtures pass. The only output
differences remain `SimpleScripts/for_in_str` and `for_in_str2` under the
[UTF-8 decision](../decisions/string-encoding.md). `just fixture-update`
raised only FailureScripts (526 to 529) and LambdaFail (1 to 6).

All 39 scored in-scope categories cleared both the 90% target and the
Phase 6 review threshold. The two unscored categories are AutoFormat and
External. The review retained the bytecode owner decision and the existing
scope boundaries. The [full corpus](../../testdata/fixtures/TEST_STATUS.md)
includes host suites and scores 1,793/2,014 with 27 skips.

Verification passed with `go test -timeout 55m ./...`, targeted race tests,
`go vet` on all eight affected packages and changed-code lint. The closure
tests passed 50 repetitions and the LambdaFail fixture group passed 20.

## 2026-12-25 — JSON number conversion errors (PLAN 5.9)

Before the fix, `JSON.Parse`, `JSON.ParseUTF8` and `ParseJSON` turned
`[1e400]` into `["1e400"]`. The typed integer and float array parsers
returned `[0]`. All of these paths now report a JSON parse error.

`TestJSONNumberRange` checks both the parser and the public Go API.
Numbers that fit a signed 64-bit integer remain exact. Finite exponents
and integers just outside either bound still use floating-point values.
Positive and negative overflow fail the entire parse, including inside
nested containers. Quoted digits stay strings. `JSON.ParseIntegerArray`
reports integers outside the int64 range instead of returning a wrong value.
A custom `Stringify` result keeps such number literals unchanged. The CLI retained its
syntax diagnostics and both fixture runners retained the same failing
names and category totals.

## 2026-12-24 — Formatter write protection and exit status

[PR #483](https://github.com/CWBudde/go-dws/pull/483) covers PLAN 7.1 and 7.2.

- `TestFmtWrite` reproduced dropped includes and conditional branches, truncation
  at a raw NUL, changed expression grouping and broken string quoting. Write mode
  and `FormatFile` inspect raw comments and directives before preprocessing, compare
  the tokens and reparse the output. The tests check rejected files byte for byte
  and run a supported declaration twice, preserving its BOM and final semicolon.
  Writes go through a temporary file and an atomic rename. `TestFmtWriteReplacesFile`
  checks the mode, symbolic links and read-only files.
- `TestFmtRecursive` reproduced exit 0 for a directory containing only `var i := ;`.
  Recursive formatting now reports failures and continues through siblings.
  `TestFmtStdin` checks the diff, list and default modes with the CLI entry point,
  including sources with comments, which previews now show as lost.

The phase 7 package checks, full race suite, build, vet, format, tidy and changed-code
lint passed. The fixture gate passed and the CLI report matched the baseline byte
for byte. The printer still needs the preservation work tracked in 7.7–7.11.

## 2026-12-25 — Statement outcomes and nested cleanup (PLAN 5.6)

`TestStatementOutcomes` runs normal completion, returned errors, explicit
raises, `break`, `continue` and `Exit(Inner())` through two cleanup blocks
in ascending and descending counted loops, `for-in`, `while` and `repeat`.
Each cleanup must run once in order. All five exit cases previously ran the
next iteration and returned 0. They now finish the nested call, run cleanup
and return 7 to the caller.

Mutation counters exposed extra work after a failed loop bound, collection,
selector or condition. A failed exit argument could also overwrite `Result`
or leave the handler with an exit pending. The evaluator checks failure before
consuming control flow and waits for a successful argument before committing
an exit. A failing argument to `raise` preserves its original exception.
Helper and class property calls consume their own exits. The public
engine still converts unhandled failures to Go errors.
A destructor run by an automatic release now finishes even if the scope is
leaving through `Exit` or `break`, and its own `Exit` no longer ends the caller.

The unused duplicate parameterless-call path was removed. The phase tests,
race suite and changed-code lint passed. Both fixture runners
retained all category totals and failing names.

## 2026-12-25 — Shared class variables during calls (PLAN 5.10)

`TestClassVariableWrites` reproduced lost writes in class and record getters
and direct record class methods. After division by zero, an outer handler
read 0 even though the getter had assigned 1. An explicit raise preserved 1.
Nested calls also read stale values, and a setter parameter could replace
the class variable of the same name when the setter returned.

The evaluator now binds class variables to shared storage. Earlier writes
remain visible through both failure paths. The tests check exception
identity, exact division diagnostics, nested calls, inherited storage and
record instance fields. Both fixture runners retained the same failing
names and category totals.

Review found related scope leaks. A class property accessor resolved bare
names in the caller's scope, so a caller's local could be stored in a class
variable, and it had no `Self`, class constants, sibling methods or `inherited`.
It now runs in its declaration scope. Record methods no longer copy a parameter
or local over the record field of the same name.

## 2026-12-24 — Critical runtime fixes

Five public engine regression tests in `pkg/dwscript` cover the phase 5 review cases.

- **5.1** `TestRoutineDeclarationScope` checks declaration scopes and receiver bindings
  across two runs of each program. The shadowing example now prints 8 then 9. Nested
  routines and callbacks retain the enclosing activation, including during recursion.
- **5.2** `TestArrayObjectIdentity` checks that IndexOf, Contains and Remove compare
  object references by identity. Removing an absent instance leaves the array unchanged.
- **5.4** `TestCountedLoopPendingException` checks that raising on the first iteration
  stops ascending, descending, stepped and nested loops after one host call.
- **5.5** `TestExceptionClausePropagation` checks that failures in handlers and cleanup
  reach outer handlers, including exception replacement and nested re-raise.
- **5.7** `TestEngine_SliceBounds` checks oversized counts, invalid indices, empty
  inputs and static arrays with positive and negative lower bounds. Copy, Delete
  and Trim bound counts before addition. Slice shares one offset calculation.

The full native Go suite and `go vet ./...` passed on a temporary ext4 copy with
VCS stamping disabled. The five tests passed three runs under the race detector.
Changed-code lint reported no issues. Both fixture runners retained the same failing
names. The Go harness passed 1,793 of 2,014 scored cases overall. The in-scope CLI
passed 1,793 of 1,795, with only `SimpleScripts/for_in_str` and `for_in_str2` failing.
No baseline changed.

## 2026-12-25 — Array search and Variant equality (PLAN 5.3)

`TestLanguageEquality` reproduced different results for the same search.
For `[Red, Blue]`, global `IndexOf` returned −1 while the method returned 1.
Two distinct objects boxed in Variants compared equal and removing one could
delete the other. A Variant holding 1 matched `'01'` in a membership test
but neither search function found it.

The global and method searches now share runtime comparison rules with
Variant equality. Objects retain their identity. A boxed enum compares by its
ordinal, which is all that DWScript stores in a Variant, so `=` agrees with
`===`. A `case` with a Variant selector uses the same rules. The public engine test checks aliases,
nil, mixed numbers, scalar conversions and a declared operator. The two
fixture runners retained their failing names and all category counts.

During integration, `ArrayPass/array_index_of_func_ptr` caught a method
pointer regression. Method comparison now includes the callable and its
receiver. `AssociativePass/by_ref2` and `data_key` check that copied static
arrays still match by value. Dynamic arrays keep their reference identity.

## 2026-12-24 — WASM program ownership (PLAN 9.1)

In `build/wasm/smoke-programs.mjs`, A compiled a script that prints 42 and B
one that prints 10. The first program in each instance had the same ID.
Before [PR #490](https://github.com/CWBudde/go-dws/pull/490), passing A's
handle to B executed B's script and wrote `/10` to a test filesystem.

Each instance now checks the original JavaScript object before execution.
The Node test covers copies, changed IDs, unknown IDs, throwing getters,
malformed inputs and a disposed owner's handle. Invalid calls leave both
filesystem writes and output callbacks empty. Both valid scripts still run.
WASM unit tests used a minimal environment with `GOMAXPROCS=1`. Both smoke
suites, the native race suite, vet and changed-code lint passed. Fixture
failure lists were unchanged.

## 2026-12-25 — Unicode positions in Pos (PLAN 5.8)

`TestPosCharacterPositions` covers the public engine path. For `äbc`,
`Pos('b', …)` returned 3 without an offset and 2 with offset 1. Passing
3 to `Copy` selected `c`. The two-argument search now counts code points
before the match. Both calls return 2 and `Copy` selects `b`.

The CLI also returned 2 for `b` after a supplementary character and 4 for
the second `b` in `äb😀b` starting at position 3. Empty searches retain
their previous behavior. Both fixture runners retained the same failing
names and category totals.

## 2026-12-24 — Critical type and generic fixes

- **6.1** `TestWritableArgumentCompatibility` reproduced an Integer changing from
  7 to 1.5 through a Float `var` parameter. Checked calls now reject that conversion
  before execution. Value widening still works. For writable overloads a Base slot
  holding a Child selects the Base overload, and a nil Child slot selects Child.
- **6.2** `TestEngine_UnitSignatureMismatch` reproduced a unit accepting a constant
  through a value declaration backed by a writable implementation. Matching checks
  parameter modes in both directions, parameter order and resolved types including
  the result. `TestEngine_UnitSignatureOverloads` runs reordered overloads with aliases.
- **6.4** `TestGenericSubstitution` reproduced `o.T` returning the value of
  `o.Integer` (12 instead of 7). The clone pass respects selectors, declaration
  names and local bindings. `TestMonomorphize_BoundTypeParameters` checks both
  Integer and String specializations against an unchanged template and method.
- **6.5** `TestCompile_ExpandingGeneric` timed out after five seconds before the fix.
  A field `Next: TG<TG<T>>` in `TG<T>` now reports `E_GENERICS_LIMIT` at line 2,
  column 9 in the regression, with type checking on or off. Self-references and
  finite nesting compile. `TestMonomorphize_Budgets` runs small limits in a
  separate process under the same deadline.

Instrumenting the original specialization pass across the 23 GenericsPass programs
showed per-program maxima of one active expansion, three unique specializations
and 39 bytes of normalized keys. The limits of 32 active expansions, 1,024 unique
specializations and 1 MiB of cumulative key bytes leave room for larger applications.
The depth bound catches growing dependency chains, the count bounds independent
branches and the byte budget catches rapidly growing type names. Cache hits are free.

Both fixture runners retained the same failing names as the base commit `24a4ba00`.
The Go harness recorded 1,793 passes, 221 failures and 27 skips across all categories.
The in-scope CLI passed 1,793 of 1,795 scored fixtures. Only `SimpleScripts/for_in_str`
and `SimpleScripts/for_in_str2` failed in scope. No fixture baseline changed.

## 2026-12-25 — Duplicate imported unit implementations (PLAN 6.3)

With one public declaration of `P` and two implementations named `P` and
`p`, the importing script compiled and printed `second`. Compiling the
unit directly already rejected the second procedure. The analyzer now
checks whether a matching header already has a body before binding it.

`TestUnitImplementationOnce` covers the public compile path. Matching
follows the complete signature, so implementations may appear out of
order. A duplicate cannot stand in for a missing overload. The CLI
reports both diagnostics in the same order for imported and main units.
The checker still analyzes a duplicate body for errors. A repeated
`forward` directive cannot supply a missing body. In an overload set
the compiler checks the directive before comparing forwards. The CLI
reports a missing `overload` at the header and the missing implementation
at the public declaration.
Both fixture runners retained the same failing names and category totals.

## Phase 8 Go embedding and host services

For current usage, see [sharing an engine](../guide/ffi.md#sharing-a-configured-engine),
[output settings](../guide/ffi.md#output-from-separate-evaluations) and
[platform time](../guide/date-time.md#host-clocks-and-delays).

## 2026-12-24 — Engine configuration and captured output (PLAN 8.1)

[PR #488](https://github.com/CWBudde/go-dws/pull/488) removes writes to shared
engine options from `Eval` and `runInterpreter`. The interpreter gets a local
options copy. `Eval` uses the private buffer that `Run` already allocates when
the configured writer is nil.

Before the fix, `TestEngineEval_OutputIsolation` detected a race with
`io.Discard`. Two workers' markers also appeared in one captured result.
The serial control passed. Ten runs under the race detector now pass with
four goroutines evaluating ten distinct scripts per output mode. The phase
race checks and full suite passed, with no change in fixture identities.
Concurrent use of a shared program remains outside this guarantee.

## 2026-12-24 — Synchronous FFI callback isolation (PLAN 8.2)

[PR #489](https://github.com/CWBudde/go-dws/pull/489) passes the interpreter
into each host invocation. Fixed and variadic calls share argument conversion.
The public `ExternalFunction.Call` signature is unchanged.

`TestFFICallback_ExecutionIsolation` previously detected two writes to the
same wrapper in `SetInterpreter`. The serial control passed. The interleaved
case waits until both calls enter the same registered function. One script
prints 101 three times and succeeds. The other prints 202 and alone reports
`failed-202`. The test uses separate evaluations and disables type checking
pending 8.4. Twenty focused race runs, the phase checks and the full race
suite passed. Neither fixture runner changed its failure list.

## 2026-12-24 — Engine ownership and cached units (PLAN 8.3)

[PR #500](https://github.com/CWBudde/go-dws/pull/500) documents which
operations callers must serialize. `Program.AST()` exposes the tree used
by the interpreter. Removing a statement from that view in a scratch
program changed the next run's output. Callers must treat it as read-only.
The [FFI guide](../guide/ffi.md#sharing-a-configured-engine) covers shared
writers, receivers, configuration and synchronous callback lifetimes.

`TestEngine_ConcurrentDistinctPrograms` checks symbols, output and four
different types at the same source position before and after execution.
`TestEngine_SharedMethodAndWriter` verifies synchronized host state with
type checking disabled pending 8.4. `TestEngine_SetOutputBetweenRuns`
switches from a caller-owned buffer to independent capture between runs.

`TestEngine_RunFreshUnitAfterSuccessAndFailure` verifies when the search
path is copied. It removes the unit source after compilation and checks
initialization, private state and finalization through a successful run,
a missing-file failure and recovery. Ten focused race runs, the phase
checks and the full race suite passed. Fixture failure lists stayed unchanged.

## 2026-12-24 — Checked Go calls in scripts and units (PLAN 8.4)

Before [PR #503](https://github.com/CWBudde/go-dws/pull/503), the default
engine reported an unknown name for a registered `HostFn`. The
[FFI quick start](../guide/ffi-guide.md#register-before-compiling) now
prints `123` with checking enabled. `TestTypedHostDefaultEngine` checks
case-insensitive lookup and duplicate rejection. `TestTypedHostCalls`,
`TestTypedHostInvalidCalls` and `TestTypedHostUnit` cover methods, arity,
argument and return types, writable storage, variadics, callbacks and maps.
The compiler knows the value type of a Go map. `TestTypedHostMissingMapKey`
checks that a missing key fails at runtime.

Review reproduced a String result in an Integer variable when a different
engine supplied the function. `TestTypedHostBindingMismatch` and
`TestTypedHostUnitBindings` now require failure before output, initialization
or Go calls. `TestTypedHostCompatibleBindings` permits compatible
implementations and unrelated registrations. `TestTypedHostLateRegistration`,
`TestTypedHostCastBinding` and `TestTypedHostImplicitRecordMethod` cover
collisions with built-ins, casts and script methods.

The callback and shared-method race tests from 8.2 and 8.3 now use default
checking. The focused tests, phase checks, full race suite, vet and
changed-code lint passed. Both fixture runners retained the same failing
names, with 1,793 of 1,795 scored fixtures passing in scope.

## 2026-12-24 — Exact Go types and mixed maps (PLAN 8.5)

[PR #504](https://github.com/CWBudde/go-dws/pull/504) fixes a reflection
panic when a host function expected `type Units int64` and received a plain
`int64`. `TestExactGoTypes` verifies that the argument is `Units(5)` and
the script prints `6`. It also covers typed keys, collections, pointers,
callbacks and variadics. `TestExactGoCallbackErrors` checks how failures
reach Go. `TestExactGoRejectUnsupported` verifies failed registrations
leave the name available.

`TestExactGoDynamicMap` and `TestExactGoDynamicMapErrors` cover mixed
records in both directions, including nil entries, nested literals and
Variant values. `TestExactGoDynamicMapCycles` rejects circular references
and `TestExactGoDynamicMapSharedValues` accepts shared fields.
`TestExactGoEmptySliceGrowth` and `TestExactGoDynamicSliceMetadata`
cover scalar and nested element types when a returned slice grows.

The [guide examples](../guide/ffi.md#type-mapping) ran with default
checking, including a JSON round trip. Phase tests, the full race suite,
changed-code lint and vet passed. The CLI and Go fixture runs retained
the same failing names and 1,793 of 1,795 scored passes in scope.

## 2026-12-24 — Signed host conversions (PLAN 8.6)

Before [PR #505](https://github.com/CWBudde/go-dws/pull/505), an `int8`
parameter received `-128` for `128`. `TestNarrowIntegerLimits` covers both
endpoints and out-of-range values for signed Go types and their named
counterparts. `TestNarrowIntegerLiterals` checks the parser boundary beyond
signed 64-bit values. `TestNarrowCollectionsAndVariadics` checks the failing
argument path. `TestNarrowWriteback` verifies that propagating an overflow
from a callback leaves references unchanged, including wrapped errors.

The public narrowing tests passed on linux/amd64 and linux/386. A separate
public API check passed both `Low(Integer)` and `High(Integer)` through an
`int64` host function on each architecture. `TestConstIntegerLimits`
checks both constant values. Keeping native `int` where it fits preserved
the existing arithmetic and `Log2` folding used by `Algorithms/lucas_lehmer`.
Two 386 test package build failures are tracked in 10.14.

The full amd64 race tests, lint and vet passed. The CLI and Go fixture
runs retained the same failing names and 1,793 of 1,795 scored passes in scope.

## 2026-12-24 — Concrete Go errors (PLAN 8.7)

Before [PR #506](https://github.com/CWBudde/go-dws/pull/506), returning a
struct error alone or alongside a result caused a reflection panic.
`TestConcreteHostErrors` verifies the original message in both cases and
covers [nil error returns](../guide/ffi.md#error-return). A separate public
API check printed `main.fault failed with 43` from the exception's Go type
and message. `TestConcreteHostPanic` verifies the panic prefix for a real
host panic. These tests use checked `Exception` and unchecked `EHost`
handlers. Item 8.13 covers checked `EHost` handlers.

The phase and full race tests, lint and vet passed. The CLI and Go fixture
runs retained the same failing names and 1,793 of 1,795 scored passes in scope.

## 2026-12-24 — Checked host exception handlers (PLAN 8.13)

[PR #507](https://github.com/CWBudde/go-dws/pull/507) registered the runtime's
`EHost` class with the type checker. `TestEHostDeclaration` checks the
constructor, `ExceptionClass` and inherited `Message`. `TestCheckedEHostHandler` checks the exact
Go type and message and verifies that a script exception reaches the outer
handler. `TestRegisterFunctionWithError`, `TestConcreteHostErrors`,
`TestConcreteHostPanic` and `TestFFIRealGoFunctions/FileOperations` now run
with default checking. Item 10.15 tracks the file test's shared path.

All eight handler examples in the [quick start](../guide/ffi-guide.md#error-handling)
and [FFI reference](../guide/ffi.md#error-handling) ran with default checking,
a temporary directory and a local HTTP stub. Both race suites, lint and vet
passed. The CLI and Go fixture runs retained the same failing names and
1,793 of 1,795 scored passes in scope.

## 2026-12-25 — Empty Variant casts (PLAN 5.11)

The IR runner review exposed a host panic on `Integer(v)` with a
fresh Variant. The evaluator now unwraps through the runtime sentinel
and propagates a nested cast exception before reading the operand.
Records, arrays, function results and cleared variables keep Variant
storage. Scalar casts share the same empty, null and Boolean conversions
across checked and unchecked expressions. The IR runner handles an empty
Variant and uses the same string-to-Boolean helper. That helper follows
upstream `StringToBoolean`: signs, fractions and padding give False,
also for an `Assert` condition. An enumeration cast reads an empty or null Variant as ordinal 0.

`TestEmptyVariantCasts` runs each of 36 scripts twice with each checker
setting. `TestRun_ScalarPrograms` covers the IR cases. An additional
272 CLI comparisons covered aliases, boundary values, reassignments
and invalid casts. The upstream [conversion tests](../../testdata/fixtures/UdwsUtilsTests.pas)
distinguish the printed strings for Null and Unassigned. The pinned
[ordinal implementation](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCoreExprs.pas#L3950)
rejects both in `Ord`.

## 2026-12-24 — Checked FFI examples (PLAN 8.14)

Enabling default checking in `TestFFIBasicIntegration` exposed a local
`isEven` that hid the registered `IsEven` on its second call. In
`TestFFIMethodsWithCallbacks`, the result variable `greaterThanThree`
duplicated the callback name. [PR #509](https://github.com/CWBudde/go-dws/pull/509)
uses `fourIsEven` and `valuesAboveThree` and avoids the same naming issue
with `CircleArea`. The [FFI quick start](../guide/ffi-guide.md#register-before-compiling)
explains how to keep a registered function visible.

Both tests passed with their original output. `TestFFIErrorIntegration`
and `TestFFICallbacksWithErrors` still exercise unchecked execution.
Both race suites, lint and vet passed. The CLI and Go fixture runs matched
the merged baseline, including 1,793 of 1,795 scored passes in scope.

## 2026-12-24 — Parameterless host calls (PLAN 8.15)

[PR #510](https://github.com/CWBudde/go-dws/pull/510) documents the existing
checked syntax. `TestTypedHostParameterlessCalls` verifies that `HostFn()`
calls Go once. A bare name or direct callback reference to the registered
function fails compilation before Go runs. Parameterless script functions
accept either spelling in `PrintLn`. The tests also check same-name script
functions and variables with different capitalization.

The [wrapper example](../guide/ffi.md#parameterless-calls-and-callbacks)
ran with four calls to `HostFn` and one to `Apply`. The phase and full race
tests, lint and vet passed. The CLI and Go fixture runs retained the same
failing names and 1,793 of 1,795 scored passes in scope.

## 2026-12-24 — Per-run output (PLAN 8.8)

Before [PR #511](https://github.com/CWBudde/go-dws/pull/511), printing
`1` then `2` into a buffer starting with `prefix:` returned `prefix:12`
on the second call. The buffer still holds `prefix:12`, while the results
now contain `1` and `2` separately. `TestEngine_OutputPerRun` checks
`Run` and `Eval` with both engines and all five
[output settings](../guide/ffi.md#output-from-separate-evaluations).
`TestEngine_OutputExcludesHostWrites` distinguishes script output from
direct host writes to the same buffer.

`TestEngine_OutputUnitFailure` verifies partial output on initialization
and finalization errors. `TestEngine_OutputBeforeExecution` checks that
compilation and invalid program errors leave the writer untouched.
Both README examples and the basic, repeated-run and host function GoDoc
examples printed the expected text. The phase and full race tests, lint
and vet passed. The CLI and Go fixture runs retained the same failing
names and 1,793 of 1,795 scored passes in scope.

## 2026-12-25 — Failed output writes (PLAN 8.9)

Before [PR #513](https://github.com/CWBudde/go-dws/pull/513), a partial
write could return a successful result and let later callbacks run.
`TestEngine_OutputWriteFailure` now checks both `Run` and `Eval` with
closed pipes, short writes and a failure after successful output. The
writer keeps accepted bytes. Streaming results stay empty. Callers can
inspect the first cause with `errors.Is` and obtain a `*RuntimeError`
with `errors.As`, even when the script catches the exception.

Review exposed callbacks running in branches and later arguments, skipped
destructor work and missed cleanup after partial unit initialization.
Regression tests cover all three paths. A real `io.Pipe` accepted
`"ab\nab"` before closing partway through the second line. Forty concurrent
evaluations on one engine returned 20 failures and 20 successes as expected.
The phase and full race tests, lint and vet passed. The CLI and Go fixture
runs retained the same failing names and 1,793 of 1,795 scored passes in scope.

## 2026-12-25 — Platform clock and sleeper (PLAN 8.10)

Before [PR #514](https://github.com/CWBudde/go-dws/pull/514), `YearOf(Now)`
returned 2026 with a clock fixed in July 1970. The platform recorded no delays.
`TestWithPlatform_ClockAndSleep` now verifies local and UTC values, Unix
timestamps, date parsing and the exact positive delays. A separate probe
advanced the clock across UTC midnight under UTC, New York and Kathmandu.

Review found that converting a large positive delay could send a negative
duration to the host. `TestWithPlatform_SleepDurationLimit` verifies that the
platform receives 9,223,372,036,854 ms once. One millisecond more raises a
script error before calling the platform and preserves earlier output.

Native defaults, fixture clock overrides, phase and full race tests, lint
and vet passed. The CLI and Go fixture runners retained the same failing
names and 1,793 of 1,795 scored passes in scope.

## 2026-12-25 — Go tracing and embedding examples (PLAN 8.11 and 8.12)

[PR #515](https://github.com/CWBudde/go-dws/pull/515) closes Phase 8.
`WithTrace` wrote a flag that neither execution mode read. The option
and `Options.Trace` remain available to custom options and are now
[deprecated](../guide/ffi.md#execution-tracing). In eight combinations of
mode, method and flag, `TestWithTrace_PreservesOutput` verified the flag,
writer and captured output, including partial output on errors. Neither
standard stream received trace text. The CLI still handles `--trace` separately.

The package and README now distinguish the Go 1.24.0 minimum from the
preferred go1.24.7 toolchain and explain concurrency, host calls, output
and platform behavior. The FFI demo disabled type checking and compiled
`Add('wrong', 1)`. With the defaults, `TestDemo_DefaultChecking` verifies
that compilation rejects this call and runs the demo. All 42 lines of
demo output matched the earlier run.

Both README programs, three embedding snippets from the package documentation
and seven Go examples passed on Go 1.26.8. The phase and full race tests,
lint and vet passed. Both fixture runners retained the same failing names
and 1,793 of 1,795 scored passes in scope.

## Phase 9 WASM interpreter and npm

| Item | Regression | PR |
| --- | --- | --- |
| [9.1](#2026-12-24--wasm-program-ownership-plan-91) | `smoke-programs.mjs` | [#490](https://github.com/CWBudde/go-dws/pull/490) |
| 9.2 | `TestEngine_DefaultWASMFileSystem`, `smoke-fs.mjs` | [#532](https://github.com/CWBudde/go-dws/pull/532) |
| 9.3 | `TestReleaseProgram`, `smoke-programs.mjs` | [#533](https://github.com/CWBudde/go-dws/pull/533) |
| 9.7 | `smoke-npm.mjs` | [#534](https://github.com/CWBudde/go-dws/pull/534) |
| 9.4 | `checkRuntimeRetry`, `checkRunFailures` | [#535](https://github.com/CWBudde/go-dws/pull/535) |
| 9.5 | `TestWASMErrorContract`, `smoke-errors.mjs`, `api-types.test.ts` | [#536](https://github.com/CWBudde/go-dws/pull/536) |
| 9.6 | `TestWASMInputCallback`, `TestHostInputExpression`, `smoke-input.mjs`, `api-types.test.ts` | [#537](https://github.com/CWBudde/go-dws/pull/537) |

## 2026-12-25 — WASM filesystem lifetime (PLAN 9.2)

In `TestEngine_DefaultWASMFileSystem`, writing `sample.txt` worked, but
the next `Engine.FS()` returned an empty filesystem. Both attempts to read
the file in a script failed at line 1, column 9. `dwscript.New` now selects
the platform once after applying host options. The interpreter uses it on
every run. A second Go engine can run the same program and read different
contents at the same path without changing the first engine's file.

The JavaScript bridge already supplies an explicit platform.
`build/wasm/smoke-fs.mjs` now uses one reader before and after each
filesystem change. Rejected replacements leave the active filesystem
intact, and `setFileSystem(null)` restores the original virtual file.
Five focused Go-on-WASM runs, the WASM unit tests, both Node smoke
suites and native race tests passed. Fixture failures were unchanged.

## 2026-12-25 — Releasing compiled programs (PLAN 9.3)

Each successful `compile` used to keep a program in the instance registry
until disposal. The new `release(program)` returns `null` after removing
the original handle. The Go bridge shares one ownership check between
`run` and `release`. It reads the ID only once, so a getter that returns a
different ID on the next read cannot cause a different program to be removed.

In `TestReleaseProgram`, 32 cycles each returned the registry to one
entry and left its output intact. Both methods return `ProgramError`
for a released handle. Disposal clears the remaining program and function
references. The Node smoke suite also checks foreign, copied and tampered
handles against filesystem writes and output callbacks. A strict TypeScript
test checks the return type and rejects missing handles and bare IDs.

The playground releases its compile-only result immediately because
Run Code evaluates the current source. Testing the npm entry points
exposed the separate ES module initialization failure recorded as 9.7.

## 2026-12-25 — npm package imports (PLAN 9.7)

Importing the package as an ES module raised
`ReferenceError: createDWScript is not defined` before the factory could
run. Re-exporting the name from `loader.js` did not create a local binding
for the default export. Both exports now point directly at the loader's
factory. `build/wasm/smoke-npm.mjs` verifies package resolution and
program lifetimes through both ES module imports and CommonJS. It uses
a freshly built WASM module and matching runtime glue in a temporary
package. The checked-in copies stayed unchanged.

## 2026-12-25 — npm runtime startup (PLAN 9.4)

The loader cached the first rejection indefinitely. It could also
report a ready runtime after Go rejected an invalid WebAssembly instance.
The loader now publishes the shared attempt before invoking any host hook.
A failed attempt clears its own cache entry so a later caller can retry.
An exit or rejection before readiness fails startup.

The package smoke test uses separate Node processes for default startup,
retry and early exit. `checkRuntimeRetry` shares a failure between
concurrent callers, retries with a real WASM module and checks that even
a call made by the instantiation hook shares the same runtime.
`checkRunFailures` checks a rejected Go start and premature return,
then verifies that ordinary initialization still works. None of these
cases calls the testing reset helper.

Review found a second race when the first CommonJS call had to wait
for a dynamic import. Both module systems now reach the same startup
functions immediately once the loader is available. Tests cover both
orders of the first calls and check the original rejection by identity.
The CommonJS entry still loads in bundles that have no `url` module or
replace `require.resolve` with a module id. It then waits for the import.

## 2026-12-25 — JavaScript errors and TypeScript declarations (PLAN 9.5)

`compile()` returns a compile error directly and `eval()` places it
in the failed result. Both retain all diagnostics and the first error's
location when available. Runtime errors keep the original message and
the result keeps any output produced before failure. The error listener
receives the same error once. A throwing output listener causes an
internal error on success but cannot replace a script failure.

The bridge distinguishes invalid arguments, stale or foreign handles,
constructor failures and recovered panics. Invalid initialization options
reject the promise without replacing existing listeners. The npm factory
disposes an unpublished instance when initialization fails.

`TestWASMErrorContract`, `smoke-errors.mjs`, `npm-consumer.mjs` and
`api-types.test.ts` cover these paths and TypeScript narrowing.
The playground uses compiler locations to place Monaco markers, counting
UTF-16 units and avoiding duplicate messages. The npm examples and
[API reference](../wasm/API.md) show how to check each return shape.

## 2026-12-25 — Synchronous WASM input (PLAN 9.6)

Both listener APIs stored a callback but no script could call it.
`PrintLn(ReadLine());` failed at compile time with an unknown name.
The WebAssembly bridge now registers `ReadLine()` through the checked
host-function API and connects the instance's console to the current
listener. The prompt is empty. The listener must return a string.
Missing input, exceptions and invalid results raise `EHost`. Go callers
of `Callbacks.Input` now receive a string and an error. The TypeScript
declarations no longer accept asynchronous handlers.

An input listener that executed another script on the same instance
overwrote the first script's output. The bridge now reads each run's
own captured output from the engine. `TestWASMInputCallback` checks
this case, a failed read after printing and valid empty input.
`smoke-input.mjs` also checks both registration paths, replacement,
isolation, handled exceptions and delayed and cross-realm rejections
under Node's strict rejection policy. `api-types.test.ts` rejects
Promise-returning listeners at both entry points.

Review exposed two further failures. Evaluating a failed read as an
operand could consume the next line and replace the input error with
a type mismatch. A routine's local handler could also miss the exception
because host calls used the top-level context. The adapter now binds
to the current frame and the evaluator unwinds a failed expression.
`TestHostInputExpression` covers first-failure behavior
in binary expressions, argument lists, array literals, `Map` callbacks,
nested routines, handlers, contracts and cleanup. The control-flow change in
[#517](https://github.com/CWBudde/go-dws/pull/517) is also needed for
handlers that recover from a failed `Exit(ReadLine())`. Both local and
caller-side handlers passed against the combined changes on Node 22
and 24. The Promise observer discards both fulfillment
and rejection values so the observer cannot create a second failure by
trying to resolve an object again.

## 2026-12-25 — WASM and Node integration CI (PLAN 10.7)

The `test-wasm` job uses the existing code-change filter. It runs
`just wasm-test-unit` and `just wasm-smoke` with Go 1.24 and Node 22.
The first recipe tests the bridge and platform packages and requires
an explicit pass for `TestEngine_DefaultWASMFileSystem`. The second
builds the interpreter in a private directory and runs the filesystem,
ownership, error, input and npm suites with the matching Go glue.
The recipe appends strict rejection handling to the caller's Node
options. A preload probe reached all five suites and six npm subprocesses.

With a 12 KiB environment variable the original launcher failed before
either package could run. Limiting the child environment let both packages
and the engine test run. A skipped engine test failed the recipe.

In a disposable copy, inverting `fromA.success` in `smoke-programs.mjs`
went unnoticed by the old recipe. Running the new workflow commands
locally on Go 1.24.13 and Node 22.22.1 produced exit codes 0, 1 and 0
for the Go tests, Node tests and final asset check. The unmodified suite
returned 0 for each step. The SHA-256 hashes of both checked-in npm
runtime files matched before and after each run.

## 2026-12-24 — Public concurrency in CI (PLAN 10.6)

The [unit job](https://github.com/CWBudde/go-dws/actions/runs/51629677261/job/159585872422)
on [PR #500](https://github.com/CWBudde/go-dws/pull/500) ran all six tests
below at `958b3e49`. The existing `test-unit.yaml` workflow calls
`just test-unit`, which runs `go test -v -race ./...`. Ten focused local
runs also passed for each test.

```sh
go test -race -count=10 -v -run '^(TestEngineEval_OutputIsolation|TestFFICallback_ExecutionIsolation|TestEngine_ConcurrentDistinctPrograms|TestEngine_SharedMethodAndWriter|TestEngine_RunFreshUnitAfterSuccessAndFailure|TestEngine_SetOutputBetweenRuns)$' ./pkg/dwscript
```

These tests cover independent programs, nil output capture, synchronized
host callbacks and writers, output changes between runs and unit state
after a failed execution. Concurrent use of the same compiled program
still requires caller synchronization.

To reproduce the original failure, extract `411e8e5f` (before
[#488](https://github.com/CWBudde/go-dws/pull/488)) into a temporary
directory and copy only `pkg/dwscript/engine_isolation_test.go` from
`81f4855d` into the same path there. In that directory, run

```sh
go test -race -count=1 -run '^TestEngineEval_OutputIsolation$/^concurrent_discard$' ./pkg/dwscript
```

The detector reported a write in `Engine.runInterpreter` at
`dwscript.go:284` racing with a read in `Options.GetExternalFunctions`.

## 2026-12-25 — Generic template scope (PLAN 6.6)

A second `tBOX<T>` could silently change the type of `V` in an earlier
`TBox<Integer>` from Integer to String. The command-line reproducer
printed `wrong` and exited successfully. Collection now rejects the
second name before specializing any use. Both checked and unchecked
compilation report `E_GENERICS_DUPLICATE` at that identifier.

`TestGenericTemplateScope` exercises the public compiler and evaluator.
Independent blocks can use the same name and type argument for different
templates. A single template can still produce several specializations.
Dependencies resolve where the template was declared, while a local
type argument keeps the generated declaration inside its scope.

The compiler gives local specializations distinct internal names. This
keeps class variables separate even when two nested type arguments have
the same spelling. `ClassName` still reports the source spelling.
`TestMonomorphize_Budgets` checks that all scopes share the program's
expansion limits. The two fixture runners retained their category totals
and failing names.

## 2026-12-25 — Generic types in units (PLAN 6.7)

A procedure that stored 5 in a `TBox<Integer>` and printed the field
worked in a script. Moving the same code to a unit caused an unknown
type error for `T` during compilation or an uninitialized object error
during unchecked execution. Both paths now print 5.

The compiler prepares the unit graph before specialization. Templates
in a unit interface are visible through direct imports and namespace
units. Implementation templates stay private. Specializations retain
their declaring unit's method scope, so a public method can call a
private helper. Compiled programs reuse the prepared declarations on
each run and keep runtime state separate.

The compiler can encounter a concrete type in several importers.
It keys the specialization by the template declaration and the types
supplied as arguments. A qualified and an unqualified reference to
the same declaration share a key. The earliest section that needs the
type gets its declaration, including when a method body reveals that
dependency late. Reusing the declaration consumes no extra budget.

The generated class may need to live alongside an argument declared by
its caller. The compiler records which names were visible at the original
method header. Checked calls use that scope, and unchecked execution
binds the body to its unit's environment for the current run. A later
private routine cannot replace a call to an earlier import.

`TestUnitGenericTemplates` covers the public API, initialization and
reverse finalization, duplicate imports, private types with identical
names and the existing expansion limits. Both fixture runners retained
their category totals and failing cases.

`TestUnitGenericVisibility` checks that callers can see the types they
pass and that constraints use the declaring unit's imports.
`TestUnitGenericIdentity` checks that two callers using the same imported
argument can exchange a record and share one class variable. Same-named
types from different units still produce distinct specializations.
`TestCompile_UnitSpecializationDiagnostics` covers diagnostic ownership.
With type checking disabled, imports now resolve during compilation,
so a missing unit fails before execution. A mismatch between an import
and its declared unit name produces `E_UNIT_NAME` at the declaration.

A specialization emitted beside a caller's type now resolves the whole
declaration in the template's unit: ancestors, interfaces, constants, nested
types, helpers and inline method bodies. Previously a caller's `TBase` could
replace the template's ancestor, or the ancestor was unknown. `is` and `as`
also recognize a class first specialized in another unit's implementation.
Mutually recursive generic classes receive a forward declaration in units.
In an implementation cycle, the analyzer completes the template's unit first.
`TestUnitGenericLexicalScope`, `TestUnitGenericClassIdentity` and
`TestUnitGenericImplementationCycle` cover these cases. Two units whose
templates use each other's private types in a cycle still fail type checking.

## 2026-12-24 — Lexical diagnostics and conditional constants

[PR #484](https://github.com/CWBudde/go-dws/pull/484) covers three phase 7 regressions.

- **7.3** `TestRun_IndependentIncludeDiagnostics` previously printed 999 because
  a warning suppressed a matching error in another file. Both messages now
  survive and compilation fails. Tests cover repeated nested includes and
  parser rewinds across a warning or a missing include.
- **7.4** `TestRun_ConditionalConstants` reproduced the wrong branch for `1+1`,
  signs, separators, precedence and references to earlier constants. The
  lexer evaluates complete declarations and active conditions with the same
  expression evaluator. The parser and lexer share integer literal decoding.
  `not` binds to a single term, as in DWScript, and a `deprecated` suffix is
  excluded from the value.
- **7.5** `TestRun_EmbeddedNUL` previously printed the first statement and exited
  successfully. Run and compile-only now report the raw byte at line 1, column 12.
  Public Parse, Compile and formatter tests cover rejection, partial trees,
  unchanged files and the legal `#0` string escape.

After #483 merged, the phase checks, race suite, vet, build, format, tidy and
changed-code lint passed on top of `8c3296b1`. The CLI reports and Go fixture
failure lists matched that base. No fixture baseline changed.

## 2026-12-25 — Fatal diagnostics before bytecode emission (PLAN 7.12)

The compiler previously reported success for
`PrintLn(1); {$FATAL 'stop'} PrintLn(2);`, replacing an existing file
with bytecode for the valid prefix. The parser alone did not expose the
fatal directive. The command now uses the shared frontend and reports
the same error as `run` at line 1, column 15. Fatal input stops the
compiler before bytecode preparation, including with `--skip-type-check`.

`TestCompileFatalDiagnostics` checks the CLI and public Go diagnostics,
missing and existing outputs, malformed literals and relative includes.
The Go source API still has no implicit include directory. CLI file
inputs use the script directory, and imported units use their own paths.

## 2026-12-25 — Checked bytecode imports (PLAN 7.13)

Importing a unit previously turned off type checking for the entire
bytecode compile command. A procedure declared with a value parameter
and implemented with a `var` parameter could be compiled and run despite
the mismatch. The frontend now checks both the program and imports by
default. Bytecode preparation uses the same unit nodes and semantic
metadata that passed analysis, preserving initialization order and
reverse finalization order.

`TestCompileScript_UnitSemantics` exercises the default checks, explicit
opt-out, execution of a supported unit and rejection of unsupported
lowering before writing an artifact. Malformed unit constants still fail
when type checking is disabled. The experimental VM remains unchanged.

## 2026-12-25 — Unsupported bytecode calls (PLAN 7.16)

Testing imported routines exposed two compiler defects, also reproducible
in a single source file. A bare `P;` loaded a procedure and discarded it
without calling it. When `P` called a previously declared `Q()`, the
compiler emitted an index into the enclosing constant pool. The VM used
the index in the current routine's pool. A script could print part of its
output before the call failed.

The compiler rejects both forms before executing any statements or
writing an artifact. `TestBytecodeUnsafeRoutineCalls` exercises both
type-check settings. The checks include bare builtins, bare self-calls
and direct static record calls from another routine. Explicit recursion uses an
indirect call and still works. `TestCompiler_BareCallStatements` covers
bare methods and routine variables, which need semantic information. The
AST interpreter and VM are unchanged.

## 2026-12-25 — Compilation modes (PLAN 7.14)

The [guide](../guide/error-messages.md#choosing-a-compilation-mode)
compares the stages and options of eight entry points. `TestCompilationModes`
checks positioned errors and the partial AST that Go callers can recover
after a fatal directive. It also distinguishes a syntax-only formatter
from a type checker. A conditional include and a unit initializer show
which paths load files, report pedantic hints and execute statements.
The saved bytecode still runs after replacing the source with a fatal
directive. Both harness flags reject precompiled input.

## 2026-12-24 — Physical token ends (PLAN 7.6)

[PR #485](https://github.com/CWBudde/go-dws/pull/485) records exclusive source
ends in the scanner before lookahead can buffer the token. In
`TestParse_PhysicalTokenEnds`, the identifier `é` previously yielded only its first
byte, `'abc'` yielded `'ab` and both LF and CRLF strings ended on the first line.
The public parser now recovers the original spelling, including doubled quotes
and indentation, even for complete nodes before a syntax error. Review caught a
truncated nested method owner. Its span now includes all owner segments.

The new `token.Token.EndPos` field requires callers using positional struct
literals to switch to keyed fields or `token.NewToken`. The constructor and
decoded rune count are unchanged. The race suite, phase checks and vet passed.
Both fixture runners retained the failing names from `9580f865`, with 1,793 of
1,795 scored fixtures passing in scope.

## 2026-12-25 — Compound type spans (PLAN 7.15)

In `new TOuter.TInner()`, a Go visitor used to see a class name whose
value was `TOuter.TInner` but whose source slice was only `TInner`.
`TestParse_CompoundTypeSpans` checks the full slice through `Engine.Parse`
and `ast.Inspect`. Errors for an unknown class still point to the last
component. `TestTypeAnnotation_UnicodeEnd` checks the fallback for a
synthesized type name. Adding the byte length of `TÉ` used to advance
three columns. It now advances two columns and three bytes.
`TestIdentifier_SynthesizedQualifiedEnd` covers an identifier built
without an explicit end, where counting the full name from the start
of the final token would extend past the name.
An annotation that wraps an inline type, as in `function F: array  of TÉ`,
used to end where its normalized name would. It now ends with that type.

## 2026-12-25 — Native toolchain (PLAN 4.1)

The compiler emits LLVM IR text with `github.com/llir/llvm`. It can build
with cgo disabled. A separate Go build produces a runtime archive and C
header. Clang compiles the IR and links a Linux/amd64 executable. The
[toolchain decision](../decisions/compiler-backends.md#native-toolchain)
records the build steps and host dependencies.

`TestNativeLink` linked two executables to one archive and ran them outside
the build directory. Each sent 9007199254740993 to Go, printed the exact
value and verified its negation in native code. Go 1.24 with Clang 18 and
Go 1.26 with Clang 21 passed. Tests also cover canceled builds, missing
entry points and incomplete LLVM blocks. CI now runs the integration test
on Ubuntu 24.04 with Clang 18.

## 2026-12-25 — Native runtime (PLAN 4.2)

The compiler carries its own [runtime](../decisions/compiler-backends.md#native-runtime)
and builds a reusable Go archive in an isolated module. Native code uses
integer handles for Go references. Fixed slots bound the number of roots
in a loop. Inline values copy on assignment and return. A dynamic array
shares its cells and projects each address by index. The signature and
slot together select virtual and interface methods.

Typed handlers resolve named runtime exceptions against the declared
class hierarchy in each unit with the frontend's identifier comparison.
Matching a script class uses its original type ID across unit boundaries.
The recursion guard preserves the failing call's routine, line and column
through unwinding and rethrow. The native link probe catches a bounds
fault as both `EScriptError` and `Exception`.

Regression tests cover UTF-16 indexing, live addresses, malformed layouts,
object lifetimes, aliases through interfaces and cleanup during an unwind.
Review found cases where a destructor could resize an array or change a
nested field during assignment. The new value now takes ownership before
callbacks run. Final releases preserve a list of the original owners.

`TestRuntimeLink` exercised the production archive with Go 1.24 and
Clang 18, then Go 1.26 and Clang 21. The probe handled an index fault,
raised and inspected a typed exception and shrank an interface array.
A compiled destructor printed a string containing a NUL and a supplementary
character exactly once. The second executable rethrew the first exception
and reported line 9, column 12 with exit code 1. The race run, stricter
cgo pointer checks and interpreter compatibility checks passed.

## Phase 4 LLVM backend

| Item | Result | PR |
| --- | --- | --- |
| 4.1 | Linux/amd64 toolchain and Clang integration | [#565](https://github.com/CWBudde/go-dws/pull/565) |
| 4.2 | Go runtime and C archive interface | [#566](https://github.com/CWBudde/go-dws/pull/566) |
| 4.3 | LLVM emitter, native CLI and 16 checked folder scores | [#567](https://github.com/CWBudde/go-dws/pull/567) |

## 2026-12-25 — Native executables and fixture scores (PLAN 4.3)

`dwscript compile --target llvm` emits a Linux/amd64 executable. It checks
the shared SSA graph, emits LLVM functions and links them with a private Go
archive. The default extension is `.native`. A successful build installs
the finished executable atomically. See [native output](../decisions/compiler-backends.md#native-output)
for requirements, examples and stack limits.

`backend-report --target llvm --corpus --check` reuses one runtime archive
and runs each compiled program in a fresh directory. On the [16 native
suites](../decisions/compiler-backends.md#native-fixture-scores) 952 executions
and 13 compiler diagnostics matched out of 976 scored fixtures. Two
BuildScripts drivers have no saved result. The smallest rate was 32/33
in InterfacesPass. CI checks the 90% requirement and all recorded matches
individually.

Review found two ways to exhaust the process stack during recursion.
The linker now checks actual Clang frame sizes including spills. Calls
check the Linux stack bounds and raise a script exception while there is
still space to unwind. Tests also cover Variant array bounds and map key
types, delayed map insertion, borrowed array elements, exception sites,
simultaneous phi assignments and embedded NULs.

The parse signature tests pass verified but unsupported declarations of
`TryStrToInt` and `TryStrToFloat` to the compiler. It already rejected
empty argument lists. The inner binder could panic if called directly.
It now checks for the source and output arguments before reading the
destination type. Both handler overloads follow the same declared
ancestry for named faults. The linked JSON tests use the same cases
as JavaScript and Wasm, including ordered container comparisons, compact
number and string output, and the numeric kind of a `Length` member.
The same tests caught a difference for null and missing members.
Ordering these values now raises a catchable script error at the
comparison in all three compilers. Equality still yields a Boolean.

Shared lowering now preserves earlier arguments if later ones modify the
source. Inline records and static arrays copy by value. References and
dynamic receivers stay alive during argument evaluation. JavaScript and
WebAssembly retained their respective 938 and 943 matches. The six IR
suites also retained all previously recorded passes.

## 2026-12-24 — Preserve formatter source text (PLAN 7.7)

Before [PR #486](https://github.com/CWBudde/go-dws/pull/486), previews in
`TestFmtPreservesDirectives` dropped every comment, the include and the inactive
branch. Checked writes refused the file. The formatter now uses the physical
token ends from 7.6 to retain source text between matched tokens. It compares
the complete raw token stream and reparses the result. Expression include
macros remain unsupported because moving a call can change its value.

The same driver printed 23 without `TEST` and 13 with it before and after
two writes. The include contributed 3 in each case and its bytes stayed
unchanged. Tests also cover UTF-8 byte order marks, CRLF, inline comments,
nested conditionals, preview modes and rejected writes. The phase checks,
race suite, vet and changed-code lint passed. Both fixture runners retained
the same failing names as the base of the stack.

## Phase 1 shared backend groundwork

| Item | Result | PR |
| --- | --- | --- |
| 1.1 | [Architecture decision](../decisions/compiler-backends.md) | [#477](https://github.com/CWBudde/go-dws/pull/477) |
| 1.2 | SSA graph and verifier | [#549](https://github.com/CWBudde/go-dws/pull/549) |
| 1.3 | Checked lowering and static overloads | [#550](https://github.com/CWBudde/go-dws/pull/550) |
| 1.4 | IR fixture runner and compile target | [#551](https://github.com/CWBudde/go-dws/pull/551) |
| 1.5 | Structured control flow | [#553](https://github.com/CWBudde/go-dws/pull/553) |

## 2026-12-25 — Verified SSA graph (PLAN 1.2)

The new [IR package](../../internal/ir/) represents resolved routines,
storage, reference-count operations and nested exception regions. Its
[builder example](../decisions/compiler-backends.md#building-and-checking-ssa)
constructs and verifies a maximum function. It uses only the standard
library. Source lowering is tracked in 1.3.

`TestBuilder_TerminatedBlock` started with the missing builder API.
`TestDump_Golden` checks five hand-written outputs twice on freshly built
graphs. The loop includes a forward reference to a backedge value.
`TestVerify_Integrity` and `TestVerify_Regions` initially exposed a dead
predecessor and an inactive handler accepted as reachable. Zero-length
dominance intervals now identify dead blocks. Verification treats a
protected block's phis as available on its exceptional edge while ordinary
instruction results require a normal path.

Review also reproduced a local address escaping in a boxed record and
an empty array whose high bound would fall below the signed 64-bit minimum.
`TestModuleTypes_AddressEscape` checks storage and return restrictions.
The verifier checks both ends of each static array range.

`go test -count=1 -cover ./internal/ir` passed on Linux amd64 and 386.
Temporary Go test overlays compared dominance with a path search on 1,092
reachable four-block graphs (17,472 ordinary uses and 25,776 phi inputs)
and 192 graphs with unwind edges (3,072 uses). They also checked repeatable
verification and dumps across 80,000 instruction mutations. The example
compiled and printed the expected diamond with a phi at the join.
Race tests, lint, vet and both interpreter fixture gates passed unchanged.

## 2026-12-25 — Checked programs and static overloads (PLAN 1.3)

[Lowering](../decisions/compiler-backends.md#lowering-checked-programs)
takes the checked frontend result and returns a verified module or a
positioned gap. `TestExecutionCorpus` runs the interpreter's scored
execution inputs with the same frontend policy. Of 1,365 sources, 163
verified, 981 reached a construct without a lowering rule and 221 produced
frontend diagnostics. The verified set contains 109 SimpleScripts, 26
FunctionsMath, 18 FunctionsString, six Algorithms, two OverloadsPass and two
DOMParser programs. These counts measure structure. Backend execution and
the 90% targets belong to the subsequent phases.

**Dispatch comparison.** No bundled fixture exhibited a difference in the
observed overload choices. Temporary test overlays traced all 2,041 inputs
before and after the change. They compared 239 distinct call-site and
implementation pairs in 46 fixtures with the checked selection. Of these,
185 matched the declaration, 47 shared the body of a copied declaration,
six matched the signature and one selected a builtin. The site, body and
invocation counts stayed the same. This only covers calls reached by the
harness.

Additional examples did expose divergences. Three earlier writable argument
tests expected a child overload for a base-typed variable. They now test
the static choice and separately check the old value-based choice with
type checking disabled. `TestStaticOverload` and `TestStaticOperatorSelection`
cover nested routines, constructors, helper and record calls, class and
interface calls, virtual slots, bare inherited calls, lazy and writable
arguments, builtin extensions and operators. Runtime dispatch follows
overrides of the selected signature.

Review reproduced a recursive call on reading a function's own result,
an incorrect loop limit, precision loss for integer `/=` and unscoped
conditional declarations escaping their defining branches. Lowering now
shares result storage, binds the loop index before the limit, distinguishes
integer and checked floating division, and reports unsupported conditional
declarations. The IR records source positions on calls, conversions and
binary operations. Both interpreter runners retained their passing and
failing fixture sets.

A later review found gaps outside the fixture corpus. `Integer / Integer` now
has type Float in the analyzer, as upstream. It selects the Float overload,
and assigning it to an Integer is a compile error. Constructors called through
a class reference keep the checked slot when the descendant hides its ancestor.
`inherited` finds the declaring class in a unit's implementation section.
A failing argument reports its own message and position.

## 2026-12-25 — Backend fixture runner (PLAN 1.4)

Added `dwscript compile --target ir` for inspecting verified SSA. The
default remains bytecode. Both modes reject aliases of the input file.
The [backend report](../decisions/compiler-backends.md#running-backend-fixtures)
compiles each program in a private directory and records passing executions
separately from expected compiler errors. The test target runs scalar IR
with bounded resources. Missing features count as failures. Tool and
timeout errors invalidate the report.

Six CI suites protect 126 executions, including 110 SimpleScripts, and
13 matching BuildScripts diagnostics. `TestBackendOperations` verifies
seven executions twice and three frontend failures. Unit initialization
awaits lowering and two writes require host filesystem access. The smoke
tests and fixture scores remain separate.

Lowering verifies 166 programs. The first operation checks exposed
missing integer bounds and string method support. The evaluator and IR
executor now share Unicode slice bounds, while preserving the different
rules for a start below one in `Copy` and `String.Copy`. Integer
`Round` and `Trunc` preserve all 64 bits. Variant conditions test
nonempty strings independently of explicit Boolean casts.

Review of [#551](https://github.com/CWBudde/go-dws/pull/551) uncovered
a spelling-dependent bound. A string variable named `integer` produced
the 64-bit limits in IR. Even the evaluator did this for the spelling
`Integer`. The analyzer now resolves lexical values before scalar type
names. `TestBoundOperandBinding` checks both paths, including a parameter
that shadows the type. Integer bounds skip operand evaluation. String
bounds evaluate it once. `TestUnsupportedBoundOperand` checks that an
unsupported operand reports its location and produces no module.

Comparing Variant conversions also exposed a pre-existing AST evaluator
panic when the payload of an explicitly cast Variant is uninitialized.
Track the evaluator correction separately under PLAN 5.11.

## 2026-12-25 — Structured control flow (PLAN 1.5)

Added [`structure.Build`](../../internal/structure/) for JavaScript and
WebAssembly. It verifies and preserves the SSA module, converts phis to
typed copies on each incoming edge, recovers conditionals, loops and
protected bodies, and uses a dispatcher for irreducible functions.
The [control-flow notes](../decisions/compiler-backends.md#structured-control-flow)
describe the contract for emitters.

All 166 lowered programs produced deterministic structured output without
dispatch. Three [goldens](../../internal/structure/testdata/) cover nested
loops, early transfers and short-circuit evaluation. Synthetic graphs
exercise unwind, shared handlers, parallel swaps and irreducible cycles.
The path tests compare recorded effects and transfers for up to 16
probe calls per execution. An extended run checked 3,932,160 paths on
12,288 generated graphs. Flat lists of 20,000 exit guards, shared hits
and case arms stayed shallow after moving large arms below the branch.

## Interface lifetime

| PLAN | Completed on 2026-12-25 | Pull request |
| --- | --- | --- |
| 5.13 | Balance the lifetime of initialized interfaces | [#568](https://github.com/CWBudde/go-dws/pull/568) |
| 5.14 | Release references when a routine raises | [#569](https://github.com/CWBudde/go-dws/pull/569) |
| 5.15 | Keep a boxed interface alive through its final Variant owner | [#570](https://github.com/CWBudde/go-dws/pull/570) |
| 5.16 | Keep captured variables alive after a scope exits | [#571](https://github.com/CWBudde/go-dws/pull/571) |

## 2026-12-25 — Escaping closures (PLAN 5.16)

The evaluator now keeps the shared storage of a captured local, argument
or caught exception until the final callback releases it. This applies to
lambdas and local routine pointers, including calls that leave through
exceptions. A callback can overwrite a sibling's captured variable or
clear its own last owner. Other locals release when their scope ends.
The [lambda guide](../guide/lambdas.md#keeping-a-variable-after-a-call)
demonstrates the observable destruction order.

The capture walk and execution use the nearest visible declaration.
Bare references to a function's own name read its result, while calls
and explicit addresses can still refer to the routine. Deferred arguments
use their caller's bindings. Tests run scripts twice with each type-checking
mode and cover forwarded aliases, callbacks in containers, nested calls,
conditional shadowing, recursion and cycles reachable from the host.

Captures also outlive repeated invocations by one built-in or host call, even
if the callback clears the variable that supplied it. Abandoned recursive
lambdas are reclaimed while the program runs, so a loop that creates them
no longer occupies more memory on each pass.

## 2026-12-25 — Variant ownership (PLAN 5.15)

Clearing an interface used to destroy its object while a Variant still
held it. In a routine that kept the Variant until an exception, the CLI
printed `drop` before `held`. It now prints `held`, `drop`, `caught`, `end`
in that order. Boxing borrows a value. Owning storage retains the payload
and releases it on replacement, clear or scope exit.

The evaluator checks boxed interface conversions before changing a
destination. The tests use an unrelated class declaring a matching method
to verify that a failed cast preserves the earlier value. They also cover
shared map entries, implicit and static fields, calls through multiple
aliases, cycles and exceptional cleanup. Earlier operands keep snapshots
of inline values when an index, receiver or later argument changes the
source. Record defaults run once per declared variable.

The [Variant guide](../guide/variant.md#holding-an-interface-in-a-variant)
shows the last release. Embedding tests execute each script twice with
type checking enabled and twice with it disabled. The generic implicit
operator fixture still takes precedence over default boxing.

Casting an empty Variant with a type name or `as` no longer dereferences a
missing payload. Fixed array fields and class variables create their nested
arrays and maps up front, so `h.grid[1, 0] := v` writes the stored element.

## 2026-12-25 — Exceptional reference cleanup (PLAN 5.14)

A local assigned an interface lost its destructor when the routine
raised. Calls now release exactly the slots they own on every return
path, including contract failures. A successful result transfers to
the calling statement before the scope exits. A failed result releases
with the frame. Writable arguments keep their live caller storage.

An active exception owns its object through stack unwinding, handlers,
nested raises and cleanup. An automatic destructor can raise a replacement
without resuming a stale `Exit`, `Break` or `Continue`. Handler locals
can read `ExceptObject` during destruction. The original owner plus two
replacements fit a recursion limit of two. Another replacement reports
a finalization error and the engine cannot run that chain a second time.

A unit declaration failure prevents initialization and the main program.
If initialization fails, previously initialized units still finalize in
reverse order. The first finalizer error reaches the CLI and Go API, and
a secondary exception cannot skip a later finalizer. Unit variables hold
their references through finalization. Plain, pretty and test-envelope
diagnostics now surface failed cleanup. The test envelope preserves
partial output even for failures before the main program.

Regression tests exercise checked and unchecked runs twice, including
ordinary calls, helpers, methods, handlers, unit aliases and nested
destructor errors. The guide records [the lifetime rules](../guide/interfaces-guide.md#interface-variables-and-lifetime).

## 2026-12-25 — Interface ownership in the evaluator (PLAN 5.13)

The JavaScript lifetime comparison exposed a reference leak in the AST
interpreter. Initializing an interface with `new` held two references
where assigning to an existing variable held one. Returning a reference
from a call could also release it before the caller stored it in a field.

The evaluator now creates borrowed interface views. A store takes its
own reference and a writable argument refers to the captured slot.
The execution context tracks temporary results and earlier operands until
the statement consumes them. It protects `Self` during construction and
holds receivers while evaluating indices and arguments. Aliased dynamic
and associative arrays share one set of managed elements. Records and
static arrays copy inline storage. A bound method retains its receiver.

The review exposed a second retain and release when a method took a
writable reference to an array element or field. The method wrapper
now forwards the underlying setter's ownership policy. Direct writes
and built-ins such as `Swap` use that policy. `TestEngine_MethodVarStorage`
checks assignment, clearing, forwarding and swapping for ordinary
variables, array and map elements, object and record fields and class
variables. Each case checks when the final destructor runs.

Forwarding through an override also exposed a missing argument on bare
`inherited` calls. The receiver scope now supplies the invoked method
and its parameter frame. This preserves writable references, argument
order and changed default values across overrides. In unchecked calls,
an override and its virtual ancestor occupy one slot when ranking
overloads. `TestEngine_MethodVarInherited` exercises both checking modes,
including an exception handler that shadows the parameter name.
`TestEngine_MethodVarNonvirtual` rejects a nonvirtual parent.

The static signature supplies omitted arguments for virtual calls,
including calls through implicit `Self`. Unchecked calls retain the
declared class on variables, parameters and function results. A fresh
virtual method declared with `reintroduce` cannot borrow a hidden
default. `TestEngine_MethodVarInheritedDefaults`,
`TestEngine_MethodVarSelfDefaults` and
`TestEngine_MethodVarReintroducedDefaults` cover these cases.
`TestEngine_MethodVarVirtualSlot` checks that an overload with the same
argument count and a different type cannot mask an override.

Cleanup detaches slots before invoking user code. The last program or
static reference releases after unit finalization. A destructor can
populate a slot again, so the evaluator revisits it and reports recursive
finalization beyond the configured depth. The class-variable tests now
expect a final `D` after the last use of both a static object and a
static method pointer.

Owning fields exposed a self-reference in `TestMemoryHostLifecycle`.
Finalization traces objects with managed fields. References from outside
the graph keep reachable objects alive, including cycles rooted at a
host reference. Releasing that host reference after program exit runs
the remaining destructors. `TestMemoryHostRetainsCycle` also exercises
two-object links through fields and both kinds of dynamic arrays.

Automatic and explicit destruction now share the evaluator's method
scope. A local created by a destructor therefore releases on return.
The cleanup pass keeps detached arrays and records writable for later
destructors. A test with 25 linked cycles at recursion depth eight
distinguishes existing storage from cycles created during finalization.

The latest main branch also tests a generic caller that hides a unit's
interface name. The conversion now uses the implementing class's interface
declaration, including inherited interfaces. A second test exercises
implicit parameter conversion, an explicit cast and the last release
without a generic specialization.

Class variables of a helper follow the same rules as those of a class or
record. `TestEngine_StaticFieldLifetime` checks writes through the helped
type, helper methods and program exit. Class, record and helper constants
own their storage from the declaration on. Otherwise every indexed read of
a constant table would retain and release all of its elements.
`TestDeclaredConstantsOwnElements` guards this.

The public API regressions use both checking modes and run each program
twice. They cover separate assignments, calls and casts, argument order,
object and record properties, shared array storage, reentrant mutation
and explicit destruction. `JSONConnectorPass/stringify_class_getter`
checks that a getter still sees the object stored in its receiver.
See the [lifetime example](../guide/interfaces-guide.md#interface-variables-and-lifetime).

## 2026-12-25 — Exported unit variables in the evaluator (PLAN 5.12)

The evaluator used to place the exports of every imported unit in one program
environment. Two units declaring `Value` could overwrite one another. Each run
now creates a public environment for each unit. A unit's implementation can
access it, while callers see only its exported names. The last matching import
wins for a bare name. Local declarations take precedence.

The analyzer records the declaring unit for writable members and callbacks.
Indexed access treats a qualified variable as a value instead of probing the
unit for object properties. Evaluator reads, assignments and references use
the same live slot. A private dependency named JSON leaves the built-in
namespace available to the importer.

`TestEngine_UnitExportedStorage` and its companion tests exercise aliases,
shadowing, indexed access, callbacks, dependencies, initialization and
finalization. `storage/unit` prints 15, 99, 42 and 16 on two consecutive runs
through the public API, CLI, IR and generated JavaScript. The CLI and Go
fixture runners report the same failures as before.

Interface declarations that run later follow the same rule. Class, record and
helper accessor expressions, field initializers and default arguments read and
write their own unit's names when an importer reuses them. `Swap` accepts a
qualified variable. An element of a qualified constant array and a qualified
constant set can no longer be changed. Accessor expressions of an indexed
interface property still resolve names in the caller's scope.

## Phase 3 WebAssembly backend

| Item | Result | PR |
| --- | --- | --- |
| 3.1 | [WasmGC and Node.js host](../decisions/compiler-backends.md#backend-decisions) | [#477](https://github.com/CWBudde/go-dws/pull/477) |
| 3.2 | WasmGC emitter, host and CLI | [#563](https://github.com/CWBudde/go-dws/pull/563) |
| 3.3 | All 16 native folders at or above 90% | [#564](https://github.com/CWBudde/go-dws/pull/564) |

## 2026-12-25 — WebAssembly emitter and Node host (PLAN 3.2)

The [WebAssembly target](../decisions/compiler-backends.md#webassembly-output)
consumes the structured IR and emits a WasmGC binary. Its Node host shares
the JavaScript runtime's builtins, output and exception protocol. The CLI
packages both pieces as `.wasm.js`. The interpreter bridge is unchanged.

Node.js 22 and 24 ran the generated programs. Regression tests cover
shared writable arguments, global initialization on callback reentry,
non-reducible loops, integer boundaries, unwinding and an exception with
an empty message. An early virtual call adapter exhausted the host stack
before the script could catch its recursion limit. Native `call_ref`
dispatch now reaches 1,024 calls in that test. Oversized signatures and
local lists are diagnosed during compilation.
`Print` on this target spells floats like the interpreter, for example
`0.3` for `0.1+0.2` and `INF` for a float division by zero.

## 2026-12-25 — Native WebAssembly fixture coverage (PLAN 3.3)

The [16 native fixture folders](../decisions/compiler-backends.md#webassembly-fixture-scores)
match 943 of 976 scored programs on Node.js 22 and 24. The 930 passing
executions and 13 matching compiler errors have independent filename
checks. CI also enforces 90% within each folder. FunctionsTime is the
lowest at 27/30. Two BuildScripts drivers lack native expectations.

The shared JavaScript and WebAssembly runtime compares native JSON
containers by serialized text. Keys and values use DWScript escaping,
integer precision and 15 significant digits for non-integral numbers.
Previously, equal objects could compare unequal and ordering could
terminate Node. A JSON string or array's `Length` member retains
the JSON numeric kind (`VarType` 5). Plain string lengths still report 20.
Regression tests compare both targets with the interpreter and check
that a container remains usable after comparison.

All ten FunctionsVariant programs now pass. Checked namespace bindings
distinguish the native JSON parser from an external JS property and
user receivers, including implicit Self members. Native JSON preserves
signed integers, key order and null values. Only field and index reads
are supported on parsed values. Unsupported connector calls get a
lowering diagnostic. Nine additional programs verify and structure,
bringing the shared checked set to 998. JavaScript retains its 938/975
matches with the upstream JS profile.

## Phase 2 JavaScript backend

| Item | Result | PR |
| --- | --- | --- |
| 2.1 | Standalone JavaScript emitter and unit initialization | [#554](https://github.com/CWBudde/go-dws/pull/554) |
| 2.2 | Non-optimized upstream JS corpus and initial floors | [#556](https://github.com/CWBudde/go-dws/pull/556) |
| 2.3a | 938/975 upstream JS matches with 14 of 16 folders at or above 90% | [#561](https://github.com/CWBudde/go-dws/pull/561) |
| 2.3b | 945/975 production matches with all 16 folders at or above 90% and [separate upstream checks](../decisions/compiler-backends.md#production-javascript-for-plan-23b) | [#572](https://github.com/CWBudde/go-dws/pull/572) |
| 2.4 | UTF-16 output and non-ASCII differences | [#562](https://github.com/CWBudde/go-dws/pull/562) |

## 2026-12-25 — JavaScript emitter and unit initialization (PLAN 2.1)

The first Node regression lacked an emitter. Lowering rejected `uses`
and unit drivers. The shared pass now imports declarations, then runs
each initializer once in dependency order. `SemanticInfo.UnitStorage`
records the declaring unit of an imported name, including namespace
reexports. Tests cover private storage, declaration order and overloads.
The IR execution floors gained nine BuildScripts and one OverloadsPass
program. All 176 protected programs lower, verify and structure.

Review found that an omitted argument declared in a unit interface could
fail at run time or during lowering. `TestUnitInterfaceDefaults` exercises
implicit, qualified and overloaded calls in the evaluator, IR and Node.
The public signature supplies the defaults even when the implementation
repeats an expression or renames a parameter. Checked calls preserve the
constant captured in the interface. Unchecked calls match the header at
registration. Neither path rewrites the parsed parameter list.
`TestUnitDefaultImportOrder` reverses two direct imports and includes a
third, private routine. A main-program declaration has priority, followed
by the last direct public declaration for ordinary routines.

`dwscript compile --target js` emits a standalone script. The emitter
uses structured statements, signed 64-bit BigInt operations, UTF-16
strings and shared cells for writable arguments. Tests execute both
module formats, compare recursive output, and exercise dispatcher and
exception paths with hand-built graphs. Review regressions cover
identifier escaping, numeric prefixes, invalid exponents and name
collisions. Both IR and JS pass 11 operation controls. The other two
require host file access.

Finalization, unresolved implementation cycles, source-level exception
handling and aggregates remain outside this subset. The upstream JS
test profile and coverage targets belong to 2.2–2.4. The evaluator's
separate problem with same-named exported storage is tracked in 5.12.

## 2026-12-25 — JavaScript fixture scores (PLAN 2.2)

The backend report follows the upstream non-optimized JavaScript harness
across [16 folders](../decisions/compiler-backends.md#javascript-fixture-scores).
It preserves significant whitespace and distinguishes expected compiler
errors from successful executions. It checks all 975 cases, including 21
with no expected file. It excludes the three `array_element_var` variants.

Node.js 22 and 24 produced identical reports. Of the 140 matches, 127 ran
generated code and 13 matched compiler errors. Of the 835 failures, 783
stopped at lowering. CI checks the scored count and previously matching
filenames for each folder under `testdata/backend/js`. The interpreter and
IR checks retain their own frontend settings and scores.

## 2026-12-25 — JavaScript feature coverage (PLAN 2.3a)

The shared compiler now lowers records, dynamic and static arrays,
maps, sets, enums, classes, interfaces, properties, helpers, exceptions,
closures and lazy arguments. Programs use typed IR through structuring
and standalone Node.js emission. The graph verifier checks dispatch slots,
aggregate layouts, captures and call signatures. Lowering and structuring
protect 989 named fixtures, up from 176.

The IR accepts signed 64-bit integer literals. Lowering converts native
array bounds and enum ordinals at this boundary, including the wide flag
values from 10.18. `TestLower_Ordinals` exercises a range above 2³² in
an array with a negative lower bound, a range of enum values and the
built-in `DateTimeZone.UTC` ordinal.

Regression tests exercise calls during construction, destructor reentry,
temporary arguments on exceptional exits, record properties through const
parameters, transitive captures, inherited contracts and typed exception
handlers across units. The JS fixture profile enforces upstream restrictions
on passing fields and elements by reference, including its record exception.
The default frontend still accepts writable fields and elements.

Review regressions in `TestLower_InlineArguments` and
`TestLower_ArrayReceiverLifetime` protect by-value records and static
arrays before later arguments can modify their contents. An array method
now retains its dynamic receiver while evaluating arguments. If a later
argument clears the source, a copy can still read its elements. Unwinding
an argument releases the retained receiver before entering the handler.
The shared pass also keeps the resolved bounds from 1.4 and the interface
defaults from 2.1 when compiling nonliteral defaults.

`TestLower_OperandLifetime` applies the same rule to the other operands
that a later one can release. It covers array literals, concatenation,
array and map indices, `for in`, property accessors and helper receivers.
Operands without calls or property reads add no cleanup handler. A string
element assignment now updates the value left by its own operands.

`TestLower_ConditionalTemporaries` compiles temporaries inside a branch.
An `exit(Make().n)` or a similar `raise` in one arm previously failed
verification, as did calls in later membership labels, contract messages
and vector method arguments. Each path now releases its own temporaries.

The [JavaScript report](../decisions/compiler-backends.md#feature-coverage-for-plan-23)
rose from 140 to 938 matches out of 975. The floors distinguish 921
executions from 17 expected compiler diagnostics. The two remaining
thresholds led to 2.3b. The five interface lifetime expectations
omit observable destructor calls. Two Variant expectations conflict with
other fixtures printing the same values. No upstream expectations or
interpreter baselines changed.

## 2026-12-25 — Production and upstream JavaScript results (PLAN 2.3b)

The [production JavaScript report](../decisions/compiler-backends.md#production-javascript-for-plan-23b)
checks the same 975 source names against DWScript expectations with
no skips. It initially protected 929 executions and 13 matching diagnostics. Every
folder reaches 90%, including 31/33 in InterfacesPass and 10/10 in
FunctionsVariant. Both supported Node versions returned identical results.

The original upstream comparison still matches 938/975. Its five
lifetime overrides omit observable destructor calls. Two pairs of Variant
programs expect different text for the same values. The unmodified
comparison therefore remains at 28/33 and 8/10 in these folders. CI
preserves each previously passing name and caps mismatches per folder.

The production emitter uses DWScript interface boxing. Native and
upstream JS programs retain every destructor call. Tests compare emitted
JavaScript and the WebAssembly host with the evaluator for interface
identity, nulls and strict equality. A separate profile test uses renamed
inputs, conflicting expectations and whitespace changes to check that
the expected output cannot affect compilation.

The [Variant follow-up](../decisions/compiler-backends.md#variant-expressions-across-compiler-targets)
adds three named SimpleScripts matches to both production JavaScript
and WebAssembly. `variant_unassigned_equal` distinguishes a fresh slot
from an explicit empty value. `variants_strict` checks numeric kinds.
`variants_binary_bool_int` distinguishes logical negation of a stored
Variant from the complement of an integer result. The public CLI also
replays `variant_ops` to check rounding after multiplication.

With the same diagnostics, the totals reach 932 passing executions
for production JavaScript (945/975) and 933 for WebAssembly (946/976).
The LLVM report retains 965/976. The scalar IR runner accepts the new
binding operations. Shared tests cover conditional results, reassignment,
typed array storage, searches, map keys, formatting and conversion
errors. The array storage example checks the typed cells from
[PLAN 5.15](https://github.com/CWBudde/go-dws/pull/570).

The review added three corrections shared by all targets. A builtin
called or referenced before a later routine of the same name stays bound
to the builtin. JSON values used as associative array keys match by
their text. A `not lowered` message names the unit file that contains
the construct. The interpreter also closes the scope of a `repeat` body
before it reads the `until` condition, as upstream does.

## 2026-12-25 — JavaScript string measurements (PLAN 2.4)

Compared stdout for 957 paired executions from 975 JS drivers using
the two fixture profiles. Eighteen drivers had no JS execution. Of
31 stdout differences, [five involved non-ASCII text](../decisions/known-divergences.md#non-ascii-output-in-generated-javascript).
Three exercise UTF-16 length or indexing. Two reflect uppercasing and
French collation. CLI replays of the five agreed on Node.js 22.22.1 and
24.17.0. No runtime, fixture or score changed.

## 2026-12-24 — Expression grouping in formatted code (PLAN 7.8)

[PR #487](https://github.com/CWBudde/go-dws/pull/487) keeps the parsed spelling
of infix negation. All three printer styles previously turned `1 not in [0,2]`
into `not 1 in [0,2]`, changing True to False. The CLI now accepts checked
writes of the original expression with leading and inline comments intact.

`TestExpressionGrouping` exercises both parsed and constructed trees. Right-nested
subtraction and division previously yielded 3 and 4 instead of 5 and 16.
The printer now adds the required parentheses and keeps explicit groups.
Review added coverage for trailing conditional expressions, qualified comparisons
and ambiguous identifier operands in `TestIsComparisonGrouping`. The tests run
each expression and check the second print. Phase checks and the race suite
passed. Both fixture runners retained the same failing names.

## 2026-12-25 — String literals in formatted source (PLAN 7.9)

The printer wrapped decoded values in double quotes. For `'say "hi"'`
this produced invalid source, while `'a'#0'b'` put a raw zero byte into
preview output. Write mode refused both files. All three printer styles
now double embedded quotes and use decimal codes for NUL, CR and LF.
Empty quoted segments keep even a single encoded control a string.

`TestStringLiteralRoundTrip` compares the original and parsed values,
formatted text on the second pass and the output of the running script.
CLI checks write the files twice, run them and compare the output byte
for byte. A raw NUL in the input still leaves the file untouched.
`TestDeclarationStringLiterals` checks the same escaping in declaration
values. Anonymous records encode their quoted field names and values too.
An external variable's quoted name stays attached to the variable
declaration, with the semicolon following the name. Direct printer output
keeps that final semicolon for external variables and routines at EOF.

## 2026-12-25 — Compact token separators (PLAN 7.10)

Compact formatting turned `if i = 1 then PrintLn(i)` into
`ifi = 1thenPrintLn(i)`. The parser stopped at the `t` after the digit.
Two unary minus signs also became a single decrement token. The DWScript
printer now keeps the space needed to separate those tokens when it drops
other spaces and line breaks. `TestUnaryTokenSeparators` covers repeated
signs across all three styles, which shared the same operator bug.

`TestCompactTokenSeparators` reparses the output, prints it again and
runs it. Cases include Unicode names, numeric bounds, strings, character
codes, unary signs, compound operators and ranges. `TestFmtWrite` checks
that two compact writes of the reported file succeed and the program
prints `1`. The CLI still rejects changes to the token sequence.

## 2026-12-25 — Formatter round trips (PLAN 7.11)

`TestIdempotency` used to format the original twice, so it could pass even
when the formatted program no longer parsed. The second pass now reads
the first result. `TestProgramRoundTrip` and `TestFormatRoundTrip` compare
parsed expressions, exact output before and after formatting, and stable
text in detailed, compact and multiline styles. CLI tests cover comments,
conditional branches, previews, rejected writes and recursive traversal.

The new tests exposed lost inline loop variables, missing collection step
expressions, escaped keywords printed as ordinary keywords and missing
terminators on final declarations and empty loops. The printer now
preserves those details. The surrounding statement list supplies a
bodyless exported routine's terminator, avoiding doubled semicolons.
It also prints the original list of statements in a `repeat` loop without
adding a `begin` block. `TestRepeatTrailingSemicolon` checks that the
parser records the optional semicolon before `until`, including after
an explicit block. `TestFmtRecursiveRoundTrip` runs the same file with
and without the `TEST` define before and after the write.

## 2026-12-24 — Shared CLI integration binary (PLAN 10.1)

[PR #493](https://github.com/CWBudde/go-dws/pull/493) removes 71 builds across
22 test files. The focused array tests used to build twice in one process.
TestMain now creates one temporary executable and returns the suite status
after cleanup. The formatter subprocesses still run the instrumented test
binary and skip the CLI build on re-entry.

Two runs of `go test -count=1 ./cmd/dwscript` on the same NTFS/FUSE project
checkout took 19.224 and 15.411 seconds wall time (16.470 and 13.891 seconds
reported by Go). Both used the default VCS settings, four Go processors and
the same overlay of 54 changed Go files from the temporary worktree. A
transparent launcher counted one build per process under different temporary
directories. Both directories were removed. The project binary retained its
inode, size, modification time and SHA-256 digest. The timeout was unchanged.

Injected compiler and test failures printed diagnostics, returned status 1
and cleaned up. A malformed test-selection regex exited inside Go's test
runner and needed manual cleanup. The four array execution cases skipped
for missing expected output. Both findings are tracked separately.
The full race suite passed and fixture failure lists stayed unchanged.

## 2026-12-25 — Comparing Go and CLI behavior (PLAN 10.8)

`TestOperationEquivalence` runs the [shared cases](../../internal/testutil/equivalence/cases.go)
through both the Go API and CLI. They cover global and method calls,
direct and boxed storage, script and unit bindings, raw and escaped NUL,
partial output and filesystem writes before success and failure.
Each API program runs twice. Each CLI case has two compile-only probes
and two ordinary runs in separate processes. Seeding the file before
every operation exposes unintended writes during compilation and
missed writes on a second run.

The CLI uses `Syntax Error` for both frontend phases. Comparing checked
and unchecked compilation distinguishes them for these cases. Go reports
the stage explicitly. Runtime errors use different prefixes, so the tests
check each spelling with the same message and position. The
[guide](../guide/error-messages.md#comparing-go-api-and-cli-results)
records flag, capture and host differences.

All 13 cases passed on both paths. A temporary Go overlay deliberately
changed five expectations covering output, phase, success and file
contents. Both paths rejected all five. PLAN 1.4 tracks reuse by
the backend runner, separately from upstream compatibility scores.

## 2026-12-24 — Interpreter fixture identities (PLAN 10.2)

[PR #494](https://github.com/CWBudde/go-dws/pull/494) records passing source
filenames per category alongside the numeric floors. A new pass previously hid
a lost pass in the same suite. `TestFixturePassIdentityGate` moves one expected
output between two scripts. Both runs show one pass and one failure. The second
now exits 1 and names both the lost and the new pass.

The focused tests also cover skips, renames, gains and sorted updates. Two full
updates in a temporary copy reproduced the same 1,793 names across 61 categories
and left all numeric floors identical. The race suite passed and both runners
retained the same failing names.

## 2026-12-25 — Bounded Go fuzzing (PLAN 10.9)

The [mutation commands](../../CONTRIBUTING.md#bounded-fuzz-tests) each ran
for 30 seconds with two workers. All five targets passed without generating
a failure corpus. Ordinary tests replay the seeds, including on the race job.

| Target | Checked behavior |
| --- | --- |
| `FuzzLexerRanges` | Physical rune boundaries, monotonic byte ranges by include occurrence, peek and termination |
| `FuzzFormatRoundTrip` | Three styles, preserved trivia, reparsed expressions and stable second pass |
| `FuzzCollectionBounds` | Full-width indices, returned elements, mutation and error channels |
| `FuzzJSONNumbers` | Integer precision, float bits, overflow, malformed and quoted numbers |
| `FuzzGenericNesting` | Cached recursion, finite chains and positioned depth, count and name errors |

No generated scripts run. `TestBoundedProbe` checks binary payload delivery
to a time-limited test process. Lexer inputs and recursive generic cases
use that process, so the fuzzer cannot see coverage inside those probes.
Temporary overlays confirmed that both signs of overflowing JSON numbers
failed against the pre-5.9 parser and that increasing the depth allowance
by one failed the finite-chain control. The clean baseline also reproduced
the intermittent CLI `FunctionsGlobalVars/inc_expire` failure once. The same
binary passed on rerun. See 10.13 for the timing investigation.

## 2026-12-24 — Fixture coverage and registration (PLAN 10.3)

[PR #495](https://github.com/CWBudde/go-dws/pull/495) records every eligible
source in `interpreter-sources.json`. The 61 suites include 221 failures and
27 skips that the pass list alone could not protect. New suites need explicit
registration. Additional sources in an existing suite still run immediately.

Deleting Algorithms previously removed 53 passing scripts without failing
`just fixture-check`. Both the normal gate and a focused Algorithms run now
fail. A focused SimpleScripts run still passes. The `TestFixtureCoverage`
tests also cover empty suites, zero floors, missing keys and individual files.

In an isolated checkout, registering and then retiring a new suite required
an explicit update at each step. All three JSON files returned to their
original bytes. The race suite passed and fixture failure lists stayed unchanged.

## 2026-12-25 — Isolated FFI file operations (PLAN 10.15)

A test overlay refused writes to `/tmp/ffi_test_file.txt` before touching the
file. This failed `TestFFIRealGoFunctions/FileOperations` at the write on
the old code. The checked script now calls `TestFilePath()` for a path in
its own `t.TempDir()`. Passing the path as a value keeps quotes and Unicode
in host paths out of the source. The same guard now passes.

Ran two copies of `go test -count=1 -run '^TestFFIRealGoFunctions$/^FileOperations$' ./pkg/dwscript`
concurrently under a temporary root containing spaces, an apostrophe and
`ü`. A temporary trace in the write callback showed distinct paths. Both
runs checked existence, contents, removal and output and left the root empty.

## 2026-12-24 — Skipped interpreter tests (PLAN 10.5)

[PR #496](https://github.com/CWBudde/go-dws/pull/496) replaces ten unconditional
skips with real script coverage and removes both interface harness skips.

| Former skips | Active tests |
| --- | --- |
| Field registration and inheritance | `TestClassMetadataPopulation`, `TestClassMetadataInheritance` |
| Construction, initialization, field reads, writes and undefined fields | `TestObjectInstanceInitializeFields`, `TestFieldNotFound` |
| Indexed, multi-index and default writes | `TestIndexedPropertyWrite`, `TestMultiIndexPropertyWrite`, `TestDefaultPropertyWrite` |
| Invalid indexed assignments | `TestIndexedPropertyAssignmentErrors`, `TestIndexedPropertyAssignmentTypeErrors`, `TestIndexedPropertyReadOnlyError`, `TestIndexedPropertyWriteFieldBackedError` |
| Empty corpus and parse failures | `TestInterfaceReferenceTests` |

All 33 interface scripts passed. In an isolated test directory, a parse
error, missing required output, unexpected declaration output and an empty
directory each changed from exit 0 to exit 1. The [interface guide](../guide/interfaces-guide.md#compatibility)
lists the five scripts that require silence. The race suite passed and
neither fixture runner changed its failure list.

## 2026-12-24 — Fixture score display (PLAN 10.4)

[PR #497](https://github.com/CWBudde/go-dws/pull/497) fixes two rounded
100% results. The in-scope report now shows 99.9% for 1,793/1,795 and
SimpleScripts shows 99.5% for 441/443. AutoFormat and External show N/A.
Only complete scores display 100%.

`TestFormatPassRate` covers the rounding boundary, including one loss in
10,000. `TestPrintReport_ScoredPassRates` and `TestWriteFixtureStatus_ScoredPassRates`
exercise both renderers. The full CLI and generated page agree across 61
categories and on 89.0% overall (1,793/2,014). The integer checks and all
three JSON baselines are unchanged. The race suite passed.

## 2026-12-25 — Integer constant width (PLAN 10.14)

Before the change both test packages failed to compile on Linux 386.
Once the expectations compiled, `9007199254740993 + 0` folded to 1,
`Log2(High(Integer))` failed constant evaluation and a shift count of
4294967296 behaved like zero. Folded integers now use signed 64-bit values
through arithmetic, builtins, default arguments and bound comparisons.
Native metadata fields check representability before storing an array
bound, subrange bound or ordinary enum ordinal. Shift counts and integer
array constructor endpoints stay full-width during execution.

`TestConstantArithmetic_PrecisionAndNumericContracts`,
`TestConstantArithmetic_NamedWidth`, `TestIntegerDefaultWidth_ForwardSnapshot`,
`TestOrdinalWidth_NativeStorage`, `TestIntegerConstantShiftWidth`,
`TestHighLowDirectValues` and `TestIntegerWidth_ArrayRanges` passed on
386 and amd64. The last case checks both directions across 2147483647.
Both full packages passed with `CGO_ENABLED=0 GOARCH=amd64`.

With `CGO_ENABLED=0 GOARCH=386` the semantic suite passed. The interpreter
suite built and reported the following pre-existing failures. A temporary
copy of main with only the tests made buildable reproduced all of them.
The new code recovered `Algorithms/lucas_lehmer` and
`FailureScripts/array_range1` on 386, leaving 1,787 passes, 227 failures
and 27 skips across all categories. The amd64 fixture identities stayed
unchanged.

| Follow-up | 386 observation |
| --- | --- |
| 10.16 | `TestBuiltinSubStr_BasicUsage` and `TestBuiltinSubStr_InExpressions` panic. `Algorithms/factorize` and `FunctionsString/substrings` hit the same slice overflow. |
| 10.17 | `TestForStepOverflow` and `SimpleScripts/for_step_overflow` report a negative step. `SimpleScripts/in_integer_operator2` prints `bug a`. |
| 10.18 | `SimpleScripts/enum_flags1` prints 0 instead of 4294967296. |
| 10.19 | `Algorithms/aes_encryption` reports an invalid expanded key. `TestBuiltinExp_BasicUsage` differs by one ULP for 1.5. |

## 2026-12-25 — Substring bounds on both architectures (PLAN 10.16)

The omitted count in `SubStr(s, 2)` triggered a slice panic on 386.
An explicit `High(Integer)` count caused the same panic on amd64.
The shared rune slicing helper now validates the full-width start and
caps the count at the remaining length before addition. Global string
`Copy` uses that helper too. `SubString` checks its exclusive end before
subtracting the clamped start.

`Trim(s, High(Integer), High(Integer))` and
`Delete(s, 2, High(Integer))` panicked on amd64 for the same reason and
wrapped to wrong results on 386. Both now compare full-width counts with
the remaining length. The counted `TrimLeft` and `TrimRight`,
`StrDeleteLeft` and `StrDeleteRight` no longer narrow their count on 386.

All `TestSubstringBounds` and `TestStringDeleteBounds` cases passed on
Linux 386 and amd64, as did
`TestBuiltinSubStr_BasicUsage` and `TestBuiltinSubStr_InExpressions`.
A temporary overlay compared 11,560 results per architecture with a
character-by-character reference over four strings and 17 boundary values.
`Algorithms/factorize` and `FunctionsString/substrings` passed through
both runners. The 386 Go fixture suite reached 1,789 passes, 225 failures
and 27 skips. The four remaining lost passes and two standalone failures
are tracked in 10.17–10.19. The amd64 fixture scores stayed unchanged.

## 2026-12-25 — Full-width loops and membership (PLAN 10.17)

On 386 the step in `TestForStepOverflow` became −858993460. A step of
−4294967295 ran as +1. The interval `[1..3]` admitted 4294967297 in a stored
Integer set. On amd64 an enum loop starting at 3 with step `High(Integer)`
wrapped and visited an extra negative ordinal.

Both directions now check the remaining distance before advancing. Loop
steps, ordinal reconstruction, mixed case ranges, bracketed membership
and stored Integer sets keep 64-bit values. The evaluator still checks
an array's length after the body. Negative Integer members participate
in equality, insertion and deletion. Set comparison and algebra merge
intervals without allocating an entry for each possible value. See the
[output limit](../guide/control-flow.md#membership-in-integer-ranges)
for printing and JSON serialization of range-backed sets.

`TestLoopIntegerWidth`, `TestLoopStepWidth`, `TestOrdinalLoopControls`,
`TestMembershipIntegerWidth`, `TestEnumRangeIntegerWidth`,
`TestSetIntegerWidth`, `TestSetIntegerRanges`, `TestSetOutputWidth` and
`TestForStepOverflow` passed on both hosts. Temporary overlays checked
6,525 scripts against exact arithmetic and 26,000 set results against
bit masks per architecture. Both CLIs matched `for_step_overflow` and
`in_integer_operator2`. The 386 Go fixture suite reached 1,792 passes,
222 failures and 27 skips, also recovering `Algorithms/aes_encryption`.
The remaining failures relative to amd64 were `enum_flags1` and the
standalone `TestBuiltinExp_BasicUsage` (10.18 and 10.19). No amd64
fixture changed status.

## 2026-12-25 — 64-bit flag ordinals (PLAN 10.18)

On Linux 386, bit 31 was negative, bits 32–62 printed as zero and a
set containing the last two flags could lose both when one was removed.
The analyzer and the unchecked evaluator each used a native integer
to store the ordinal. Both now preserve the signed 64-bit value.
Checked execution reuses the analyzer's enum metadata. Ordinary enum
declarations retain their native range. The public
`ast.EnumElementBinding.Ordinal` field changed from `int` to `int64`.

Array and JSON indexing check bounds before narrowing. A flag-indexed
static dimension and auto-growth in a single JSON assignment each have
a limit of 1,048,576 slots. Flag set ranges stay lazy. Ordinary enum set
ranges expand up to 1,048,576 distinct range members before falling back
to lazy storage. Enum aliases resolve to their declared element type.

The combined review of 10.18 and 5.15 exposed two more paths to an
array element. On 386 a Variant containing `'4294967296'` or
`4294967296.0` could write to slot zero. Built-ins taking a variable
could also reject a valid Variant index. The evaluator now checks all
conversions before narrowing and shares the live array reference with
declared `var` parameters. `TestVariantIndexConversions`,
`TestVariantIndexBounds`, `TestVariantIndexNonFinite` and
`TestArrayElementPhysicalIndex` cover both host widths, evaluation order,
failed writes and overflowing offsets.

A failed index outside any `try` is now reported as itself. Before, the
error of the abandoned call replaced it, for example `Inc() failed to
evaluate lvalue: index must be Integer, got INTEGER`
(`TestVariantIndexUncaught`). Enum set ranges in mask storage ignore
negative cast endpoints, as single elements do
(`TestEnumSetRangeNegativeEndpoint`).

`TestFlagOrdinalWidth`, `TestFlagEnumOrdinalWidth`,
`TestFlagEnumLocalDeclaration`, `TestFlagEnumOrdinalOverflow`,
`TestFlagEnumArrayBounds`, `TestFlagsEnumRuntimeOrdinals`,
`TestEnumAliasSetLiteral` and `TestEnumSetRangeBeyondLazyOutputLimit`
passed on Linux amd64 and 386. The CLI matched all 15,876 results for
bitwise operations and membership over all 63 × 63 flag pairs on each
architecture. `SimpleScripts/enum_flags1` prints 4294967296 and
`FailureScripts/enum_flags_overflow` retains its diagnostic at 8:19.
The 386 fixture run matched amd64 in every category and failing name
(1,793 passed, 221 failed, 27 skipped). Only the separate
`TestBuiltinExp_BasicUsage` difference remains for 10.19.

## 2026-12-25 — 386 and amd64 parity (PLAN 10.19)

The 386 build before [#544](https://github.com/CWBudde/go-dws/pull/544)
rejected every input in the `[0x00000000..0xFFFFFFFF]` range test
used by `Algorithms/aes_encryption`. Its upper bound had narrowed to −1.
`TestUnsignedWordMembership` covers both endpoints, two interior values
and both outside neighbors. Both CLIs from 10.17 and 10.18 matched the
fixture after the usual BOM and final newline handling.

Go's `math.Exp(1.5)` gave 4.4816890703380645 on Linux 386 and
4.4816890703380654 on Linux amd64. A 90-digit decimal calculation puts
the exact result between those adjacent binary64 values, about 0.343
of the spacing above the lower one. `TestBuiltinExp_BasicUsage` verifies
that bound and requires both script calls to match the host exactly.
A temporary overlay moving the result up by one binary64 step failed
both cases on both hosts. No runtime changes were needed.

`CGO_ENABLED=0 go test -count=1 ./internal/semantic ./internal/interp`
passed with both `GOARCH=386` and `GOARCH=amd64`, without exclusions.
Both Go fixture runs had identical failure names and totals across all
61 categories (1,793 passed, 221 failed, 27 skipped).

## 2026-12-24 — CLI array output checks (PLAN 10.11)

[PR #498](https://github.com/CWBudde/go-dws/pull/498) supplies the four
missing output files for Copy, Search, Reverse and Sort. Two independent
readings of the scripts produced the same expected bytes. The CLI matched
them exactly, including the final newline, with no stderr output.

`TestArrayFunctions` previously passed with all four cases skipped. It now
checks successful execution with the existing `--type-check=false` flag.
In a temporary checkout, a missing expected output, an extra blank line,
two swapped values and a missing script each failed the corresponding test.
`TestArrayFunctionsParsing` also failed on the missing script. All eight
unaltered cases passed without skips. The race suite and fixture checks passed.

## 2026-12-25 — Fixture expiration under host delay (PLAN 10.13)

`TestRun_ExpirationIgnoresHostDelay` and
`TestFixtureClock_ExpirationIgnoresHostDelay` pause the first script write
for 5 ms, after the 1 ms lifetimes begin and before `Sleep(10)`. On
the native clock, `beta` and `gamma` had expired by their increments.
The CLI printed `11 1 1 41 2 1 4 41` in place of
`11 21 31 41 2 21 4 41` (one value per line). The Go harness already
passed but replaced a process-wide store and registered a second Sleep.

Both runners now select the same fixture platform for
`FunctionsGlobalVars/inc_expire`. It connects 8.10's built-in `Sleep` to
the clock used for global expiration. The CLI report opts in with
`--test-envelope --test-clock`. `TestFixtureArgs_ExpirationClock` verifies
selection and `TestCLI_FixtureClock` checks the flag combinations, native
time and exact script time. `TestScriptClock_PerRunExpiration` checks the
1 ms boundary. `TestFixtureClock_Isolation` and
`TestEvaluator_PlatformGlobalVars` cover per-run stores including queues
and var-parameter reads. Ordinary hosts still share the default store.

Both delayed tests passed 20 consecutive runs. All 20 CLI category reports
scored 16/16 with the original scripts, expectations and thresholds.

## 2026-12-24 — CLI build after test selection (PLAN 10.12)

[PR #499](https://github.com/CWBudde/go-dws/pull/499) defers the shared build
until the first test launches the CLI. All 78 launch sites retain their
arguments and data paths. The formatter subprocess still runs the instrumented
test binary. Go handles selection and reports invalid expressions.

`TestInvalidRunPatternLeavesNoCLIDirectory` reproduced a leaked directory
for `-test.run=[`. The process now prints the diagnostic and exits 1 with
an empty temporary directory. A logging launcher counted zero builds for
invalid, empty and formatter-only selections. Two shuffled passes through
the entire CLI package built once. An injected compiler error produced one
diagnostic, exit 1 and no leftover files. The shuffled race run passed twice.

One in-scope CLI run lost `FunctionsGlobalVars/inc_expire`. The full CLI
report and the Go harness agreed with their baselines. All ten focused CLI
reruns passed 16/16, the Go clock tests passed ten times, and the complete
recheck matched the previous failure lists. See 10.13 for the timing follow-up.

## 2026-12-25 — Review verification (PLAN 10.10)

I tested the review changes together in a clean, detached checkout on Linux
amd64 with Go 1.26.8 and Node 24.17.0. The base was
[main at #515](https://github.com/CWBudde/go-dws/commit/300ea4d7371d084f03fc8edc7f4d49863c713f7b).
The table below identifies the revisions of #516–547 included in the test.
I applied the changes in PR order, including each dependency once.
The resulting Git tree was `0128be1bd2c377b83edc034aae19d1066451b9ac`.
This records an integration test while the PRs were open. The checkout
was clean before and after the checks.

### Test results

Both fixture runners agreed. **No newly failing names** appeared in either
runner. All 61 category counts and failure lists matched the base.

| Scope | Sources | Scored | Passed | Failed | Skipped | Pass rate |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Language target, 41 suites | 1,821 | 1,795 | 1,793 | 2 | 26 | 99.9% |
| All 61 suites | 2,041 | 2,014 | 1,793 | 221 | 27 | 89.0% |

**Documented divergences.** The two in-scope failures remain
`SimpleScripts/for_in_str` and `SimpleScripts/for_in_str2`. They expect UTF-16
surrogate iteration. The evaluator iterates UTF-8 strings by code point.
The [Memory checks](../decisions/known-divergences.md#fixtures-that-cannot-pass-as-written)
compare portable output only. They do not measure live Delphi objects.
The other 219 failures belong to [excluded suites](../decisions/v1-compatibility-target.md).

**Unscored sources.** The [expectation policy](../../internal/fixtureconfig/policy.go)
skips the following files with no applicable expectation. Missing output
in ordinary execution suites counts as expected silence.

| Suite | Skipped sources |
| --- | --- |
| AutoFormat | `class`, `function_params`, `functions`, `try`, `unit` (both `.pas` and `.fmt.pas`) |
| BuildScripts | `ImplUsesA.dws`, `InitFactoryMain.dws` |
| DelegateLib (excluded) | `factory.pas` |
| External | `simple.pas` |
| FailureScripts | `duplicate_field`, `duplicate_property`, `exit_result1`, `exit_result3`, `exit_result4`, `for_non_int_bounds1`, `for_non_int_bounds2`, `if1`, `if2`, `invalid_float`, `invalid_hex`, `invalid_integer`, `no_switch` (all `.pas`) |

**Go skips.** The race job logged 36 skipped tests and subtests, unchanged
from the isolated 10.15 run. These are separate from fixture scores.
The CLI accounts for 18, including four cases each under
`TestForStepIntegration`, `TestOrdinalFunctions` and `TestStringFunctions`.
The other skips comprise six in `internal/interp` (including the worker
entry point), seven in its evaluator, three in the parser and two in
the semantic analyzer (including the opt-in regeneration test).

### Commands and public examples

```sh
go vet ./...
go test -count=1 ./...
go test -count=1 -v ./internal/interp -run '^TestDWScriptFixtures$'
go run ./cmd/fixture-report --in-scope --list-fails
go run ./cmd/fixture-report --build=false --list-fails
FIXTURE_LIST_FAILS=1 go test -count=1 -v ./internal/interp -run TestDWScriptFixtures
just fixture-check
just test-unit
just wasm-test-unit
just wasm-smoke
```

All commands passed, including the CI race recipe and five Node suites.
The tracked npm runtime and Go glue retained their original checksums.
The strict TypeScript API check also passed.

The README and WASM build guide each declared `result` twice in one scope.
The corrected snippets printed `The answer is 42` and `Hello from WASM!`
with Node 22 and 24, a local response serving the fresh module and matching
Go glue. The FFI troubleshooting example referenced a nonexistent
`Result.Error`. The updated Go example ran through success, a compilation
failure with no result, and a runtime error with partial output.
The guide now distinguishes default native file access from a host-supplied
restricted filesystem.

### Review regressions by item

| Item | Regression | PR and tested head for open changes |
| --- | --- | --- |
| 5.1 | `TestRoutineDeclarationScope` | [#480](https://github.com/CWBudde/go-dws/pull/480) |
| 5.2 | `TestArrayObjectIdentity` | [#480](https://github.com/CWBudde/go-dws/pull/480) |
| 5.3 | `TestLanguageEquality` | [#516](https://github.com/CWBudde/go-dws/pull/516) [`c561cf54`](https://github.com/CWBudde/go-dws/commit/c561cf54ae4e4d94212d4fae265ba3f34faba702) |
| 5.4 | `TestCountedLoopPendingException` | [#480](https://github.com/CWBudde/go-dws/pull/480) |
| 5.5 | `TestExceptionClausePropagation` | [#480](https://github.com/CWBudde/go-dws/pull/480) |
| 5.6 | `TestStatementOutcomes` | [#517](https://github.com/CWBudde/go-dws/pull/517) [`3a4c9335`](https://github.com/CWBudde/go-dws/commit/3a4c9335fc4b95eae132ef86f5b02403ba236c83) |
| 5.7 | `TestEngine_SliceBounds` | [#480](https://github.com/CWBudde/go-dws/pull/480) |
| 5.8 | `TestPosCharacterPositions` | [#519](https://github.com/CWBudde/go-dws/pull/519) [`7a941e7e`](https://github.com/CWBudde/go-dws/commit/7a941e7e7cbd346cf027eaff11a28be5ab415109) |
| 5.9 | `TestJSONNumberRange` | [#520](https://github.com/CWBudde/go-dws/pull/520) [`39907e66`](https://github.com/CWBudde/go-dws/commit/39907e66eed2ce79d9613acdf6632500d4e48171) |
| 5.10 | `TestClassVariableWrites` | [#518](https://github.com/CWBudde/go-dws/pull/518) [`aff4ed29`](https://github.com/CWBudde/go-dws/commit/aff4ed292332c6b3a295e4926d87a847d91880ae) |
| 6.1 | `TestWritableArgumentCompatibility` | [#482](https://github.com/CWBudde/go-dws/pull/482) |
| 6.2 | `TestEngine_UnitSignatureMismatch`, `TestEngine_UnitSignatureOverloads` | [#482](https://github.com/CWBudde/go-dws/pull/482) |
| 6.3 | `TestUnitImplementationOnce` | [#521](https://github.com/CWBudde/go-dws/pull/521) [`e104f659`](https://github.com/CWBudde/go-dws/commit/e104f659f3bdfd15819c1521e462b286f52daee6) |
| 6.4 | `TestGenericSubstitution`, `TestMonomorphize_BoundTypeParameters` | [#482](https://github.com/CWBudde/go-dws/pull/482) |
| 6.5 | `TestCompile_ExpandingGeneric`, `TestMonomorphize_Budgets` | [#482](https://github.com/CWBudde/go-dws/pull/482) |
| 6.6 | `TestGenericTemplateScope` | [#522](https://github.com/CWBudde/go-dws/pull/522) [`da79a171`](https://github.com/CWBudde/go-dws/commit/da79a171d9f57a1191607b8be124a3774e121767) |
| 6.7 | `TestUnitGenericTemplates`, `TestUnitGenericVisibility`, `TestUnitGenericIdentity` | [#523](https://github.com/CWBudde/go-dws/pull/523) [`475c5adf`](https://github.com/CWBudde/go-dws/commit/475c5adfb8860a5ef0fdd773e86ed3084959079d) |
| 7.1 | `TestFmtWrite`, `TestFmtWriteReplacesFile` | [#483](https://github.com/CWBudde/go-dws/pull/483) |
| 7.2 | `TestFmtRecursive`, `TestFmtStdin` | [#483](https://github.com/CWBudde/go-dws/pull/483) |
| 7.3 | `TestRun_IndependentIncludeDiagnostics` | [#484](https://github.com/CWBudde/go-dws/pull/484) |
| 7.4 | `TestRun_ConditionalConstants` | [#484](https://github.com/CWBudde/go-dws/pull/484) |
| 7.5 | `TestRun_EmbeddedNUL` | [#484](https://github.com/CWBudde/go-dws/pull/484) |
| 7.6 | `TestParse_PhysicalTokenEnds` | [#485](https://github.com/CWBudde/go-dws/pull/485) |
| 7.7 | `TestFmtPreservesDirectives` | [#486](https://github.com/CWBudde/go-dws/pull/486) |
| 7.8 | `TestExpressionGrouping`, `TestIsComparisonGrouping` | [#487](https://github.com/CWBudde/go-dws/pull/487) |
| 7.9 | `TestStringLiteralRoundTrip`, `TestDeclarationStringLiterals` | [#524](https://github.com/CWBudde/go-dws/pull/524) [`cde3542e`](https://github.com/CWBudde/go-dws/commit/cde3542e50eaf1d05316b2596fe704913196bc27) |
| 7.10 | `TestCompactTokenSeparators`, `TestUnaryTokenSeparators` | [#525](https://github.com/CWBudde/go-dws/pull/525) [`d44da170`](https://github.com/CWBudde/go-dws/commit/d44da170aa8cf59bb6cce48c1a157db716a5eb67) |
| 7.11 | `TestProgramRoundTrip`, `TestFormatRoundTrip`, `TestFmtRecursiveRoundTrip` | [#526](https://github.com/CWBudde/go-dws/pull/526) [`a55c3b4a`](https://github.com/CWBudde/go-dws/commit/a55c3b4ac109e1c8bf865f9da4d5acb8e07869bb) |
| 7.12 | `TestCompileFatalDiagnostics` | [#527](https://github.com/CWBudde/go-dws/pull/527) [`9e39df57`](https://github.com/CWBudde/go-dws/commit/9e39df57001f4c44d95c72fdf252c047d960f294) |
| 7.13 | `TestCompileScript_UnitSemantics` | [#528](https://github.com/CWBudde/go-dws/pull/528) [`b8318b41`](https://github.com/CWBudde/go-dws/commit/b8318b419b8726cbab8c9b08ea7716de0a68b920) |
| 7.14 | `TestCompilationModes` | [#530](https://github.com/CWBudde/go-dws/pull/530) [`05f6e180`](https://github.com/CWBudde/go-dws/commit/05f6e18044fb15d0d142368cadaf6f5164d3112f) |
| 7.15 | `TestParse_CompoundTypeSpans`, `TestCompile_QualifiedTypeDiagnosticPosition`, `TestTypeAnnotation_UnicodeEnd` | [#531](https://github.com/CWBudde/go-dws/pull/531) [`e898ab50`](https://github.com/CWBudde/go-dws/commit/e898ab502253ca283877d20f781c69f269e52ba8) |
| 7.16 | `TestBytecodeUnsafeRoutineCalls` | [#529](https://github.com/CWBudde/go-dws/pull/529) [`6f144888`](https://github.com/CWBudde/go-dws/commit/6f1448881bc60bebd57191a1ad63eeaedda34d38) |
| 8.1 | `TestEngineEval_OutputIsolation` | [#488](https://github.com/CWBudde/go-dws/pull/488) |
| 8.2 | `TestFFICallback_ExecutionIsolation` | [#489](https://github.com/CWBudde/go-dws/pull/489) |
| 8.3 | `TestEngine_ConcurrentDistinctPrograms`, `TestEngine_RunFreshUnitAfterSuccessAndFailure` | [#500](https://github.com/CWBudde/go-dws/pull/500) |
| 8.4 | `TestTypedHostCalls`, `TestTypedHostUnitBindings` | [#503](https://github.com/CWBudde/go-dws/pull/503) |
| 8.5 | `TestExactGoTypes`, `TestExactGoDynamicMap` | [#504](https://github.com/CWBudde/go-dws/pull/504) |
| 8.6 | `TestNarrowIntegerLimits` | [#505](https://github.com/CWBudde/go-dws/pull/505) |
| 8.7 | `TestConcreteHostErrors` | [#506](https://github.com/CWBudde/go-dws/pull/506) |
| 8.8 | `TestEngine_OutputPerRun` | [#511](https://github.com/CWBudde/go-dws/pull/511) |
| 8.9 | `TestEngine_OutputWriteFailure` | [#513](https://github.com/CWBudde/go-dws/pull/513) |
| 8.10 | `TestWithPlatform_ClockAndSleep` | [#514](https://github.com/CWBudde/go-dws/pull/514) |
| 8.11 | `TestWithTrace_PreservesOutput` | [#515](https://github.com/CWBudde/go-dws/pull/515) |
| 8.12 | `TestDemo_DefaultChecking` | [#515](https://github.com/CWBudde/go-dws/pull/515) |
| 8.13 | `TestCheckedEHostHandler` | [#507](https://github.com/CWBudde/go-dws/pull/507) |
| 8.14 | `TestFFIBasicIntegration`, `TestFFIMethodsWithCallbacks` | [#509](https://github.com/CWBudde/go-dws/pull/509) |
| 8.15 | `TestTypedHostParameterlessCalls` | [#510](https://github.com/CWBudde/go-dws/pull/510) |
| 9.1 | `smoke-programs.mjs` | [#490](https://github.com/CWBudde/go-dws/pull/490) |
| 9.2 | `TestEngine_DefaultWASMFileSystem`, `smoke-fs.mjs` | [#532](https://github.com/CWBudde/go-dws/pull/532) [`a9edf45f`](https://github.com/CWBudde/go-dws/commit/a9edf45fa953c43c8edfa8441a978008285f8f93) |
| 9.3 | `TestReleaseProgram`, `smoke-programs.mjs` | [#533](https://github.com/CWBudde/go-dws/pull/533) [`4e814fa5`](https://github.com/CWBudde/go-dws/commit/4e814fa53eff45d1a4325be248a6aabce61a7a8f) |
| 9.4 | `checkRuntimeRetry`, `checkRunFailures` | [#535](https://github.com/CWBudde/go-dws/pull/535) [`4d2e8a18`](https://github.com/CWBudde/go-dws/commit/4d2e8a18cab825d9b45fe1b9f7ffc2c590fd2960) |
| 9.5 | `TestWASMErrorContract`, `smoke-errors.mjs`, `api-types.test.ts` | [#536](https://github.com/CWBudde/go-dws/pull/536) [`72beb90d`](https://github.com/CWBudde/go-dws/commit/72beb90dbce288e6cc60896d5670ce9044e3ab85) |
| 9.6 | `TestWASMInputCallback`, `TestHostInputExpression`, `smoke-input.mjs`, `api-types.test.ts` | [#537](https://github.com/CWBudde/go-dws/pull/537) [`3b687183`](https://github.com/CWBudde/go-dws/commit/3b68718388254e854d6d339e336bd61255604151) |
| 9.7 | `smoke-npm.mjs` | [#534](https://github.com/CWBudde/go-dws/pull/534) [`36ab496a`](https://github.com/CWBudde/go-dws/commit/36ab496ac92eb1c69edbc9167167823cc5e5bfc4) |
| 10.1 | `TestArrayFunctions`, `TestArrayFunctionsParsing` (a logging launcher counted one CLI build per process) | [#493](https://github.com/CWBudde/go-dws/pull/493) |
| 10.2 | `TestFixturePassIdentityGate` | [#494](https://github.com/CWBudde/go-dws/pull/494) |
| 10.3 | `TestFixtureCoverageRemovedCategory`, `TestFixtureCoverageMissingSources`, `TestFixtureCoverageNewCategory` | [#495](https://github.com/CWBudde/go-dws/pull/495) |
| 10.4 | `TestFormatPassRate`, `TestPrintReport_ScoredPassRates`, `TestWriteFixtureStatus_ScoredPassRates` | [#497](https://github.com/CWBudde/go-dws/pull/497) |
| 10.5 | `TestClassMetadataPopulation`, `TestObjectInstanceInitializeFields`, `TestIndexedPropertyWrite`, `TestIndexedPropertyAssignmentErrors`, `TestInterfaceReferenceTests` | [#496](https://github.com/CWBudde/go-dws/pull/496) |
| 10.6 | `TestEngineEval_OutputIsolation`, `TestFFICallback_ExecutionIsolation`, `TestEngine_ConcurrentDistinctPrograms`, `TestEngine_SharedMethodAndWriter`, `TestEngine_RunFreshUnitAfterSuccessAndFailure`, `TestEngine_SetOutputBetweenRuns` | [#500](https://github.com/CWBudde/go-dws/pull/500), [#501](https://github.com/CWBudde/go-dws/pull/501) |
| 10.7 | `TestEngine_DefaultWASMFileSystem`, `smoke-fs.mjs`, `smoke-programs.mjs`, `smoke-errors.mjs`, `smoke-input.mjs`, `smoke-npm.mjs` | [#538](https://github.com/CWBudde/go-dws/pull/538) [`12e0c8e7`](https://github.com/CWBudde/go-dws/commit/12e0c8e7b3f30ca97d0d0fb98745d275caf4b32f) |
| 10.8 | `TestOperationEquivalence` | [#539](https://github.com/CWBudde/go-dws/pull/539) [`1209155c`](https://github.com/CWBudde/go-dws/commit/1209155c6d8fad053022c41d601220617371910e) |
| 10.9 | `FuzzLexerRanges`, `FuzzFormatRoundTrip`, `FuzzCollectionBounds`, `FuzzJSONNumbers`, `FuzzGenericNesting` | [#540](https://github.com/CWBudde/go-dws/pull/540) [`328bc04f`](https://github.com/CWBudde/go-dws/commit/328bc04f59e5b783b5f63832c1ff1a9abc427b47) |
| 10.10 | `TestDWScriptFixtures`, `just test-unit`, `just wasm-test-unit`, `just wasm-smoke` | [#548](https://github.com/CWBudde/go-dws/pull/548) |
| 10.11 | `TestArrayFunctions`, `TestArrayFunctionsParsing` | [#498](https://github.com/CWBudde/go-dws/pull/498) |
| 10.12 | `TestInvalidRunPatternLeavesNoCLIDirectory` | [#499](https://github.com/CWBudde/go-dws/pull/499) |
| 10.13 | `TestRun_ExpirationIgnoresHostDelay`, `TestFixtureClock_ExpirationIgnoresHostDelay`, `TestFixtureArgs_ExpirationClock` | [#541](https://github.com/CWBudde/go-dws/pull/541) [`551da498`](https://github.com/CWBudde/go-dws/commit/551da498eae6fead5c952653f105cc9092c192db) |
| 10.14 | `TestConstantArithmetic_NamedWidth`, `TestIntegerDefaultWidth_ForwardSnapshot`, `TestIntegerConstantShiftWidth`, `TestIntegerWidth_ArrayRanges` | [#542](https://github.com/CWBudde/go-dws/pull/542) [`e2836f11`](https://github.com/CWBudde/go-dws/commit/e2836f11273054ff8bb1ad2bcee99a34dd04a6da) |
| 10.15 | `TestFFIRealGoFunctions/FileOperations` | [#547](https://github.com/CWBudde/go-dws/pull/547) [`295220af`](https://github.com/CWBudde/go-dws/commit/295220af6f74591cb805d0722054b12282a2a2c0) |
| 10.16 | `TestSubstringBounds` | [#543](https://github.com/CWBudde/go-dws/pull/543) [`d970ff25`](https://github.com/CWBudde/go-dws/commit/d970ff25f8e8856700d0a9038c0ec7f49c0c0df9) |
| 10.17 | `TestLoopIntegerWidth`, `TestLoopStepWidth`, `TestMembershipIntegerWidth`, `TestSetIntegerWidth` | [#544](https://github.com/CWBudde/go-dws/pull/544) [`34141458`](https://github.com/CWBudde/go-dws/commit/34141458240e925e8f2210d64ff8b1b32aece061) |
| 10.18 | `TestFlagOrdinalWidth`, `TestFlagEnumOrdinalWidth`, `TestFlagsEnumRuntimeOrdinals` | [#545](https://github.com/CWBudde/go-dws/pull/545) [`05357823`](https://github.com/CWBudde/go-dws/commit/05357823cab26bb8d7ae210ead02195acf64accf) |
| 10.19 | `TestUnsignedWordMembership`, `TestBuiltinExp_BasicUsage` | [#546](https://github.com/CWBudde/go-dws/pull/546) [`a56c1cd7`](https://github.com/CWBudde/go-dws/commit/a56c1cd7ee41fedac42650da39df90b8dd98539a) |

### Additional review regressions

The six findings below bring the review map to 80 items. Each test
runs through the Go embedding API in `pkg/dwscript`.

| Item | Regression | PR and tested head |
| --- | --- | --- |
| 5.11 | `TestEmptyVariantCasts` | [#552](https://github.com/CWBudde/go-dws/pull/552) [`c7483a59`](https://github.com/CWBudde/go-dws/commit/c7483a59495d1a4781becfa0b14c8e608ac900a7) |
| 5.12 | `TestEngine_UnitExportedStorage` | [#555](https://github.com/CWBudde/go-dws/pull/555) [`c2fab07d`](https://github.com/CWBudde/go-dws/commit/c2fab07d98ecf2701a3632b06234e573db3f0c28) |
| 5.13 | `TestEngine_InterfaceOwnership` | [#568](https://github.com/CWBudde/go-dws/pull/568) [`4ea3626c`](https://github.com/CWBudde/go-dws/commit/4ea3626c58909a6e0e5e8c80929e941a336fd3db) |
| 5.14 | `TestEngine_ExceptionalRoutineLifetime` | [#569](https://github.com/CWBudde/go-dws/pull/569) [`6dd01839`](https://github.com/CWBudde/go-dws/commit/6dd01839495677a174c967d9e40bd5f4b766aa3f) |
| 5.15 | `TestEngine_VariantOwnership` | [#570](https://github.com/CWBudde/go-dws/pull/570) [`c71e5b2a`](https://github.com/CWBudde/go-dws/commit/c71e5b2a3c86b214b868a2ea177bc063f19a77af) |
| 5.16 | `TestEngine_ClosureLifetime` | [#571](https://github.com/CWBudde/go-dws/pull/571) [`b8bcd7d6`](https://github.com/CWBudde/go-dws/commit/b8bcd7d6916a1bfd121dd34b9340220555489fb3) |

### Combined verification through PR 572

I repeated the checks above in a clean checkout based on
[main at #535](https://github.com/CWBudde/go-dws/commit/65055fabe1c3ac6a3845c94fa7d7d763a56f803d).
The first local tree `efafb32a3dce3eb46b3ab5214b314e697f269ff2`
combined #516–556 and #561–572, with each prerequisite applied once.
After the review fixes I repeated the checks on tree
`a657f2e696c24595d321c2a3311b394c339e14b8`.
The [reproduction steps in #548](https://github.com/CWBudde/go-dws/pull/548)
verify that tree before adding this documentation update.

Four evaluator files needed manual reconciliation when combining
the branches. The counted loop uses 64-bit steps and keeps the
reference to its live storage. Both writes and writable arguments
preserve associative keys and use checked conversions for ordinal
indexes. Binding an element returns its raw slot for record
initialization and a live, owner-aware reference for access after
a resize. The affected files in `internal/interp/evaluator` are
`index_assignment.go`, `var_params.go`, `visitor_expressions_functions.go`
and `visitor_statements.go`.

The first combined run exposed an interaction between 5.15 and 10.18. On 386,
the Variant index `'4294967296'` could overwrite element zero and
release an interface early. [#545](https://github.com/CWBudde/go-dws/pull/545)
[`2737cd5a`](https://github.com/CWBudde/go-dws/commit/2737cd5ace47e6bf5c41d31dc3c9bb056cfe3566) adds
`TestVariantIndexConversions`, `TestVariantIndexBounds`,
`TestVariantIndexNonFinite` and an overflowing-offset case in
`TestArrayElementPhysicalIndex`. After the fix, 11 command-line cases
gave identical output and diagnostic positions on 386 and amd64.
A rejected write preserved the object until the valid slot was
cleared. Its destructor ran once.

The wider enum ordinals also reach the SSA builder. [#561](https://github.com/CWBudde/go-dws/pull/561)
[`5931f2f8`](https://github.com/CWBudde/go-dws/commit/5931f2f83914568f83cda4aaa2f8804a1fc7f9a4)
normalizes array bounds and enum values at the IR boundary.
`TestLower_Ordinals` checks that conversion. A 63-flag script printed
the same five lines in the interpreter and the JS, Wasm and native
outputs on amd64. Compiling it on 386 produced byte-for-byte identical
JS and Wasm files.

The ten PR review findings were fixed on their respective branches.
The links below include the focused regression commands.

| PR | Behavior checked after review |
| --- | --- |
| [#551](https://github.com/CWBudde/go-dws/pull/551) | `High` and `Low` use the bound operand when a value shadows `Integer`. |
| [#554](https://github.com/CWBudde/go-dws/pull/554) | A unit routine retains the default declared on its public overload regardless of import order. |
| [#561](https://github.com/CWBudde/go-dws/pull/561) | By-value arguments keep their original contents and array receivers stay alive during later argument evaluation. |
| [#564](https://github.com/CWBudde/go-dws/pull/564) | JS and Wasm compare native JSON containers by their DWScript text and preserve the JSON kind of `Length`. |
| [#566](https://github.com/CWBudde/go-dws/pull/566) | Typed native handlers catch built-in exceptions and recursion errors retain the failing call site. |
| [#567](https://github.com/CWBudde/go-dws/pull/567) | The native binder rejects a zero-argument parse signature without panicking. |
| [#568](https://github.com/CWBudde/go-dws/pull/568) | Passing writable storage through a method wrapper preserves its ownership through forwarding and inheritance. |

I also compared 27 Variant programs from
[#572](https://github.com/CWBudde/go-dws/pull/572) across the combined
evaluator, production JS, Wasm and native executables. All agreed.
The IR runner preserves the difference between casting `nil` and the
empty Variant defaults in [#552](https://github.com/CWBudde/go-dws/pull/552).
Three more SimpleScripts programs now run successfully in production JS
and Wasm. They are `variant_unassigned_equal`, `variants_binary_bool_int`
and `variants_strict`. Both reports retain every earlier match.

- On Linux amd64 with Go 1.24.13 and 1.26.8, the uncached Go suite,
  vet, race job, formatting and module checks passed. The default and
  LLVM-tagged lint runs passed on Go 1.26.8. Both fixture
  runners matched the table above, down to all 61 category counts
  and failing names. The same fixture results held on 386.
- I reran the 119 distinct Go test and fuzz names in the review
  tables without the test cache. All 115 native cases passed. The
  four WASM-only tests passed under both Node versions. The five
  fuzz targets ran their seeds in this check.
- The race job now lists 44 skips. The eight additions are the
  `host-write` and `host-write-before-error` cases of
  `TestBackendOperations` for IR, JS, JS with DWScript expectations,
  and Wasm. These targets lack writable host files. The separate
  tagged run lists 12 skips. Two are the same host writes under
  `TestBackendOperationsLLVM`. The other ten also appear in the
  race job. These skips do not affect fixture totals.
- The Go WASM bridge tests, five Node smoke suites and strict TypeScript
  check passed. Node 22.22.1 and 24.17.0 produced identical full
  reports for both JS profiles and Wasm. The Linux amd64 native reports
  matched under Clang 18.1.8 and 21.1.8.
- The IR corpus check verified 998 programs. It counted 146 unsupported
  programs and 221 frontend diagnostics separately.
- With `GOARCH=386 CGO_ENABLED=0`, the interpreter, semantic analyzer,
  embedding API and compiler packages passed. The wider `go test -count=1 ./...`
  run failed only in the [parked VM](../decisions/bytecode-vm.md).
  `TestInvokeMethodStringHelpers/Copy_with_start_only` panicked with
  slice bound `-2147483643` at `internal/bytecode/vm_builtins_string.go:106`.
  The same test failed there on unmodified main at `65055fab`.

| Compiler report | Executions matched | Diagnostics matched | Total matched | Folders at or above 90% |
| --- | ---: | ---: | ---: | ---: |
| Upstream JS | 921 | 17 | 938/975 | 14/16 |
| JS with DWScript expectations | 932 | 13 | 945/975 | 16/16 |
| Wasm | 933 | 13 | 946/976 | 16/16 |
| LLVM | 952 | 13 | 965/976 | 16/16 |

The upstream JS comparison still falls short in `InterfacesPass`
(28/33) and `FunctionsVariant` (8/10). The production JS report
scores the same 975 drivers against DWScript expectations. It keeps
destructor output and a consistent representation of Variant values.
Each report has its own checks and counts.
Wasm and LLVM each leave two BuildScripts sources unscored.

```sh
set -e
for target in js js-dwscript wasm llvm; do
  go run ./cmd/backend-report --target "$target" --corpus --check --list-fails
done
```

## Phase 11. Bytecode VM

### 11.1 Guard reference arguments during migration

Version 1 passed copies for `var` arguments, so an assignment of 42 left
the caller's value at 1. The compiler now rejects these declarations in
named routines and lambdas, including imported implementations. Existing
artifacts bypass the check. `TestBytecodeVarArguments` covers direct,
aliased, indexed, lambda and imported calls and protects existing files.
The CLI, embedding and bytecode package tests passed.

### 11.2 Use character positions in bytecode strings

Version 1 now counts Unicode code points and uses the shared one-based
substring helper for `Copy` and indexed reads. `TestBytecodeStringCharacters`
compares AST, live VM, saved artifact and Go API results, including empty
strings, bounds errors, supplementary characters and an array control.
The CLI, embedding and VM tests passed, including the focused 386 checks.

### 11.3 Document the version 2 migration

The [migration contract](../decisions/bytecode-vm.md#migration-contract)
records the public options, v1 example inventory and checked compilation
requirements. The original source is required to upgrade old files.
`TestBytecodeVersionOne` runs the saved 1.0 sample independently of the
current serializer. The migration tests passed with the legacy compiler.

### 11.4 Compare execution paths

TestBytecodeOperations runs the shared operation suite and eight migration cases
through the evaluator, live and saved CLI bytecode and the embedding API. It
compares output, exit status, diagnostics, locations and file effects, runs each
embedded program twice and removes unit sources before loading the artifact.
Named version 1 differences are checked exactly until the public switch in 11.15.
The CLI, embedding and bytecode package tests passed.

### 11.5 Execute verified bytecode

The new bytecode target verifies SSA before emitting typed slots, constants
and resolved calls. TestVerifiedBytecodeTarget runs PrintLn(42) through shared
output code twice after the source graph changes. TestBytecodeUncalledOperation
checks a positioned diagnostic in an unused routine. The first 16-folder report
matched 22 executions and 13 diagnostics out of 976 scored scripts. Of the 941
failures, 301 first reached global storage, 176 calls and 154 array allocation.
The migration tests pin each remaining shared operation gap.

### 11.6 Share values and host services

Bytecode slots carry runtime.Value. The VM resolves concrete signatures before
invoking the shared builtin registry. Both execution engines now share conversions,
formatting and per-run Randomize state, including the host clock. Bytecode creates
fresh global variables unless the host platform supplies GlobalVars. File operations
use the host filesystem or a rooted working directory in the backend harness.
The standalone Go storage runtime and layout builder moved under
internal/backend/compiled for reuse by LLVM and bytecode. The race tests, LLVM
link and execution tests, and tests for overloads, host isolation and writer
failures passed.

### 11.7 Execute scalar operations and branches

The register VM implements arithmetic, comparisons, checked faults, scalar
storage and conditional edges. Each edge snapshots its phi inputs before
writing any result, including simultaneous swaps. Tests exercise untaken
short-circuit operands, nested loops, integer extremes, NaN and cancellation.
String reads and writes now use the same source position as the evaluator.
Shared UTF-8 helpers keep edits character-based. The 16-folder report matched
202 executions and 13 diagnostics. All other cases stopped before execution.

### 11.8 Preserve writes across calls

The new backend runs implicit, recursive and nested calls, overloads, defaults,
procedure references and escaping closures. It keeps projected cell addresses
and unwinds compiler-generated cleanup regions. TestRegisterWritableArguments
checks exact output for the five 11.1 cases twice. The public version 1 guard
stays active until the coordinated switch in 11.15. All 15 shared operation
controls passed without gaps, and 459 executions plus 13 diagnostics matched
across the corpus.

### 11.9 Distinguish copied and shared storage

Bound the shared compiled operations for records, static and dynamic arrays, maps,
sets and enums. Preserved Variant boxes, nil, Null and empty values through calls
and output. The builtin registry now sees the same per-run date and time settings
as compiled operations. Added checks for nested writes, bounds, equality, signed
zero and splitting supplementary characters. The bytecode, compiled runtime and
backend-report tests passed under the race detector. The in-memory corpus matched
698 of 976 cases, including 13 matching diagnostics.

### 11.10 Resolve methods against the live receiver

Implemented static and dynamic class references, dynamic construction and virtual
and interface calls using the compiled dispatch and ownership tables. Tests check
constructor arguments, properties, nil class errors, replacement of a receiver
during argument evaluation and one destructor call on normal and exceptional
exits. Casting an alias back to its underlying class now selects the class method
instead of the alias helper. The shared lowering and VM race tests passed, as did
the JavaScript and WebAssembly corpus checks. The VM matched 899 of 976 cases.

### 11.11 Preserve exceptions across calls and unit cleanup

Bound the compiled exception operations and preserved constructor, fault,
explicit raise and re-raise positions independently. Callers survive unwinding,
including the declaring unit and the member position of a record method. Tests
cover typed catches, nested handlers, early transfers, partial output at column
30, failures in initialization, the program body and finalization, and cleanup
in reverse order. Writable array arguments now report the end of the argument.

The affected packages passed their race tests. The in-memory backend matched
973 of 976 upstream cases (960 executions and 13 compiler diagnostics).
`SimpleScripts/external.pas` needs external symbol lowering. `for_in_str.pas`
and `for_in_str2.pas` expect UTF-16 code units where go-dws iterates Unicode
code points. All three are still counted as failures.

### 11.12 Serialize and relink DWC 2.0

Specified the little-endian [wire layout](../decisions/bytecode-vm.md#dwc-20-format)
and implemented deterministic encoding, loading and disassembly. A fresh process
loads the artifact after source cleanup and reproduces the listing, partial
output, unit finalization and named fault with its caller. The tests also check
NUL and supplementary text, exact float bits, back edges, escaping closures,
dispatch and typed handlers. An independent version 1 test checks the rebuild
instruction. Race tests passed for the VM, IR and reporting command.

### 11.13 Verify artifacts before use

Added cumulative table and file budgets, per-frame and operand limits, bounded
handler and layout depth, and checks for source positions, method slots and
script-only callbacks. Old headers are rejected before the body is read.
Truncated files, invalid references, inconsistent control flow, and unknown or
incompatible builtin declarations yield no program. An invalid saved module
invalidates a backend run even when the corresponding source operation would
have counted as unsupported.

Verified the changes with race and 386 tests. Two bounded `FuzzLoad` runs passed,
including 1,395,156 coverage-guided executions over 150 seconds. The harness
performs round trips and disassembly only. See the [limits and reproducer](../decisions/bytecode-vm.md#validation-and-resource-limits).

### 11.14 Check the same 16 folders in memory and after reload

The bytecode CI check now runs both paths against one reviewed baseline.
Compared every filename and outcome from both runs and verified the complete
driver set on disk. Each path matched 960 executions and 13 diagnostics out of
976 scored scripts. Every folder exceeded 90%, with the same three differences
and two unscored drivers [documented here](../decisions/bytecode-vm.md#corpus-checks).
Tests protect the exact threshold, distinguish diagnostic and execution losses,
and detect a removed failing driver even if the total population stays constant.
Race tests and `go run ./cmd/backend-report --target bytecode --corpus --check` passed.

### 11.15 Public bytecode entry points

All bytecode commands and the Go API now consume the same verified SSA emitter.
The CLI checks DWC 2.0 before disassembly or execution, rejects old files with
recompilation instructions and stages an artifact before replacing its destination.
The API caches checked code, validates bindings and applies the running engine's
platform, recursion limit and output policy. Registered Go calls still require
the AST evaluator. VM compilation rejects them before script effects.

The four-way migration cases now require exact results, including reference writes,
imported routines and partial output. Additional tests cover class and Boolean
`is`, unchecked options, aliases, cancellation, writer failures during cleanup and
the two math examples with frontend errors. Public package tests, race tests,
the LLVM suite, both VM corpus checks and lint on the changed code passed.

### 11.16 Retire the stack compiler and VM

Removed the version 1 AST compiler, stack instructions, optimizer, serializer,
values and private builtin implementations. Migrated the language controls to
fixed expectations on the evaluator, live VM and reloaded VM. Re-enabled the
loop and function cases and covered implicit calls, cast targets, typed nil
and class versus interface output. The original DWC 1.0 rejection sample stays.

The value builtin context no longer requires a current AST node. Moving default
platform selection to `internal/hostplatform` removed the transitive dependency
on the unit loader, parser and semantic analyzer. The boundary test and
`go list -deps ./internal/bytecode` confirmed the separation. Native, LLVM,
WebAssembly and npm smoke tests passed. Lint found no new issues.

### 11.17 Measured compilation, artifact loading and execution

[Reproducible benchmarks](../decisions/bytecode-vm.md#performance) exercise
loops, calls, Unicode strings, collections and virtual dispatch. Each script
has an independent output check on the evaluator, live VM and reloaded VM.
Seven samples per operation on Linux/amd64 showed 35% to 71% more compile
time for the VM. The evaluator took 2.1 to 11.7 times as long on repeat runs.
The VM allocated fewer bytes per run but made more allocations in the loop.
The VM remains experimental. Both bytecode paths matched 973 of 976 scored
drivers in the final 16-folder check.

### Phase 11 review. Unicode fields and indexed assignment

The VM now counts complete code points in Variant `LeftStr` and in both the
precision and width of formatted strings. The native backend retains its
UTF-16 policy. Dynamic string writes check bounds at the opening bracket
before reporting an empty replacement at `:=`. The replacement and index
expressions run once each, in evaluator order. The four public paths pass
`TestBytecodeUnicodeFields` and `TestBytecodeStringWritePositions`. The shared
lowering and native formatting tests also pass.

### Phase 11 review. Host global variables

The VM passes scalar results, Unassigned, boxed nil and JSON to the global
store in their script-visible forms. Unsupported values report DWScript
symbol names. Go callers can reuse the platform returned by
`dwscript.ShareGlobalVars(host)` for a private store across engines. Its
clock follows the host. `TestBytecodeGlobalArguments` covers the four paths
and `TestBytecodeSharedGlobals` uses only public packages. The affected
packages passed under the race detector.

### Phase 11 review. Writable argument lifetime

Routine, callback and interface calls now retain a projected argument's
owner while later arguments and the callee execute. Existing cleanup
regions release the owner on return and unwind. Nested inline records and
fixed arrays use their captured storage, while map insertion still uses the
original address. Parentheses no longer hide a writable argument.
`TestRegisterWritableArguments` and `TestBytecodeVarArguments` exercise these
paths, including the case where a later argument raises before the call.

### Phase 11 review. Method receivers

Direct instance calls check for destruction after evaluating their arguments.
Ordinary property reads check at the member, before invoking a getter. Keep
nonvirtual methods on nil, inherited destruction and indexed accessors that do
not use Self working. `TestBytecodeDestroyedReceiver` covers the CLI, Go and
reloaded paths against the evaluator. The lowering, backend and public tests
passed, as did both bytecode corpus checks, including `ifthenelse_optimize2.pas`.

### Phase 11 review. Program and unit ownership

Global storage survives every user finalizer. The entry graph now drops
main, unit and static references in order, even after a partial declaration,
failed initializer or finalizer. A managed unit variable and its aliases
release the underlying object once. Separate cleanup handlers let subsequent
destructors run without adding script calls or nesting one handler per slot.
A program failure takes precedence over errors raised during these releases.

`TestBytecodeUnitOwnership` compares all four entry points. `TestRegisterUnits`,
`TestLower_UnitFinalization` and `TestRegisterGlobalLifetime` exercise failed
loads, initialization, finalization and more than 256 variables. The native
and LLVM-tagged suites for the affected packages passed, including the scalar
IR runner. Both bytecode corpus runs stayed at 973 of 976.

### Phase 11 review. Unit errors and stack depth

Name the failing unit and section in diagnostics, keeping the CLI's extra
initialization context and the Go API's error format. Hide compiler-generated
unit wrappers from script stack traces and recursion accounting. Real script
routines retain their names and unit qualifiers. `TestBytecodeUnitDiagnostics`,
`TestEngine_UnitErrorMessage` and `TestRegisterUnitStack` cover main, imported
and reloaded paths. Both bytecode corpus checks passed.

### Phase 11 review. Source identity in the Go API

Added `Engine.CompileNamed(filename, source)` for the six file-based programs
that lost their main filename, include context or same-stem unit selection
when embedded as unnamed strings. Explicit unit paths retain precedence.
Compiler file reads use the host filesystem. Existing `Compile` and `Eval`
keep file includes in unnamed main source disabled.

`TestCompileNamed` and `TestCompileNamedSourceLookup` pass in both modes,
including repeated runs without the input files. A separate comparison
matched all 960 successful bytecode drivers to the CLI artifacts after eager
Go compilation and after delayed lowering of a checked AST program, twice
each. The full Go 1.24 and 1.26 suites and focused 386 and race tests passed.

### Phase 11 verification

The [final measurements](../decisions/bytecode-vm.md#performance) use
`f5f88565`, after the review fixes. Seven samples for each of 40 operations
gave 280 samples. All 120 published time, byte and allocation medians were
checked against the raw measurements. The [additional comparisons](../decisions/bytecode-vm.md#differences-outside-the-scored-corpus)
record six cases where the evaluator and compiled targets can differ.

- `go test -count=1 ./...` passed on Go 1.24.13 and 1.26.8, as did
  `go test -count=1 -race ./...` on 1.26.8. Each covered 56 test packages.
  Focused 386 tests, a clean exported build, vet, formatting, tidy and
  changed-line lint checks passed.
- `go run ./cmd/backend-report --target bytecode --corpus --check` passed
  for both paths. All 960 executable drivers produced identical artifacts
  and listings on the two toolchains. Live and reloaded output, diagnostics
  and exit codes agreed. Interpreter fixture results were unchanged, with
  1,793 passes, two existing Unicode iteration failures and 26 skips in scope.
- The scalar IR, both JavaScript profiles, Wasm and LLVM 18 passed their
  regression checks. The LLVM-tagged tests, `just wasm-test-unit` and
  `just wasm-smoke` passed. Three minutes of `FuzzLoad` completed 1,527,011
  executions without failure.

### Phase 11 CI. Consistent date fixtures

The [first fixture run](https://github.com/CWBudde/go-dws/actions/runs/52818550553/job/163498410917)
reproduced a host-dependent score. Under UTC, both VM paths matched 26 of
30 time scripts. The report now uses the shared `Europe/Berlin` fixture
location for in-process execution, matching the interpreter and generated
program workers. Normal CLI and embedding time zones are unchanged.

`TestBytecodeReportTimeZone` failed before the fix on UTC and New York
hosts. Both paths now match all 30 under those zones and under Kathmandu,
Sydney and Berlin. The full `TZ=UTC` bytecode report and interpreter fixture
report match the local results. No baselines or thresholds changed.

## Phase 13. Formatter style

### 13.1. AutoFormat baseline

`TestAutoFormatPairs` exercised the CLI against five temporary copies.
The detailed profile at `1e942d51` matched none. The comparison follows
`CheckAutoFormatted` by ignoring line ending differences and final whitespace
on both sides, then trimming only the expected end of each line.

| Input | Preview | Checked write |
| --- | --- | --- |
| class | Layout difference on line 1 | Refused, 124 → 127 tokens |
| function_params | Layout difference on line 1 | Same difference, stable second write |
| functions | Token count error | Refused, 48 → 51 tokens |
| try | Layout difference on line 2 | Refused, 35 → 37 tokens |
| unit | Token count error | Refused, 106 → 111 tokens |

All four refusals left the original bytes intact. The paired files and
the v1.0 interpreter baselines remain read-only inputs.

### 13.2. Profile and flags

[The profile](../decisions/formatter-style-guide.md) records the source
examples, three-column tabs and 80-column soft limit. The CLI rejects
indentation widths outside 1–16 before reading or writing files.
`TestFmtIndentFlags` caught all three formerly accepted invalid widths.
`TestUpstreamIndentOptions` covers explicit spaces and tabs in either order.
Detailed and multiline still default to two spaces.

### 13.3. Syntax and token boundaries

The [updated AST audit](../decisions/formatter-ast-audit.md) traces the
missing punctuation to the difference between syntax and diagnostic spans.
`printer.FormatSource` checks tokens and reparses the result.
`printer.PreviewSource` runs the same checks for the upstream profile.
Both preserve spelling from byte ranges, including empty parameter lists,
optional separators, escaped names and adjacent quoted runs.
`TestUpstreamKeepsSyntax` reproduced the four refusals, then confirmed
all five temporary copies kept their tokens and were stable on a second
write. The detailed, compact and multiline safeguards still apply.

### 13.4. Comments and directives

`TestUpstreamComments` covers the three `SkipComments` and two
`Conditionals` examples, routine and unit comments, BOM, CRLF, multiline
literals and nested inactive code. [Comment attachment](../architecture/comment-preservation.md#source-formatting)
uses the gap between the same two tokens. `TestUpstreamRefusals` left
the original bytes intact for malformed text and expression macros.
The control formatted a driver with a fatal directive in its include file
without reading the include.

### 13.5. Shared layout rules

The [layout rules](../../pkg/printer/upstream_layout.go) combine required
line breaks, indentation ranges and optional list breaks. `TestUpstreamWidth`
covers 79, 80 and 81 columns, including nested groups, tabs, Greek text and
surrogate pairs. `TestUpstreamLayout` and `TestUpstreamOtherFormats` cover
CLI defaults through the source options, AST rendering and unchanged tree,
JSON and compact output. The three formatter packages passed on Go 1.24.13
and 1.26.8.

### 13.6. Declarations and units

`TestUpstreamPairs` matched `class`, `functions` and `unit` and their
byte-identical second passes, including the single-statement branches,
loops and repeat block in those routines. `TestUpstreamDeclarations`
covers attributes, grouped fields, visibility, default properties, method
directives, nested types, helper targets and unit initialization and
finalization. Source order keeps related members together. An implicit
enum sharing a set name receives only one level of indentation.

### 13.7. Control flow

- Matched the `try` pair, including nested blocks, typed handlers, the fallback
  `else` and `finally`. Clause boundaries come from the parsed statement.
- Kept the sign attached to each range endpoint and an empty loop's terminator
  on the loop header. Covered single statements, nested loops, case labels and
  the upstream control-flow examples with exact, two-pass tests.
- Reparsed both forms of the dangling `else` and asserted the owning `if`
  and the presence or absence of the enclosing block.

### 13.8. Expressions and lists

- Matched `function_params` and the upstream examples for nested calls, array
  rows, assignment continuations, aligned binary expressions and conditional
  expressions. All five pairs now pass the library comparison and second pass.
- Grouped generic type arguments using parsed type positions so a comma
  inside a specialization stays out of the enclosing call's separator list.
  Kept distinct comparison, shift, unary and binary operator tokens.
- Added exact two-pass checks for selectors, indexes, ranges, exponents, long
  literals, explicit rows and comments before continued expressions.

### 13.9. Command-line profile

- Enabled `dwscript fmt --style upstream`. The library's checked path applies
  to previews, lists, diffs and writes. The default profile remains `detailed`.
- Required all five AutoFormat pairs to match in CLI preview and on temporary
  write copies. Checked byte-identical preview and file contents, stable second
  writes, directory traversal, stdin, flags, diagnostics and exit codes.
- Exercised the existing atomic replacement path with both profiles, including
  file modes, symlinks and read-only files where enforced. Documented the
  formatter and ran the README example with a freshly built CLI.

### 13.10. Stability and semantics

- Covered all 44 inline assertions in `UAutoFormatTests.pas`. There are
  42 formatting assertions (one repeated `Hello` case) and two malformed
  `SimpleClass` examples whose unfinished comments must refuse a write.
- Checked all 820 named Pascal sources from the 13 folders in `SetUp`
  against the existing source manifest. The test only executes these trusted
  inputs in isolated workers, using decoded source and the shared frontend.
- 819 were byte-identical on a second pass and equivalent in compilation,
  output and runtime errors, including nine runtime failures. All 38 observed
  differences in reported locations mapped to the same token boundaries.
  Other bytes and stack frames must match. Both normal and race runs passed.
- The one intentional refusal is [SimpleScripts/include_expr.pas](../../testdata/fixtures/SimpleScripts/include_expr.pas),
  which uses location-sensitive expression includes. The test names the
  source and the reason and fails on a new refusal. No fixture scores changed.

### 13.11. Style regression checks

- Added all four source profiles to `FuzzFormatRoundTrip` and exercised
  upstream calls, generic arguments, arrays, handlers, case ranges and
  conditionals. Fixed-depth generated inputs carry at most 96 bytes of
  variable text. They are parsed and reformatted without executing scripts.
- Added the paired CLI comparisons, fuzz seeds and semantic corpus check
  to the fixture workflow. Verified the commands on Go 1.24.13 and ran
  the required three-package tests on Go 1.24.13 and 1.26.8. The 30-second
  bounded fuzz run passed, including a repeat with the extra indentation
  and nested-handler seeds.
- Published [the four profiles](../decisions/formatter-style-guide.md)
  with examples, checks and a link to the earlier four-space proposal.
  The default and interpreter compatibility scores remain unchanged.

### Phase 13 review

- Measured the same trailing semicolon for conditional expressions and
  calls. In mixed LF and CRLF files, the first preserved break can set the
  ending when joining lines removes the original first break. Both cases
  now give a clean `-d` immediately after `-w`.
- Matched lambda terminators before pairing outer blocks. Distinguished
  parameter separators from statements inside a call and measured the
  lambda after applying nested branch and loop breaks. Kept single
  statements under their `else` even with a line comment in between.
- Kept parsed calling conventions on the routine header. Wrapped long
  `uses` lists at commas and retained explicit rows. Kept the original
  whitespace after directives so aligning binary operands cannot add
  extra spaces on each pass.
- Added regression tests and bounded fuzz cases. Temporary checks covered
  eight indentation widths on the 819 supported scripts, 12 changes of
  whitespace or comment placement per script, and 3,586 valid whitespace,
  directive and comment variants of the five AutoFormat inputs.
  Each produced a byte-identical second pass. No expectation files or
  fixture baselines changed.

## Phase 12. Filter scripts

### 12.1 Template driver inventory

- Pinned the names of all 10 HTML, 57 JavaScript and 5 diagnostic
  drivers in [filtertest](../../internal/testutil/filtertest/). The
  support units remain in the separate interpreter inventory.
- Tested BOM decoding, CRLF input, CRLF HTML and LF browser expectations,
  missing pairs, case duplicates and empty files. The first difference
  includes the stage, line, character column and a short excerpt.
- Verified with `go test -count=1 ./internal/testutil/filtertest`.

### 12.2 Template blocks and locations

- Added a scanner for text, statements, expressions and browser code.
  It uses raw DWScript tokens to ignore closing delimiters inside strings
  and comments. An open block can run to the end of the source.
- Kept a sparse mapping from generated regions to the original filename,
  line, rune column and byte offset. Checked actual compiler errors after
  XML, adjacent tags, Unicode, a BOM and CRLF, and the upstream editor
  mode and pattern examples.
- `go test -count=1 -cover ./internal/filter ./internal/testutil/filtertest`
  passed. The scanner and source builder reached 96.1% statement coverage.

### 12.3 One HTML program

- Translated literal regions to single print calls and evaluated statements,
  expressions, loops and conditionals together through the shared frontend
  and AST evaluator. Kept raw interpolation distinct from `StrToHtml`.
- Matched the template result unit's CRLF for line writes and its `Send`
  and `SendLn` aliases. Ordinary scripts still use LF. Compiler messages
  retain the original template filename and location.
- All 10 HTML drivers matched exactly, including the two `stuffed` drivers
  that first exposed the LF difference. The frontend, interpreter,
  evaluator, embedding and filter tests passed with `go test -count=1`.

### 12.4 Filtered includes and unit lookup

- Walked active directives in lexer order so filtered `{$F}` and plain
  `{$I}` files share scope, nested definitions and include-once state.
  Preserved positions and location macros through expansion. Kept file
  access under the configured roots, with cycle and depth checks.
- Verified both upstream include examples, relative nesting, inactive
  branches, symlinks, missing files and diagnostics in included files.
  The JS dependency controls load `Hello.pas` and `ExternalNative.pas`
  from JSFilterScripts and `include.inc` from SimpleScripts.
- Filter, lexer, parser, unit, frontend and embedding tests passed.

### 12.5 Chromium observation

- Added a test-only Playwright worker using one offline context per
  document. It blocks network requests and WebSockets, bounds the result
  to 1 MiB and applies both page and worker deadlines.
- Measured `document.body.innerText` in the trailing inline script used
  by the upstream harness. Waiting for parsing when a resource blocks
  the script does not resample the body after timers run.
- The command `go test -tags filterbrowser -count=2 -run '^TestFilterBrowser'
  ./internal/testutil/filtertest` passed twice with playwright-core 1.66.1
  and Chromium 161.0.8219.4. Controls include missing Chromium, recovery
  after a timeout, empty output, page errors and isolation.

### 12.6 Browser code generation

- Reused checked SSA and the JavaScript emitter. Page programs call the page's `Print` and `PrintLn` and let the browser report uncaught errors. The Node and Wasm runtime adapters retain their existing defaults.
- Preserved the order of ordinary JS, shared declarations and unit lifetime by resuming the entry procedure at each subsequent block. Included templates use the same subfilter and source map.
- Chromium matched `two_blocks`, `two_blocks2`, `exception`, `neg_constant` and `type_alias`. Controls covered cross-tag and adjacent blocks, page argument types and an embedded script terminator. Lowering, JS and Wasm package tests passed.

### 12.7 Compiler diagnostics

- Scoped the JS language extension and variable argument policy to browser code and its units. Added the external `JObject` root and external property keys, distinguished implicit construction from a declared `Create` member, and kept a local external declaration separate from the unit-qualified name.
- Compared all five `JSFilterScriptsFail` compilations in order, without evaluation. All matched, including the empty expectation. Chromium also matched both warning positions and the entire `Errors >>>>` / `Result >>>>` envelope in `hint`.

### 12.8 JavaScript bindings and published values

- Bound page variables, globals, functions, constructors, properties, static and instance members by declaration identity. Native subclasses preserve the prototype chain, page receiver and case-sensitive keys. Imported routines follow the same rules.
- Added anonymous class and record initializers, typed arrays and published record snapshots. A filter-only inline statement preserves the original JavaScript initializers and checks their DWScript references.
- All 15 `external_*` drivers, `uses_hello`, `anonymous_class`, `anonymous_record`, `publish_properties1` and `auto_init_class_array` matched in Chromium. With earlier controls that brings the browser run to 26 passing drivers. Extra cases cover lexical collisions, dotted receivers and different reader and writer keys.

### 12.9 Embedded JavaScript

- Resolved inline references to checked addresses, var-parameter boxes, receivers and first-class routines. Boundaries convert integers for JavaScript and keep callbacks alive. Native errors enter DWScript's exception handlers with the JS name and message.
- Preserved quoted text, escaped delimiters, comments, regular expressions, object keys and source positions after multiline blocks. Escaped closing script tags. Ordinary scripts and HTML statements reject this extension.
- All six `asm_*` drivers and `wrap_js_except` passed, bringing Chromium coverage to 33 drivers. Additional tests cover malformed bindings, a Unicode diagnostic, routine references, shadowing and inline strings.

### 12.10 Dynamic browser values

- Added JavaScript property and index access, receiver-preserving calls, dynamic function values, `Defined`, `TypeOf` and key enumeration. An explicit array cast provides a live typed view. Assigning a typed array to a dynamic property takes a snapshot.
- Filter lambdas now use scope-aware capture lists, including an empty list when an inner loop shadows an outer variable.
- Chromium matched all 50 drivers reached so far, including the Variant, connector, DOM and iteration cases. Controls check argument diagnostics, undefined and null, chained identity, index evaluation, loop scope and two-way mutation.

### 12.11 Callbacks and promise scheduling

- Added checked browser procedure bodies and async routines, including suspension and re-entry at `await`. Pending promises release their synchronous recursion frames. The page owns program globals and escaped callbacks, with typed conversions in both directions.
- Chromium matched all 57 ordinary JS drivers, including the seven callback, local parameter, closure and async cases. All 10 HTML results and five diagnostics also passed with no skips.
- Additional tests exercise separate counter lifetimes, retained callbacks, global state, callback identity, rejected promises and 1,030 pending calls. The scheduling test takes the upstream snapshot first and reads the settled result via a completion promise, with no sleep.

### 12.12 Optimization and smart linking

- Folded constant integer and floating-point addition, subtraction and multiplication in browser emission. Loads, checked operations and calls retain their evaluation order. Repeated emission leaves the verified SSA unchanged.
- Smart-linked one program per template via the pinned Go esbuild API, with the page bindings and cross-tag continuation outside the transformed body. Tested all four flag combinations. Dead routines disappear while an inline-only reference, a callback and a side-effecting initializer still run.
- All 57 positive drivers passed with both settings enabled in a separate Chromium run. Malformed embedded JS stops linking. The JS and Wasm package tests passed.

### 12.13 Release profile and independent browser results

- Enabled the upstream release options as a browser-only preset. The compiler folds constants, removes dead code, shortens private identifiers, preserves public field keys and avoids page-name collisions. Virtual methods with overrides retain dispatch tables.
- Release programs omit source positions, explicit range, instantiation and loop-step guards, contract checks and unit finalizers. Unit initializers remain live. Tested those boundaries separately from ordinary rendering.
- All 57 release runs and 57 ordinary runs matched independently in Chromium. The same run passed 10 HTML comparisons and five diagnostic comparisons, with no skipped drivers. Additional tests cover script boundaries, deterministic names, method overrides, raw JavaScript and published properties.

### 12.14 Opt-in templates in Go and the CLI

- Added [`Engine.CompileTemplate` and `dwscript run --template`](../guide/templates.md) on the shared template compiler. `Release` and `--template-release` select the browser release profile. The AST interpreter runs server code and delivers browser code as text. Chromium remains a test dependency.
- Checked empty, literal, mixed and repeated renders, file roots and dependencies, partial output, compiler messages, original positions and ordinary scripts. Go callbacks remain server-only even when server checking is disabled. Precompiled bytecode and the VM reject template mode.
- The CLI and Go API produced identical bytes for both profiles. All 129 comparisons passed through the public API without a skip. The guide's Go example rendered `<p>42</p>` and the page example displayed `42` in Chromium in both profiles.

### 12.15 CI coverage for the complete template inventory

- Added [`just filter-setup` and `just filter-check`](../../testdata/fixtures/README.md#template-filter-checks) to reproduce the fixture workflow with pinned Playwright and Chromium. Each profile must report a pass for every driver. A test run that intentionally omitted `eval` was rejected even though Go exited successfully.
- With Go 1.24 and Node.js 22, all 10 HTML outputs, 57 ordinary pages, 57 release pages and five diagnostic lists matched. No driver was skipped. The three supporting Pascal units retain their existing interpreter checks.
- Both [JS reports](../decisions/compiler-backends.md#javascript-fixture-scores) passed their checks at 939/975 and 948/975. The Wasm report passed at 951/976 scored, with two excluded. Interpreter results matched the pre-phase run, including the two [known string-iteration differences](../decisions/known-divergences.md). No baseline was rewritten.
- Documented [template support and the scope boundary](../decisions/out-of-scope.md#8-running-javascript-inside-the-go-host). General web scraping, embedded JS execution and host-library bindings remain outside the template feature.

### Phase 12 review

- Preserved token boundaries at tight server tags and editor columns across JS regions. Nested filtered templates carry the including directory and depth into their page compiler. Server runtime positions and unit diagnostics point back into the original sources.
- Resumed sequential nested blocks in source order. The compiler now reports the delimiter when a split could skip or repeat a continuation inside a loop, conditional or routine.
- Fixed inherited native construction, per-signature array and callback views, anonymous record visibility and collisions between embedded JavaScript and generated locals. Embedded template expressions can use DWScript bindings.
- Added checks for async results used without `await`, promise scheduling in both profiles, fractional Variant casts and indexed or chained calls that preserve the page receiver. The browser controls exercise case-sensitive keys and the distinction between native and DWScript class roots.
- Verified all 58 tested packages and all 129 template comparisons with and without race detection. The interpreter, JS, JS-DWScript and Wasm reports matched the previous results. Wasm unit tests and all five smoke suites passed.

## Phase 14. Types and contracts

The [completed checklist](https://github.com/CWBudde/go-dws/blob/07e239bfb9c6bf1a5cb72dc9ebbe2a87f3876303/PLAN.md#phase-14-types-and-contracts)
links each item to its implementation. The measurements below use go-dws
in default and DWScript compatibility modes. Reference outcomes come from
upstream tests and the [pinned compiler source](https://github.com/EricGrange/DWScript/tree/1dbf8a90329cc3f2638516e89c0668f916c1ddb9).
No Delphi compiler was available. The [verification results](#phase-14-verification)
keep the interpreter and compiled targets separate.

### 14.1 SizeOf in the evaluator

The [upstream example](../../testdata/fixtures/UCornerCasesTests.pas#L2566-L2583)
failed at 1:7 with `Unknown name "SizeOf"`. `TestSizeOfSpecial` now compiles
and runs it through the public engine in both modes and compares all three
bytes of `112`. The [intrinsic](../guide/builtins.md#sizeof) stores a checked
slot count in semantic metadata. A call counter stays at zero until an
explicit call. The frontend rejects missing punctuation, unknown names,
procedures, extra arguments and qualified special names.

### 14.2 Composite storage

The initial `TestSizeOfComposite` run rejected records, sets and references.
The [pinned symbols](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L7726-L7733)
count instance fields and multiply by the inclusive static array length.
[ReadSetOfType](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7821-L7830)
counts from zero even when early ordinals are unused. Spans of 63, 64
and 65 values take 1, 2 and 2 slots.

`TestVariantSlots` checks recursive layouts, overflow in sums and products
and a `2^62` result without allocating the underlying data. Empty named
records keep their declaration error. A record with only a shared variable,
accepted by go-dws, takes zero instance slots. A record with one Integer
and an array of two Integers takes three. The compiler distinguishes a
bare function's result type from an explicit address and checks missing
arguments without executing the call. The same tests passed on Linux
386 and amd64 with CGO disabled.

### 14.3 Constants and shared lowering

`const N = SizeOf(Next()) + 1` initially failed with `Constant expression
expected`, and a normal call reached lowering as an unresolved name.
Constant evaluation, scalar diagnostic positions and SSA now consume the
same checked value, following [ReadSpecialFunction](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L14376-L14379).
`TestLower_SizeOf` finds zero operand calls in an initializer, an expression
and a nested array literal. The explicit call control contains one.

The [shared operations](../../internal/testutil/equivalence/cases.go) compare
the exact `112` from the upstream script and `32` from a record and its
two-element field. The Go engine, CLI, VM, DWC reload, both JS profiles,
Wasm and native LLVM matched on repeat runs. The scalar IR executor joins
the call counter and missing-name checks. `Next` changes the counter only
when called explicitly (`2178`). A missing operand fails at 1:14 before
emission and creates no DWC file.

### 14.4 Routine comparisons with nil

The [failing callback fixture](../../testdata/fixtures/FailureScripts/callback_err_vs_nil.txt)
requires an argument error followed by `Invalid Operands`. For parameterless
variables, the old CLI reported `requires comparable types` in both orders.
The [frontend matrix](../../internal/frontend/callback_nil_test.go) uses
pedantic hints. The [public API controls](../../pkg/dwscript/callback_nil_test.go)
run with checking enabled in both default and DWScript compatibility modes.

Expected outcomes below are derived from the pin's [implicit call reader](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L5294-L5321),
[comparison branches](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L11186-L11241)
and [dynamic array comparison](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsArrayExprs.pas#L3498-L3512).

| Operand `f` in `Print(…)` | `f = nil` / `f <> nil` | `nil = f` / `nil <> f` |
| --- | --- | --- |
| Unassigned procedure or procedure bound to `P` | Invalid Operands | Invalid Operands |
| Function returning Integer | Invalid Operands | Interface expected |
| Function returning a nil object | True / False | Interface expected |
| Bound method returning Self | False / True | Interface expected |
| Function returning an empty dynamic array | True / False | True / False |
| Function returning `[42]` | False / True | False / True |

Both operator errors point at the operator (column 9 or 11 for `f`).
Explicit calls give the same result. Accepted expressions call once.
`Assigned(f)` leaves the counter at zero, `f()` advances it and `f := nil`
clears the binding. Calling the unbound object function raises
`Function pointer is nil` at the following token, as in
[GetFuncExpr](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L1465-L1472).
The [shared operations](../../internal/testutil/equivalence/cases.go) check
the exact counter sequence, both exception positions and compile rejection.

Review found a different result for a callback stored in an array. The
evaluator called `a[I()]` in `a[I()] = nil`, while compiled code read only
the binding. Lowering now uses the checked call decision on the loaded
element. The shared `callback-nil/element` case prints one `I` and three
`called` markers across two comparisons and one explicit call. An empty
slot raises `Function pointer is nil` at 7:15.

### 14.5 Subrange assignments

The pin's [ReadType alternatives](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L10894-L10901)
exclude numeric types written as ranges. At the `1` of `type T = 1..10;`
the [type-name fallback](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L10996-L11051)
reports `Type expected`. This source comparison provides no evidence for
rejecting an assignment earlier in the go-dws extension. The [existing
semantic tests](../../internal/semantic/subrange_test.go) remain unchanged.

[TestSubrangeAssignment](../../pkg/dwscript/subrange_test.go) compiles
and runs both `var v: T := expr` and `v := expr` in both checked modes.
Inputs are a literal `N`, `const K = N + 1 - 1`, an Integer parameter and
an Integer variable. All four sources compile for every value tested.

| Input | Initializer | Assignment starting at 5 |
| --- | --- | --- |
| 1 or 10 | Stores the input | Stores the input |
| 0 or 11 | Runtime range error at `var` | Runtime range error at `v`, still 5 |
| 4294967297 or −4294967295 | Same range error | Same range error, still 5 |

On Linux 386 both wide values could narrow to 1 before validation.
The check now uses the full Integer, with matching messages and positions
on 386 and amd64. For example, the literal assignment gives `value 11 is
out of range for type T (1..10) [line: 4, column: 5]`. The parameter case
adds `in Apply` and reports line 6, column 5.

`TestSubrangeStorage` also reproduced a `var` parameter, field or array
write that stored 11, and an Integer copy that still shared the source's
bounds and value. The evaluator checks the destination before replacing
its binding. A failed second write through `var` now preserves 10. Assigning
to a copy leaves the original alone. The VM probe `type T = 1..10; var d:
T := 1; Print(d);` still stops at `TypeDeclaration not lowered` at 1:1.

Review also reproduced an error on the first valid class variable write
and unchecked assignments to implicit fields inside class and record
methods. Subrange storage now starts at the lower bound in each case.
The [storage tests](../../pkg/dwscript/subrange_test.go) check `1111` for
a record field, instance field, static array element and newly grown
dynamic array element. Each method preserves 5 after rejecting 11 at 6:7.
Raw Integer array literals such as `[1, 2]` still fail conversion to
`array of T` as they did before 14.5. A literal containing a `T` works.

### 14.6 Class invariants

The pin defines an [invariants token](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsTokenTypes.pas#L42)
and a [symbol](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L843-L850).
The word is absent from [reserved names](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsPascalTokenizer.pas#L80-L92)
and the [class member switch](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L9313-L9383).
Following the source for `type T = class invariants False; end;` gives
[`Colon ":" expected`](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L10335-L10341)
after the field name. `False` cannot start the next [name list](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L8736-L8744),
giving `Name expected`. There is no upstream class check to schedule.

With pedantic hints in both modes, the go-dws CLI accepted `invariants False;`,
`invariants 42 : Missing();` and `invariants Missing();`. Each constructed
object printed `True` from `Assigned(o)`. An empty condition still gives
`Expression expected`. In `invariants True; invariants False;` the second
`invariants` can now be an identifier. The [syntax check](../../internal/frontend/constant_contract_test.go)
retains `Name expected` at `False` and drops the earlier error on the identifier.
[TestClassInvariantExtension](../../pkg/dwscript/invariants_test.go)
prints `00BCfail00False1broken1` with the clause, matching the control without
it. Construction, an override calling its parent and a caught exception
leave both counters at zero. Explicit getter and message calls increment
them once each. [Lowering](../../internal/lower/contracts_test.go) returns
`class declaration not lowered` at 1:10 for the minimal class, with no module.

The valid `Invariants: Integer` field previously failed at the colon.
The parser now distinguishes fields from the clause and the AST prints
the plural keyword on a [round trip](../../internal/parser/class_members_test.go).
The [shared field case](../../internal/testutil/equivalence/cases.go) prints `42`.

### 14.7 Early construction of abstract descendants

The [pinned name reader](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L4909-L4923)
stops on an unknown name. go-dws predeclares top-level class names, so the
early form below is a go-dws extension. The comparison uses the later form,
[abstract.pas](../../testdata/fixtures/FailureScripts/abstract.pas) and
[its expected errors](../../testdata/fixtures/FailureScripts/abstract.txt).
The pinned compiler [checks the final class](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompilerUtils.pas#L337-L351)
and assigns the same [virtual slot](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L5678-L5724)
only to an override.

```pascal
var c := TC.Create;
type TB = class procedure Go; virtual; abstract; end;
type TC = class(TB) end;
```

The CLI ran with `--compile-only --diagnostics=plain --hints=pedantic`,
with and without `--dwscript-compatibility`. Both modes gave the same
results. The [frontend tests](../../internal/frontend/early_construction_test.go)
pin full messages, order and positions. Here `abstract` means `Error:
Trying to create an instance of an abstract class`.

| Construction site | Before | After |
| --- | --- | --- |
| First line above | Accepted | abstract at 1:13 |
| After both declarations | abstract at 3:13 | Same |
| `TC.Create()` or `new TC` first | Accepted | abstract at 1:10 |
| Explicit `TC = class abstract end` | abstract at 1:13 | Same |
| Child of an explicitly abstract base with no outstanding methods | Accepted | Same |
| After the base, before the child's concrete override | abstract at 2:13 | Accepted, `c.Go` prints `ok` |
| Between partial declarations with an override in the last part | abstract at 3:13 | Accepted |
| After child and forward parent, before parent's abstract method | Accepted | abstract at 3:13 |
| After a forward declaration of `TC` | Incomplete class, then inaccessible `Create` | Same |
| Cycle closed by `TB = class(TC)` | Incomplete `TC` at 3:15 | Same |
| One of two abstract overloads left open | Accepted | abstract at the call in either order |

The analyzer keeps the class identity and diagnostic position until all
required declarations are complete. A stop in an earlier deferred body
can still prevent that completion. Calling a later method or reading a later
field still reports an inaccessible member. The earlier hints, method
overlap warning and compiler stop remain in source order.

The [pin restricts the compile-time check](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompilerUtils.pas#L482-L494)
to a constant class reference. For `var m: class of TC := TD` where `TD`
overrides `Go`, the evaluator previously printed `ok` before the declarations
and rejected the same call afterwards. [Both orders](../../pkg/dwscript/early_construction_test.go)
now print `ok` for `m.Create`, `m.Create()`, `new m` and `new (m)`. Assigning
`TC` to `m` raises a catchable error before initialization. This extends
the [go-dws runtime check](../decisions/known-divergences.md#working-controls)
to all construction paths. The shared dynamic case changed from `okcreated`
in compiled code to `okTrying to create an instance of an abstract class
[line: 8, column: 5]`. A factory in a separate unit prints `rejectTConcretereject`
for an explicitly abstract class, its concrete child and an unrelated class
with an unimplemented method.

### Phase 14 verification

The [interpreter checks](../../CONTRIBUTING.md#regression-checks) ran before
14.1, after each numbered item, after lint cleanup and after the
[review fixes](https://github.com/CWBudde/go-dws/commit/07e239bfb9c6bf1a5cb72dc9ebbe2a87f3876303).
All ten runs passed the per-file baseline check. The Go and CLI reports
agreed on all 41 in-scope categories each time. Of 1,821 inputs, 1,793 passed,
26 were skipped and the same two [string cases](../decisions/known-divergences.md#fixtures-that-cannot-pass-as-written)
failed, `SimpleScripts/for_in_str` and `SimpleScripts/for_in_str2`.
No baseline or fixture was changed.

Both Linux widths passed the focused tests with CGO disabled. The full
suite passed all 58 packages with tests on Go 1.26.8 and again under the
race detector on Go 1.24.13. `go vet ./...` and the lint check against the
start of the phase were clean. The following commands reproduce the main
language and shared backend checks from the repository root.

```sh
go test -count=1 ./internal/types ./internal/semantic ./internal/frontend ./internal/interp ./internal/lower ./pkg/dwscript
for arch in 386 amd64; do
  GOOS=linux GOARCH="$arch" CGO_ENABLED=0 go test -count=1 \
    -run 'SizeOf|VariantSlots|Subrange|TestValidateRange|CallbackNil|ClassInvariant|InvariantsIdentifier|EarlyConstruction|ClassConstruction|AbstractConstructor|ConstructorOverride' \
    ./internal/types ./internal/semantic ./internal/frontend ./internal/interp ./internal/lower ./pkg/ast ./pkg/dwscript
done
go test -count=1 -tags llvm -run '^Test(BackendOperations|BytecodeOperations|OperationEquivalence|BackendOperationsLLVM)$' ./cmd/backend-report ./cmd/dwscript
```

Every Phase 14 operation ran on each applicable path. The scalar IR
executor checks the unevaluated operand and the missing-name error.
Aggregate cases run on the evaluator and compiled targets. The shared
suite skipped two unrelated host-file operations on each target without
a writable host filesystem (IR, both JS profiles, Wasm and LLVM).

The [backend fixture checks](../decisions/compiler-backends.md#running-backend-fixtures)
passed their existing thresholds with Go 1.24.13, Node 22.22.1 and Clang
21.1.8 on Linux amd64. These counts include earlier mismatches and
unsupported programs. They are separate from the interpreter score.

| Target | Suites | Inputs | Passed | Failed | Skipped |
| --- | ---: | ---: | ---: | ---: | ---: |
| Scalar IR | 6 | 684 | 174 | 508 | 2 |
| VM | 16 | 978 | 973 | 3 | 2 |
| Reloaded DWC | 16 | 978 | 973 | 3 | 2 |
| JavaScript | 16 | 975 | 939 | 36 | 0 |
| JavaScript DWScript profile | 16 | 975 | 948 | 27 | 0 |
| Wasm | 16 | 978 | 951 | 25 | 2 |
| Native LLVM | 16 | 978 | 969 | 7 | 2 |

The IR sample covers Algorithms, BuildScripts, FunctionsMath, FunctionsString,
OverloadsPass and SimpleScripts with `--category` and `--check`. The other
targets used `--corpus --check --list-fails`. The final review fixes left
these counts and the reported failing filenames unchanged.

## Phase 15. Callable signatures and overloads

The [completed checklist](https://github.com/CWBudde/go-dws/blob/9e73ed7a12b3a3f31214910facc4432e92192016/PLAN.md#phase-15-callable-signatures-and-overloads)
links each item to its implementation. The checks use the public compiler
and engine in default and DWScript compatibility modes. The reference is
the [pinned DWScript source](https://github.com/EricGrange/DWScript/tree/1dbf8a90329cc3f2638516e89c0668f916c1ddb9)
and upstream fixtures. No Delphi compiler was available. The
[verification results](#phase-15-verification) separate the interpreter
and backend reports.

### 15.1 Helper implementations

With only `H.Pick(Integer)` implemented, compilation previously succeeded.
[HelperImplementationBySignature](../../internal/frontend/helper_implementation_test.go)
now gets `Method "Pick" of class "H" not implemented` at 3:12. Implementing
only the String overload moves the error to 2:12. Omitting both gives
both errors in that order. A duplicate Integer body reports
`There is already a method with name "Pick"` at 6:29 and leaves the String
declaration pending. Mixed case, reversed bodies and the
[guide example](../guide/helpers.md#overloaded-implementations) work
(`answer=7`). Inline, empty, abstract and external declarations need no
additional body. A compiler stop skips the final check.

The analyzer now uses the same ordered list as classes and records, with an
entry for each pending signature. This follows [CheckMethodsImplemented](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L3113-L3144)
and [ReadProcBody](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L4043-L4052).
Twenty shuffled runs gave the same complete diagnostics with pedantic hints.

### 15.2 Callable default validation

[The parameter matrix](../../internal/frontend/required_default_test.go)
compiles eleven forms in both modes. The routine already rejected
`a: Float = Random`. A procedure pointer accepted it, as did helper,
record and anonymous function declarations. The procedure pointer now
reports `Constant expression expected` at 1:37. Grouped initializers are
checked once in the declaring scope following [ReadParams](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L12447-L12484).
On line two, `a,b: Float = Random; c,d: Integer)` reports a nonconstant
at column 20 and a missing default at 34. `a,b: Integer = 1.5` reports
the type error at 14. `a,b: array of const` requires `const` at 15,
while `const a,b: array of const` and `a,b: array of Variant` compile.

Tests include legacy pointer hints, nested signatures, modified defaults,
unit interfaces and implementations, and both forms of helper call after a
rejected default. [Operator operands](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L4377-L4383)
are types. The routine after `uses` gets normal validation. The parser now
accepts the same [anonymous procedure](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L11950-L11953)
syntax as the existing filter reader. Its body is checked and the printer
preserves the header. [Runtime controls](../../pkg/dwscript/callable_defaults_test.go)
print `8` after printing and recompiling, and `77899` for two member
constants plus an explicit argument from the caller.

### 15.3 Composite defaults and declaration scope

An ordinary forward with `x: T = [1,2]` used to accept a body with
`x: T = [2,1]` and run it with the replacement. [The comparison tests](../../internal/frontend/composite_defaults_test.go)
now report `Parameter 0 (x) - default value at implementation does not match declaration or forward`
at 3:31. The tests exercise omission, addition, equivalent repetition and
replacement across ordinary forwards, classes, records, helpers and units.
They cover named constants, aliases, a changed nested element, empty values,
field order and case, zero fields and set ranges. The compiler compares
data captured at declaration time. A repeated expression must fold successfully to compare equal. [Range merging](../../internal/types/ordinal_range_test.go)
also covers both limits of Integer without expanding the set.

[ReadProcDecl](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L3405-L3430)
makes interface routines forwards. [CheckParams](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L13223-L13231)
compares repeated defaults by [SameParam](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L6757-L6769).
The previous [unit control](../../internal/lower/unit_defaults_test.go)
accepted `Different(x: Integer = 9)` for a public 7. Checked compilation
now reports the mismatch at 6:38, retaining the body literal. Unchecked
calls still print 7 and 2. A named public 7 and a repeated literal 7
compile and execute through both evaluators, IR and Node.

The evaluator now supplies the declared type to anonymous record
initializers. Lowering uses the owner's constants when building each default
and prepares helper defaults from the original header. [GenerateParam](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L12337-L12345)
initializes an empty array default with the target type's zero data. The
pinned `SameParam` also permits different data for a dynamic-array parameter
after alias resolution. The original declaration supplies that argument.
Four [shared operations](../../internal/testutil/equivalence/defaults.go)
print `7070998` after mutating a previous argument, `6788994` for member,
caller and global constants, `7799` for an imported unit and `000078` for
two fresh zero arrays and two repeated dynamic-array initializers. All pass
twice on the API, CLI, bytecode, reloaded bytecode, both JavaScript targets,
WebAssembly and LLVM. The guide example prints 7 then 99 in both modes.

### 15.4 Exact overload declarations and typed references

For `procedure P(x: Integer=1); overload; forward;`, changing only `x` to
`y`, adding `type` or replacing 1 with 2 used to consume the declaration.
[The matrix](../../internal/frontend/exact_overload_test.go) checks the
entire diagnostic stream in both modes with pedantic hints. An unmarked
mismatch now reports the missing directive at 2:1, then the pending forward
at 1:11. Marking the renamed body `overload` produces ambiguity at 2:1,
then the same pending forward. Changing only the result also conflicts.
A nested routine or a new overload with distinct parameter types leaves
only the pending forward. Omitting the default, changing case or repeating
`2-1` works. A rejected body cannot consume a later correct implementation
or its String sibling. This covers imported unit headers and class, record
and helper overloads. Class recovery for an unrelated parameter list
preserves the full `OverloadsFail/overload_missing` diagnostic sequence.

The pinned source checks the [lexical level](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L9774-L9786),
[routine kind, result and parameters](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L4563-L4580)
and [parameter names, modes and options](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L6662-L6670).
The two older controls that allowed renaming now check a rejected rename
and a case-only change. The existing directional-default and result-conflict
tests pass. Twenty shuffled runs produced the same outcomes.

[WrapUpFunctionRead](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7680-L7704)
can supply a delegate signature to [ResolveOverload](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7353-L7367).
An ordinary `Pick(1)` still selects Integer even when String is expected.
A Float callback previously lost the selection at `@Pick` or left the
destination undeclared. During testing the evaluator still printed `6f6`
where compiled targets printed `ff6`. The checked binding now identifies a
reference and keeps the selected implementation across grouping, local
captures, implicit receivers, class methods and unit qualification.
[The four shared cases](../../internal/testutil/equivalence/overloads.go)
print `ff6ffff`, `ff567ff`, `TT3` and `uu3uu` twice on each backend.
Local captures print `ll5mm5` in default mode. Compatibility mode retains
its local-delegate diagnostic. The guide example prints `f6` in both modes.

### 15.5 Inherited constructor selection

The [guide example](../guide/dwscript-features.md#classes) with two empty
subclasses prints `778`. With `overload` the original implementation
accepted `C.Create` and `C.Create(8)` but rejected `C.Create()` at 7:3.
It also rejected `new C`, `new C()` and the corresponding metaclass calls.
All twelve [call sites](../../internal/frontend/constructor_selection_test.go)
now bind the same original default and out-of-line body. Omitting `overload`
gives the same output. Removing `= 7` prints just `8`, matching the
[upstream parameterless fallback](../../testdata/fixtures/OverloadsPass/overload_constructor.pas).

The pinned compiler declares [TObject.Create](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L15056-L15060)
once, [collects visible overloads](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7251-L7272)
and [ranks declaring classes after arguments](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7463-L7494).
The port now retains that owner through inherited views and no longer adds
a new zero-argument body on each class or named constructor. Two empty-call
signatures on the same class are a [declaration conflict](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L4530-L4558)
at 3:3, in either order. The [inherited reader](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L4795-L4797)
checks a single unmarked `Build(Integer)` against its argument. Two older tests
assumed a generated overload. They now cover both the argument position for
an unmarked declaration and the member position for a marked one.
[FindDefaultConstructor](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L5896-L5922)
prefers a local default, then a local Create, before searching the parent.
Explicit `.Create()` stays distinct from `new`.

Ten [execution cases](../../internal/testutil/equivalence/constructors.go)
run in both checked modes and twice on each backend. The inherited and
derived-default cases print `778778778778/12`, the explicit zero-argument
child `zz8zz8zz8zz8/12` and the implicit fallback `8888/4`. The overloaded
parent case prints `777s8/5`, a tied nonempty call `7b89b89b83f8/6`, the
out-of-line case `7778`, virtual dispatch `b7b7b7b7b9b9` and the named
default `5a5cc`. The metaclass expression and supplied argument run once
per use (`m7mn8/2`). The focused checks passed 20 shuffled runs.

### 15.6 Helper receivers and declaration ownership

The [input matrix](../../internal/frontend/helper_overload_ownership_test.go)
uses pedantic diagnostics in both checked modes. The expected results below
come from reading the pinned source. A local Delphi compiler was unavailable. The [member reader](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L5992-L6018)
enters [ReadTypeHelper](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L14821-L14906)
before native metatype dispatch. [FindLocal](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L6966-L6994)
and [sorted insertion](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L7419-L7443)
use the same midpoint. Each [method declaration](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L3680-L3685)
searches before insertion. With only two `Pick` entries this finds the
second declaration. With three it finds the middle declaration. Other
member names participate in that search.

For `T`, pair instance `Pick(Integer)`, class `Pick(String)` and static
`Pick(Boolean)` in each order. Calling `o.Pick` with the first declaration's
argument used to succeed in all six cases. Now each reports only no matching
overload at 7:3. A type call through an initial instance member reports
class method or constructor expected there. A type call through the class
or static member succeeds. [TOverloadedExpr](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsExprs.pas#L7551-L7574)
inserts one receiver according to the initial member. It [transfers those arguments](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsExprs.pas#L7594-L7639)
to the selected declaration. A [lexical call](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7143-L7170)
uses the body's Self. Hence the instance body `Apply` calling `Pick('x')`
in the instance/class pair has no match at 5:25 and `Pick(1)` succeeds.

The same lookup applies to a [record type value](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L5261-L5267).
The older class-first `R.Pick(1)` control missed the initial instance method.
It gets the receiver error followed by no match at 6:3, while `R.Pick('a')`
gets just the receiver error. Reverse the declarations or use `H.Pick(R,1)`
and the class overload runs. [CreateSelfParameter](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L9652-L9673)
supplies no Self to a primitive class method. The former positive control now
uses a class target, with a separate primitive unknown-name error at 3:66.

[Helper eligibility](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L9696-L9707),
[target distance](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L3303-L3310)
and [local-before-import enumeration](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L7182-L7195)
explain three earlier failures. Derived targets missed base helpers, strict
Integer helpers leaked onto aliases, and imported declarations could replace
local ones. The strict alias and underlying controls now reject `Pick` at
6:3, the strict ancestor at 7:3. Ordinary inheritance and explicit calls
succeed. A closer helper cannot borrow another's overload (10:3).
[Ordinal casts](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L14558-L14580)
retain their alias. An imported and local `H` on Integer used to print
`ISI` and fail lowering. Runtime registration and call selection now preserve
the declaring AST even for equal names and targets.

The [17 shared scripts](../../internal/testutil/equivalence/helper_owners.go)
run through the public engine in both modes and twice on each backend.
The two three-way orders print `CTCTITCTS`, the two lexical bodies `ITCTIT`
and `CTITCT`, written Self `ITSITIT`, receiver as argument `97z7x3a` and
dynamic class as argument `C3B1CaC2`. Derived and imported base helpers
both print `ISSS`, the closer child `CSSI`, local and same-name shadows
`LSS` and `LSL`, alias and fallback `AIIA` and `3`, metaclass `MSM`,
class Self `CBCC` and the callback parameter `LI`. The [guide](../guide/helpers.md#method-resolution-priority)
prints `basebase`. The [parent-helper extension](../../pkg/dwscript/helper_owners_test.go)
prints `KSI` in the evaluator and rejects borrowing a hidden overload at
8:3. [ReadHelperDecl](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L10429-L10441)
has no parent syntax. These two extension checks carry no upstream or
compiled-backend claim.
The ownership checks passed 20 shuffled runs. Both fixture runners retained
all 150 named cases and the same two known string differences.

### 15.7 Helper ranking and argument context

Before changing shared costs, the ordinary, method, constructor and helper
overload controls passed. New [ranking scripts](../../internal/testutil/equivalence/helper_ranking.go)
rejected the Integer/Float choice for `v: Variant := 1` and printed `IIBB`
for the boxing probe. [ResolveOverload](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7375-L7458)
charges 256 for Variant to Integer, 1 for other compatible reads, 128 for
scalar boxing and 256 for class or interface boxing.
[Variant compatibility](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L6376-L6392)
excludes arrays and callbacks as destinations. Without that check the
array and callback overloads both beat Integer (`AF`). The port retains
its one-way metatype and value-returning routine boxing controls.
[Empty literals](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L8092-L8099)
rank as zero-length static arrays. An element conversion cannot break
a tie for `[]`.

[Equal scores](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7472-L7495)
favor the deeper declaring class. Equal helper candidates retain the
first visited member and produce an ambiguity hint. The
[enumerator](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L7525-L7547)
walks the sorted table backwards. With pedantic hints the tied `Pick`
calls in [helper_ranking_test.go](../../internal/frontend/helper_ranking_test.go)
report one hint each at 4:25, 7:3 and 8:3. With hints disabled they
report nothing. The two declaration orders print `AAAB` and `BBAB`.
The Variant probes print `IFFFF` in both orders, `IFVVV` with a third
exact overload, `VIFB` for boxing and `Ii` for restricted conversions.
The ordinary routine and method pair prints `IFFiff`, inherited methods
and separately owned helpers `babBAA`, and the [guide](../guide/helpers.md#choosing-an-overload)
`IFF`. A Variant passed to an array or callback and an array passed to
a Variant now report no match at 8:3, 9:3 and 10:3. Scalar boxing succeeds.

[ExpectedArg](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsExprs.pas#L7998-L8014)
and [ReadParams](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L12418-L12433)
supply an agreed callback type or stop at a missing colon (8:16).
The [argument scripts](../../internal/testutil/equivalence/helper_arguments.go)
print `688101214` for shared callbacks, `ISI` with conflicting signatures,
`I0S0` for shared nil and array types and `ABIS` for unrelated classes and
arrays (previously `ABSS`). The ambiguous `nil` callback gives a hint at
8:3, the two `[]` calls at 6:3 and 7:3. The typed controls have no hints.
As in [overload_ambiguous_delegate](../../testdata/fixtures/OverloadsPass/overload_ambiguous_delegate.pas),
`Fn`, `@Fn` and `Fn()` with a competing value overload give `IFI`, formerly
`FFI`. Without a common delegate type, [WrapUpFunctionRead](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7680-L7704)
treats a bare routine as a call. A missing argument at 9:8 or a failed
overload at 10:8 precedes the outer mismatch at column 3. In a common
slot, `Inner` at 8:10 and `Other` at 8:29 precede `Take` at 8:3.

One narrower case remains unverified. Append `n.Pick(@Fn);` to the
`overloaded` input in [TestCompile_HelperRankingCallbackErrors](../../internal/frontend/helper_ranking_test.go).
Both `Fn` and `Pick` have two signatures. With pedantic hints and no
target type, both compiler modes give these messages in order.

```text
Syntax Error: unexpected "@" [line: 10, column: 8]
Syntax Error: There is no overloaded version of "Pick" that can be called with these arguments [line: 10, column: 3]
```

[ReadAt](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L11828-L11856)
asks for any routine and the [reference](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsExprs.pas#L5698-L5702)
keeps the initial symbol. [FindLocal](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L6966-L6994)
searches a [sorted table](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L7043-L7074)
where equal names can exchange places. We could not establish which global
overload would be captured for this program. This specific reading is
unchanged. Both `var cb:F := @Fn; n.Pick(cb);` and its `G` equivalent
compile without diagnostics and select the requested signature.

[Receiver creation](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompilerUtils.pas#L574-L590)
discards a static receiver. The unused case now prints `IS0` instead
of `RIS0`. Lowering previously treated a lazy argument as its thunk in
arithmetic. Sharing the ordinary parameter binder gives `RILL8RILL17RILL26156`,
one receiver and index per call, two lazy reads and three writes to the
same slot. All 16 execution cases passed in both checked modes and in
the shared backend tests including LLVM. The ranking and diagnostic tests
passed 20 shuffled runs.
The final phase checks passed, both runners retained all 150 named cases
and the two intentional string differences, and changed-line lint was clean.

### 15.8 Callable members and callback defaults

[func_ptr3](../../testdata/fixtures/SimpleScripts/func_ptr3.pas) covers record
and class fields and a property. A doubling function in `r.cb` still returns
6 for `r.cb(3)`. The pinned [member reader](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L6039-L6061)
reads a field or property before [ReadSymbol](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L5748-L5763)
invokes the result. [GetFuncExpr](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L1463-L1472)
uses the current token position. Previously the direct call could point
at the dot, skip nested errors or try to invoke a method named `cb`.
The [diagnostic matrix](../../internal/frontend/callable_member_test.go)
checks both modes with pedantic hints. A record field, class field, record
or class property, interface property and inherited interface property give
the same missing argument at 4:11, excess argument at 5:12, grouped omission
at 6:13, Boolean argument 0 at 7:12, casing hint at 8:9 and omission at 9:3.
Child errors at 5:16 and 5:26 precede the excess argument at 5:11.
A private field or write-only property reports its own error at 4:9.

The original [23 shared scripts](../../internal/testutil/equivalence/callable_members.go)
exercise the checked API and CLI, bytecode and reload, both JavaScript profiles,
WebAssembly and LLVM. A global used to mask the selected callback inside a
class. The direct, grouped, saved, local and implicit receiver combinations
now print `69810686696` for all five storage forms and `6666969` with an
earlier global and a local variable. [ReadAt](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L11828-L11856)
preserves an existing callback. Three saved references survive reassignment
(`68109`), the interface property prints `69`, and a captured interface
method survives clearing its source variable (`6810`). Calling a nil field
raises `Function pointer is nil` at 6:9 or 7:11 for the grouped call, and
at 19:9 through an interface. No-argument callbacks print `1111`, shared
class and record variables `6699`. `RGA6G9RG9` shows one receiver and getter
before the argument changes the callback, including a bare receiver on the
last call. [ReadName](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L4899-L4907)
checks special names first. Explicit `Ord(1.5)` methods and bare `Ord('A')`
now coexist (`1226566676768`). A bare `Ord(1.5)` in a method gives
`Invalid Operands` at 6:14.

A missing argument previously failed even when the pointer type supplied
a default. [TFuncPtrExpr](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsExprs.pas#L5763-L5781)
uses the declared pointer type. [TypeCheckArguments](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompilerUtils.pas#L664-L675)
completes its missing arguments from that signature. The checked call
retains a snapshot of the folded values while the original declaration
keeps its source expressions. Required, partial and excess calls still
report errors at 9:10, 9:24 and 9:38. With a declaration default of 7,
implementation default of 3 and local constant of 99, the explicit and
implicit calls print `1414141414141661414`. Fresh arrays give `170270394`,
record and set literals `7TrueFalse`, named composites `7True4` (previously
`9False6`), a unit signature `14` and inferred routines `681012`. The
[guide example](../guide/lambdas.md#calling-a-stored-callback) prints 6,
8, 14 and 6 on separate lines in both modes and bytecode. The focused
tests passed 20 shuffled runs. Both fixture runners retained the same
150 named passes, two known string differences and 26 skips.

### Phase 15 review fixes

The [default argument tests](../../internal/testutil/equivalence/defaults.go)
now include three cases from review. The checker records each folded
default with its declaration. Both the evaluator and lowering use that
value for a direct call and a saved reference.

- With a global `N=9`, an inherited `N=7` and a later subclass's `N=5`,
  `defaults/inherited-constant` printed `59559` in the evaluator and `79559`
  in compiled code. Both print `77559`. A derived signature can see a
  [protected constant](../../internal/frontend/composite_defaults_test.go)
  while a private one stays inaccessible.
- `defaults/nested-storage` compares `(n:1;a:[])` with `(n:1;a:[0,0])`.
  Both passed comparison but the nested empty array failed at execution
  and lowering. Each omitted argument now owns a fresh two-element array.
  Mutating it on every call gives `100200100200`.
- `defaults/enum-field` uses [TEnumerationSymbol.DefaultValue](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L8531-L8543).
  Omitting a field compares equal to naming the first member and differs
  from naming the second. The first ordinals are 0 and 2. A direct call,
  a callback and a typed record argument together print `102202314`.

In the [inherited ranking test](../../internal/testutil/equivalence/helper_ranking.go)
the implicit `Choose` previously reported no match at 6:39. It now uses
the same declaring class as `Self.Choose`. A Float in the second slot
selects the base method. The three calls print `bba`. An overload that accepts a
[method pointer as a Variant](../../internal/semantic/writable_arguments_test.go)
keeps the supplied pointer during the final argument check.

Six more [callback scripts](../../internal/testutil/equivalence/callable_members.go)
bring that group to 29. [ReadInstr](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L4688-L4694)
and [ReadArguments](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7777-L7791)
invoke a stored callback in a statement and when a value is expected.
[Print](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsResultFunctions.pas#L53-L56) supplies a Variant
for its [first argument](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsExprs.pas#L5089-L5094).
The two bare-call scripts now print `HHH7H7H7H4H4` and `777`. A required
argument gives `More arguments expected` at 4:5, 5:7, 6:11, 7:13, 9:3
and 11:3 in the [grouping test](../../internal/frontend/callable_member_test.go).
An unchecked local call also reports its arity error without a panic.

A callback accepting a lazy argument now reads it once per use in
compiled code, including anonymous functions (`AA6AA6AA6AA6`).
An intervening `var` write is visible to the second read (`74`).
A `const` record works as a literal or a variable (`68`). Calling
through a returned record evaluates the receiver once with or without
explicit parentheses (`R6R8`).

[FindStructMember](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L13283-L13290)
checks visibility [before reading a property](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L6020-L6056).
Both [class](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L9337-L9345)
and [record](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L10173-L10175)
properties have their own visibility. External direct, grouped and `@`
reads of a private callback property now fail at 4:9, 5:10 and 6:16.
A derived class can call a protected property that fails externally at
5:9. A public property can still expose a private field.

The [filter language tests](../../internal/filter/include_test.go) now
check anonymous procedures in ordinary code and both filter modes. The
ordinary language accepts them under the same [upstream rule](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L11950-L11953)
as in 15.2.

### Phase 15 verification

The [interpreter checks](../../CONTRIBUTING.md#regression-checks) ran at
[the starting commit](https://github.com/CWBudde/go-dws/commit/afd25e241b5ccb64196414cfee22364c673ce2de),
after each numbered item and after the
[review fixes](https://github.com/CWBudde/go-dws/commit/f52885f2b213a6d8940f21e80302969f9618a45e).
The Go and CLI reports agreed on counts and failure names in all 41
in-scope categories. Of 1,821 inputs, 1,793 passed, 26 were skipped
and the two [documented string cases](../decisions/known-divergences.md#fixtures-that-cannot-pass-as-written)
failed, `SimpleScripts/for_in_str` and `SimpleScripts/for_in_str2`.
All 150 required names matched the files, source manifest and pass
manifest. No fixture, baseline or generated status file changed.

| Suites | Pass suite matched | Fail suite matched | Skipped |
| --- | ---: | ---: | ---: |
| Helpers | 27 | 18 | 0 |
| Overloads | 39 | 14 | 0 |
| Interfaces | 33 | 19 | 0 |

All 87 focused tests passed on Linux 386 and amd64 with CGO disabled.
Twenty shuffled repetitions on amd64 kept the same ordered diagnostics,
including the checks in both language modes. The full suite passed all
58 packages with tests on Go 1.26.8 and under the race detector on Go
1.24.13. Formatting, `go mod tidy -diff`, `go vet ./...` and lint against
the starting commit passed. The browser checks matched 10 HTML outputs,
57 JS outputs in each of two modes and five diagnostic lists. The Wasm
unit tests and five Node smoke suites also passed.

```sh
go test -count=1 ./internal/frontend ./internal/semantic ./internal/interp ./internal/lower ./pkg/dwscript
checks="^Test(Compile_(CallableMember|OrdOperands|CompositeDefault|Default(Class|Implementation|\
Parameter)|ImportedParameter|ConstructorSelection|ExactOverload|Overload(Reference|\
ReturnType|Simple)|ForwardDefaultDirection|Helper|RecordHelper)|UnitChangedDefault|\
FunctionPointerType_Defaults|MergeOrdinalRanges|BestOverloadsWithStorage_OmittedArguments|\
SemanticInfo_(StoredCallback|ParameterDefault)|MemberDefaultLocalConstant|\
AnonymousProcedureDefaultSource|CompositeDefault|CallableMembers|ConstructorSelection|\
OverloadReferences|Helper(Owners|Ranking)|ParentHelperOverloadOwnership|\
FilterAnonymousProcedure|AssignmentCallReading_UncheckedLocalName|\
WritableArgumentCompatibility)"
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go test -count=20 -shuffle=on -run "$checks" \
  ./internal/frontend ./internal/semantic ./internal/interp/evaluator ./internal/filter \
  ./internal/lower ./pkg/ast ./pkg/dwscript ./internal/types
go test -count=1 -tags llvm -run '^Test(BackendOperations|BytecodeOperations|OperationEquivalence|BackendOperationsLLVM)$' ./cmd/backend-report ./cmd/dwscript
```

All 84 [shared cases](../../internal/testutil/equivalence/cases.go) ran
on the API, CLI, checked evaluator, VM, DWC reload, both JavaScript profiles,
Wasm and native LLVM. They cover seven defaults, four typed references,
ten constructors, 17 helper owner cases, ten ranking cases, seven argument
contexts and 29 stored callbacks. The scalar IR executor runs its own
subset. An unresolved comparison in [15.7](#157-helper-ranking-and-argument-context)
contributes no pass.

The separate [backend fixture checks](../decisions/compiler-backends.md#running-backend-fixtures)
met all existing thresholds on Linux amd64 with Go 1.24.13, Node 22.22.1
and Clang 21.1.8. The review fixes left the counts, execution and diagnostic
breakdown and failing filenames unchanged. The two middle result columns
count successful executions and matching compiler diagnostics respectively.

| Target | Suites | Inputs | Executions | Diagnostics | Failed | Skipped |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Scalar IR | 6 | 684 | 161 | 13 | 508 | 2 |
| VM | 16 | 978 | 960 | 13 | 3 | 2 |
| Reloaded DWC | 16 | 978 | 960 | 13 | 3 | 2 |
| JavaScript | 16 | 975 | 922 | 17 | 36 | 0 |
| JavaScript DWScript profile | 16 | 975 | 935 | 13 | 27 | 0 |
| Wasm | 16 | 978 | 938 | 13 | 25 | 2 |
| Native LLVM | 16 | 978 | 956 | 13 | 7 | 2 |

IR ran Algorithms, BuildScripts, FunctionsMath, FunctionsString,
OverloadsPass and SimpleScripts with `--category NAME --check --list-fails`.
The other profiles used `--corpus --check --list-fails`.

## Phase 16. Indexed records and property calls

The [completed checklist](https://github.com/CWBudde/go-dws/blob/b06c982c39ecdbd5b64468c44bf6e4cd185c139b/PLAN.md#phase-16-indexed-records-and-property-calls)
links each of the nine items to its implementation. The comparisons use
the [pinned DWScript source](https://github.com/EricGrange/DWScript/tree/1dbf8a90329cc3f2638516e89c0668f916c1ddb9)
and upstream fixtures. No Delphi compiler was available. Unless stated
otherwise the tests use both the default and DWScript compatibility modes.
The [review fixes](#phase-16-review-fixes) add further cases to the
[verification results](#phase-16-verification).

### 16.1 Record index arguments

[RecordIndexReads](../../internal/testutil/equivalence/record_indices.go)
started with `Array expected` at 7:12 on `r.P[i]`. Supplying six arguments
to the default getter produced five `Too many indices` errors. The class
control already printed `4455`. The record type receiver printed `4343`
because it passed copies of the indices. Resolving the declarations first
revealed the same lost update on instances and a missing method on inline
records.

A checked [binding](../../pkg/ast/metadata.go) now identifies the receiver,
record declaration, property and operands of one bracket group. The
evaluator and SSA carry addresses through both calls for `var` indices.
Inline and anonymous values keep their own methods. In default and
compatibility modes, the named, inline and anonymous scripts print `4`,
`4`, `5` and `5` on separate lines, starting from 3. The alias and static
cases print `4455`. The grouped test prints `50`, `77`, `34` and `89`.
All six traces matched on the compiled targets.

[Argument checks](../../internal/frontend/record_indices_test.go) cover both
modes and all three declaration forms. Missing, empty or short lists report
`More arguments expected`. Extra arguments, a Boolean in an Integer slot,
a literal, a constant and a computed `var` argument are rejected. The last
three name the getter parameter `actual`. The first regression run caught
a changed error on [record_default_property_index_type](../../testdata/fixtures/FailureScripts/record_default_property_index_type.pas).
A value index of the wrong type again reports `Array index expected "Integer" but got "String"`
at the operand, 13:11. The named fixture and `TestRecordDefaultPropertyIndexType`
pass with their original expectations.

### 16.2 Capture indexed write targets

[RecordIndexWrites and IndexCompounds](../../internal/testutil/equivalence/record_indices.go)
caught the RHS running before a failed index, a missing default argument and
a class compound setter updating a copy (`RIJGVS19`, `3`, `100`). The
[evaluator](../../internal/interp/evaluator/property_index_target.go)
captures each receiver and each index once. It reuses the locations across
a compound getter and setter. The [checker](../../internal/semantic/record_meta.go)
now validates the selected writer, including its own parameter names.

Both named and default writes print `RCIJVS12`, `1`, `5`, `100` on
successive lines. The copy keeps 1. Replacing the receiver array still
writes 13 to the original element. A thrown index stops at `RCI!index`
and a bounds failure at `RCBcaught`. A thrown RHS stops at `RCIJ!value`.
None of these failures runs the setter. The class control prints `RIJVS12`,
`5`, `100`. The write-only record prints `104155`. Both modes agree.

The default mode prints `RCIJGVS20`, `1`, `6`, `100` on records and
`RIJGVS20`, `6`, `100` on classes for combined writes. Compatibility
mode rejects all four at `+=` with `Cannot use combined assignment on property`.
All 18 shared traces so far matched across the compiled targets.

### 16.3 Record expression scope and forwarding

[RecordIndexAccessors](../../internal/testutil/equivalence/record_indices.go)
started with `default property is write-only` for `P[3]` and
`default property read accessor 'Q' is not a method` after two forwards.
The SSA verifier caught a forwarded setter missing its indices. A local
`bias` then exposed a missing declaration-scope global in the compiled
accessor. The [pinned getter](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L9977-L10018)
and [setter](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L10057-L10096)
select the underlying symbol and give an expression its own parameters.

[Declaration checks](../../internal/semantic/record_property_declarations.go)
now check each expression once in record scope. Both engines use the checked
reader and writer separately. The [frontend tests](../../internal/frontend/record_indices_test.go)
pin circular names and `Self` expressions, wrong scope, missing accessors,
private access and the original parameter names in rejected calls.

In both modes the named, inline and anonymous cases print `469100`. The
first digit is `P[3]`. The private expression sees the global 2, printing
`G7`, `4`, `15` and the caller's `100`. Method forwarding prints `G44S66`,
static forwarding `46` and independent read/write chains `5910`. The
setter reading its own getter prints `910`. An exception in each accessor
preserves the index mutations, skips the failed field store and leaves
the next access usable (`fail1fail20844`).

### 16.4 Record declaration recovery

[TestCompile_RecordIndexRecovery](../../internal/frontend/record_indices_test.go)
compares named, inline and anonymous records with normal hints and symbol
dictionary diagnostics disabled, in both modes. The valid `array of Integer`
control and `Next[1]` compile cleanly. The old array reader consumed `]` or
`;` after `array of` and reported a second, spurious missing bracket. The old
inline declaration discarded the entire record at `1:8`. The anonymous
declaration lost the location and an earlier accessor error.

The [pinned parameter reader](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L12267-L12309)
calls [ReadType](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L10998-L11050)
again for [array elements](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7953-L7971).
The index reader now keeps the separator and recovers just the element
as Variant. The only syntax error is `Type expected` at 2:25 for `]`,
2:31 for the grouped `;` or 2:40 for the nested array. A named missing
element instead gives `Unknown name "Missing"` at 2:32. The
[metadata check](../../internal/semantic/record_index_declarations_test.go)
verifies both dimensions and the shared grouped type.

[All three forms](../../internal/semantic/record_property_declarations.go)
now keep a prior parameter mismatch and incompatible method at 3:46, report
the invalid property `Q` and its owner at 4:2 and type-check the following
`Next[True]` at 8:14 (named) or 7:14 (inline and anonymous). A later
malformed list instead ends with `Unknown name "MissingIndex"` at 5:31
and `"]" expected` at 5:32. A missing element immediately followed by `:`
reports both `Type expected` and `"]" expected` at 2:25. Both stops
suppress `Tail` and the following error directive.

### 16.5 Property calls and bracket groups

The [pinned compiler](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L5018-L5036)
uses Self for named properties inside a method. [ReadPropertyExpr](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L5419-L5483)
consumes a compatibility pair and one argument list. [ReadImplicitCall](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L5294-L5324)
and [ReadSymbol](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L5697-L5767)
handle implicit calls, default properties and later operations on the result.
The [frontend cases](../../internal/frontend/property_calls_test.go) record
the full ordered messages in both modes with normal hints and dictionary
diagnostics off. The [execution cases](../../internal/testutil/equivalence/property_calls.go)
also run on compiled paths.

Previously `Prop[3]` and a plain property failed with `Array expected` at 9:21.
They now agree with `Prop()[3]`, `Self.Prop[3]` and both inherited forms
(`G13`). Only a compatibility pair gives the hint at its opening parenthesis.
`Prop[3]()` stops with `Not a method` at 9:24. A default read prints `IG13`.
`Obj()[I(),J()]` stops at 11:10 with `Not a method`, replacing a generic
function error at the closing parenthesis. A returning function or function
variable prints `FIG13` for every named or default variant. Previously bare
receivers failed at `[` or at the next member.

A two-index getter used to accept both bracket spellings (`IJP31`). Now
`Obj.Grid[I()][J()]` gives `More arguments expected` at 11:15 followed by
`Array expected` at 11:20. A one-index array getter used to receive two
arguments at run time for both spellings. `Rows[I(),J()]` now reports
`Too many arguments` at 11:15 and `Rows[I()][J()]` prints `IRJ5` with or
without the compatibility pair. Exceptions stop the chain
(`BreceiverXindexIRJ5`). Calling a returned function prints `G3C8G5C12G7C16`
for the plain, compatibility and default reads together. All 36 shared
traces and both fixture comparisons passed.

### 16.6 Declared indices and the index directive

[ReadPropertyExpr](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L5419-L5483)
and [ReadPropertyWriteExpr](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L5500-L5563)
read the declared indices before invoking [ReadPropertyArrayAccessor](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L5633-L5658).
It appends the [typed constant](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L9745-L9754)
and then the assigned expression. [TypeCheckArguments](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompilerUtils.pas#L647-L676)
fills trailing defaults. [CheckPropertyFuncParams](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L9565-L9598)
compares modes and defaults only for the explicit indices. Named
[inherited access](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L4799-L4806)
passes the same read/write flag and Self.

Before this change `Self.P[3] := 4` printed `S374`, but `P[3] := 4` gave
`More arguments expected` and `Array expected` at 11:2 and 11:3. The
inherited variant gave `Array expected` at 11:13. A setter with `var v`
mutated a copy, leaving the caller at 8. `P[]` could compile with an
accessor default and fail at run time, while a write stopped at `]`.
String, Boolean and Float directives were rejected as non-integers.

The [checked binding](../../internal/semantic/property_binding.go)
now records the method owner and complete arguments for evaluation and
lowering. In [both modes](../../internal/testutil/equivalence/property_calls.go)
unqualified, default and inherited accesses print `S172S374S576G3710G279G178`.
Two explicit arguments, the constant 7 and the RHS print
`FIJG34714FIJVS3479IJG34714IJVS3479`. The `var` index and assigned
variable both retain storage (`G41-224S52-2959`). With `tag = 4` and
`v = 9` as defaults, `P[]` calls `Get(7,4)` and `P[] := 6` calls
`Put(7,6,9)`. The complete trace is `G3710S375G7411S769`.
An inherited caller shadowing the declaration constant prints `3747874759`.
The range cases retain 4294967296, -2147483649, `High(Integer)` and
`Low(Integer)` in both directions. String, Boolean and Float controls
print `1ab2abxyz`, `ababxyz` and `-35.5`.

[Complete diagnostics](../../internal/frontend/property_calls_test.go)
use normal hints and dictionary diagnostics off. For a flagged property
the bare read checks argument 0 at 11:14. The inherited compatibility
read hints at 11:19 then checks at 11:20. A wrong setter value is
argument 2 at 11:8, 11:3 or 11:13 for explicit, implicit or inherited
access. A `var` directive parameter rejects argument 1 at the read and
write. An accessor-only default on a declared parameter emits the detail
then summary at 4:47 and 4:57. A variable directive gives only
`Constant expression expected` at 5:42. Parser-only clients retain the
provisional empty-group error. Unchecked compilation resolves that ambiguity
without publishing a checked program or suppressing an ordinary array error.

### 16.7 Compatibility writes and returned callbacks

The [pinned reader](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L5421-L5435)
consumes `()` before choosing [write](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L5510-L5563)
or read. A [further pair](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L5748-L5762)
invokes the result. [Statements](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L4686-L4695)
and [value arguments](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7785-L7791)
may invoke the callback implicitly. [Assigned](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L14266-L14274)
tests the reference itself. These are source comparisons against the pinned
revision. [Cases and exact traces](../../internal/testutil/equivalence/property_calls.go)
run in Go and through the compiled operations suite.

Before the fix, `Obj.Prop() := V()` failed with `invalid assignment target`
at 14:12 and the indexed write failed member lookup at 13:5. The ordinary
controls printed `VS3G3` and `IVS23`. The [parser](../../internal/parser/assignments_test.go)
now retains a named empty pair. Binding rejects assignments to functions
and methods at `:=`. [Diagnostics in both modes](../../internal/frontend/property_calls_test.go)
with normal hints and dictionary diagnostics off pin the hint at 14:9 or
13:9, then any argument mismatch at the closing parenthesis. Writing an
inherited read-only property hints at 4:21 and reports the error at 4:22.
The implicit write-only read gives the hint at 3:26 and error at 3:27.
An ordinary non-callback property in call syntax reports the invalid
instruction at the member and stops at `(` before reaching operands.

Explicit, unqualified and inherited setters now call once. Returning
receivers and indexed writes print `FIVS23`. Failures before the setter
and a successful retry print `BobjFXargFIXargFIVS23`. Default combined
writes print `GVS3G3V6` and `FIGVS25`. In compatibility mode the errors
are at 14:12 and 14:49, or 13:15, after the corresponding hints.

A typed callback destination previously received an Integer for `Prop()`.
A second call stopped at its opening parenthesis. The reference, value
argument and explicit calls now print `GTrueC42GTrueC42GC42GC42GC42`.
Both parameterized forms print `GC8GIC6GIC6` together. An inherited result
also works as a callee. A nil reference is unassigned and calling it gives
`Function pointer is nil` at 12:21. A throwing getter skips the argument
and callback (`Ggetter`). Parser coverage rose to 5,104/6,440 (79.3%).

### 16.8 Property declaration visibility

The [pinned name reader](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L6004-L6056)
tries a [helper](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L14825-L14858)
before [ordinary lookup](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L13283-L13291).
[Member lookup](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L7564-L7611) skips hidden
declarations. Only a failed visible search retries without access restrictions
to diagnose the inaccessible member. The [inherited reader](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L4775-L4806)
starts with the immediate parent. [Promotion](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L9697-L9709)
constructs a property around existing accessors and declared indices.
[Specialization](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L5218-L5243) also copies the
deprecation message. Neither constructor carries the compatibility marker.
These comparisons use the pinned Pascal source and the existing
[implicit](../../internal/frontend/property_implicit_indexed_test.go) and
[inherited](../../internal/frontend/property_inherited_indexed_test.go) tests.

Before the change, `Base.One` called the descendant getter (`W20`) while
`Base.One()` called the selected one (`V10`). A private shadow printed
`D23D23T45W20W20` from outside the class, and the same-named class indexer
printed `B11B12S34S56` in place of the helper. [Execution cases](../../internal/testutil/equivalence/property_calls.go)
in both modes cover the following results with hints disabled.

| Program | Complete output |
| --- | --- |
| Base variable and inherited access | `D21D22B13S45W20V10BV21B16S78B16S78V10V10` |
| Private property inside and outside the class | `B13B13S45V10V10D21D22B13S45W20V10` |
| Same-named fields | `2522256575` |
| Promotion and specialization controls | `BB23B13S45` and `DG23D23G4S56` |
| Helper method, array property, indexed getter and setter | `H31H31`, `H31H32` and `H31H32J34J56` |
| All four forms of lookup in one program | `DG23H33H34G5S67` |
| Virtual indexer, hiding method and ordinary property | `31D22D23T45`, `M4B13B12` and `11B13` |
| Helper expression, writable index and scalar helper | `315`, `H32J353` and `H31H31J1J2` |
| Class receivers and class override | `V10V10V10V10B11B12W20S3S4S5S6T7` and `W20W20W20W20` |
| Nested helper class storage | `5` then `10` on separate lines, matching [the lowering control](../../internal/lower/helpers_test.go) |
| Throwing receiver on read and write | `RstopRstop` |

The [diagnostic cases](../../internal/frontend/property_calls_test.go) use
pedantic hints with dictionary diagnostics off in both modes. They assert
the complete ordered lists. For `Print(Obj.pROP()[True])`, an inaccessible
declaration reports visibility, spelling and deprecation at 9:11, the hint
at 9:15 and the type error at 9:16. A write-only reader stops before
`Missing`, reporting the reader at 9:16 and the bracket at 9:17. Through
a class name an unknown child at 9:20 suppresses both eligibility messages.
An ordinary helper property rejects `()` at 12:15. Promoted and specialized
pairs report missing arguments at column 11 and stop at column 15 on lines
8 and 7 respectively. The specialized case warns first. The inherited
private read warns at 7:53, hints at 7:57 and diagnoses the type at 7:58.
A [destroyed receiver](../../internal/testutil/equivalence/property_calls.go) reports `Object already destroyed` at 9:15 and 10:9.
A class accessor through a nil instance reports `Object not instantiated`
at 8:15 and 9:9. Neither reaches the index, value or accessor. The compiled
path previously evaluated these operands on a freed instance and located
the nil error on the receiver. The [class property fixture](../../testdata/fixtures/SimpleScripts/class_property.pas)
also caught that change at 69:4. Both engines now report 69:6. The existing
[nil instance controls](../../internal/interp/nil_property_chain_test.go)
still permit nonvirtual accessors that do not dereference `Self`.

**Static caller comparison.** In [the inherited test](../../internal/frontend/property_inherited_indexed_test.go)
a static `TChild.Read(Prop: Integer)` contains `inherited Prop()[Prop]` or
`inherited Prop[Prop]`. In both modes with normal hints and dictionary
diagnostics off, the first reports `cannot call property 'Prop' as a method`
at 7:17 and the second reports `Array expected` at 7:31. Removing `static`
from the declaration accepts the first with just the bracket hint at 7:31.
The pinned [static directive](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L4937-L4948)
clears `SelfSym`. [ReadInherited](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L4799-L4805)
passes that symbol into [CreateTyped](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCoreExprs.pas#L1869-L1877),
which immediately reads its type. This source path supplies no reliable
diagnostic for a missing `SelfSym`. The existing rejections remain unchanged.
This comparison establishes neither new static support nor a fixture gain.

### 16.9 Unchecked property execution and formatting

[The API tests](../../pkg/dwscript/property_calls_test.go) initially failed
on 81 of 87 unchecked programs. For example, an index passed by reference
printed `4343` instead of `4455`. The interpreter treated `obj.Prop()` as a
method call and rejected an assignment to the same spelling. A read-only
record property evaluated its RHS. A missing receiver in a partial binding
caused a Go panic.

[Declarations](../../internal/property/declaration.go) now supply the
same index groups, passing modes and argument order to both paths. With
`WithTypeCheck(false)`, the [evaluator](../../internal/interp/evaluator/property_unchecked.go)
uses storage types and declared results to select a property without running
a candidate getter. The first implementation lost a writable index through
a `var` record parameter and ran a private getter through dynamic lookup.
The [record tests](../../internal/testutil/equivalence/record_indices.go)
now print `4455` through the parameter and `B44B55` through a returning
method. The [class control](../../internal/testutil/equivalence/property_calls.go)
prints `BVG9BVVS99BVG9`. Each `B` marks a single receiver call.

The first formatter run failed 138 of 261 round trips. It lost declaration
order, groups, defaults, directives or call syntax. The [printer](../../pkg/printer/declaration_members.go)
now emits declarations in source order and groups parameters by the shared
type node from the parser. [FormatSource](../../pkg/printer/source.go)
checks provisional empty groups on a separate local parse, preserving the
original generic syntax and avoiding unit and include loading. The
[round trips](../../pkg/printer/property_calls_test.go) check stable second
output and execute the result for the printer and both profiles. They ignore
only the changed source coordinates in caught messages. Unformatted tests
still check those coordinates. A mixed `obj.P[]` and `a[]` file is refused.

**Receiver lifetime comparison.** Three earlier [CLI and VM expectations](../../cmd/dwscript/bytecode_operations_test.go)
disagreed with the pinned implementation. The compiler constructs an
[ordinary method call for a property](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L5624-L5658).
[Method selection](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompilerUtils.pas#L508-L516)
chooses [nonvirtual](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsMethodExprs.pas#L521-L531)
or [virtual](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsMethodExprs.pas#L581-L591)
dispatch. The [receiver check](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsMethodExprs.pas#L385-L405)
precedes [argument evaluation](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsExprs.pas#L5112-L5121).
An ordinary [field assignment](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsExprs.pas#L4468-L4474)
evaluates the value before [dereferencing the field](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCoreExprs.pas#L3059-L3065).

The following are complete observations on `c175f2b1` and the corrected
evaluator, with plain diagnostics, hints off and dictionary diagnostics
disabled, in both modes. Normal exits are zero with empty stderr. Errors
exit 1 and print one `Runtime Error` line at the listed position.

| Case in `TestBytecodeDestroyedReceiver` | Before | After |
| --- | --- | --- |
| `nil property`, read `obj.X` without touching `Self` | Empty output, `Object not instantiated` at 1:131 | `body\n1\n` |
| `indexed getter`, read on nil then after `Free` | `1\n2\n` | `1\n`, `Object already destroyed` at 1:177 |
| `setter`, assign through an explicitly freed instance | `1\n` | Empty output, `Object already destroyed` at 1:127 |

The virtual controls skip all index and value effects on nil. A named getter
and setter report `Object not instantiated` at 8:15 and 9:9. Default calls
preserve the receiver positions at 8:11 and 9:5. A field-backed write prints
the RHS marker before the exception at 12:9. Lowering previously reported
a generated writer at 6:11. The class-expression control still reads
`TC.Prop[1]` from shared storage and prints `42` without an instance.

The [unchecked failure table](../../pkg/dwscript/property_calls_test.go)
initially ran 25 programs twice in each language mode. It requires a positioned
`RuntimeError` with the appropriate message and exact partial output.
The missing record writer used to print `VV` before failing. It now skips
both operands. A callback error after a getter still prints exactly `G`.
[Partial bindings](../../internal/interp/evaluator/property_index_modes_test.go)
exercise the evaluator directly with absent declarations and arguments.

Before review the shared execution tests covered 29 record and 65 class cases,
including six combined assignments using the default extension. The other 88 ran in
both language modes with and without type checking. All 282 round trips
passed. The upstream corpus retained 819 stable and equivalent programs
out of 820, including nine runtime errors. The sole refusal is still
`SimpleScripts/include_expr.pas`.

### Phase 16 review fixes

Review of the nine changes identified eight further mismatches. Each has
a failing example and a passing control in the [record](../../internal/testutil/equivalence/record_indices.go)
or [class](../../internal/testutil/equivalence/property_calls.go) cases.
The [record diagnostics](../../internal/frontend/record_indices_test.go)
and [class diagnostics](../../internal/frontend/property_calls_test.go)
use normal hints with symbol dictionary diagnostics disabled.

1. [Chained reads](https://github.com/CWBudde/go-dws/commit/ba53bdbfd6d873de44d8e08f857cd03b03f0fe05)
   now use the field or accessor's declared result. With `j=3`,
   `x[0].P[j]` and `x.Items[0][j]` each call the outer getter once.
   Printing each result and `j` gives `B44B55` in place of `B43B43`
   on unchecked reads. A field gives `4455`. The same paths with a
   descendant hiding the base property print `B1B1` and `11`.
2. [Record arguments](https://github.com/CWBudde/go-dws/commit/a15afd41717d125fbce4481407c9f7e6f663ace0)
   now capture even the final index before the RHS. After `b.P[a] := 5`,
   an expression assigning `x.n := Value` leaves `a.n` at 0 for value
   and `const` indices, and sets it to 5 for `var`. Previously all three
   printed `5`. An RHS setting `a.n` to 9 before the setter runs gives
   `09`, `09` and `99` respectively. A partial parameter-name list now
   gives a [script error](../../internal/interp/evaluator/property_index_modes_test.go).
3. [Setter values](https://github.com/CWBudde/go-dws/commit/be0d95887bb728d7e635feff8c8fe41ead06ad97)
   follow the last formal's mode. With `SetX(i: Integer; var v: Integer)`
   incrementing and printing `v`, `var x:=1; r.P[2]:=x; Print(x);` now
   prints `22` instead of `21`, matching the class control. The forwarded
   array slot gives `IVS3II!`, including the out-of-bounds stop. A literal
   gives `Syntax Error: Argument 1 (v) cannot be passed as Var-parameter`
   at 4:27. Unchecked execution reports `var parameter requires a variable`
   with empty output.
4. [Unqualified record reads and writes](https://github.com/CWBudde/go-dws/commit/a0501e60f3f86c211841d856e11225a1fb8d0209)
   previously produced `Array expected`. Starting at `j=3`, reading
   `P[j]`, printing `j`, writing 8 and printing `j` gives `4485` for
   bare, explicit `Self`, expression and class accessors. A same-named
   global array stays unchanged (`44853`). A local array or parameter
   hides the property (`408`).
5. [Omitted indices](https://github.com/CWBudde/go-dws/commit/d5286f6acb7c2996adba5357739e1f649650255b)
   follow the same [argument insertion order](#166-declared-indices-and-the-index-directive)
   as `[]`. With `index 7` and defaults 4 and 9,
   `Print(Obj.P); Obj.P := 5;` calls `Get(7,4)` and `Put(7,5,9)`
   (`G7411S759`). It previously failed to supply an index. The inherited
   form has the same output. Without a directive or defaults, each
   operation gives only `Syntax Error: More arguments expected`,
   at 7:12 on the read and 7:7 on the write.
6. [Combined assignments](https://github.com/CWBudde/go-dws/commit/ef0e12d84db2d483136f18a6a2129aa40f0bb21a)
   in the default language retain both accessor signatures. Adding 5
   through `Obj.P[]`, `Obj.P()`, `Obj.P` or `Obj[]` now gives `G74S7169`
   for each, and `Obj.P()[3]` gives `G37S3715`. A saved array element
   remains live through rebinding (`FIG27VS271438`). In
   `obj.Value()[Mark()] += Mark()`, the method pair and two mixed
   expression cases print `IGIS`, `IGI14` and `IIS` on a live instance.
   On nil each gives only `Object not instantiated [line: 8, column: 9]`,
   before either marker. With a missing getter argument, `Obj.P[] += 5`
   gives `Syntax Error: More arguments expected` at 9:6. Compatibility
   mode rejects the extension with `Syntax Error: Cannot use combined assignment on property`
   at 9:9.
7. [Unchecked defaults](https://github.com/CWBudde/go-dws/commit/4ff4b8b64eac0bafd7aeb10e3323f8c834e26b44)
   use the declaring scope. With constants `VAL=4` and `VDEF=9`,
   calling `Check(3,8)` with those same parameter names used to give
   `G7310S738S788`. Global and class constants now both give
   `G7411S739S789`. Inherited access gives `G7411S739` and the
   default-language combined write gives `G74S7149`.
8. [Callback arguments](https://github.com/CWBudde/go-dws/commit/b06c982c39ecdbd5b64468c44bf6e4cd185c139b)
   follow the [empty pair rule](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L5424-L5435)
   for [implicit](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L5029-L5036)
   and [inherited](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L4799-L4805)
   reads too. Previously `Print(Obj.Prop(3));` executed and printed
   `GC6` without a hint. It now gives exactly the two lines below.
   `Prop(3)`, `Self.Prop(3)` and `inherited Prop(3)` report the same
   messages on line 9 at columns 35/36, 40/41 and 45/46 respectively.
   With checking off, `Obj.Prop(I())` fails with `takes no call arguments`
   before any output. `Prop()(I())` and ordinary `Plain(I())` each give
   `GIC6`, also with `Self` or `inherited`. An ordinary `inherited Plain()`
   missing its argument gives only `Syntax Error: More arguments expected`
   at 9:46.

```text
Hint: Property "Prop" reintroduced a method, you should remove empty brackets () [line: 10, column: 15]
Syntax Error: ")" expected [line: 10, column: 16]
```

**Private default indexer control.** The following eight lines use the
same property name in both declarations.

```pascal
type TBase = class
 property P[i: Integer]: Integer read (1); default;
end;
type TChild = class(TBase)
 private property P[i: Integer]: Integer read (2); default;
end;
var x := new TChild;
Print(x[3]);
```

In both modes with plain diagnostics, normal hints and dictionary
diagnostics off, the CLI exits 1 with only `Syntax Error: Member symbol "P" is not visible from this scope`
at 8:8. With type checking and hints off it exits 1 with the same message
as a runtime error at 8:7. Both have empty script output. Substituting
`Print(TBase(x)[3]);` or `Print(x.P[3]);` prints `1` with exit 0 in all
four configurations. The default lookup keeps its visibility check.
These controls document the existing rule without claiming upstream parity.

### Phase 16 verification

The [interpreter checks](../../CONTRIBUTING.md#regression-checks) ran at
[the starting commit](https://github.com/CWBudde/go-dws/commit/c175f2b17e8353603ba120e198494fbafee10a48),
after every numbered item and after the [review fixes](#phase-16-review-fixes).
The Go and CLI reports agreed on counts and failure names in all 41
in-scope categories. Of 1,821 inputs, 1,793 passed, 26 were skipped
and the two [documented string cases](../decisions/known-divergences.md#fixtures-that-cannot-pass-as-written)
failed, `SimpleScripts/for_in_str` and `SimpleScripts/for_in_str2`.
All 32 required filenames matched the files, source manifest and pass
manifest. No fixture, baseline or generated status file changed.

| Required cases | Matched |
| --- | ---: |
| PropertyExpressionsPass | 19/19 |
| PropertyExpressionsFail | 10/10 |
| FailureScripts/property_reintroduce1 and property_reintroduce2 | 2/2 |
| SimpleScripts/property_reintroduce | 1/1 |

The [shared tests](../../internal/testutil/equivalence/property_calls.go)
cover 51 record-index cases, including class controls, and 85 property-call
cases. The [checked and unchecked API tests](../../pkg/dwscript/property_calls_test.go)
run 120 in both modes. The other 16 use combined assignments in the default
language, with [record](../../internal/frontend/record_indices_test.go)
and [class](../../internal/frontend/property_calls_test.go) checks for
the compatibility-mode rejection. The 27 unchecked error programs ran
twice per mode. All 108 executions produced the expected script error
and partial output.

The 136 programs passed on the API, CLI, checked evaluator, VM, DWC reload,
both JavaScript profiles, Wasm and native LLVM. The scalar IR executor runs
its own subset. The [formatter checks](../../CONTRIBUTING.md#formatter-checks)
passed all 408 round trips across the printer and two profiles.
The upstream comparison retained 819 of 820 stable, equivalent inputs,
including nine runtime errors. `SimpleScripts/include_expr.pas` remained
the only refusal.

All 93 focused tests passed on Linux 386 and amd64 with CGO disabled.
Twenty shuffled repetitions on amd64 preserved the traces and ordered
diagnostics. Parser statement coverage rose from 5,080/6,429 (79.0%)
to 5,104/6,440 (79.3%).

```sh
go test -count=1 ./internal/frontend ./internal/semantic ./internal/interp/... ./internal/lower ./pkg/dwscript ./pkg/printer
checks="^Test(Compile_(RecordIndex|PropertyCall|InheritedIndexed|IndexedProperty(Empty|Unfinished)|DeferredIndex)|\
RecordIndex|Engine(Compile|Run)_RecordIndex|PropertyCall|PropertyIndexModes|UncheckedProperty|\
PropertyRoundTrip|FormatPropertyEmptyGroups|Incomplete(Property|RecordIndex)|Assignment_PropertyCallTarget|\
SemanticInfo_(PropertyBindingsIndependent|MemberSelectionLifetime)|BytecodeDestroyedReceiver)"
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go test -count=20 -shuffle=on -run "$checks" \
  ./internal/frontend ./internal/parser ./internal/semantic ./internal/interp/evaluator \
  ./pkg/ast ./pkg/dwscript ./pkg/printer ./cmd/dwscript
go test -count=1 -tags llvm -run '^Test(BackendOperations|BytecodeOperations|OperationEquivalence|BackendOperationsLLVM)$' ./cmd/backend-report ./cmd/dwscript
```

All 58 packages with tests passed `go test -count=1 ./...` on Go 1.26.8
and `go test -race -count=1 ./...` on Go 1.24.13. The full
[LLVM checks](../../.github/workflows/test-llvm.yaml) also passed locally
with `CGO_ENABLED=0` and Go 1.24.13.
`go vet ./...`, `go mod tidy -diff` and lint against `c175f2b1` were clean.
The recursive formatting recipe picked up untracked generated files in
`.claude`. Both `gofmt -l` on the tracked files and `just check-fmt` on a
clean export of the same 2,003 Go files passed. The three
[record examples](../guide/records.md#indexed-property-declarations)
produced the documented output in each mode on checked, unchecked and
bytecode CLI runs. The browser checks matched 10 HTML outputs, 57 JS
outputs in each of two modes and five diagnostic lists. The Wasm unit
tests and five Node smoke suites passed.

The [backend fixture checks](../decisions/compiler-backends.md#running-backend-fixtures)
met all existing thresholds on Linux amd64 with Go 1.24.13, Node 22.22.1
and Clang 21.1.8. Each category retained the same counts, failure names
and failure stages as `c175f2b1`. The middle two result columns count
successful executions and matching compiler diagnostics respectively.

| Target | Suites | Inputs | Executions | Diagnostics | Failed | Skipped |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Scalar IR | 6 | 684 | 161 | 13 | 508 | 2 |
| VM | 16 | 978 | 960 | 13 | 3 | 2 |
| Reloaded DWC | 16 | 978 | 960 | 13 | 3 | 2 |
| JavaScript | 16 | 975 | 922 | 17 | 36 | 0 |
| JavaScript DWScript profile | 16 | 975 | 935 | 13 | 27 | 0 |
| Wasm | 16 | 978 | 938 | 13 | 25 | 2 |
| Native LLVM | 16 | 978 | 956 | 13 | 7 | 2 |

IR ran Algorithms, BuildScripts, FunctionsMath, FunctionsString,
OverloadsPass and SimpleScripts with `--category NAME --check --list-fails`.
The other profiles used `--corpus --check --list-fails`.

## Phase 17. Name lookup and diagnostic recovery

### 17.1 Qualified builtins

[ReadName](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L4927-L4964)
checks the qualifier's spelling, then uses `FindLocal` on the selected
table. The evidence here and throughout Phase 17 is the source at the
repository's pinned revision and its tests. The downloaded archive's
commit ID matched the gitlink. No Delphi compiler was available to run
the upstream implementation.

| Unit | Evidence and scope |
| --- | --- |
| Internal | [Implicit unit and registration](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsFunctions.pas#L810-L926) plus [Sin, Sqr, Abs, DivMod and Pi](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsMathFunctions.pas#L1044-L1116) and [IntToStr and UpperCase](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsStringFunctions.pas#L1475-L1514). [AddProcHelper](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsFunctions.pas#L487-L490) also installs the specified method aliases. |
| System | [InitSystemTable](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L14993-L15142) defines the base type Integer. It has no Abs entry. |
| Default | The [result unit](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsResultFunctions.pas#L47-L58) exports Print and PrintLn. |

At the [starting commit](https://github.com/CWBudde/go-dws/commit/5a2cdd510ff1491c3371d5c6e64dbeb07e66c1fc)
both `Internal.Abs(-3);` and `System.Abs(-3);` reported `Dot "." expected`
at columns 9 and 7. The [lookup tests](../../internal/frontend/qualified_builtin_test.go)
use pedantic hints and the symbol dictionary in both modes. The first
program now compiles silently and the second stops with
`Syntax Error: Unknown name "System.Abs" [line: 1, column: 8]`.
`iNtErNaL.aBs(-3);` emits just the qualifier case hint at 1:1.
`Internal.Abs(1, Missing);` stops at `Missing` at 1:17 before overload
selection. A bare `Internal.Abs` with no delegate context has no matching
overload. [WrapUpFunctionRead](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7660-L7705)
distinguishes typed references and calls. The tests include ordinary
functions, an imported Internal unit, a shadowing parameter, explicit
addresses, parameterless reads, numeric helpers and writable arguments.

The registry marks 237 implemented routines with matching upstream
registrations. Six more use dedicated handlers for writable arguments.
Go-only names, compiler specials and host functions do not gain unit
membership. The [eight execution cases](../../internal/testutil/equivalence/qualified_builtins.go)
record the exact output separately from the lookup checks.

Both fixture runners matched the starting 41 categories after 17.1.
Of 1,821 inputs, 1,793 passed, 26 were skipped and the same two
[`for_in_str` and `for_in_str2` fixtures](../decisions/known-divergences.md#fixtures-that-cannot-pass-as-written)
failed. All eight execution cases passed on the evaluator, VM, reloaded
bytecode, both JavaScript profiles, Wasm and native LLVM.

### 17.2 Interrupted unit calls

[ReadName](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L4926-L4962)
checks the qualifier and looks up the member before the argument reader
runs. With pedantic hints in either mode, `Default.Low(;` used to report
`Expression expected` at 1:13. `Default.Low(Unknown, ;` instead stopped at
`Unknown`. Both now give only `Syntax Error: Unknown name "Default.Low"
[line: 1, column: 9]`, just like `Default.Low(Integer);`. Parsing alone
keeps the first syntax error at 1:13 and now carries the main filename.

The [ordered cases](../../internal/frontend/truncated_call_test.go) cover
qualified calls inside discarded outer calls, grouped callees, source-unit
routines and casts, directives, prior errors and pending forward declarations.
`Default.PrintLn(12+'x' 1);` reaches `Invalid Operands` at 1:19 before
`")" expected` at 1:24. [enums8](../../testdata/fixtures/FailureScripts/enums8.txt)
still stops at 3:19. The CLI reproduced the member stop even with a later
fatal directive inside the argument list.
Both fixture runs matched 17.1 by name and category, and the qualified
lookup and interrupted call tests passed ten shuffled repetitions.

### 17.3 Hints inside an interrupted argument

[ReadName](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L4852-L4860)
calls [CheckSpecialNameCase](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L13057-L13065)
before [ReadSpecialFunction](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L14196-L14206)
checks the optional empty pair. In both modes `debugbreak(;` already
reported the pedantic case hint at 1:1 before the closing error at 1:12.
The nested [frontend case](../../internal/frontend/debugbreak_test.go)
`PrintLn(debugbreak(;` originally lost the first line. It now produces

```text
Hint: "debugbreak" does not match case of declaration ("DebugBreak") [line: 1, column: 9]
Syntax Error: ")" expected [line: 1, column: 20]
```

Strict, normal, disabled and parse-only checks give only the closing
error. EOF moves it to the opener at 1:19. The correctly cased
[debugbreak fixture](../../testdata/fixtures/FailureScripts/debugbreak.txt)
still produces only the error at 3:12. Both argument readers retain the
interrupted child and stop before its siblings. This also preserves a
nested unit lookup such as `PrintLn(Internal.Missing(;` at 1:18, which
the identifier-first reader discarded even after 17.2. The analyzer
unwinds before checking a parent operator. Directives reached on the same
line are ordered against semantic hints by column. Both runners matched
the 17.2 fixture results by name.

### 17.4 Malformed reintroduced property reads

[ReadPropertyExpr](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L5421-L5436)
checks for an immediate closer and reports a recoverable error without
consuming a mismatch. [TestDelete](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsTokenizer.pas#L1343-L1359)
leaves the last token's position intact at EOF.
[ReadVarDeclBlock](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L2793-L2803)
then requires [a semicolon](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L2375-L2382).
[ReadRootBlock](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L2315-L2358)
and [UnexpectedBlockTokenError](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L4460-L4484)
explain the terminal literal diagnostic.

The [tests](../../internal/frontend/property_interruption_test.go) replace
line 10 in memory in [property_reintroduce2](../../testdata/fixtures/FailureScripts/property_reintroduce2.pas).
With pedantic hints in either mode, `var a := t.Prop2(1;` previously gave
two closing errors at 10:18 and 10:19. At EOF after the opener, the semicolon
error at 10:17 preceded a closing error at 10:18. Checked declarations now
give the compatibility hint at 10:17 and the following errors in order.

| Text after the opener | Diagnostics after the hint |
| --- | --- |
| `;` | `")" expected` at 10:18. The declaration is available afterwards. |
| `1;` | `")" expected`, `";" expected`, then a stop with `Unexpected "Integer Literal"`, all at 10:18. |
| EOF | `")" expected`, then `";" expected`, both at 10:17. |
| `end;` at script scope | `")" expected`, `";" expected`, then `Unexpected END`, all at 10:18. |

In `PrintLn(t.Prop2(;` the hint is at 10:16, followed by two identical
closing errors at 10:17. Only the [enclosing argument reader](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7798-L7805)
stops. [ReadBracket](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L11998-L12005)
also requires its own closer. Checks cover explicit, implicit and inherited
reads, earlier arguments, a pending forward, late directives, an interrupted
group and a fatal directive in place of a closer. Parse-only runs keep
their provisional expression or closing error. No fixture files changed.
The ordered cases passed ten shuffled repetitions. Both fixture runners
matched 17.3 after the recovery change and the lexer cutoff refactor.

### 17.5 Read-only writes and unread values

[ReadPropertyWriteExpr](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L5502-L5565)
consumes the operator and emits a recoverable error at the property. The
[root](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L2324-L2355)
and [block readers](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L4461-L4546)
then test the same untouched value token. [Routine bodies](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L4147)
allow two closers. The [token names and enumeration order](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsTokenTypes.pas#L73-L140)
determine the wording.

The [ordered tests](../../internal/frontend/readonly_write_test.go) declare
`TObj.Prop` backed by `F` and instantiate `t` on line 2. In both modes
with pedantic hints, each line below first reports `Cannot set a value for a read-only property`.
Previously only script scope produced the second error, and compilation
continued to later names. The second error now stops compilation.

| Line 3 | First error | Stop |
| --- | --- | --- |
| `t.Prop := 1; Missing;` | 3:3 | `Unexpected "Integer Literal"` at 3:11 |
| `begin t.Prop := 1; end; Missing;` | 3:9 | `"end" expected but "Integer Literal" found` at 3:17 |
| `procedure Run; begin t.Prop := 1; end;` | 3:24 | `"ensure" or "end" expected but "Integer Literal" found` at 3:32 |
| `begin t.Prop := Missing; end;` | 3:9 | `"end" expected but identifier found` at 3:17 |

Grouped and malformed values use the first token. A writable control
accepts `1`, stops on `Missing` and reports `Invalid Operands` once for
`1+True`. Empty values defer the parser stop until the assignment needs
the expression. Reached directives keep their order around the operator.
The tests cover class, interface and record targets, including implicit,
inherited and indexed writes. The [writer fixture](../../testdata/fixtures/PropertyExpressionsFail/expr_write_readonly_property.txt)
retains all seven messages. The ordered cases passed ten shuffled repetitions.
Both fixture runners matched 17.4 across all 41 categories.

### 17.6 Private record field references

The pinned [field reader](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L10346-L10369)
records a declaration for each name. The [collector](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L13321-L13371)
visits structured types in the main and imported tables. It looks for a
reference to that declaration. [Class variables](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L1470-L1473)
have a separate symbol type. Both [property accessors](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L9805-L9846)
and [named constant fields](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L12212-L12232)
record references.

With pedantic hints and the dictionary enabled, the [comparison tests](../../internal/frontend/private_fields_test.go)
use `type TObj = record` or `type TObj = class` followed by ` private F: Integer;`.
Previously only the class gave `Private field "F" declared but never used`
at 2:10. Both now give exactly that hint when unused or shadowed by a local,
parameter or index. Reads, writes, named accessors, expression accessors
and callback invocations leave no unused-field hint. The analyzer resolves
scalar record expression accessors in their declaring scope, including a
writer's `Value` parameter. Private class variables and routine-local types
fall outside this collection. Disabling the dictionary suppresses these
hints in both modes.

For `uses Data` the main record's `V` at 3:10 precedes the unit hints at
4:10, 12:10 and 15:10. Writing a separate `V` in the implementation
leaves those declarations unused. Initializing the imported `TPublic.V`
removes just the 4:10 hint and retains the visibility error at 2:21.
The tests also cover duplicate import paths and a stop in the main file.
Ten shuffled runs passed. Both fixture runners retained the same 41
category results and named failures as 17.5.

### 17.7 Private hints and missing bodies

The pinned [compiler](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L1731-L1741)
checks the dictionary after reading implementations and before initializing
the program and unit tables. A stop skips both steps. Ordinary errors
allow both to run. The [collector](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L13321-L13371)
uses the [normal hint level](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsErrors.pas#L229-L233)
and the [active setting at emission](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L12807-L12815).
Previously a recoverable assignment error hid unused fields, ordinary
methods and missing bodies. Overloads followed a different rule.

The [timing tests](../../internal/frontend/private_timing_test.go) use
`type TObj = class`, ` private F: Integer;` and `end;` on separate lines.
They append `var i: Integer;`, `i := 'a';` and `type TPending = class procedure P; end;`.
With the dictionary and pedantic hints in either mode, the complete result is

1. `Syntax Error: Incompatible types: Cannot assign "String" to "Integer"` at 5:6.
2. `Hint: Private field "F" declared but never used` at 2:10.
3. `Syntax Error: Method "P" of class "TPending" not implemented` at 6:33.

Appending `Missing;` keeps the first error and stops at 7:1 with
`Unknown name "Missing"`. Disabling the dictionary alone removes just the
hint. The same timing holds for records, ordinary methods and overloaded
methods. With no errors the unused members still produce hints at normal,
strict and pedantic levels. A final `{$HINTS OFF}` suppresses them.

The [method tests](../../internal/frontend/private_methods_test.go)
distinguish references by declaration, including property accessors,
method references and imported units. [Interface matching](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L3321-L3338)
can use a private method on the implementing class. Ancestor lookup
requires public visibility. Only [the selected overload](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L5526-L5537)
is exempt. A resolved reference still counts after a visibility error.

The [enumerator](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L7525-L7549)
visits a name-sorted table backwards for private hints.
[Initialization](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L6954-L6988)
visits it forwards, then [orders missing bodies by declaration](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L3111-L3143)
within each type. [overloads_not_implem](../../testdata/fixtures/OverloadsFail/overloads_not_implem.txt)
keeps its field hint at 4:5, then six errors for `Create` at 6:17,
`Exec` at 7:14 and `Match` at 8:14, 9:14, 10:20 and 11:20. A setter
call leaves this check until the body can be known.

The [runner tests](../../internal/fixtureconfig/policy_test.go) check
the bundled Pascal options against the [shared settings](../../testdata/fixtures/README.md#symbol-dictionary-diagnostics).
The pinned runners confirm the strict default outside `UScriptTests`.
Nine in-scope categories and both Windows COM suites previously enabled
the dictionary in error. No case-mismatch rule or fixture baseline changed.

### Phase 17 review fixes

The independent review of [17.1 through 17.7](https://github.com/CWBudde/go-dws/compare/5a2cdd510ff1491c3371d5c6e64dbeb07e66c1fc...45db1b1cad9f40e68629ce0fe056513389640794)
found two execution failures. Both had passed the original focused tests.
The [new call tests](../../internal/frontend/truncated_call_test.go)
and [write tests](../../pkg/dwscript/qualified_builtin_test.go) reproduce
them through the frontend and the embedding API.

- `begin Internal.Abs(123 {$HINT 'early'} end; {$HINT 'late'} PrintLn('REACHED');`
  previously ran through to `PrintLn`. With pedantic hints in either mode
  it now reports `early` at 1:26 and stops with `")" expected` at 1:40.
  Both argument readers follow [ReadArguments](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7752-L7804).
  An incomplete call inside `[…]` or `@` retains its own callee and reached
  arguments. `PrintLn([Default.Low(;` stops at 1:18.
- Calling `@Internal.VarClear` left the caller's Variant unchanged.
  `var f := @Internal.VarClear;` now reports `unexpected "@"` at 1:10.
  Unchecked execution reports `cannot take address of Internal.VarClear`
  before the next statement. Direct calls still clear the slot. The
  same protection applies to `Delete` and `SetLength`.

The [internal declarations](../../internal/builtins/internal_syntax.go)
and registered signatures identify all 14 writable routines. The
[call checks](../../internal/frontend/qualified_builtin_test.go) follow
[TypeCheckArguments](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompilerUtils.pas#L604-L730)
after reading the arguments. `Internal.DivMod(Missing); {$HINT 'late'}`
formerly produced an overload error and the hint. The only diagnostic is
now `Unknown name "Missing"` at 1:17. `Internal.DivMod(1,2,3,4)` reports
non-writable `result` at 1:21 and `remainder` at 1:23. Replacing `4` with
`Missing` gives just the unknown name at 1:23. The parameter names
come from the pinned [math](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsMathFunctions.pas#L1101-L1103),
[string](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsStringFunctions.pas#L1481-L1523),
[Variant](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsVariantFunctions.pas#L318),
[time](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsTimeFunctions.pas#L1065-L1068)
and [global variable](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsGlobalVarsFunctions.pas#L1023-L1047)
registrations. The checks cover the existing Go call forms, including
both `TryStrToInt` arities. The optional time-zone argument in the
Pascal declarations remains outside the Go handlers.

Two [shared cases](../../internal/testutil/equivalence/qualified_builtins.go)
bring the execution set to ten. An integer field named `Internal` now
wins over `uses Internal` in both the bare and parenthesized `Abs` reads,
producing `44` for `-4`. An inferred `@Internal.Sqr` callback now squares
integer and floating-point values in the compiled targets and accepts
both numeric Variant payloads in the evaluator. Invalid string operands
still expose the runtime difference between the evaluator's `STRING`
and the VM wrapper's `VARIANT` in the error text and stack location.

The [directive tests](../../internal/frontend/debugbreak_test.go) include
`PrintLn(debugbreak({$HINT 'seen'}`. The first implementation dropped
`seen`. The scanner now retains the casing hint at 1:9, `seen` at 1:22
and the missing closer at 1:19, in that order. The cursor reaches EOF
even though the displayed position remains on `(`.
For a [reintroduced property](../../internal/frontend/property_interruption_test.go)
only an immediate `)` counts. A later one in `var a := t.Prop2(1);`
leaves the same four messages as the unclosed form in 17.4. The
[read-only cases](../../internal/frontend/readonly_write_test.go) now
select the active closer in `repeat`, `try`, `except` and `finally` using
[the upstream block reader](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L4459-L4483).

The [private member controls](../../internal/frontend/private_methods_test.go)
credit exactly the getter, setter or typed method reference that resolved,
including an accessor whose type check failed. Imported routine forwards
wait alongside missing method bodies. With an unused `Data.T.F` and
an unimplemented `Data.Pending`, `uses Data; Default.Low(; {$HINT 'late'}`
produces only the unknown member at 1:20. A prior recoverable unit
error survives the stop. With just `uses Data;`, the field hint at
3:25 precedes the missing routine at 4:11 in `Data`. Recovered unit
diagnostics and missing bodies include the logical filename, following
[TScriptPos.AsInfo](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsScriptSource.pas#L305-L328)
and [the sections fixture](../../testdata/fixtures/BuildScripts/sections_test.txt).

### Phase 17 verification

The [completed checklist](https://github.com/CWBudde/go-dws/blob/b618d41271cf438d48f10f8707d1e38b7bd61a28/PLAN.md#phase-17-name-lookup-and-diagnostic-recovery)
links all seven commits. A [final review commit](https://github.com/CWBudde/go-dws/commit/b618d41271cf438d48f10f8707d1e38b7bd61a28)
covers the additional regressions above. The evidence comes from the
pinned [Pascal sources](https://github.com/EricGrange/DWScript/tree/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source),
upstream expected results and Go executions. No Delphi compiler was
available for a fresh reference run.

The Go harness and CLI agreed on counts and failing filenames in all
61 categories at the [starting commit](https://github.com/CWBudde/go-dws/commit/5a2cdd510ff1491c3371d5c6e64dbeb07e66c1fc),
after each item and after review. The [runner settings](../../internal/fixtureconfig/policy.go)
determine hints, dictionary use and execution separately for each category.
The [ten CLI comparisons](../../cmd/dwscript/diagnostic_parity_test.go)
matched frontend messages, order and exit status under `run --compile-only
--dwscript-compatibility --hints pedantic`. The frontend cases exercise
both language modes and assert severity, file, line, column and stop status.

| Selection | Suites | Inputs | Passed | Failed | Skipped |
| --- | ---: | ---: | ---: | ---: | ---: |
| In-scope compile only | 14 | 654 | 641 | 0 | 13 |
| All compile only, including Windows COM | 15 | 662 | 641 | 8 | 13 |
| In-scope interpreter | 41 | 1,821 | 1,793 | 2 | 26 |
| All interpreter categories | 61 | 2,041 | 1,793 | 221 | 27 |

Both runners kept the two [intentional string differences](../decisions/known-divergences.md#fixtures-that-cannot-pass-as-written),
`SimpleScripts/for_in_str` and `SimpleScripts/for_in_str2`. The eight
`COMConnectorFailure` cases require a Windows host. The five named controls
`FailureScripts/enums8`, `FailureScripts/debugbreak`,
`FailureScripts/property_reintroduce2`,
`PropertyExpressionsFail/expr_write_readonly_property` and
`OverloadsFail/overloads_not_implem` remained in both source and pass
manifests. Their scripts and expected output were byte-identical across
the nine snapshots. No fixture expectations, baseline or status report changed.

```sh
go test -count=1 ./internal/parser ./internal/frontend ./internal/semantic ./cmd/dwscript ./pkg/dwscript
order="^Test(Compile_(QualifiedBuiltin|UnitQualifiedSpecial|Truncated|DebugBreak|Interrupted|ReadOnlyWrite|Private)|\
CompileOnlyDiagnosticParity|Parser_InterruptedProperty|SymbolDictionaryDiagnostics|\
Analyzer_CompilerStopPrivateEndHints|UnusedPrivateFieldHint)"
go test -count=10 -shuffle=on -run "$order" \
  ./internal/frontend ./internal/parser ./internal/semantic ./cmd/dwscript ./internal/fixtureconfig
just fixture-check
FIXTURE_LIST_FAILS=1 go test -count=1 -v ./internal/interp -run '^TestDWScriptFixtures$'
just fixture-report --in-scope --list-fails
just fixture-report --list-fails
```

All five exit packages and ten shuffled repetitions of the ordering
checks passed. The full suite passed in all 58 packages with tests on
Go 1.26.8. Parser statement coverage rose from 5,104/6,440 (79.25%)
to 5,138/6,463 (79.50%). `go vet ./...`, `go mod tidy -diff` and
`golangci-lint run --new-from-rev=5a2cdd51 --timeout=10m ./...` passed.
All 2,015 tracked Go files passed `gofmt -l`. A clean export also passed
`just check-fmt` and reproduced the generated AST visitor byte for byte.

The formatter retained 819 of 820 stable, equivalent inputs including
nine runtime errors. `SimpleScripts/include_expr.pas` remained the sole
refusal. The browser checks passed 10 HTML outputs, 57 ordinary JS outputs,
57 release outputs and five diagnostic lists. The Wasm unit tests and all
five Node smoke suites passed.

The [CLI unit controls](https://github.com/CWBudde/go-dws/commit/0b1c9c6eecc9d593fa72fa09b475d2eb32359398)
now run as ordinary tests. `UnitOne.GetValue()` and `UnitTwo.GetValue()`
returned `1` and `2` respectively at both revisions. On the starting
revision `TestMissingImplementation` reported a missing body without its
unit name even when the main file stopped. The same test now reports
the declaration at 3:10 in `BadUnit` on completion, or just
`Unknown name "Default.Low"` at 2:9 after the interrupted call. The
final `PrintLn` runs in neither case.

A shuffled CLI test run (seed `1798740542384295156`, `-tags=llvm`)
exposed a test isolation problem on both revisions. A previous script
could leave usage text disabled for the next invocation. The
[capture helper](https://github.com/CWBudde/go-dws/commit/82ae3b67fd2ca5e572b0ad0d3d1666f4bbc30642)
now resets that flag alongside the run options.
`TestRun_NoArgsKeepsUsage` first checks that `Default.Low(;` suppresses
usage and then that a fresh invocation without input keeps it enabled.
The original order and two fresh shuffles passed.

On Go 1.24.13, 93 focused tests passed on Linux amd64 and 386 with CGO
disabled. The race detector passed all 58 packages with tests on amd64.
The [LLVM workflow's tests](../../.github/workflows/test-llvm.yaml)
passed with Clang 18.1.8. The ten qualified builtin operations passed
through the API, CLI, bytecode, DWC reload, both JavaScript profiles,
Wasm and native LLVM. The Go API controls also ran with type checking off.

The [backend reports](../decisions/compiler-backends.md#running-backend-fixtures)
ran with `--check --list-fails` on the starting and reviewed code.
IR ran its six registered categories separately. The other targets used
`--corpus`. Counts, failing filenames and failure stages matched in
all 102 target and category pairs. Each column below counts individual
drivers, with matching compiler diagnostics separate from executions.

| Target | Suites | Inputs | Executions | Diagnostics | Failed | Skipped |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Scalar IR | 6 | 684 | 161 | 13 | 508 | 2 |
| VM | 16 | 978 | 960 | 13 | 3 | 2 |
| Reloaded DWC | 16 | 978 | 960 | 13 | 3 | 2 |
| JavaScript | 16 | 975 | 922 | 17 | 36 | 0 |
| JavaScript DWScript profile | 16 | 975 | 935 | 13 | 27 | 0 |
| Wasm | 16 | 978 | 938 | 13 | 25 | 2 |
| Native LLVM | 16 | 978 | 956 | 13 | 7 | 2 |

### Phase 17 scope and limits

The lookup measurements cover registered routines and their owning units.
They leave type casts such as `System.Integer(...)`, the spelling rules
for source units, source-unit routine addresses and host-specific overloads
such as `MinInt` and array `Copy` unchanged. Unknown unqualified partial calls
keep their existing syntax fallback. General recovery from syntax errors
inside a malformed imported file remains separate from deciding when a
successfully parsed unit reports missing bodies.

Private usage tracks the declaration the analyzer selected. These checks
do not establish runtime dispatch for every overloaded property accessor
or general record callback capture. See the [review cases](#phase-17-review-fixes)
for the remaining callback error-format difference.
