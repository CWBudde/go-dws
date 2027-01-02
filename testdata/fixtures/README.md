# DWScript Test Fixtures

This directory contains the comprehensive test suite copied from the original DWScript project. It provides extensive coverage of the DWScript language features and serves as a reference implementation for verifying compatibility.

## Overview

Raw file counts (what `find` sees) and scored counts (what the Go harness compares) differ, so keep them apart:

- **Raw contents**: 64 directories, ~2,100 `.pas` scripts, ~2,050 `.txt` expectations, plus `.jstxt`, `.optimized.txt`, `.fpctxt` variants, 123 `.dws` drivers and filter scripts, and support files (`.dll`, `.s3db`, `.ply`, ...).
- **Scored set**: `internal/interp/fixture_test.go` (`discoverFixtureCategories`) selects `.dws` drivers in BuildScripts and `.pas` files in other categories (61 today; nested subdirectories are not walked). Each selected source is compared against its sibling `.txt` only (`runFixtureTest`). A source without a `.txt` is scored against empty output except for the category exclusions documented below (36 scored this way, 27 skipped). All other expectation variants are ignored, see [Expected-output variants that are not scored](#expected-output-variants-that-are-not-scored).

Live per-category pass/skip numbers are generated into [TEST_STATUS.md](TEST_STATUS.md); do not rely on the counts in this file for scoring.

## Directory Structure

### Core Language Tests

#### Pass Cases (Working Features)
- **SimpleScripts** (443 tests) - Basic language features and scripts
- **Algorithms** (53 tests) - Algorithm implementations
- **ArrayPass** (115 tests) - Array operations and features
- **AssociativePass** (27 tests) - Associative arrays/maps
- **SetOfPass** (25 tests) - Set operations
- **OverloadsPass** (39 tests) - Function/method overloading
- **OperatorOverloadPass** (8 tests) - Operator overloading
- **GenericsPass** (23 tests) - Generic types and methods
- **HelpersPass** (27 tests) - Type helpers
- **LambdaPass** (6 tests) - Lambda expressions
- **PropertyExpressionsPass** (19 tests) - Property expressions
- **InterfacesPass** (33 tests) - Interface declarations and usage
- **InnerClassesPass** (2 tests) - Nested class declarations

#### Failure Cases (Error Handling)
- **FailureScripts** (542 sources) - Compile-only diagnostics
- **AssociativeFail** (4 tests) - Associative array error cases
- **SetOfFail** (14 tests) - Set operation error cases
- **OverloadsFail** (14 tests) - Overloading error cases
- **OperatorOverloadFail** (6 tests) - Operator overload error cases
- **GenericsFail** (8 tests) - Generic type error cases
- **HelpersFail** (18 tests) - Type helper error cases
- **LambdaFail** (6 tests) - Lambda expression error cases
- **PropertyExpressionsFail** (10 tests) - Property expression error cases
- **InterfacesFail** (19 tests) - Interface error cases
- **InnerClassesFail** (1 test) - Nested class error cases
- **AttributesFail** (2 tests) - Attribute error cases

### Built-in Functions

- **FunctionsMath** (40 tests) - Mathematical functions
- **FunctionsMath3D** (2 tests) - 3D math functions
- **FunctionsMathComplex** (6 tests) - Complex number functions
- **FunctionsString** (58 tests) - String manipulation functions
- **FunctionsTime** (30 tests) - Date/time functions
- **FunctionsByteBuffer** (19 tests) - Byte buffer operations
- **FunctionsFile** (15 tests) - [Two pure path drivers](#optional-host-libraries) and 13 file-service drivers
- **FunctionsGlobalVars** (16 tests) - Global variable functions
- **FunctionsVariant** (10 tests) - Variant type functions
- **FunctionsRTTI** (6 tests) - Runtime type information functions
- **FunctionsDebug** (3 tests) - Debug/diagnostic functions

### Library Tests

- **ClassesLib** (12 tests) - [Collections, builders and compression](#optional-host-libraries)
- **JSONConnectorPass** (82 tests) - JSON parsing and generation
- **JSONConnectorFail** (9 tests) - JSON error cases
- **LinqJSON** (6 tests) - LINQ-style JSON queries
- **Linq** (7 tests) - LINQ-style queries
- **DOMParser** (23 pairs) - [Pascal source outlines](../../docs/guide/pascal-outlines.md#running-the-checks) run separately with `just codedom-check`
- **DelegateLib** (13 drivers and one support unit) - [Host callbacks](#optional-host-libraries)
- **DataBaseLib** (36 tests) - Database operations [requires sqlite3.dll]
- **COMConnector** (19 tests) - COM interop tests [Windows only]
- **COMConnectorFailure** (8 tests) - COM error cases [Windows only]
- **EncodingLib** (12 tests) - Encoding/decoding functions
- **CryptoLib** (17 tests) - Cryptographic functions
- **TabularLib** (16 tests) - [One in-memory table](#optional-host-libraries) and 15 SQLite drivers
- **TimeSeriesLib** (5 tests) - [Time series in memory](#optional-host-libraries)
- **SystemInfoLib** (3 tests) - System information [requires external libs]
- **IniFileLib** (2 tests) - [In-memory INI operations](#optional-host-libraries)
- **WebLib** (3 tests) - [One offline request](#optional-host-libraries) and two excluded DNS drivers
- **GraphicsLib** (4 tests) - Graphics operations [requires external libs]

### Advanced Features

- **BigInteger** (16 tests) - Arbitrary precision integers
- **Memory** (13 tests) - Memory management tests. Both runners load the
  [shared test host](../../internal/fixtureconfig/memory.go) for this suite.
  To reproduce a single case, run
  `dwscript run --dwscript-compatibility --test-envelope --memory-test-host --hints strict testdata/fixtures/Memory/external_constructor_exception2.pas`.
  The score compares script output. Separate Go tests check callback counts,
  explicit cleanup, cycles and retained references.
- **AutoFormat** (10 tests) - Code auto-formatting

### Codegen Tests (Stage 12)

- **BuildScripts** (51 `.dws` drivers, 54 supporting `.pas` files) - Build/unit tests;
  the runners execute drivers and load their Pascal units, without JS transpilation.
  For a failed driver compilation, both fixture runners prepend `Errors >>>>`
  to the diagnostics and omit the result section, matching upstream `TBuildTests.Execution`.
  Standalone CLI compile diagnostics remain flat.
  See the [execution audit](../../docs/architecture/execution-suite-triage-2026-09.md#buildscripts-runner-mismatch)
  for the earlier runner mismatch.

### Template filter checks

Run the [template](../../docs/guide/templates.md) comparison from the repository
root with Go, Node.js 22 and npm on `PATH`.

```bash
just filter-setup
just filter-check
```

The first command installs the [locked dependency](../../internal/testutil/filtertest/package-lock.json)
`playwright-core@1.66.1` under the user cache and its Chromium headless
shell 161.0.8219.4 (revision 1260) in Playwright's browser cache. Repeat setup
when the lock changes. On a fresh Ubuntu runner the [workflow](../../.github/workflows/test-fixtures.yaml)
uses `node internal/testutil/filtertest/check.cjs setup --with-deps` to install
system libraries too. Without `just`, use the same setup command without
`--with-deps` and run `node internal/testutil/filtertest/check.cjs check`.

| Go subtest group | Drivers | Compared with the sibling `.txt` |
| --- | ---: | --- |
| `TestHTMLFilterScripts` | 10 | Exact server output, including whitespace and CRLF |
| `TestJSFilterScripts` | 57 | Chromium body text and any diagnostic envelope |
| `TestJSFilterScriptsRelease` | 57 | Same drivers and expectations, compiled independently in release mode |
| `TestJSFilterScriptsFail` | 5 | Ordered compiler messages only, including one empty expectation |

The [runner](../../internal/testutil/filtertest/) pins all 72 source names
and checks each of the 129 individual results. The command prints each driver's
status and four totals. Missing pairs, a skipped driver, a missing browser
or an unexpected error fail the check. A mismatch identifies the stage and
first differing character. For a compile-only driver, an empty expectation
requires successful compilation with no messages.

Like [UHTMLFilterTests](UHTMLFilterTests.pas) and [UJSFilterTests](UJSFilterTests.pas),
the loader decodes the files and terminates each input line with CRLF.
HTML expectations use CRLF, and JS and diagnostic expectations use LF.
Empty files stay empty. The runner compares actual output without trimming.
Only the trusted local pages run in isolated offline Chromium contexts.
The last inline script samples `document.body.innerText` before timers,
following [UJSTestChromium](UJSTestChromium.pas). The comparison allows
five seconds and 1 MiB per page.

These scores are independent of the interpreter baselines. The interpreter
still checks two `.pas` units in `JSFilterScripts` and one in
`JSFilterScriptsFail`. The standalone [backend checks](../../docs/decisions/compiler-backends.md#javascript-fixture-scores)
also remain separate.

## File Naming Conventions

### Test Files
- **`.pas`** - DWScript source code (Pascal syntax)
- **`.txt`** - Expected output or error messages. This is the **only** expectation the go-dws harness scores.

### Expectation variants (never scored by go-dws)
- **`.optimized.txt`** - Upstream's expectation when the compiler runs with `coOptimize`. Upstream runs each suite twice (optimized and non-optimized) and picks this file only in the optimized run (`reference/dwscript-original/Test/UScriptTests.pas`, lines 219-224 for execution and 329-333 for failure tests); otherwise it uses `.txt`. Constant folding changes which hints and errors appear, so the content is not merely "fewer hints". go-dws has no optimizer and therefore corresponds to the non-optimized configuration, for which upstream mandates `.txt`.
- **`.jstxt`** - Expected output of the JavaScript code-generation backend (consumed upstream only by `UJSCodeGenTests.pas` / `UJSFilterTests.pas`).
- **`.fpctxt`** - Free Pascal variant of an expectation (`{$ifdef FPC}` upstream).

### Codegen Files
- **`.dws`** - BuildScripts drivers and HTML or JavaScript templates

### Support Files
- **`.dll`** - Windows DLL dependencies (e.g., `sqlite3.dll`, `BeaEngine64.dll`)
- **`.s3db`** - SQLite database files
- **`.ply`** - 3D model files
- **`.dfm`** / **`.inc`** - Delphi form and include files. Both runners use
  `SimpleScripts` for top-level includes in the categories collected by
  `UScriptTests.pas`, following `TScriptTests.DoInclude`. The CLI report passes
  that directory to `run --include-dir`. Other runners use the fixture directory.

## Running Tests

### Fixed timezone

The [shared fixture timezone](../../internal/fixtureconfig/clock.go) is
`Europe/Berlin`. Four `FunctionsTime` scripts assume a Central European host.
`incmonth` and `local_utc_unix` expect winter and summer offsets of +1 and
+2 hours. The `encode` and `utc` scripts reject a UTC host.

The interpreter workers, CLI report and generated programs receive the
zone through `TZ` in their child processes. `backend-report` also sets its
own Go location at startup because it runs live and reloaded bytecode
in process. The fixture harness needs an available IANA timezone database.
Normal CLI and embedding calls use the host's local timezone.

### Expiration fixture clock

Both runners execute `FunctionsGlobalVars/inc_expire` with an isolated global-variable store
and a clock advanced by the script's `Sleep` calls. The fixture sets 1 ms expirations before
executing several statements, then explicitly sleeps 10 ms. Host scheduling pauses and race
instrumentation must not consume that first millisecond and change the expected increments.
The fixture source, expected output and baseline are unchanged. The CLI report selects
`--test-clock` only for this fixture. Ordinary CLI runs, including `--test-envelope` alone,
use wall-clock time. To reproduce the harness timing from the repository root, run

```bash
go run ./cmd/dwscript run --test-envelope --test-clock --hints strict testdata/fixtures/FunctionsGlobalVars/inc_expire.pas
```

### Run All Tests
```bash
go test -v ./internal/interp -run TestDWScriptFixtures
```

### Run Specific Category
```bash
go test -v ./internal/interp -run TestDWScriptFixtures/SimpleScripts
```

### Run with Coverage
```bash
go test -cover ./internal/interp -run TestDWScriptFixtures
```

## Run a single fixture

The Go harness groups subtests by category. To check one file, run the
CLI from the repository root after `just build`.

### Execution

[`SimpleScripts/aliased_enum.pas`](SimpleScripts/aliased_enum.pas) prints
two enum ordinals. Compare stdout with [the expected output](SimpleScripts/aliased_enum.txt).
This command exits 0.

```bash
./bin/dwscript run --dwscript-compatibility --test-envelope --hints pedantic \
  --symbol-dictionary-diagnostics=false testdata/fixtures/SimpleScripts/aliased_enum.pas
```

### Compile-only diagnostics

The failure suites compare the full compiler message list without running
the script. [`FailureScripts/abstract_method.pas`](FailureScripts/abstract_method.pas)
produces [one hint and two errors](FailureScripts/abstract_method.txt).
For this example the CLI exits 1 and writes the expected diagnostics to stderr.

```bash
./bin/dwscript run --dwscript-compatibility --compile-only --hints pedantic \
  testdata/fixtures/FailureScripts/abstract_method.pas
```

## Working on a failing fixture

Both runners enable DWScript compatibility for every category. When reproducing
a fixture manually, pass `--dwscript-compatibility` to `dwscript run` to apply
the same [language restrictions](../../docs/decisions/known-divergences.md#supported-extensions).
The flag is independent of diagnostic formatting and hint level.

- **Scope.** The host-library categories listed in
  [`docs/decisions/out-of-scope.md`](../../docs/decisions/out-of-scope.md) are scored but excluded
  from every target; `just fixture-report --in-scope` leaves them out. Deliberate per-fixture
  divergences are in [`docs/decisions/known-divergences.md`](../../docs/decisions/known-divergences.md).
- **`*Fail` suites are compile-only**, like upstream's `CompilationFailure` runner: the expectation
  is the compiler's message list, hints included, with no envelope, and nothing is executed.
  [UScriptTests.pas](UScriptTests.pas) passes only `source.Text` on line 322.
  Execution tests pass the filename too. The two `forwards_unit` fixtures exercise
  the resulting difference in unit name warnings.
  Reproduce one with `dwscript run --dwscript-compatibility --diagnostics=plain --compile-only --hints pedantic <file>`.
- **Find what is closest to passing** with `just fixture-report --in-scope --classify`
  (add `--category <Cat> --list-fails` to narrow it). It reports each failure's distance in lines,
  whether a diagnostic or the program's output differs, and which message shapes recur.
  `baselines.json` cannot show any of this, because it only holds pass-count floors. A wrongly
  worded diagnostic counts as one edit, so a queue of near misses across families often yields
  more than draining one family.
- **`mixed` in an execution suite is usually one fault.** A spurious compile error stops the
  program, so its output goes missing too; a one-line spurious error in a program that prints forty
  lines scores a distance of 41.
- **Read the upstream emit site before guessing** a message, hint level or anchor. Hint levels are
  per diagnostic, not uniform, and anchors are often not the obvious token. The
  `reference/dwscript-original` submodule does not carry the compiler sources; fetch them from
  `https://raw.githubusercontent.com/EricGrange/DWScript/master/Source/<unit>.pas`.
- **Close work through the real path.** Write the failing test through the real compile/run path
  first, then fix, then ratchet with `just fixture-update`.

### Checking interpreter regressions

`just fixture-check` checks each discovered category against its pass-count floor in
[`baselines.json`](baselines.json) and the sorted source filenames in
[`interpreter-passes.json`](interpreter-passes.json). Each name includes its extension
and belongs to one category. A failure, skip or rename loses a recorded pass. If a
different fixture starts passing, the error lists both names even when the count stays
the same. A gain alone passes the check.

[`interpreter-sources.json`](interpreter-sources.json) also records failed and skipped
sources. The harness looks for `.dws` in BuildScripts and `.pas` elsewhere. Removing a
recorded source, deleting or emptying a registered suite, or losing a category key in
any of the three baselines fails the check. Directories with no eligible sources and
no baseline entries are ignored.

### Registering a suite or changing coverage

1. Run `just fixture-check` before updating. A new suite must be registered explicitly.
   An additional file in an existing suite runs immediately and joins the inventory on
   the next update. To investigate one suite, use
   `go test -count=1 -v ./internal/interp -run '^TestDWScriptFixtures$/^Algorithms$'`.
   This also reports a missing Algorithms suite.
2. Restore accidental deletions or missing baseline entries from version control.
   For an intentional removal or rename, verify every affected source and explain
   the change in the PR. Compare both runners before accepting any change in passes.
3. Run `just fixture-update` on the complete fixture tree. Review `baselines.json`,
   `interpreter-passes.json`, `interpreter-sources.json` and `TEST_STATUS.md` together.
   The update accepts the current results for every suite. Investigate unrelated
   changes before committing.
4. Run `just fixture-check` again and commit the fixture changes with the updated
   files. These baselines apply only to the interpreter.

### Reading the report

The CLI and [generated status](TEST_STATUS.md) calculate each pass rate from
passes divided by passes plus failures. Skips are excluded. The total uses the
combined counts across the selected suites. `--in-scope` limits the CLI to the
compatibility target, while the status page includes all suites.

`N/A` means no fixtures were scored. `0%` means all scored fixtures failed.
Partial scores use one decimal place. For example, 441 passes out of 443 show
`99.5%`. A partial score that would round to 100% displays `>99.9%`.
Only a perfect score displays `100%`. The regression checks use exact counts.

Use the following commands to compare the runners.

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

The target these numbers are measured against is in
[`docs/decisions/v1-compatibility-target.md`](../../docs/decisions/v1-compatibility-target.md).

## Current Implementation Status

See `TEST_STATUS.md` for detailed pass/fail counts per category and known issues.

### Feature Readiness

✅ **Ready to Test** (Stages 1-8)
- Basic expressions and statements
- Control flow (if/while/for/repeat)
- Functions and procedures
- Type checking
- Arrays and records
- Enumerations
- Classes and OOP features
- Interfaces
- Generics
- Helpers
- Lambdas

**Separate checks and exclusions**

- [JavaScript reports](#codegen-dependencies) and [template filters](#template-filter-checks)
  have their own comparisons.
- [Optional libraries and platform-specific features](../../docs/decisions/out-of-scope.md)
  stay outside the v1 language target.

## Dependencies

### Optional host libraries

`just host-check` checks the [inventory](../../internal/testutil/hosttest/inventory_test.go)
of 73 optional drivers. Each installed driver compiles once and runs twice
through the public embedding API. The [host guide](../../docs/guide/host-units.md)
documents the explicit units, bindings and services.

- [External](External/simple.pas) must run silently with typed bindings.
- All 13 DelegateLib drivers must match. Four import
  [Factory](DelegateLib/factory.pas), which is never executed as a driver.
- [WebLib/webrequest](WebLib/webrequest.pas) must print `GET` and `World`
  using an injected request. The scripts need no network or host files.
- All 12 ClassesLib and both IniFileLib drivers must match in memory.
- [FunctionsFile/changefileext](FunctionsFile/changefileext.pas) and
  [extract](FunctionsFile/extract.pas) must match without filesystem calls.
  The check lists the 13 file-service drivers separately by name.
- All six [FunctionsRTTI](FunctionsRTTI/) drivers must match with
  [System.RTTI](../../docs/guide/host-units.md#script-reflection). The
  reflected event setter must change the handler between `1` and `4`.
- All six [complex](FunctionsMathComplex/), two [vector](FunctionsMath3D/)
  and 16 [arbitrary-precision](BigInteger/) drivers must match. The
  [numeric units](../../docs/guide/host-units.md#numeric-libraries) are
  independently selectable. The integer comparison includes the original
  compiler messages and repeats the random cases with controlled sources.
- All six [LinqJSON](LinqJSON/) programs must match with
  [JSON queries enabled](../../docs/guide/host-units.md#in-memory-json-queries).
  Both parser settings must preserve the ordinary JSONConnectorPass and
  JSONConnectorFail results.
- All five [TimeSeriesLib](TimeSeriesLib/) drivers must match with
  [System.Data.TimeSeries](../../docs/guide/host-units.md#time-series).
- [TabularLib/newcolumns_compute](TabularLib/newcolumns_compute.pas)
  must print `333333000` with
  [System.Data.Tabular](../../docs/guide/host-units.md#in-memory-tables).
  The check reports 1/16 and lists the 15 SQLite drivers separately.

All 73 distinct offline drivers must match, with no skips. Missing or
duplicate results and disabled libraries fail the check. These results
stay separate from the interpreter scores and their baselines.

### External Libraries
Some test categories require external dependencies:

- **DataBaseLib** - Requires `sqlite3.dll` (Windows) or equivalent shared library
- **TabularLib** - All drivers except `newcolumns_compute` need SQLite and dataset bindings
- **COMConnector** / **COMConnectorFailure** - Windows only (COM interop)
- **GraphicsLib** - Requires graphics library
- **WebLib** - DNS drivers would need network services
- **SystemInfoLib** - Platform-specific system information

The full report scores these suites when they have expectations, even when
the host libraries are unavailable. Use `--in-scope` to omit the host-library
suites. The [missing expectation rules](#a-missing-txt-means-must-print-nothing-upstream)
explain which sources are skipped.

### Codegen Dependencies

The [JavaScript reports](../../docs/decisions/compiler-backends.md#javascript-fixture-scores)
run 975 drivers under Node.js with separate upstream JavaScript and production
DWScript expectations. [Phase 18](../../PLAN.md#phase-18-standalone-javascript-profiles)
tracks the remaining standalone generator profiles. The browser-based
[filter checks](#template-filter-checks) run separately.

## Contributing

When fixing failing tests:

1. Focus on one category at a time
2. Start with SimpleScripts and core language features
3. Run `just fixture-update` after verifying stable gains and review the generated files
4. Document any differences from original DWScript behavior
5. Add comments explaining complex fixes

## References

- Original DWScript: https://www.delphitools.info/dwscript/
- DWScript Language Reference: https://www.delphitools.info/dwscript/language/
- Open work: [`../../PLAN.md`](../../PLAN.md)

## Expected-output variants that are not scored

Only the sibling `.txt` file is compared. `.jstxt` (68 files, JavaScript backend), `.optimized.txt` (31 files: 22 in FailureScripts, 3 OverloadsFail, 2 SimpleScripts, 2 OperatorOverloadFail, 1 SetOfFail, 1 HelpersFail; every one has a sibling `.txt`) and `.fpctxt` (2 files, Free Pascal) are never opened by the Go harness or by `cmd/fixture-report`. A missing plain `.txt` uses the scoring policy in the next section; none of these variants substitutes for it.

**Decision (2026-09-06): `.optimized.txt` is not accepted as an alternative expected output, neither for FailureScripts nor anywhere else.** Reasons:

- Upstream selects `.optimized.txt` only when compiling with `coOptimize` and mandates `.txt` in the non-optimized configuration. go-dws has no optimizer, so `.txt` is the matching expectation.
- The optimized variants encode optimizer behaviour, not looser output. Examples: `FailureScripts/abstract_method` drops an unused-Result hint; `FailureScripts/unused_variables` is empty; `FailureScripts/ignore_result` turns a hint into `Compile Error: Evaluation of "StrToInt" failed ...` through constant folding; `FailureScripts/div_by_zero_int` adds `Syntax Error: Division by zero`.
- Accepting either file would loosen 22 FailureScripts assertions and in some cases could only be matched by implementing an optimizer.

If a fixture fails only because go-dws emits a hint or error that the optimized variant hides, fix the diagnostics to match `.txt`, do not fall back to `.optimized.txt`.

## A missing `.txt` means "must print nothing" upstream

Implemented 2026-09-13 (T7). Both go-dws runners use
`internal/fixtureconfig` to read expectations and choose category hint levels. An existing `.txt`
is always compared, including in otherwise excluded categories. Read or decode errors fail the
fixture; only a missing file can trigger the policy below.

Upstream's execution runners score a missing expectation against empty output:

```pascal
if FileExists(resultsFileName) then begin
   expectedResult.LoadFromFile(resultsFileName);
   CheckEquals(expectedResult.Text, output, FTests[i]);
end else CheckEquals('', output, FTests[i]);
```

See `UScriptTests.pas:238` and `UMemoryTests.pas:254` in this directory.

**36 imported `.pas` fixtures** are now scored against silence — Memory 10, SimpleScripts 7,
InterfacesPass 5, FunctionsMath 5, FunctionsTime 3, JSFilterScripts 2, FunctionsGlobalVars 2,
FunctionsVariant 1 and JSFilterScriptsFail 1. All 36 appear in the
[recorded interpreter passes](interpreter-passes.json).
The JSFilterScripts categories contain supporting Pascal units: upstream's `UJSFilterTests.pas`
collects `.dws` scripts. Our existing `.pas` discovery checks these units on their own;
JSFilterScriptsFail still uses compile-only mode and requires empty diagnostics.

Three groups remain **unscored when their `.txt` is missing** (27 fixtures):

- **BuildScripts (2) and AutoFormat (10)** use different upstream runners. BuildScripts
  compares driver execution output; its two drivers without `.txt` expectations remain
  unscored in the exact-output metric.
- **External (1) and DelegateLib (1)** are the silent driver and the support unit
  described in [optional host libraries](#optional-host-libraries).
- **FailureScripts (13)** lack exact diagnostic expectations. Upstream's `CompilationFailure`
  runner (`UScriptTests.pas:344`) requires nonempty diagnostics when a `.txt` is missing; it does
  **not** require silence. These remain skipped in our exact-output metric. The affected names
  are `duplicate_field`, `duplicate_property`, `exit_result1`, `exit_result3`, `exit_result4`,
  `for_non_int_bounds1`, `for_non_int_bounds2`, `if1`, `if2`, `invalid_float`, `invalid_hex`,
  `invalid_integer` and `no_switch`.

The 24 categories collected by `UScriptTests` use **pedantic** hints; every other category uses
the compiler's **strict** default. Missing expectations still detect unexpected output,
compile diagnostics and runtime errors; they do not mean an automatic pass.

### Symbol-dictionary diagnostics

The shared `internal/fixtureconfig.SymbolDictionaryDiagnostics` policy controls
dictionary-dependent hints in both the Go harness and `fixture-report`, which passes
`--symbol-dictionary-diagnostics=true|false` to the CLI. In the bundled
[UScriptTests.pas](UScriptTests.pas), `ExecutionNonOptimized` and `ExecutionOptimized`
omit `coSymbolDictionary`, while `FailuresNonOptimized` enables it. Accordingly,
the collected execution categories disable these hints and the nonoptimized failure
categories enable them. The other 17 in-scope categories use strict hints.
The [policy tests](../../internal/fixtureconfig/policy_test.go) check the
settings against the bundled Pascal runners.

| Runner | Categories | Symbol dictionary |
| --- | --- | --- |
| [UdwsFunctionsTests](UdwsFunctionsTests.pas) | FunctionsByteBuffer, FunctionsDebug, FunctionsGlobalVars, FunctionsMath, FunctionsString, FunctionsTime, FunctionsVariant | On |
| [UAutoFormatTests](UAutoFormatTests.pas) | AutoFormat | On |
| [UAlgorithmsTests](UAlgorithmsTests.pas), [UBuildTests](UBuildTests.pas), [UdwsEncodingTests](UdwsEncodingTests.pas), [UExternalFunctionTests](UExternalFunctionTests.pas), [UMemoryTests](UMemoryTests.pas) | Algorithms, BuildScripts, EncodingLib, External, Memory | Off |
| [UJSONConnectorTests](UJSONConnectorTests.pas) | JSONConnectorPass, JSONConnectorFail | Off |
| [UJSFilterTests](UJSFilterTests.pas) | JSFilterScripts, JSFilterScriptsFail | Off for the main compiler. The inner JS compiler has its own options. |

Fourteen compile-only suites are in scope. The Windows-only
[UCOMConnectorTests](UCOMConnectorTests.pas) runner also compiles
`COMConnectorFailure` with strict hints and the dictionary disabled.
Its execution suite uses the same settings. Both are scored separately
outside the compatibility target.

This controls unused locals, unused `Result`, unused private members, and unwritten
reference `var` parameter hints. Hint levels still apply independently. Interface
implementations are exempt from unused-private hints, but unrelated private methods
are not: `InterfacesPass/intf_private` prints only `hello TTest` under its runner
policy, while enabling dictionary diagnostics preserves the hint for `Unused`.
No per-fixture suppression or expectation rewriting is involved.

### Evidence for case-mismatch hint settings

The shared `internal/fixtureconfig.HintsLevel` policy supplies both the Go harness's category
configuration and `fixture-report`'s CLI `--hints` argument. Its split follows the bundled
upstream runners rather than harness convenience.

| Runner | Categories | Hint level |
| --- | --- | --- |
| [UScriptTests.pas](UScriptTests.pas), collection at lines 73-107, compiler setup at line 111 | SimpleScripts, ArrayPass, FailureScripts, AttributesFail, LambdaPass, LambdaFail, InterfacesPass, InterfacesFail, OperatorOverloadPass, OperatorOverloadFail, OverloadsPass, OverloadsFail, HelpersPass, HelpersFail, PropertyExpressionsPass, PropertyExpressionsFail, SetOfPass, SetOfFail, AssociativePass, AssociativeFail, GenericsPass, GenericsFail, InnerClassesPass, InnerClassesFail | Pedantic; no per-fixture override |
| Every other bundled runner, e.g. [UAlgorithmsTests.pas](UAlgorithmsTests.pas), [UdwsFunctionsTests.pas](UdwsFunctionsTests.pas), [UMemoryTests.pas](UMemoryTests.pas) | Algorithms, FunctionsMath, FunctionsString, Memory, ClassesLib, ... | Strict, the `TdwsConfiguration` default; case-mismatch hints stay silent |

`UScriptTests` is the only output-comparison runner that raises the level: `grep -l HintsLevel
*.pas` in this directory also matches `UCornerCasesTests`, `UJITTests`, `UJSCodeGenTests` and
`USourceUtilsTests`, none of which score these `.txt` expectations.

The `.txt` expectations confirm the split from the other direction. Case-mismatch hints appear in
exactly eight categories -- ArrayPass, FailureScripts, GenericsFail, HelpersPass, LambdaPass,
OverloadsPass, PropertyExpressionsPass and SimpleScripts -- all of them `UScriptTests` categories.
`FunctionsMath/lcm.pas` settles the ambiguous case: it spells the same builtin `Lcm` on lines 1-7
and `lcm` on line 11 and expects no hint for either, which no single declared spelling can produce.

This resolves the `ArrayPass/array_in2` versus `Algorithms/hanoi` example: both use lowercase
`println`, but only the pedantic runner expects case hints. Fresh CLI output matches both
expectations using these settings. go-dws uses the non-optimized `.txt` expectations described
above; optimization variants do not establish a per-fixture hint-level override.

`FailureScripts/hint_pedantic` and `SimpleScripts/inherited_constructor`
both match their expected diagnostics with the current settings. The
[original hint audit](../../docs/history/progress-log-2026-09.md#2026-09-13--fixture-hint-configuration-e3a)
records the earlier differences.
