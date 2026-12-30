# go-dws work plan

## Open work

Phases 1–13 are complete. See the [progress logs](docs/history/) for the
completed work and [documentation index](docs/README.md) for the current
reference. The [issue tracker](https://github.com/CWBudde/go-dws/issues)
collects reports.

Reopen language work when a failing fixture or user report identifies a specific gap.
Follow the [acceptance rules](docs/decisions/v1-compatibility-target.md#accepting-work)
and [regression checks](CONTRIBUTING.md#regression-checks). Start each item with
a named test and a passing control. Verify it and check it off before opening its PR.
Keep each phase's measurements separate from the interpreter's v1.0 score.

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

## Parked

See [known divergences](docs/decisions/known-divergences.md#behaviour-without-a-fixture-that-demands-it)
for behaviour without a fixture and the evidence needed to reopen each case.

## Later / out of scope

- [Host-library bindings and the capabilities model](docs/decisions/out-of-scope.md).
- Standalone optimized, smart-linked and obfuscated [JavaScript code generation](testdata/fixtures/UJSCodeGenTests.pas)
  outside the filter release tests.
