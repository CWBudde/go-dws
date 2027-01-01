# v1.0 compatibility target and acceptance rules

go-dws measures compatibility against the upstream DWScript fixture corpus in
[`testdata/fixtures/`](../../testdata/fixtures/). This page defines the v1.0 target, the scope it
covers and the rules any new work must meet. Current numbers are generated, never hand-written:
see [`TEST_STATUS.md`](../../testdata/fixtures/TEST_STATUS.md) and the pass-count floors in
[`baselines.json`](../../testdata/fixtures/baselines.json).

## Target

- **≥90 % per scored in-scope category in both runners**: the Go harness
  (`TestDWScriptFixtures`, which CI gates on) and the CLI report (`cmd/fixture-report`). Use
  integer counts: a category meets the target when `10 × passed ≥ 9 × scored`.
- **Compare fixture names across both runners.** The Go harness enforces the category
  floors in `baselines.json` and the individual passes in
  [`interpreter-passes.json`](../../testdata/fixtures/interpreter-passes.json).
  A new pass cannot compensate for losing a recorded pass in the same category.
- **Scored** excludes skipped fixtures. **In scope** excludes the
  [host-library suites](out-of-scope.md), as listed in `outOfScopeCategories` in
  [`cmd/fixture-report/main.go`](../../cmd/fixture-report/main.go); `just fixture-report --in-scope`
  leaves them out. AutoFormat and External have no scored fixtures.
- **Exact diagnostics** for FailureScripts and every in-scope `*Fail` suite: the compiler's message
  list, hints included. [Documented divergences](known-divergences.md) stay visible in the scores.
- **One production pipeline**: one type model, one evaluator and one compile pipeline.
  Experimental API and CLI modes are labelled as such.

Both runners enable DWScript compatibility checks for every category
([supported extensions](known-divergences.md#supported-extensions)). Ordinary CLI and Go API use
keeps the extensions enabled by default.

## Accepting work

- **Behaviour changes** start from a named failing fixture, a user report or a measured shape.
  Pin the failure through the real compile/run path first. The work is done when the named
  fixtures pass with the complete expected output in both runners and nothing new fails.
  Use the [measurement rules](../../PLAN.md#working-rules) for
  [cases without a scored fixture](known-divergences.md#behaviour-without-a-fixture-that-demands-it).
  Leave behaviour unchanged until there is evidence for a specific change.
- **Refactors** keep behaviour unchanged, keep the real-path controls passing and remove the
  duplication they set out to remove.
- **Measurement** ends with named targets or a documented reason to park. A passing control alone
  does not justify widening a feature.
- **Ratchet** stable gains with `just fixture-update`. Inspect the diff for unrelated changes and
  repeat any inconsistent result before accepting it. The workflow and commands are in
  [working on a failing fixture](../../testdata/fixtures/README.md#working-on-a-failing-fixture).

Unqualified diagnostic fixture names in plans and logs refer to FailureScripts.

## Outside the v1.0 target

- **Bytecode VM**: experimental and opt-in. Its separate compatibility checks are in
  [`bytecode-vm.md`](bytecode-vm.md).
- **Host-library bindings and the capabilities model**: outside the language target. See
  [`out-of-scope.md`](out-of-scope.md).
- **[Template filters](../../testdata/fixtures/README.md#template-filter-checks)**
  have a separate CI check for 72 `.dws` drivers including the 57 positive JS
  drivers run in both profiles. The three supporting Pascal units keep their
  original interpreter checks.
- **[Pascal source outlines](../guide/pascal-outlines.md)** have a separate
  syntax check for 23 verbose pairs, 46 compact assertions and 870 inputs
  that must parse without errors. These checks do not execute the sources.
- **[Compiler backends](compiler-backends.md)** (JavaScript, WebAssembly, LLVM) have separate
  targets. The AST evaluator defines the expected language behaviour. Production reports use
  DWScript expectations. The separate [upstream JavaScript comparison](compiler-backends.md#javascript-fixture-scores)
  uses JS-specific expectations when available.
- **Formatter**. The [upstream profile](formatter-style-guide.md) tracks DWScript
  AutoFormat separately from v1 fixture scores. The [paired CLI tests](../../cmd/dwscript/autoformat_test.go)
  compare layout and the [corpus check](../../internal/interp/autoformat_test.go)
  verifies stability, compilation and execution. See the [AST audit](formatter-ast-audit.md)
  and [formatter refusals](../guide/error-messages.md#formatter-refusals) for write safeguards.
