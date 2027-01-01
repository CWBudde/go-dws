# go-dws work plan

## Open work

Verify the Phase 18 exit checks.
Work down one checklist at a time. The dependencies below allow independent
work on the JavaScript backend, parser tools and embedding API.

| Phase | Depends on | Completion check |
| --- | --- | --- |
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

- Phases 1–17 are complete. See [history](docs/history/), the [documentation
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
- Keep the [two intentional string differences](docs/decisions/known-divergences.md#fixtures-that-cannot-pass-as-written)
  visible in both interpreter runners. Add shared execution cases to [equivalence](internal/testutil/equivalence/cases.go)
  when lowering changes. Keep each backend, outline and optional library report separate.

### Review focus

| Case | What the test must prove |
| --- | --- |
| A driver silently drops out (18.12, 19.1, 21.1) | Each report fails even if the remaining results match. |
| A program crosses engines (20.7, 21.6) | The executing engine controls access and owns live handles. |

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

- [x] [18.1](https://github.com/CWBudde/go-dws/commit/a84c4345f8d089e78326b26221c675b26178026e) **Model the nine configurations.** Add table-driven controls in
  [fixtureconfig](internal/fixtureconfig/javascript.go). Keep `CONDITION`,
  `JS_CODEGEN`, symbol dictionary, context map, closure and variable-argument
  settings scoped to this harness and its units. Test includes, unit lookup,
  pedantic compilation and the strict execution override for Algorithms and
  Functions folders. Verify reversing the profile order gives the same decisions.
- [x] [18.2](https://github.com/CWBudde/go-dws/commit/a53ec881a36d43b04803f19c774831bfec6ed47c) **Select expectations before compilation.** Use the [existing 16 folders](cmd/backend-report/main.go)
  and 975 drivers, including BuildScripts `.dws` and excluding the three
  `array_element_var` names. Optimized runs use `.optimized.jstxt`, then
  `.jstxt`, then `.txt`. Require 1, 61 and 892 files respectively plus 21
  silent cases. Unoptimized runs use 62, 892 and 21. Check
  `SimpleScripts/compare_ints_table`, the empty `ignore_result.jstxt`, an
  unreadable expectation, whitespace, CRLF and absent files.
- [x] [18.3](https://github.com/CWBudde/go-dws/commit/36ce7771b53bd8c8c8d8c6f1b87e808cbdcf7482) **Separate compilation from execution.** Extend the [backend runner](internal/backend/fixture/runner.go)
  to report verified emission, execution, matching frontend rejection and
  failure by stage. Prove compile-only never starts Node. In execution retain
  [diagnostic envelopes](internal/backend/fixture/profile.go), partial output,
  deadlines, output limits and timezone. Invalid tools and incomplete runs
  invalidate the report.
- [x] [18.4](https://github.com/CWBudde/go-dws/commit/8ef489dd57c2ecaa568371526f4bd8dabe765241) **Support the JS harness language settings.** Exercise the guarded
  `asm` in `SimpleScripts/external` and `FunctionsString/hextoint_err`.
  Reuse checked JS bindings for `@i`, externals and callbacks without a page
  or a DOM. Compare the Node observation with the upstream Chromium console
  framing on these controls. Keep the extension disabled for ordinary scripts.

### Emission and integration

- [x] [18.5](https://github.com/CWBudde/go-dws/commit/f45a688c2df281d391f6de99820fa375ce7b9bb4) **Separate transformations from the host.** Add
  `func EmitWithOptions(m *ir.Module, opts Options) ([]byte, error)` to
  `internal/backend/js`. Require `Options{}` to match `js.Emit` byte for byte.
  Keep inlining, optimization, smart linking, devirtualization, obfuscation
  and size reduction independently testable. Share constant folding and the
  esbuild transform with `EmitBrowser`. Keep `EmitForUJSCodeGen`'s Variant
  conventions separate. Verify repeated emission from one immutable verified
  module in any order, including an unsupported builtin in a dead routine.
- [x] [18.6](https://github.com/CWBudde/go-dws/commit/4aecd301290a78a8a33dab590ab0e4a96ece1383) **Implement and test inline builtins.** Choose supported operations
  from the pin, show the difference in emitted calls with inlining on and off,
  and preserve evaluation count, error behaviour and argument conversion.
  Check `HexToInt` with bad input and a valid control. Changing a define alone
  cannot establish inlining.
- [x] [18.7](https://github.com/CWBudde/go-dws/commit/5a830215f3b72f4f8001c6cd87b9d68ee82f8361) **Optimize checked expressions.** Prove a constant calculation
  disappears. Exercise signed 64-bit overflow, shifts at 32 and 64, negative
  zero, NaN and division by zero. Keep thrown errors, writes, retain/release
  operations and calls in order. Compare output and failure positions with
  unoptimized production code.
- [x] [18.8](https://github.com/CWBudde/go-dws/commit/c165984908a2925df87de8007262a5d403329fe0) **Smart-link standalone programs.** Port `ClassSimple`, `AliasedRecord`,
  `UnusedRecord` and `AnonymousProc` from [UJSSmartLinkerTests](testdata/fixtures/UJSSmartLinkerTests.pas).
  Check retained and removed functions and type metadata before renaming.
  Preserve entry, unit initialization/finalization, constructors, destructors,
  dispatch tables, callbacks and embedded references. Prove the surviving
  functions execute and a dead function disappears.
- [x] [18.9](https://github.com/CWBudde/go-dws/commit/fc20a4c96119b619d8c6045ad191bf6fa88173ca) **Devirtualize only proven targets.** Compare a unique slot with
  an override reached through a base, an interface and a metaclass. Assert
  a direct call only in the proven case. Retain nil checks, receiver lifetime
  and evaluation order.
- [x] [18.10](https://github.com/CWBudde/go-dws/commit/31f8f874c60532ebd55f6c86c31fa8502c61737d) **Check obfuscation and size separately.** Prove a private
  identifier changes while published, external and diagnostic names remain
  usable. Test reserved words, shadowing, captured locals and runtime name
  collisions. Compare byte counts with and without size optimization on a
  fixed sample. Require deterministic, valid CommonJS and ES module output.
- [x] [18.11](https://github.com/CWBudde/go-dws/commit/320204dbce74f00ca6a5f5bbc6d9d82618ffc908) **Expose explicit CLI choices.** Add `--js-optimize`, `--js-inline-magics`,
  `--js-smart-link` and `--js-obfuscate` to [compile](cmd/dwscript/cmd/compile.go).
  Let [backend-report](cmd/backend-report/) select a row by upstream test name
  with `--js-profile`. Reject unknown profiles and invalid target combinations
  before writing. Run Node on the actual artifact, preserve an existing output
  on transform failure and keep the default production command unchanged.
- [x] [18.12](https://github.com/CWBudde/go-dws/commit/310f79e881498ef751378876ad8aa77abb6d18cd) **Gate every profile.** Add `just js-profile-check` to run the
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

## Phase 14. Types and contracts

- [x] **14.1–14.7 complete.** `SizeOfSpecial` prints exactly `112` on the
  evaluator, VM, reloaded DWC, both JS profiles, Wasm and native LLVM.
  Regression tests cover callback comparisons, subrange writes, parser-only
  invariant clauses and early construction of abstract classes. See the
  [completed checklist and commits](https://github.com/CWBudde/go-dws/blob/07e239bfb9c6bf1a5cb72dc9ebbe2a87f3876303/PLAN.md#phase-14-types-and-contracts),
  [measurements](docs/history/progress-log-2026-12.md#phase-14-types-and-contracts)
  and [compatibility limits](docs/decisions/known-divergences.md#working-controls).

## Phase 15. Callable signatures and overloads

- [x] **15.1–15.8 complete.** The compiler tracks helper bodies by signature
  and preserves overload choices, defaults and callback arguments through
  execution. Both interpreter runners matched all 150 named fixtures.
  All 84 shared cases passed on the evaluator and compiled targets.
  See the [completed checklist and commits](https://github.com/CWBudde/go-dws/blob/9e73ed7a12b3a3f31214910facc4432e92192016/PLAN.md#phase-15-callable-signatures-and-overloads),
  [measurements](docs/history/progress-log-2026-12.md#phase-15-callable-signatures-and-overloads),
  [verification results](docs/history/progress-log-2026-12.md#phase-15-verification)
  and [unverified overload case](docs/history/progress-log-2026-12.md#157-helper-ranking-and-argument-context).

## Phase 16. Indexed records and property calls

- [x] **16.1–16.9 complete.** Named and default record indices preserve
  writable arguments. Property reads, writes and callbacks keep the selected
  declaration and evaluate each operand once. Both interpreter runners
  matched all 32 named fixtures. All 136 shared cases passed across supported
  execution paths and all 408 printer and formatter round trips passed.
  See the [completed checklist and commits](https://github.com/CWBudde/go-dws/blob/b06c982c39ecdbd5b64468c44bf6e4cd185c139b/PLAN.md#phase-16-indexed-records-and-property-calls),
  [measurements](docs/history/progress-log-2026-12.md#phase-16-indexed-records-and-property-calls),
  [verification results](docs/history/progress-log-2026-12.md#phase-16-verification)
  and [unverified static inherited access](docs/history/progress-log-2026-12.md#168-property-declaration-visibility).

## Phase 17. Name lookup and diagnostic recovery

- [x] **17.1–17.7 complete.** Qualified builtins resolve in their owning
  units. Interrupted calls and rejected property writes preserve reached
  diagnostics. Private hints identify the selected declarations and precede
  missing bodies. Both fixture runners matched all 641 scored in-scope
  compile-only cases. See the [completed checklist and commits](https://github.com/CWBudde/go-dws/blob/b618d41271cf438d48f10f8707d1e38b7bd61a28/PLAN.md#phase-17-name-lookup-and-diagnostic-recovery),
  [measurements](docs/history/progress-log-2026-12.md#phase-17-name-lookup-and-diagnostic-recovery),
  [review fixes](docs/history/progress-log-2026-12.md#phase-17-review-fixes)
  and [verification results](docs/history/progress-log-2026-12.md#phase-17-verification).
