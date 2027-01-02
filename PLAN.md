# go-dws work plan

## Open work

The **Phase 26 exit checks** passed. See the [review notes](docs/history/progress-log-2027-01.md#phase-26-review).
Work down one checklist at a time. Phase 26 builds on the host
capabilities and bindings in phases 20 and 21.

| Phase | Depends on | Completion check |
| --- | --- | --- |
| [26. Time series and tables](#phase-26-time-series-and-tables) | 21 | Five time series and one database-free table driver |

### Working rules

- Phases 1–25 are complete. See [history](docs/history/), the [documentation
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
- Run [`just host-check`](docs/guide/host-units.md) and
  `go test -count=1 -race ./pkg/dwscript ./internal/testutil/hosttest`
  for each new library. Use the public embedding API. Compile each driver once
  and run it twice with network and host files disabled. Keep support units
  out of the driver count and preserve the ordinary language reports.

### Review focus

| Case | What the test must prove |
| --- | --- |
| A driver silently drops out ([21.1](docs/history/progress-log-2027-01.md#211-optional-fixture-inventory)) | Each report fails even if the remaining results match. |
| A program crosses engines ([20.7](docs/history/progress-log-2027-01.md#207-reusable-programs-and-dwc), [21.6](docs/history/progress-log-2027-01.md#216-retained-handlers)) | The executing engine controls access and owns live handles. |

## Phase 26. Time series and tables

Use [UdwsTimeSeriesTests](testdata/fixtures/UdwsTimeSeriesTests.pas) and the
[standalone table example](testdata/fixtures/TabularLib/newcolumns_compute.pas).
The other 15 TabularLib programs construct SQLite datasets.

- [x] 26.1 **Bind `System.Data.TimeSeries`.** Match `basic_unnamed` and `next`
  for empty sequences, out-of-order inserts, gaps, range endpoints and
  `NextTimeStamp` updating its caller. Test duplicate timestamps and unknown
  sequences against the reference.
  [631946d3](https://github.com/CWBudde/go-dws/commit/631946d364e0d378408bef19f29848bc8c6aa6c2) · [26.1 results](docs/history/progress-log-2027-01.md#261-time-series-binding)
- [x] 26.2 **Preserve samples through optimization.** Match `nans`, `ranges`
  and `rounding` before and after `Optimize`. Compare both returned arrays,
  count, precision, missing samples, `tseoIgnoreNulls` and seeded wide ranges.
  [9895c398](https://github.com/CWBudde/go-dws/commit/9895c39841247a6d29a0c9af0064b78d0232cd8a) · [26.2 results](docs/history/progress-log-2027-01.md#262-precision-and-optimization)
- [x] 26.3 **Evaluate in-memory columns.** For `newcolumns_compute` add a
  Float column of 1,000 values, derive squared and difference columns, drop
  the inputs and sum the remaining column. Require `333333000`. Check unknown
  columns, mismatched lengths, malformed expressions and empty tables.
  [25f93c2f](https://github.com/CWBudde/go-dws/commit/25f93c2fbc2cda36092765e8cf018ea603e9aa9c) · [26.3 results](docs/history/progress-log-2027-01.md#263-in-memory-columns)
- [x] 26.4 **Check isolation and limits.** Exercise repeated runs, independent
  tables and release after a failed calculation. Verify the portable cases
  neither load a database driver nor access a host file. Document exactly
  which functions and fixture names the library supports.
  [39b77e8f](https://github.com/CWBudde/go-dws/commit/39b77e8f6fb26549621f39d23a8b9c45feb26c12) · [26.4 results](docs/history/progress-log-2027-01.md#264-isolation-and-limits)

**Exit checks passed.** `just host-check` matched 5/5 TimeSeriesLib and
1/16 TabularLib (`newcolumns_compute`). The 15 SQLite drivers are listed
separately. Across phases 21–26, all 73 distinct offline drivers matched
with no skips.

## Scope boundaries

The [20 categories excluded from v1](cmd/fixture-report/main.go#L61-L76)
contain 219 scored fixtures. The [outline check](docs/guide/pascal-outlines.md)
compares 23 as Pascal syntax trees. The [host check](docs/guide/host-units.md)
matches 72 more and the separately unscored `External/simple.pas`.
`DelegateLib/factory.pas` supplies a unit. The other 124 scored fixtures
and the additional work below need a change of target or a specific host contract.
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

## Phase 18. Standalone JavaScript profiles

- [x] **18.1–18.12 complete.** The [standalone compiler](docs/guide/javascript.md)
  exposes four independent CLI switches. The two compilation profiles and
  seven execution profiles scored all 975 drivers each without skips.
  Upstream matched 940 per execution profile. Production matched 948
  with every tested setting and met the 90% requirement in every folder.
  See the [completed checklist and commits](https://github.com/CWBudde/go-dws/blob/43ec37374fd20fd383c5738698f427ee26781459/PLAN.md#phase-18-standalone-javascript-profiles),
  [profile counts](docs/history/progress-log-2027-01.md#1812-profile-gates),
  [review fixes](docs/history/progress-log-2027-01.md#phase-18-review-fixes),
  [remaining differences](docs/decisions/compiler-backends.md#phase-18-comparisons)
  and [verification results](docs/history/progress-log-2027-01.md#phase-18-verification).

## Phase 19. Pascal source outlines

- [x] **19.1–19.5 complete.** The [Pascal outline check](docs/guide/pascal-outlines.md)
  matched 23/23 verbose pairs and 46/46 compact assertions. All 870/870
  selected sources parsed without errors. `just codedom-check` verifies
  the driver names and results separately from interpreter scores.
  See the [completed checklist and commits](https://github.com/CWBudde/go-dws/blob/9308435b838c2582054f20ffa90e5211e6e9600a/PLAN.md#phase-19-pascal-source-outlines),
  [review fix](docs/history/progress-log-2027-01.md#phase-19-review-fix)
  and [verification results](docs/history/progress-log-2027-01.md#phase-19-verification).

## Phase 20. Host capabilities

- [x] **20.1–20.8 complete.** The [Go embedding API](docs/guide/host-capabilities.md)
  accepts explicit grants for source dependencies, file reads and writes,
  shared state, clock access, sleep and registered Go calls. Programs keep
  compiled data. The executing engine supplies the runtime grants.
  See the [completed checklist and commits](https://github.com/CWBudde/go-dws/blob/9a67665ffb74d7b0fff22e7c117759e03acd5fa3/PLAN.md#phase-20-host-capabilities),
  [review fixes](docs/history/progress-log-2027-01.md#phase-20-review-fixes)
  and [verification results](docs/history/progress-log-2027-01.md#phase-20-verification).

## Phase 21. Host units and callbacks

- [x] **21.1–21.8 complete.** The [host API](docs/guide/host-units.md)
  registers typed units, lends object handles and supports synchronous
  callbacks. The executing engine supplies the bindings and grants.
  `just host-check` matched 1/1 External, 13/13 DelegateLib and 1/1 offline
  WebLib drivers. At the end of Phase 21, 58 drivers remained planned.
  See the [completed checklist and commits](https://github.com/CWBudde/go-dws/blob/8d60ee1a4c14ea406bef5d5dc2a70de0be3e6cdd/PLAN.md#phase-21-host-units-and-callbacks),
  [review fixes](docs/history/progress-log-2027-01.md#phase-21-review-fixes)
  and [verification results](docs/history/progress-log-2027-01.md#phase-21-verification).

## Phase 22. Collections and file helpers

- [x] **22.1–22.5 complete.** [Optional host units](docs/guide/host-units.md)
  provide collections, builders, in-memory ZIP, DEFLATE, INI documents
  and pure path functions. `just host-check` matched 12/12 ClassesLib,
  2/2 IniFileLib and 2/2 selected FunctionsFile drivers. The other 13
  file drivers are listed separately. Both ordinary reports stayed unchanged.
  See the [completed checklist and commits](https://github.com/CWBudde/go-dws/blob/489a72600c46a4ffb8fcc4d7812b7a0e50dcead4/PLAN.md#phase-22-collections-and-file-helpers),
  [review fixes](docs/history/progress-log-2027-01.md#phase-22-review-fixes)
  and [verification results](docs/history/progress-log-2027-01.md#phase-22-verification).

## Phase 23. Script attributes and reflection

- [x] **23.1–23.5 complete.** The checker and both formatter profiles
  preserve [class and member attributes](docs/guide/dwscript-features.md#attributes).
  The opt-in [System.RTTI unit](docs/guide/host-units.md#script-reflection)
  exposes script class attributes, published fields, properties, methods
  and events. `just host-check` matched 6/6 FunctionsRTTI drivers. Both
  `AttributesFail` diagnostic lists and the ordinary reports stayed unchanged.
  See the [completed checklist and commits](https://github.com/CWBudde/go-dws/blob/c9f88b4dfb8860985524daae4aebe2fb19c355cc/PLAN.md#phase-23-script-attributes-and-reflection),
  [review fixes](docs/history/progress-log-2027-01.md#phase-23-review-fixes)
  and [verification results](docs/history/progress-log-2027-01.md#phase-23-verification).

## Phase 24. Numeric libraries

- [x] **24.1–24.5 complete.** The checked interpreter supports independent
  [complex number, vector and arbitrary-precision integer units](docs/guide/host-units.md#numeric-libraries).
  `just host-check` matched 6/6 FunctionsMathComplex, 2/2 FunctionsMath3D
  and 16/16 BigInteger drivers. All 54 ordinary math and overload controls
  matched under all eight registration combinations. Both ordinary reports
  and the 975-driver JavaScript inventory stayed unchanged.
  See the [completed checklist and commits](https://github.com/CWBudde/go-dws/blob/2fc9725830b95f384fb54a226b63c7d255afcde1/PLAN.md#phase-24-numeric-libraries),
  [review fixes](docs/history/progress-log-2027-01.md#phase-24-review-fixes)
  and [verification results](docs/history/progress-log-2027-01.md#phase-24-verification).

## Phase 25. JSON queries

- [x] **25.1–25.4 complete.** The checked AST interpreter supports
  [opt-in JSON queries](docs/guide/json-type-mapping.md#in-memory-json-queries)
  over local data, including filtering, stable ordering, grouping,
  projection and typed callbacks. `just host-check` matched 6/6
  LinqJSON drivers and 67/67 installed drivers overall. Both settings
  preserved 82/82 JSONConnectorPass and 9/9 JSONConnectorFail matches.
  Both ordinary reports stayed unchanged.
  See the [completed checklist and commits](https://github.com/CWBudde/go-dws/blob/5f34fc07499f3ac431103f642ce36479cf5980bb/PLAN.md#phase-25-json-queries),
  [review fixes](docs/history/progress-log-2027-01.md#phase-25-review-fixes)
  and [verification results](docs/history/progress-log-2027-01.md#phase-25-verification).
