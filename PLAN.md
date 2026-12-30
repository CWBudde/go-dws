# go-dws work plan

## Open work

Phase 12 remains open beyond the v1.0 language target. Work through its
checklist in order.
The [issue tracker](https://github.com/CWBudde/go-dws/issues) collects reports.
See the [documentation index](docs/README.md) for reference and [history](docs/history/)
for completed phases 1–11 and 13.

| Phase | First task | Completion check |
| --- | --- | --- |
| [12. Filter scripts](#phase-12-filter-scripts) | Identify the actual template drivers | Rendered HTML, browser output and compiler messages match upstream |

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

Follow [UHTMLFilterTests](testdata/fixtures/UHTMLFilterTests.pas) and
[UJSFilterTests](testdata/fixtures/UJSFilterTests.pas). The [interpreter inventory](testdata/fixtures/interpreter-sources.json)
currently lists only three `.pas` support files across the two JS filter folders.
Keep those checks and measure the `.dws` drivers separately.

| Suite | Drivers | Compare with each `.txt` |
| --- | ---: | --- |
| [HTMLFilterScripts](testdata/fixtures/HTMLFilterScripts/) | 10 | Template output including spaces and line breaks |
| [JSFilterScripts](testdata/fixtures/JSFilterScripts/) | 57 | Browser body text with the upstream diagnostic envelope when present |
| [JSFilterScriptsFail](testdata/fixtures/JSFilterScriptsFail/) | 5 | Ordered compile diagnostics only, including an empty expectation |

### Template handling

- [x] 12.1 **Build a dedicated fixture runner.** Discover every `.dws` by name, pair it
  with its expectation and reproduce each upstream runner's decoding and line endings.
  Fail on missing files, duplicate names or an empty suite. Distinguish an empty
  `.txt` from a missing one. Report the first failing stage and a focused diff.
- [x] 12.2 **Scan templates with original positions.** Separate text, `<?pas … ?>`
  statements, `<?pas= … ?>` expressions and `<%pas2js … %>` blocks. Map diagnostics
  back to file, line and column. Cover adjacent blocks, quotes, comments, BOM, Unicode,
  CRLF, XML headers and the upstream pattern, editor mode and unclosed-block tests.
- [x] 12.3 **Render HTML as one program.** Carry scope and control flow across literal
  text through the existing frontend and evaluator. Verify `eval`, `tight`, `variables`,
  both `stuffed` cases and `bigblock`. Preserve literal text and distinguish raw output
  from escaping. Require all ten HTML results.
- [ ] 12.4 **Resolve filtered includes and units.** Exercise `{$F}` with the upstream
  include controls. Respect configured roots, cycle and depth limits and original
  filenames. Resolve JS units from `JSFilterScripts` and includes from `SimpleScripts`.
  Test `Hello.pas`, `ExternalNative.pas` and a missing dependency.

### Browser JavaScript

- [ ] 12.5 **Reproduce the browser comparison.** Run trusted local fixtures in isolated
  Chromium pages with network access blocked, deadlines and output limits. Capture
  `document.body.innerText` at the upstream observation point. Test an empty body,
  script errors and timeouts. A missing browser must invalidate a browser run.
- [ ] 12.6 **Emit browser-compatible blocks.** Reuse [lowering](internal/lower/) and [JS emission](internal/backend/js/)
  with a browser host for page-defined `Print` and `PrintLn`. Preserve surrounding
  JavaScript, execution order and shared declarations in `two_blocks` and `two_blocks2`.
  Escape script terminators in generated literals. Check `neg_constant`, `type_alias`
  and `exception` as controls. Keep Node and Wasm host output stable.
- [ ] 12.7 **Match filter diagnostics.** Scope compiler options to filtered sources.
  Check overloads, constructors, external properties and duplicate names. Compare all
  five failure drivers without executing them, including the empty `external_already_defined`.
  Check both warning positions and the `Errors >>>>` / `Result >>>>` framing in `hint`.
- [ ] 12.8 **Bind JavaScript externals.** Cover renamed globals, constructors, inheritance,
  fields, properties, methods, receivers and casts in `external_*` and `uses_hello`.
  Preserve published names in `publish_properties1`. Verify `anonymous_class`,
  `anonymous_record` and `auto_init_class_array` with their original initializers.
- [ ] 12.9 **Support embedded JavaScript.** Restrict JS `asm` to the filter context.
  Resolve `@name` references through checked bindings, including writable arguments.
  Test the `asm_*` family, escaped braces and strings, and `wrap_js_except`.
- [ ] 12.10 **Bridge dynamic values.** Exercise the `variant_*`, `connector*`, `defined`,
  `typeof`, `array_cast`, `for_in*` and `dom_test` drivers. Check missing members, null
  and undefined, identity, array mutations, chained calls and receiver binding.
- [ ] 12.11 **Preserve callbacks and scheduling.** Cover `callback`, `closure_*`,
  `anonymous_procs`, `local_var_param_boxing` and `async_await`. Verify capture lifetimes
  and the order of synchronous output before promise completion without timing sleeps.

### Release mode and integration

- [ ] 12.12 **Optimize and smart-link filtered code.** Preserve initializers, callbacks,
  JS references and side effects across blocks. Prove a dead routine disappears and
  a routine used only from embedded JavaScript still runs.
- [ ] 12.13 **Verify obfuscation and release output.** Rename internal symbols while
  preserving external and published names. Check collisions with page variables.
  Repeat all 57 positive cases with the settings from `UJSFilterTests.ReleaseScripts`.
  Prove the options affect generated code and report release results separately.
- [ ] 12.14 **Expose explicit template processing.** Share an opt-in path between
  the Go API and CLI. Test literal-only input, mixed templates, includes, diagnostics
  and unchanged ordinary scripts. Document trusted input, raw HTML and JavaScript
  execution boundaries. Keep the browser dependency in the test runner.
- [ ] 12.15 **Enforce coverage in CI.** Publish a reproducible check command, pinned
  browser setup and per-driver results. Close remaining named gaps. Clarify the
  [scope document](docs/decisions/out-of-scope.md) for templates and retain its
  exclusions for general web scraping and host-library bindings.

**Exit checks.** Require 10/10 HTML, 57/57 ordinary JS, 57/57 release JS and 5/5
diagnostic matches with no skipped drivers. Rerun both [JavaScript reports](docs/decisions/compiler-backends.md#javascript-fixture-scores)
and `go run ./cmd/backend-report --target wasm --corpus --check` after shared emitter changes.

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
