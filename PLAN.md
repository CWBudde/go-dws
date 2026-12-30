# go-dws work plan

## Open work

These three phases are active beyond the v1.0 language target. They can start
independently. Work through each checklist in order.
The [issue tracker](https://github.com/CWBudde/go-dws/issues) collects reports.
See the [documentation index](docs/README.md) for reference and [history](docs/history/)
for completed phases 1–10.

| Phase | First task | Completion check |
| --- | --- | --- |
| [11. Bytecode VM](#phase-11-bytecode-vm) | Prevent lost parameter writes | Source, saved bytecode and Go API agree on the supported corpus |
| [12. Filter scripts](#phase-12-filter-scripts) | Identify the actual template drivers | Rendered HTML, browser output and compiler messages match upstream |
| [13. Formatter style](#phase-13-formatter-style) | Measure the five AutoFormat pairs | Stable formatting preserves source and program behaviour |

Reopen language work when a failing fixture or user report identifies a specific gap.
Follow the [acceptance rules](docs/decisions/v1-compatibility-target.md#accepting-work)
and [regression checks](CONTRIBUTING.md#regression-checks). Start each item with
a named test and a passing control. Verify it and check it off before opening its PR.
Keep each phase's measurements separate from the interpreter's v1.0 score.

## Phase 11. Bytecode VM

Rebuild the [experimental VM](docs/decisions/bytecode-vm.md) using
[verified SSA](docs/decisions/compiler-backends.md#lowering-checked-programs).
Keep the AST evaluator as the default and reference. Limit changes to the legacy
compiler to correctness safeguards during migration. Never fall back to AST execution
to make a VM test pass.

### Correctness and migration

Run each line separately with `run`, `run --bytecode`, `compile` then `run file.dwc`,
and `dwscript.WithCompileMode(dwscript.CompileModeBytecode)`. The last line is the passing control.

```pascal
procedure P(var n: Integer); begin n := 42; end; var x := 1; P(x); PrintLn(x);
var s := 'é'; PrintLn(Length(s));
PrintLn(42);
```

- [x] 11.1 **Prevent lost writes through `var` parameters.** The first program prints
  `42` on the evaluator and `1` on all three VM paths. Check aliases, indexed arguments and
  imported routines. Reject unsupported calls before emitting code until 11.8 supports
  them. Test both checked and unchecked entry points. Warn that existing `.dwc` files
  bypass source checks and must be rebuilt from source.
- [x] 11.2 **Fix character counts.** The second program prints `1` on the evaluator and
  `2` on all three VM paths. Check literals and variables, indexing, `Copy`, empty text and
  supplementary characters against the [string rules](docs/decisions/string-encoding.md).
- [x] 11.3 **Record the migration contract.** Inventory working programs, rejection tests,
  CLI flags, Go options and version 1 `.dwc` files. Document supported versions, how to
  recompile incompatible files and how unchecked callers migrate to checked lowering.
  Update the VM decision before switching any public entry point.
- [x] 11.4 **Build a differential runner.** Compare stdout, partial output, exit status,
  diagnostics, locations and side effects across the four paths above. Run a compiled
  program twice with fresh state. Include `TestBytecodeUnitOrder`, `TestBytecodeUnsafeRoutineCalls`
  and the [shared operation cases](internal/testutil/equivalence/cases.go).

### Compiler and runtime

- [x] 11.5 **Emit a first executable module.** Consume `lower.Lower` output through
  [`backend.Target`](internal/backend/backend.go). Define typed slots, constants, call
  frames, source locations and instruction operands. Run `PrintLn(42)` through the
  shared builtin. Reject unsupported operations with positions, even in uncalled
  functions. Register the target in [backend-report](cmd/backend-report/) and run
  `go run ./cmd/backend-report --target bytecode --corpus --list-fails` to guide 11.6–11.11.
- [x] 11.6 **Share values and builtins.** Use `internal/interp/runtime` values and adapt
  [`builtins.Context`](internal/builtins/context.go) to the shared registry. Check
  conversions, overloaded signatures, writer failures, platform files, clock and random
  state. Keep execution state local to each run and test isolation under the race detector.
  Honour explicit host sharing of global variables.
- [x] 11.7 **Implement scalar operations and branches.** Cover integer limits, checked
  division, float and Boolean operations, short circuiting, simultaneous phi copies,
  `for`, `case`, nested loops, `break` and `continue`. Test both taken and untaken edges.
- [x] 11.8 **Implement calls and storage.** Cover `Result`, implicit and nested calls,
  recursion limits, defaults, overloads, aliased `var` arguments and escaping closures.
  Turn the temporary rejections in 11.1 into exact write-back tests.
- [x] 11.9 **Implement compound values.** Distinguish copies of records and static arrays
  from shared dynamic arrays and maps. Test nested writes, bounds, sets, enums, Variant
  boxing, nil and equality through the shared operations.
- [ ] 11.10 **Implement object dispatch and ownership.** Cover constructor arguments,
  properties, helpers, class references, virtual and interface calls. Verify receiver
  lifetimes and exactly one destructor call on normal and exceptional exits.
- [ ] 11.11 **Unwind exceptions and units.** Test typed catches, rethrows, `finally` on
  early exits, initialization order and reverse finalization after failure. For
  `PrintLn('before'); PrintLn(5 div 0);` retain the output and report column 30,
  where the current VM reports column 1. Preserve routine and unit names in traces.

### Artifacts, integration and evidence

- [ ] 11.12 **Round-trip versioned artifacts.** Specify the instruction and metadata
  layout, stable ordering and version checks. Verify equivalent disassembly and results
  after reload in another process without source files. Keep version 1 compatibility
  tests separate from new-format tests.
- [ ] 11.13 **Validate before loading or tracing.** Bound total allocations and nesting.
  Check lengths, opcodes, indices, jump targets, frame sizes, handler ranges and
  builtin signatures. Fuzz decoding and verification with bounded inputs. Reject
  malformed files before any instruction runs, without panics or partial writes.
- [ ] 11.14 **Enforce corpus coverage.** Check both in-memory and reloaded modules.
  Require at least 90% in each of the 16 backend folders against DWScript expectations.
  Protect the population, executions and matching diagnostics by name in CI. Count
  unsupported constructs as failures. A timeout or invalid module invalidates the run.
- [ ] 11.15 **Switch the public paths together.** Require the 11.3 compatibility cases
  and 11.14 scores first. Route `run --bytecode`, default and explicit bytecode
  `compile`, `.dwc` loading and the Go API through one implementation. Check `--trace`,
  `--disassemble`, unchecked options, host bindings and atomic output on failure.
- [ ] 11.16 **Retire the legacy implementation.** Migrate remaining test callers and
  remove the duplicate AST compiler, value types and builtin implementations. Keep
  the agreed version 1 loading or rejection tests. Check for stale runtime dependencies.
- [ ] 11.17 **Measure performance fairly.** Check results before timing. Separate
  compilation, loading, first run and repeated execution with identical initialization
  and I/O. Report time and allocations over repeated samples for loops, calls, strings,
  collections and objects. Publish repeatable commands and results even if the VM
  is slower. Keep the experimental label until a separate production readiness review.

**Exit checks.** Run `go test -count=1 ./internal/bytecode ./pkg/dwscript ./cmd/dwscript ./cmd/backend-report`
and the new `go run ./cmd/backend-report --target bytecode --corpus --check`.
Require every named migration case to pass on its intended path and explain every
remaining corpus failure. Update the VM decision, README and GoDoc with measured support.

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

- [ ] 12.1 **Build a dedicated fixture runner.** Discover every `.dws` by name, pair it
  with its expectation and reproduce each upstream runner's decoding and line endings.
  Fail on missing files, duplicate names or an empty suite. Distinguish an empty
  `.txt` from a missing one. Report the first failing stage and a focused diff.
- [ ] 12.2 **Scan templates with original positions.** Separate text, `<?pas … ?>`
  statements, `<?pas= … ?>` expressions and `<%pas2js … %>` blocks. Map diagnostics
  back to file, line and column. Cover adjacent blocks, quotes, comments, BOM, Unicode,
  CRLF, XML headers and the upstream pattern, editor mode and unclosed-block tests.
- [ ] 12.3 **Render HTML as one program.** Carry scope and control flow across literal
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

Target [upstream AutoFormat](testdata/fixtures/UAutoFormatTests.pas) through an opt-in
`dwscript fmt --style upstream` profile. Keep the two-space `detailed` default, `compact`
and `multiline` available. The [historical style guide](docs/decisions/formatter-style-guide.md)
suggests four spaces and a 100-column soft limit. The upstream examples use tabs.
Use the fixtures to settle layout differences and keep the [write safeguards](docs/guide/error-messages.md#formatter-refusals).

### Baseline and source preservation

- [ ] 13.1 **Add a formatter-specific comparison.** Pair each [AutoFormat](testdata/fixtures/AutoFormat/)
  input with its `.fmt.pas` file. Follow `CheckAutoFormatted` for line endings and
  trailing whitespace. Report preview errors, write refusals and layout differences
  separately. Run writes on temporary copies and never regenerate the expectations.
  Current `fmt -w` refuses `class`, `functions`, `try` and `unit` for changed token counts.
  It writes `function_params` with different layout.
- [ ] 13.2 **Specify the profile.** Pin examples for tabs, indentation overrides,
  keyword case, blank lines, continuation widths, long tokens, final newlines and
  line endings. Define precedence for `--indent` and `--tabs` and reject invalid widths.
  Check existing [printer options](pkg/printer/styles.go) and CLI defaults for regressions.
- [ ] 13.3 **Retain original syntax.** Compare the [AST audit](docs/decisions/formatter-ast-audit.md)
  against today's parser and raw tokens. Track missing boundaries for declarations,
  parameter lists and blocks. Preserve optional semicolons, parentheses, escaped
  identifiers, numeric bases and literal spelling. Eliminate inserted tokens at the
  source of the four refusals, keeping the one-to-one token check.
- [ ] 13.4 **Place comments and directives.** Keep inline, trailing and standalone
  comments attached across line breaks. Preserve BOM, multiline strings, inactive
  branches and includes without reading other files. Exercise `functions`, `unit`,
  `SkipComments` and `Conditionals`. Unsafe macros or ambiguous placement must still
  leave the original file untouched.

### Layout rules

- [ ] 13.5 **Share layout decisions.** Give the DWScript printer explicit indentation,
  spacing, optional breaks and grouped lines. Measure tabs and Unicode consistently.
  Test lines just below, at and above the chosen width. Keep token boundaries in
  compact mode and leave tree and JSON output unchanged.
- [ ] 13.6 **Format declarations and units.** Cover `uses`, interface and implementation
  sections, attributes, types, records, visibility sections, fields, methods,
  properties and routine headers. Match `class`, `functions` and `unit` including
  comments between sections and the placement of `begin` and `end`.
- [ ] 13.7 **Format control flow.** Cover single statements, nested blocks, dangling
  `else`, `case` labels and ranges, loops and `try`/`except`/`finally`. Match `try`,
  including typed handlers. Check grouping and branch ownership after reparsing.
- [ ] 13.8 **Wrap expressions and lists.** Match `function_params` and the upstream
  nested call, array constant, binary operator and conditional expression tests.
  Keep unary and binary operators distinct. Test generic type arguments, selectors,
  indexing, ranges and literals that cannot be split.

### Public behaviour and regression checks

- [ ] 13.9 **Connect the profile to the CLI.** Share one checked formatting path for
  upstream previews, diffs and writes. Verify stdin, files, recursive input,
  `-l`, `-d`, `-w`, exit codes and error messages. Retain atomic replacement,
  permissions and symlink handling. Document options and before/after examples.
- [ ] 13.10 **Check stability and semantics.** Port the inline cases in
  `UAutoFormatTests`. Keep malformed examples such as the unfinished comment in
  `SimpleClass` as refusal tests. Inventory the 13 folders from `UAutoFormatTests.SetUp`.
  Compare compilation, output and runtime errors before and after formatting trusted
  fixtures. Account for moved source positions explicitly. Report unsupported inputs
  by name and protect successful cases against new refusals.
- [ ] 13.11 **Gate style changes.** Extend [`FuzzFormatRoundTrip`](cmd/dwscript/cmd/fmt_fuzz_test.go)
  to the new style, with bounded inputs and no execution of generated programs.
  Add the paired comparisons and stability checks to CI. Update the style guide to
  distinguish each supported profile from historical proposals.

**Exit checks.** All five upstream pairs must match through preview and checked write.
A second pass must produce byte-identical output. Require existing styles and
refusal tests to pass with `go test -count=1 ./pkg/printer ./cmd/dwscript/cmd ./cmd/dwscript`.
Run the [bounded formatter fuzz test](CONTRIBUTING.md#bounded-fuzz-tests).

## Parked

See [known divergences](docs/decisions/known-divergences.md#behaviour-without-a-fixture-that-demands-it)
for behaviour without a fixture and the evidence needed to reopen each case.

## Later / out of scope

- [Host-library bindings and the capabilities model](docs/decisions/out-of-scope.md).
- Standalone optimized, smart-linked and obfuscated [JavaScript code generation](testdata/fixtures/UJSCodeGenTests.pas)
  outside the filter release tests.
