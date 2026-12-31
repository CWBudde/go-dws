# go-dws work plan

## Open work

Start with **14.1**. The first failing example is four lines in
[SizeOfSpecial](testdata/fixtures/UCornerCasesTests.pas#L2566-L2583).
Work down one checklist at a time. The dependencies below allow independent
work on the JavaScript backend, parser tools and embedding API.

| Phase | Depends on | Completion check |
| --- | --- | --- |
| [14. Types and contracts](#phase-14-types-and-contracts) | Existing frontend | `SizeOfSpecial` prints `112` and each disputed rule has a tested outcome |
| [15. Callable signatures and overloads](#phase-15-callable-signatures-and-overloads) | Existing call bindings | Each signature gets the right body, arguments and diagnostics |
| [16. Indexed records and property calls](#phase-16-indexed-records-and-property-calls) | 15 for accessor signatures | Reads and writes use the selected accessor and evaluate each operand once |
| [17. Name lookup and diagnostic recovery](#phase-17-name-lookup-and-diagnostic-recovery) | 15–16 for completion and property cases | Exact message order, positions and stopping points |
| [18. Standalone JavaScript profiles](#phase-18-standalone-javascript-profiles) | 12 and the Node emitter | Two compilation and seven execution profiles measured independently |
| [19. Pascal source outlines](#phase-19-pascal-source-outlines) | Lexer and parser, with 13 as a regression check | 23 verbose outlines, 46 compact examples and 870 parse checks |
| [20. Host capabilities](#phase-20-host-capabilities) | Existing engine and platform API | Explicit grants enforced at compilation and execution |
| [21. Host units and callbacks](#phase-21-host-units-and-callbacks) | 20 | One External driver, 13 delegate drivers and one offline request |
| [22. Collections and file helpers](#phase-22-collections-and-file-helpers) | 21 | 12 class, two in-memory INI and two path comparisons |
| [23. Script attributes and reflection](#phase-23-script-attributes-and-reflection) | 15–16 and 21 | Six script RTTI drivers and both existing attribute failures |
| [24. Numeric libraries](#phase-24-numeric-libraries) | 21 | Six complex, two vector and 16 arbitrary-precision drivers |
| [25. JSON queries](#phase-25-json-queries) | 21 | Six queries over in-memory JSON |
| [26. Time series and tables](#phase-26-time-series-and-tables) | 21 | Five time series and one database-free table driver |

### Working rules

- Phases 1–13 are complete. See [history](docs/history/), the [documentation
  index](docs/README.md) and [issue tracker](https://github.com/CWBudde/go-dws/issues).
  These checklists describe future work. They leave the [v1.0 target](docs/decisions/v1-compatibility-target.md),
  intentional [divergences](docs/decisions/known-divergences.md) and default engine settings intact.
- Follow the [acceptance rules](docs/decisions/v1-compatibility-target.md#accepting-work).
  For each item, add a named failing test and a passing control through the real
  entry point. Record the failure, fix the owning code, rerun the test and run
  the [regression checks](CONTRIBUTING.md#regression-checks). Update the guide and
  progress log, then mark the item with its commit or PR. Retire a checklist only
  after its exit checks pass.
- **Measure** means the expected behaviour still needs evidence. Compare a
  minimal example and control against the [pinned compiler](https://github.com/EricGrange/DWScript/tree/1dbf8a90329cc3f2638516e89c0668f916c1ddb9),
  an upstream test or a reported requirement. Record inputs, settings, complete
  outcomes and provenance. Fix a confirmed mismatch in that item. If the behaviour
  already agrees, keep the regression test. If evidence is insufficient, record
  the exact missing case and leave the behaviour unchanged. A measured decision
  may close an investigation. It cannot count as a shipped feature or fixture pass.
- The proposed APIs, flags and check commands below belong to their numbered
  tasks. Use the linked source and existing commands to establish the baseline.
- For phases 14–17, compare the **names** from both interpreter runners before
  and after each change. Exercise default and compatibility modes. Keep the
  [two intentional string differences](docs/decisions/known-divergences.md#fixtures-that-cannot-pass-as-written)
  visible. Add shared execution cases to [equivalence](internal/testutil/equivalence/cases.go)
  when lowering changes. Keep each backend, outline and optional library report separate.

### Review focus

| Case | What the test must prove |
| --- | --- |
| Side effects inside `SizeOf` (14.1–14.3) | No backend calls the operand. |
| Two same-named declarations (15.1, 16.8) | Implementing or hiding one leaves the other intact. |
| A malformed call next to a directive (17.2–17.4) | Reached messages survive and later messages stay suppressed. |
| A driver silently drops out (18.12, 19.1, 21.1) | Each report fails even if the remaining results match. |
| A program crosses engines (20.7, 21.6) | The executing engine controls access and owns live handles. |

## Phase 14. Types and contracts

Use [known divergences](docs/decisions/known-divergences.md#behaviour-without-a-fixture-that-demands-it)
to distinguish current gaps from old reports. Record type values, type parameter
constraints and set loop variable checks already have working paths.
Reproduce the first failure from the repository root with the upstream input.

```sh
go run ./cmd/dwscript run --diagnostics=plain -e 'Print(SizeOf(1));
Print(SizeOf("hello"));
var t : array [0..1] of Integer;
Print(SizeOf(t));'
```

- [x] [14.1](https://github.com/CWBudde/go-dws/commit/c0a07963539c4ae21dc348dc2487d2132a8af842) **Implement `SizeOf` for the upstream example.** Add `TestSizeOfSpecial`
  in `pkg/dwscript` through `Engine.Compile` and `Run`. Today compilation stops
  with `Unknown name "SizeOf"` at 1:7. Require exactly `112` with no newline.
  Add a checked Variant slot count in [types](internal/types/) for the integer,
  string and two-element static array. Resolve the [operand type](internal/semantic/), store the
  integer constant in [SemanticInfo](pkg/ast/metadata.go) and consume it in the
  evaluator. Prove a function used as the operand never runs. Keep missing
  parentheses, unknown operands and qualified special names diagnostic.
- [x] [14.2](https://github.com/CWBudde/go-dws/commit/3435da998d5480bbdcd766332275d8ec6da1cdcd) **Count Variant slots for composite types.** Extend the calculation
  from 14.1 following the upstream [record](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L3442-L3453),
  [static array](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L8214-L8222)
  and [set](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L7726-L7733)
  rules. Sets of 63, 64 and 65 values take 1, 2 and 2 slots respectively.
  A record with one Integer and an array of two Integers takes three slots on
  both 386 and amd64. Test aliases, empty and nested records, nonzero array
  bounds, references and overflow. Keep Go byte sizes out.
- [x] [14.3](https://github.com/CWBudde/go-dws/commit/e634dffac0291c3e05688314bb108c1c6432d7d9) **Lower the same constant.** Check [the compiler rule](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L14376-L14379)
  in a constant initializer and a normal expression. Verify the IR contains no
  operand call, then run `SizeOfSpecial` on the VM, a reloaded DWC file, JS,
  Wasm and native LLVM. An unavailable type must fail before emission.
- [x] [14.4](https://github.com/CWBudde/go-dws/commit/7051c2bde1c8b789a6d458093e07487809a1ca0c) **Measure routine references against `nil`.** Try both operand orders
  for `=` and `<>` with an empty and a bound procedure, a returning function,
  and an object method. The CLI currently says `requires comparable types`.
  Distinguish invalid operands, an implicit call and a reference comparison
  using a call counter. Keep `Assigned(f)`, explicit `f()` and nil assignment
  as controls. Apply the result consistently to checking, evaluation and lowering.
- [x] [14.5](https://github.com/CWBudde/go-dws/commit/4cc708dd3e284bd8fd04a61ad48d617ddd7de9a5) **Measure subrange assignments.** `type T = 1..10;` already checks
  declaration bounds. Initializing or assigning `20` currently fails at run time.
  Compare literal, folded constant, parameter and variable sources at 0, 1, 10
  and 11. Preserve the [existing assignment tests](internal/semantic/subrange_test.go)
  unless the reference requires earlier rejection. Check that failed writes
  preserve the original value and report the correct source location.
- [x] [14.6](https://github.com/CWBudde/go-dws/commit/f2899772876940c956e943668611c2d926df8bd2) **Measure class invariants.** [Parsing](internal/parser/class_members_test.go)
  retains `ClassDecl.Invariants` but a false condition currently does nothing.
  Establish whether the pin accepts the syntax and when a check is required.
  For supported rules, test Boolean validation, message evaluation, construction,
  inherited calls, normal and exceptional exits and recursion from a getter.
  Reuse [contract handling](internal/interp/evaluator/contracts.go) and
  [contract lowering](internal/lower/contracts.go). Document any parser-only extension.
- [x] [14.7](https://github.com/CWBudde/go-dws/commit/6054f084443ed0387dcd89ea793119cc2dde17ce) **Measure early construction of abstract descendants.** Put `var c := TC.Create;`
  before and after the declaration of a base with a virtual abstract method and
  an empty descendant `TC`. Only the later form currently reports the error.
  Compare explicit abstract, concrete override, forward, partial and cyclic cases.
  Resolve any missing obligation through [class construction](internal/semantic/class_construction.go)
  without exposing later members or changing which earlier error stops compilation.

**Exit checks.** Run `go test -count=1 ./internal/types ./internal/semantic ./internal/frontend ./internal/interp ./internal/lower ./pkg/dwscript`,
the [width checks](CONTRIBUTING.md#regression-checks) and the shared backend
cases. Verify `112` on every listed path and record the result of each measurement.

## Phase 15. Callable signatures and overloads

Keep a single selection in [overload bindings](internal/semantic/overload_binding.go).
Checked evaluation and SSA must consume its declaring owner, signature and
defaults. Preserve the [existing helper controls](docs/architecture/helper-overload-measurement-2026-10.md).

- [ ] 15.1 **Track each missing helper body.** Declare `H.Pick(Integer)` and
  `H.Pick(String)` as overloads and implement only the first. Today both obligations
  disappear. Replace [name-only tracking](internal/semantic/analyze_helpers.go)
  with ordered entries for the original declarations. Report the String overload
  at its name. Test reversed bodies, mixed casing, duplicate implementations,
  two missing bodies, compiler stops and `empty`, abstract and external exemptions.
  Follow [helper initialization](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L9687-L9692)
  and [declaration ordering](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L3113-L3144).
- [ ] 15.2 **Validate defaults across callable forms.** `type P = procedure(a: Float = Random);`
  passes where an ordinary routine requires a constant. Extend the
  [parameter tests](internal/frontend/required_default_test.go) to routine and
  method pointers, anonymous routines, constructors, operators and imported
  signatures. Compare grouped `lazy`, `var`, `const`, open arrays, missing trailing
  defaults and incompatible constants. Keep working class, record, interface and
  helper checks. Follow [ReadParams](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L12447-L12484).
- [ ] 15.3 **Compare composite defaults.** Extend [default comparison](internal/semantic/parameter_default_comparison.go)
  beyond scalars for accepted array, set and record constants. Compare folded
  values including one differing nested element, aliases and empty values. Keep
  unsupported expressions distinct from equal values. Exercise omission, addition
  and replacement on forwards, unit implementations and member declarations.
  Omitted calls must see the declaring scope even when a caller shadows a constant.
- [ ] 15.4 **Measure exact overload matching.** Vary one of routine kind, scope,
  parameter names, mode, type, default and result across explicit forwards and
  implementations. Check a mismatched body leaves the original pending and
  preserves siblings. Keep [directional defaults](internal/frontend/forward_default_direction_test.go)
  and [result conflicts](internal/frontend/overload_result_test.go). Ordinary
  calls rank arguments. Only references supply an expected routine signature.
- [ ] 15.5 **Measure inherited constructor selection.** With `Create(N: Integer = 7)`
  inherited through two empty subclasses, `C.Create`, `C.Create()` and
  `C.Create(8)` print 7, 7 and 8. Adding `overload` currently rejects the empty
  call. Distinguish synthetic and explicit parameterless candidates, hiding,
  inherited defaults, `new` and metaclass receivers. Verify the selected
  constructor runs exactly once and genuine ambiguity retains its diagnostic.
- [ ] 15.6 **Measure helper ownership.** Exercise mixed instance, class and
  static overloads in both declaration orders, a derived target, imported
  helpers, metaclass targets, strict aliases and local shadows. Compare bound,
  explicit and helper-body calls. Keep the port's parent-helper extension
  separate from target-class inheritance.
- [ ] 15.7 **Measure helper ranking and argument context.** Use distinguishing
  Integer, Float and Variant arguments, boxing, tied candidates and inherited
  owners. Give each overload a distinct printed marker. Check common versus
  conflicting expectations for `nil`, `[]` and callbacks. Capture child errors
  before the outer mismatch and count evaluations
  of receiver, `var` and lazy arguments. Retest ordinary and method overloads
  before changing shared ranking weights.
- [ ] 15.8 **Verify callable member dispatch.** Keep `r.cb(3)` returning 6 for
  a stored doubling function and [record Ord](internal/frontend/ord_test.go)
  accepting a Float. Compare a missing argument, grouped reference, nil field,
  same-named local and implicit receiver in record, class and interface methods.
  Resolve discrepancies at the original call site before runtime dispatch.

**Exit checks.** Run `go test -count=1 ./internal/frontend ./internal/semantic ./internal/interp ./internal/lower ./pkg/dwscript`.
Keep all named Helpers, Overloads and Interfaces pass and failure cases in
both runners. Verify repeated compilations produce the same diagnostic order.

## Phase 16. Indexed records and property calls

Start from [record declarations](pkg/dwscript/record_index_declarations_test.go)
and the [shared read resolver](internal/semantic/property_reintroduce.go).
Keep accessor identity and argument modes in the checked binding used by
[evaluation](internal/interp/evaluator/property_read.go) and [lowering](internal/lower/properties.go).

### Record accessors

- [ ] 16.1 **Bind named and default record indices.** A declared `P[var a: Integer]`
  with a getter that increments and returns `a` currently gives `Array expected`
  at `r.P[i]`. Start `i` at 3 and require 4 twice for the result and caller.
  Cover grouped value, `var` and `const` indices, aliases, named, inline and
  anonymous records. Reject wrong arity, wrong type and non-writable arguments.
- [ ] 16.2 **Capture write targets.** Extend [target preparation](internal/interp/evaluator/property_index_target.go)
  to record storage. Trace a nested array element, side-effecting index,
  RHS and setter in order. A copied record stays independent. An index error
  must skip the RHS and setter. Exercise class indexers as controls and check
  compound writes in both default and compatibility modes.
- [ ] 16.3 **Execute expressions and forwarded accessors.** Check
  `property P[a: Integer]: Integer read (a+1)` at `P[3]` and a two-hop
  forwarding chain with renamed indices. Resolve names in the declaring
  accessor, preserve live caller storage through getters and setters, and
  reject circular or inaccessible accessors. Test exception propagation.
- [ ] 16.4 **Finish declaration recovery.** Compare a missing composite array
  element type and a bad completed property type across named, complete inline
  and anonymous records. Preserve reached diagnostics before the stopping
  token. Keep valid following members available after recoverable errors.

### Reintroduced properties

- [ ] 16.5 **Measure unqualified and chained reads.** Compare bare `Prop[i]`
  inside a method (currently `Array expected`) with `Prop()[i]`, `Self.Prop[i]`
  and `inherited Prop[i]`. Keep `F.Prop()[i]` calling a returning function once.
  Measure `Obj()[i]` versus `Obj[i]` and a callable returning an indexable object.
  Distinguish `[i,j]` from `[i][j]` and test a trailing call on the result.
- [ ] 16.6 **Bind explicit and implicit index values.** Measure a property
  combining `index` with declared parameters against [the reference reader](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L5419-L5483).
  Verify argument order, defaults, storage modes, range and error anchors
  for read, write and inherited access. Feed the directive value once.
- [ ] 16.7 **Measure writes and callback invocation.** Check `Obj.Prop() := v`
  and `Obj.Prop()[i] := v` against ordinary writes. For a function-valued
  property distinguish reading a reference, calling it and calling a nil
  result. Verify hint locations and getter, setter and callback counts.
- [ ] 16.8 **Preserve the visible declaration.** Combine promotion, generic
  specialization, descendant hiding and a helper property or method of the
  same name. Compare private, deprecated, static, write-only and inherited
  cases with the [existing indexed tests](internal/frontend/property_implicit_indexed_test.go).
  Pin the order of casing, deprecation, bracket hints, child errors and access
  checks. A rejected receiver must not trigger a getter.
- [ ] 16.9 **Check unchecked execution and printing.** Run each accepted form
  through `WithTypeCheck(false)` as well as a checked program. Test missing
  metadata and unsupported forms for script errors, never a panic or duplicate
  call. Round-trip grouped indices, `reintroduce` and compatibility brackets
  through [the printer](pkg/printer/) and both formatting profiles.

**Exit checks.** Run `go test -count=1 ./internal/frontend ./internal/semantic ./internal/interp/... ./internal/lower ./pkg/dwscript ./pkg/printer`
and the [formatter checks](CONTRIBUTING.md#formatter-checks). Keep
`FailureScripts/property_reintroduce1` and `2`, `SimpleScripts/property_reintroduce`
and both PropertyExpressions suites passing. Require identical traces on
supported compiled paths. Phase 17 owns malformed calls.

## Phase 17. Name lookup and diagnostic recovery

Use [compiler stops](docs/architecture/compile-stops.md) and
[the runner settings](internal/fixtureconfig/policy.go). Assert complete
ordered message lists, including severity, file, line, column and the
absence of messages beyond a stop.

- [ ] 17.1 **Measure qualified builtin lookup.** `Internal.Abs(-3)` and
  `System.Abs(-3)` currently produce a dot diagnostic. Identify the owning
  unit for each tested builtin and bind only its exported names. Compare
  call, reference and method syntax, mixed case, missing members and a
  shadowing parameter or imported unit. Keep [qualified specials](internal/frontend/unit_qualified_special_test.go)
  invalid and `Default.PrintLn` callable.
- [ ] 17.2 **Retain the callee on a truncated call.** `Default.Low(;` should
  stop with `Unknown name "Default.Low"` at 1:9. The parser currently reports
  `Expression expected` at 1:13. Pair it with `Default.Low(Integer)`,
  `FailureScripts/enums8` and [completed arguments](internal/frontend/truncated_call_test.go).
  Check that an unknown argument or pending forward cannot add a later error.
- [ ] 17.3 **Retain reached hints.** Compare `PrintLn(debugbreak(;` with the
  top-level form and `FailureScripts/debugbreak`. Require the reached casing
  hint at 1:9 before the closing-parenthesis error at 1:20 under pedantic
  settings. Compare strict, normal and disabled hints. Exercise comments,
  line breaks, a nested sibling and EOF.
- [ ] 17.4 **Recover malformed property calls.** Vary the last line of
  [property_reintroduce2](testdata/fixtures/FailureScripts/property_reintroduce2.pas)
  with `t.Prop2(1;`, `t.Prop2(` at EOF and `end`. Both malformed forms can
  retain the hint today at 10:17. Measure the two closing-parenthesis errors
  at 10:18 and 10:19 in the first case and the extra semicolon error at
  10:17 in the second. Cover implicit and inherited reads, discarded outer
  calls, late directives and later statements. Keep parse-only results distinct
  from checked recovery.
- [ ] 17.5 **Recover a read-only write inside a block.** Compare `begin t.Prop := 1; end;`
  with a top-level write, an invalid RHS, a writable property and
  `PropertyExpressionsFail/expr_write_readonly_property`. Pin the diagnostic
  for the unconsumed value. Preserve earlier messages and avoid duplicate
  RHS analysis.
- [ ] 17.6 **Track unused private record fields.** Compare unused, read,
  assigned, shadowed and accessor-backed fields with class fields. Record
  declaration identity in [usage tracking](internal/semantic/unused_warnings.go).
  Test symbol dictionary on/off and imports. Keep `class var` as a separate
  control. The [collector](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L13321-L13371)
  checks fields and methods, and [class variables](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L1470-L1473)
  have a distinct symbol type.
- [ ] 17.7 **Measure private hint timing.** Compare an earlier recoverable
  error, a terminal stop and a later missing body for fields, ordinary methods,
  overloaded methods and interface implementations. Preserve the field hint
  before all six missing bodies in `OverloadsFail/overloads_not_implem`.
  Verify each category's upstream hint and dictionary settings before extending
  case-mismatch coverage.

**Exit checks.** Run `go test -count=1 ./internal/parser ./internal/frontend ./internal/semantic ./cmd/dwscript ./pkg/dwscript`.
Compare `dwscript run --compile-only --dwscript-compatibility --hints pedantic`
with the frontend at identical settings, then run all compile-only suites
with their own settings. Repeat the ordering tests under `-count=10`.

## Phase 18. Standalone JavaScript profiles

Extend [standalone JS](internal/backend/js/emit.go) using the existing
[filter transformations](internal/backend/js/browser_release.go). Keep
the Node host, checked arithmetic, finalizers and exception locations.
The browser release preset deliberately omits checks and finalizers.

[UJSCodeGenTests](testdata/fixtures/UJSCodeGenTests.pas) starts from
[optimized compilation with assertions](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L38).
Each test starts with a fresh generator. All nine enable the symbol dictionary,
context map, closures and `coVariablesAsVarOnly`. “Inline” permits builtins to
be emitted directly. Only execution sets the `INLINE_MAGICS` define when
inlining is enabled.

| Upstream test | Optimize | Inline | Additional behaviour |
| --- | --- | --- | --- |
| `CompilationNormal` | yes | yes | Compile only |
| `CompilationWithMapAndSymbols` | yes | no | Compile only |
| `ExecutionNonOptimized` | no | no | Existing `js` report, verbose upstream emission |
| `ExecutionNonOptimizedWithInlineMagics` | no | yes | Inline with optimization off |
| `ExecutionOptimized` | yes | no | Optimize with inlining off |
| `ExecutionOptimizedWithInlineMagics` | yes | yes | Optimize and inline |
| `ExecutionOptimizedAndSmartLinked` | yes | yes | Smart-link and devirtualize |
| `ExecutionOptimizedAndObfuscated` | yes | yes | Rename private symbols |
| `ExecutionOptimizedObfuscatedSmartLinked` | yes | yes | Rename, smart-link and optimize for size |

### Fixture runner

- [ ] 18.1 **Model the nine configurations.** Add table-driven controls in
  [fixtureconfig](internal/fixtureconfig/javascript.go). Keep `CONDITION`,
  `JS_CODEGEN`, symbol dictionary, context map, closure and variable-argument
  settings scoped to this harness and its units. Test includes, unit lookup,
  pedantic compilation and the strict execution override for Algorithms and
  Functions folders. Verify reversing the profile order gives the same decisions.
- [ ] 18.2 **Select expectations before compilation.** Use the [existing 16 folders](cmd/backend-report/main.go)
  and 975 drivers, including BuildScripts `.dws` and excluding the three
  `array_element_var` names. Optimized runs use `.optimized.jstxt`, then
  `.jstxt`, then `.txt`. Require 1, 61 and 892 files respectively plus 21
  silent cases. Unoptimized runs use 62, 892 and 21. Check
  `SimpleScripts/compare_ints_table`, the empty `ignore_result.jstxt`, an
  unreadable expectation, whitespace, CRLF and absent files.
- [ ] 18.3 **Separate compilation from execution.** Extend the [backend runner](internal/backend/fixture/runner.go)
  to report verified emission, execution, matching frontend rejection and
  failure by stage. Prove compile-only never starts Node. In execution retain
  [diagnostic envelopes](internal/backend/fixture/profile.go), partial output,
  deadlines, output limits and timezone. Invalid tools and incomplete runs
  invalidate the report.
- [ ] 18.4 **Support the JS harness language settings.** Exercise the guarded
  `asm` in `SimpleScripts/external` and `FunctionsString/hextoint_err`.
  Reuse checked JS bindings for `@i`, externals and callbacks without a page
  or a DOM. Compare the Node observation with the upstream Chromium console
  framing on these controls. Keep the extension disabled for ordinary scripts.

### Emission and integration

- [ ] 18.5 **Separate transformations from the host.** Add
  `func EmitWithOptions(m *ir.Module, opts Options) ([]byte, error)` to
  `internal/backend/js`. Require `Options{}` to match `js.Emit` byte for byte.
  Keep inlining, optimization, smart linking, devirtualization, obfuscation
  and size reduction independently testable. Share constant folding and the
  esbuild transform with `EmitBrowser`. Keep `EmitForUJSCodeGen`'s Variant
  conventions separate. Verify repeated emission from one immutable verified
  module in any order, including an unsupported builtin in a dead routine.
- [ ] 18.6 **Implement and test inline builtins.** Choose supported operations
  from the pin, show the difference in emitted calls with inlining on and off,
  and preserve evaluation count, error behaviour and argument conversion.
  Check `HexToInt` with bad input and a valid control. Changing a define alone
  cannot establish inlining.
- [ ] 18.7 **Optimize checked expressions.** Prove a constant calculation
  disappears. Exercise signed 64-bit overflow, shifts at 32 and 64, negative
  zero, NaN and division by zero. Keep thrown errors, writes, retain/release
  operations and calls in order. Compare output and failure positions with
  unoptimized production code.
- [ ] 18.8 **Smart-link standalone programs.** Port `ClassSimple`, `AliasedRecord`,
  `UnusedRecord` and `AnonymousProc` from [UJSSmartLinkerTests](testdata/fixtures/UJSSmartLinkerTests.pas).
  Check retained and removed functions and type metadata before renaming.
  Preserve entry, unit initialization/finalization, constructors, destructors,
  dispatch tables, callbacks and embedded references. Prove the surviving
  functions execute and a dead function disappears.
- [ ] 18.9 **Devirtualize only proven targets.** Compare a unique slot with
  an override reached through a base, an interface and a metaclass. Assert
  a direct call only in the proven case. Retain nil checks, receiver lifetime
  and evaluation order.
- [ ] 18.10 **Check obfuscation and size separately.** Prove a private
  identifier changes while published, external and diagnostic names remain
  usable. Test reserved words, shadowing, captured locals and runtime name
  collisions. Compare byte counts with and without size optimization on a
  fixed sample. Require deterministic, valid CommonJS and ES module output.
- [ ] 18.11 **Expose explicit CLI choices.** Add `--js-optimize`, `--js-inline-magics`,
  `--js-smart-link` and `--js-obfuscate` to [compile](cmd/dwscript/cmd/compile.go).
  Let [backend-report](cmd/backend-report/) select a row by upstream test name
  with `--js-profile`. Reject unknown profiles and invalid target combinations
  before writing. Run Node on the actual artifact, preserve an existing output
  on transform failure and keep the default production command unchanged.
- [ ] 18.12 **Gate every profile.** Add `just js-profile-check` to run the
  nine rows in CI with the [existing name checks](internal/backend/fixture/floor.go).
  Test one omitted driver, a lost execution replaced by a diagnostic, a wrong
  expectation and a missing runtime. Compare the optimized production variants
  with ordinary production by driver. Resolve all new losses and explain any
  remaining upstream differences by name. Start each execution profile with
  the named `js` passes, using that profile's own expectations. Investigate
  every difference before recording independent per-profile floors.

**Exit checks.** Report all 1,950 compile-only and 6,825 execution-profile
outcomes, counting expected compile errors separately. Require no missing or
skipped results. Preserve the [two existing reports](docs/decisions/compiler-backends.md#javascript-fixture-scores)
at `c53be22e`, including the production 90% floor in every folder.

| Report | Matching executions | Matching diagnostics | Total matches |
| --- | ---: | ---: | ---: |
| `js` | 922 | 17 | 939/975 |
| `js-dwscript` | 935 | 13 | 948/975 |

Repeat `go run ./cmd/backend-report --target wasm --corpus --check` and
`just filter-check`. Keep all 129 template results.

## Phase 19. Pascal source outlines

[UCodeDOMTests](testdata/fixtures/UCodeDOMTests.pas) parses Pascal source,
including unresolved names, and compares the syntax tree as text. It never
executes these files. Give [DOMParser](testdata/fixtures/DOMParser/) its own
check alongside the existing formatter tests.

- [ ] 19.1 **Pin the three comparisons.** Add `TestCodeDOM` under
  `internal/testutil/codedom`. Inventory each of the 23 `.pas`/`.txt` pairs,
  each of the 46 inline compact assertions and the `ParseWithoutErrors` list.
  Reject duplicate names, missing partners and changes to the exclusion list.
  For verbose text apply only the upstream CRLF conversion and final right trim.
- [ ] 19.2 **Retain concrete tokens.** Build `internal/codedom` on
  [raw lexing](internal/lexer/raw_comments_test.go) and [parser](internal/parser/)
  spans. Preserve spelling, escaped names, literal pieces, delimiters,
  comments, inactive directives and blank lines. Verify `const_comment`,
  `TailComment` and `Conditionals`. Never read an included file or run semantic
  analysis to produce an outline.
- [ ] 19.3 **Render expressions and statements.** Implement the verbose tree
  and derive compact depth prefixes from the same nodes. Check `call.add.mult`,
  `call.mult.add`, `array_field`, `call_nested`, `unary`, ranges, dangling
  `else`, `case` and loop bodies. Compare the first differing line or node.
- [ ] 19.4 **Render declarations.** Exercise `class_decl`, `forward`,
  `property_index_decl`, `const_record` and `type_section`. Retain separators,
  visibility, comments and line flags. Prefix genuine parser messages in
  source order and add a malformed control that cannot pass as an empty tree.
- [ ] 19.5 **Run the larger parse check.** Select `.pas` in the 14 upstream
  folders including BuildScripts units. Of 874 files exclude only
  `conditionals_ifndef.pas`, `include_expr.pas`, `Sections.pas` and
  `UnfinishedDirective.pas`. Resolve remaining grammar gaps by name. Add a
  CI command and document how to reproduce a single outline.

**Exit checks.** Require 23/23 verbose, 46/46 compact and 870/870 error-free
parses. Run `go test -count=1 ./internal/lexer ./internal/parser ./internal/codedom ./internal/testutil/codedom`
and the [formatter checks](CONTRIBUTING.md#formatter-checks). Keep this
parse-only comparison out of interpreter scores.

## Phase 20. Host capabilities

Make restrictions explicit for embedders. Today [compilation](pkg/dwscript/dwscript.go)
can read dependencies independently of [WithPlatform](pkg/dwscript/options.go).
Native execution uses host files by default. A capability policy governs the
engine's service calls. A Go callback still has the authority of its host process.

- [ ] 20.1 **Map existing access paths.** Extend [platform tests](pkg/dwscript/platform_test.go)
  with recording services. Trace source includes, units, template dependencies,
  file builtins, shared variables, clock, sleep, output and Go callbacks from
  compile through finalization. Record which calls happen before `Run` and which
  are available with unchecked evaluation, checked AST and VM execution.
- [ ] 20.2 **Add explicit grants.** Introduce `WithCapabilities(Capabilities) Option`
  in [pkg/dwscript](pkg/dwscript/). Omitting the option preserves existing
  behaviour. An explicit empty policy grants no source roots, file access,
  shared state, clock, sleep, registered calls or optional libraries. Treat
  configured output separately. Run `Print(7)` through a configured writer
  under both policies and verify the writer receives exactly `7`. Copy lists
  at engine construction. Reject invalid or conflicting settings and test
  option order with `WithPlatform`.
- [ ] 20.3 **Constrain dependency lookup.** Route [unit search](internal/units/search.go),
  source reads, nested includes and [template expansion](internal/filter/include.go)
  through granted roots, including metadata lookups, alternate spellings and
  caches. Verify relative paths, symlinks, case collisions, cycles, inactive
  directives, paths supplied with `CompileNamed` and the absence of implicit
  environment or working-directory fallback under a restricted policy.
- [ ] 20.4 **Separate file reads and writes.** Enforce the executing engine's
  permissions at [the builtin boundary](internal/builtins/file.go). Test read-only,
  write-only, both and neither with native temporary roots, injected filesystems
  and the Wasm virtual filesystem. A denied operation must give a positioned
  script error without invoking the underlying operation or truncating a file.
- [ ] 20.5 **Isolate mutable services.** Test clock and sleep separately with
  a fake clock. Cover global, private and queue operations, lazy defaults,
  expiry and [explicit sharing](pkg/dwscript/globalvars.go). A restricted run
  must never fall back to process-wide storage. Verify isolation between two
  engines, two runs and two units under the race detector.
- [ ] 20.6 **Restrict registered calls by identity.** Apply grants to functions,
  bound methods, aliases and callback references. Check case-insensitive lookup,
  shadowing, changed signatures, missing registrations and unchecked calls.
  Reuse [host call validation](pkg/dwscript/ffi.go) before initialization for
  checked programs. Enforce grants at invocation on paths without metadata.
- [ ] 20.7 **Keep grants out of reusable programs.** Compile on one engine and
  run on a more restricted one, then reverse them. Exercise `Engine.Eval`,
  templates, lazy VM compilation, [VM services](internal/bytecode/services.go)
  and DWC reload. A cached program or artifact must confer no access to the
  compiling host. Unsupported host bindings must still fail explicitly.
- [ ] 20.8 **Publish the host contract.** Add runnable examples for a restricted
  evaluator, a read-only unit root and an explicitly granted callback. Document
  the default native and Wasm settings, compile-time versus runtime grants,
  output, generated code and the boundary around arbitrary Go code and page JS.
  Keep [file access guidance](README.md#filesystem-access) and API examples aligned.

**Exit checks.** Run `go test -count=1 -race ./pkg/dwscript ./internal/builtins ./internal/bytecode ./internal/units ./internal/filter`,
`just wasm-test-unit`, `just wasm-smoke` and `just filter-check`. For each grant
pair a successful operation with a denied operation and verify the host call
count. Repeat the existing unconfigured-engine and VM compatibility tests.

## Phase 21. Host units and callbacks

Build the opt-in path used by phases 22–26. Keep [host suites](docs/decisions/out-of-scope.md)
outside the language score. Each library must work through the actual embedding
API, with its names absent from an engine that did not install it.

- [ ] 21.1 **Inventory optional fixtures.** Add a separate runner in
  `internal/testutil/hosttest`. Inventory the 73 drivers for phases 21–26
  up front. Report planned suites separately until their phase ships. Map each
  driver to its upstream setup, units, expected text, allowed services and
  support files. Distinguish a missing expectation, required silence,
  compilation failure and unavailable service.
  Reject duplicate names, absent files and unreported drivers. Keep
  [interpreter discovery](internal/fixtureconfig/policy.go) unchanged.
- [ ] 21.2 **Register a typed host unit.** Add `func (e *Engine) RegisterUnit(unit HostUnit) error`
  in `pkg/dwscript`. A `HostUnit` supplies its name, dependencies, visibility,
  declarations and Go implementations before compilation.
  Use existing unit resolution, [signature checking](pkg/dwscript/ffi.go) and
  `pkg/ident`. Check imports, implicit visibility where upstream requires it,
  duplicate names, private members, dependency order and failed registration
  without partial installation. Keep ordinary `RegisterFunction` calls working.
- [ ] 21.3 **Make host object lifetime explicit.** Bind the required constructors,
  fields, properties, methods and cleanup through [runtime metadata](internal/interp/runtime/).
  Test identity, nil, inheritance, failure midway through construction, explicit
  `Free` and final release. Verify exactly one cleanup and a defined error on
  later use. Store mutable handles in the execution that owns them.
- [ ] 21.4 **Match External.** Reproduce the implicit `Helper` unit and typed
  bindings in [UExternalFunctionTests](testdata/fixtures/UExternalFunctionTests.pas).
  Run [simple.pas](testdata/fixtures/External/simple.pas) unchanged. Assert
  argument order, boxed-string lifetime, both caught exceptions, the integer
  return of 6 and empty output. A missing or mismatched binding must fail before
  its first side effect. Keep this special setup out of the default CLI.
- [ ] 21.5 **Bridge delegate calls.** Use [Test.Delegate](testdata/fixtures/DelegateTestLibModule.pas)
  with `factory.pas` as a support unit. Exercise `CallEvent`, `CallFunc`,
  `CallMe`, receiver identity and re-entry with `eventL0` through `eventL2` and
  the function and method pointer drivers. Check exception propagation and
  rejection after a callback's lifetime ends.
- [ ] 21.6 **Retain and release event handlers.** Run the delegate, method,
  factory, manual-free and automatic-free cases. Replace and clear `TFoo.OnTest`,
  then release the sender. Test repeated and concurrent runs with separate
  owners. Keep callback state out of reusable compiled programs.
- [ ] 21.7 **Supply an in-memory request.** Follow [UdwsWebLibModuleTest](testdata/fixtures/UdwsWebLibModuleTest.pas)
  for `WebLib/webrequest`. Inject `GET` and the `Hello` header so output is
  `GET` then `World`. Check absent headers, no configured request and two
  concurrent requests. This case needs no network service.
- [ ] 21.8 **Gate opt-in runs.** Add `just host-check` to run the inventory and
  each installed suite in CI. Include a missing result and a disabled library
  as negative controls. Check the same sources through `Engine.Compile` and
  repeated `Run` calls. Document library installation and service requirements.

**Exit checks.** Require 1/1 External, 13/13 DelegateLib and the one local
WebLib request. Verify the support unit is never run as a driver. Run
`go test -count=1 -race ./pkg/dwscript ./internal/testutil/hosttest`. Apply
these checks to each subsequent library, with network and host files disabled
and the ordinary language reports unchanged.

## Phase 22. Collections and file helpers

Use [UdwsClassesTests](testdata/fixtures/UdwsClassesTests.pas),
[UdwsIniFileTests](testdata/fixtures/UdwsIniFileTests.pas) and
[UdwsFunctionsTests](testdata/fixtures/UdwsFunctionsTests.pas) to select
portable operations that work without granting filesystem access.

- [ ] 22.1 **Bind strings and builders.** Cover `TStringBuilder`, `TStrings`,
  `TStrings2`, `TStrings_in`, `TStrings_names` and `inference`. Verify default
  indexing, append, escaping, line endings, lookup, sorting and bounds errors.
- [ ] 22.2 **Bind object collections.** Use `TList`, `TStrings_objects`,
  `subclass1` and `contained` for nil entries, object identity, subclass
  dispatch and ownership. Trace removals, replacement and teardown.
- [ ] 22.3 **Compare in-memory compression.** Exercise `deflate_compressor`
  and `zip_in_memory`. Compare bytes, CRC, lengths, entry order and empty
  entries. Test malformed data, repeated close and bounded decompression.
  Keep a byte mismatch visible even if a round trip succeeds.
- [ ] 22.4 **Implement in-memory INI operations.** Match `memory` and
  `erase_delete` for section order, missing keys, updates, key deletion,
  section erasure and exact serialization. Check isolation across instances.
- [ ] 22.5 **Implement pure path operations.** Match `FunctionsFile/changefileext`
  and `extract` for empty names, drive paths, UNC names and trailing separators
  on every host OS. Verify zero filesystem calls, even with access denied.

**Exit checks.** Require `just host-check` to match 12/12 ClassesLib, 2/2
IniFileLib and both named FunctionsFile cases. Report the other 13 file
drivers separately. Run the existing [platform tests](pkg/dwscript/platform_test.go)
to check the two built-in text operations.

## Phase 23. Script attributes and reflection

Expose only script declarations described by [FunctionsRTTI](testdata/fixtures/FunctionsRTTI/).
Use the engine's own metadata. Direct Delphi RTTI and unrestricted reflection
over Go objects remain excluded.

- [ ] 23.1 **Preserve attribute attachment.** Extend [attribute checking](internal/semantic/analyze_attributes.go)
  from type constructors to supported members. Bind the target declaration,
  argument values and order through specialization and unit import. Check
  short names, invalid targets, repeated attributes, AST traversal and both
  printer profiles. Keep both `AttributesFail` diagnostic lists exact.
- [ ] 23.2 **Expose typed attribute data.** Match `class_attribs` through
  `TypeOf` and `RTTIRawAttributes`. Verify `MyAttribute`, `TCustomAttribute`
  and `MyAttribute` in order. Separate immutable type identity from attribute
  instances owned by a run. Check failed constructors and cleanup.
- [ ] 23.3 **Enumerate fields and properties.** Match `field_enum` and
  `property_enum` for published members, ancestors, types, capabilities and
  direct versus computed accessors. Verify the writes reach the original
  receiver. Exclude hidden members and reject incompatible receivers.
- [ ] 23.4 **Bind method invocation.** Match `method_enum` and `method_call`
  for signatures, overloaded and overridden methods, dispatch slots, static
  methods and inherited order. Check argument conversion, wrong arity,
  abstract calls and exception propagation.
- [ ] 23.5 **Assign events through metadata.** In `property_event` set the
  second handler through the reflected setter. Require 1 followed by 4.
  Check nil and wrong-signature handlers and release of the prior target.

**Exit checks.** Require `just host-check` to match 6/6 RTTI results.
Run `go test -count=1 ./internal/frontend ./pkg/ast ./pkg/printer ./pkg/dwscript`,
the two attribute diagnostic cases and the formatter corpus. Verify disabled
reflection cannot enumerate a registered host object.

## Phase 24. Numeric libraries

Keep these libraries independently selectable. Follow the [math runner](testdata/fixtures/UdwsFunctionsTests.pas)
and [BigInteger runner](testdata/fixtures/UBigIntegerTests.pas). Preserve
ordinary Integer width, operator resolution and formatting on 386 and amd64.

- [ ] 24.1 **Bind complex numbers.** Implement `TComplex` constants, component
  access, arithmetic, helpers, overloads and output. Match `basic`, `abs`,
  `neg`, `mult`, `div` and `exp`. Check mixed operands, zero, signed values,
  formatting precision and the existing scalar `Abs`.
- [ ] 24.2 **Bind vectors.** Match `FunctionsMath3D/basic` for four components,
  typed constants, addition, subtraction, scalar multiplication in both
  directions and the final dot product of 105. Check normalization, record
  copies and every space and line in `death_star`.
- [ ] 24.3 **Represent arbitrary precision values.** Use Go's `math/big` with
  explicit copy semantics. Cover `basic_add`, `basic_mul_mod`, `negate` and
  `float_cast`. Test zero values, negative division, truncation, conversion
  failures, values beyond 64 bits and assignment without shared mutation.
- [ ] 24.4 **Check bit and blob conversions.** Match `bitlength`, `bitset`,
  `bittest`, `popcnt`, `blob`, `blob_format` and `blob_format2`. Check bit
  boundaries, leading zeroes, signed values and exact bytes in both directions
  without requiring a database.
- [ ] 24.5 **Check the remaining numeric helpers.** Run `modinv`, `modpow`,
  `isprime`, `rabin_miller` and `random` against their original expectations
  with standard library operations. Keep random state local to a run. Test
  invalid inputs and repeat with a controlled source in tests to distinguish
  an unstable expectation from an incorrect result.

**Exit checks.** Require `just host-check` to match 6/6 FunctionsMathComplex,
2/2 FunctionsMath3D and 16/16 BigInteger. Rerun FunctionsMath and both operator
overload suites with each library enabled and disabled. Keep optional
`JS_BIGINTEGER` out of the 975-driver JS inventory.

## Phase 25. JSON queries

Follow [ULinqJsonTests](testdata/fixtures/ULinqJsonTests.pas) with the
[existing JSON model](docs/guide/json-type-mapping.md). All six
[LinqJSON scripts](testdata/fixtures/LinqJSON/) use local values.

- [ ] 25.1 **Parse and bind `from`.** Enable query syntax only for the query
  extension. Preserve ordinary identifiers and source spans. Add visitor and
  printer coverage for the new syntax. Match `base`, keep the input unmodified
  and diagnose missing sources and malformed clauses at the original token.
- [ ] 25.2 **Filter and order.** Match `where` and `order`. Resolve a field
  in row scope, distinguish a missing key from JSON null and check empty
  results. Verify descending output 2 then 1, equal-key order, and a single
  evaluation of the source.
- [ ] 25.3 **Group and project.** Match `group` and `select` including the
  order of keys (2, 1, 0), descending IDs within each group, preservation of
  duplicates and the shape of projected rows. Check a missing field and mixed
  value types.
- [ ] 25.4 **Pass the result to a callback.** Match `into` through the checked
  `@processor` signature. Verify a typed array containing 2 then 1, callback
  count, exception propagation and invalid signatures. Keep database-backed
  `Linq` queries outside this extension.

**Exit checks.** Require 6/6 in `just host-check` and unchanged JSONConnectorPass
and JSONConnectorFail results. Run the parser, visitor and formatter tests
with the extension enabled and disabled.

## Phase 26. Time series and tables

Use [UdwsTimeSeriesTests](testdata/fixtures/UdwsTimeSeriesTests.pas) and the
[standalone table example](testdata/fixtures/TabularLib/newcolumns_compute.pas).
The other 15 TabularLib programs construct SQLite datasets.

- [ ] 26.1 **Bind `System.Data.TimeSeries`.** Match `basic_unnamed` and `next`
  for empty sequences, out-of-order inserts, gaps, range endpoints and
  `NextTimeStamp` updating its caller. Test duplicate timestamps and unknown
  sequences against the reference.
- [ ] 26.2 **Preserve samples through optimization.** Match `nans`, `ranges`
  and `rounding` before and after `Optimize`. Compare both returned arrays,
  count, precision, missing samples, `tseoIgnoreNulls` and seeded wide ranges.
- [ ] 26.3 **Evaluate in-memory columns.** For `newcolumns_compute` add a
  Float column of 1,000 values, derive squared and difference columns, drop
  the inputs and sum the remaining column. Require `333333000`. Check unknown
  columns, mismatched lengths, malformed expressions and empty tables.
- [ ] 26.4 **Check isolation and limits.** Exercise repeated runs, independent
  tables and release after a failed calculation. Verify the portable cases
  neither load a database driver nor access a host file. Document exactly
  which functions and fixture names the library supports.

**Exit checks.** Require `just host-check` to match 5/5 TimeSeriesLib and the
one named TabularLib result. Report 1/16 coverage for TabularLib until the
remaining drivers have their own supported host. Across phases 21–26 verify
73 distinct drivers, each with a matching result and no skips.

## Scope boundaries

The [20 categories excluded from v1](cmd/fixture-report/main.go#L61-L76)
contain 219 scored fixtures. Phase 19 compares 23 as Pascal outlines. Phases
21–26 cover 72 more, plus the separately unscored `External/simple.pas`.
`DelegateLib/factory.pas` supplies a unit. The other 124 scored fixtures and
the additional work below need a change of target or a specific host contract.
Keep the [scope decision](docs/decisions/out-of-scope.md) and full inventory intact.

| Remaining work | Condition for a new phase |
| --- | --- |
| 13 FunctionsFile drivers using `TestTempPath` | A portable host contract for handles, directory changes, timestamps, locking and cleanup |
| 36 DataBaseLib, seven Linq and 15 other TabularLib drivers | An explicitly supplied database provider, supported dialect, fixture data and lifetime rules |
| Two WebLib DNS drivers, remote HTML retrieval, scraping and embedded JS execution | A separate host use case and a reproducible offline comparison |
| 19 COMConnector, eight COMConnectorFailure, three SystemInfoLib and four GraphicsLib drivers, plus Model3D, native assembly and Delphi RTTI | A platform-specific integration decision and a maintained test host |
| 17 CryptoLib drivers | A defined host API, supported library and independent compatibility criteria |
| Other statistical or matrix functions | A named operation with a reference example beyond the phase 24 drivers |

Retain the [string model](docs/decisions/string-encoding.md), the portable
Memory checks and the [declined refactors](docs/decisions/known-divergences.md#refactors-not-worth-doing).
Neither a TODO count nor a file's length is a completion target.

## Completed work

Phases 1–10 are recorded in [history](docs/history/). The most recent
completed checklists are linked below.

## Phase 11. Bytecode VM

- [x] **11.1–11.17 complete.** The experimental VM runs checked source and
  DWC 2.0 files. Both paths matched 973 of 976 scored drivers. See the
  [completed checklist](https://github.com/CWBudde/go-dws/blob/e89dbd26fbc791deea5cd5df72709bda8fb7adf7/PLAN.md#phase-11-bytecode-vm),
  [progress log](docs/history/progress-log-2026-12.md#phase-11-bytecode-vm)
  and [coverage and measurements](docs/decisions/bytecode-vm.md#corpus-checks).

## Phase 12. Filter scripts

- [x] **12.1–12.15 complete.** The opt-in [template compiler](docs/guide/templates.md)
  matched 10 HTML outputs, 57 ordinary JS pages, the same 57 pages in release
  mode and five diagnostic lists, with no skipped drivers. See the
  [completed checklist](https://github.com/CWBudde/go-dws/blob/fc7de4efea77f695d944245c426a48e9201846f1/PLAN.md#phase-12-filter-scripts),
  [progress log](docs/history/progress-log-2026-12.md#phase-12-filter-scripts)
  and [CI checks](testdata/fixtures/README.md#template-filter-checks).

## Phase 13. Formatter style

- [x] **13.1–13.11 complete.** The opt-in `dwscript fmt --style upstream`
  matches all five AutoFormat pairs through preview and checked writes.
  Of 820 trusted inputs, 819 preserve program behaviour and produce identical
  bytes on a second pass. `SimpleScripts/include_expr.pas` is refused because
  it uses location-sensitive macros. See the [completed checklist](https://github.com/CWBudde/go-dws/blob/385321244a809b2266d106adf070c0126db63eac/PLAN.md#phase-13-formatter-style),
  [progress log](docs/history/progress-log-2026-12.md#phase-13-formatter-style)
  and [formatter profiles](docs/decisions/formatter-style-guide.md).
