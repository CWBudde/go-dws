# Standalone JavaScript

`dwscript compile --target js` produces a standalone program for Node.js.
The [production comparison](../decisions/compiler-backends.md#javascript-fixture-scores)
uses DWScript expectations. The [template compiler](templates.md) has its own
browser host and release settings.

## Command line

Compile a production program with any combination of the four JavaScript
flags. This example creates an ES module and runs the artifact in Node.

```sh
go run ./cmd/dwscript compile --target js --js-optimize --js-inline-magics \
  --js-smart-link --js-obfuscate -o /tmp/fib.mjs testdata/fixtures/Algorithms/fibonacci.pas
node /tmp/fib.mjs
```

| Flag | Effect |
| --- | --- |
| `--js-optimize` | Fold checked expressions and simplify JavaScript syntax |
| `--js-inline-magics` | Expand selected builtins at their call sites |
| `--js-smart-link` | Drop unreachable functions, data and layouts |
| `--js-obfuscate` | Shorten private identifiers |

All four default to off. Using one with any other target is an error,
even with `=false`. A failed transformation leaves an existing output
untouched. None of the flags adds harness defines, changes Variant ownership
or disables cleanup. Size reduction and direct calls are separate settings
in the generator API.

## Upstream compiler profiles

The `js` fixture target follows [UJSCodeGenTests](../../testdata/fixtures/UJSCodeGenTests.pas).
Select an exact upstream test name with `--js-profile`. Omitting it selects
`ExecutionNonOptimized` and keeps the original report format. The option
requires `--target js`. Use `--category` for one folder or `--corpus` for all
sixteen.

```sh
go run ./cmd/backend-report --target js --js-profile CompilationNormal --corpus
go run ./cmd/backend-report --target js --js-profile ExecutionOptimizedAndSmartLinked \
  --category Algorithms --list-fails
```

Each row starts with assertions, a symbol dictionary, lexical contexts,
closures, and restricted `var` arguments. These options also apply to imported
units. The driver receives its basename as `%MAINFILE%`. Includes search
SimpleScripts then BuildScripts, and units come from BuildScripts `.pas` files.

| Profile | Optimize | Inline builtins | Other generator settings |
| --- | --- | --- | --- |
| `CompilationNormal` | yes | yes | Compile only |
| `CompilationWithMapAndSymbols` | yes | no | Compile only |
| `ExecutionNonOptimized` | no | no | Default report, upstream verbose |
| `ExecutionNonOptimizedWithInlineMagics` | no | yes | |
| `ExecutionOptimized` | yes | no | |
| `ExecutionOptimizedWithInlineMagics` | yes | yes | |
| `ExecutionOptimizedAndSmartLinked` | yes | yes | Smart linking and devirtualization |
| `ExecutionOptimizedAndObfuscated` | yes | yes | Obfuscation |
| `ExecutionOptimizedObfuscatedSmartLinked` | yes | yes | Obfuscation, smart linking and size reduction |

All rows define `CONDITION` and `JS_CODEGEN`. Only execution with inlining
adds `INLINE_MAGICS`. Compilation uses pedantic hints in every folder.
Execution switches to strict hints for Algorithms and the four Functions
folders. DWScript's verbose setting describes generated text and has no
effect on the expected console output.

## Selecting a fixture expectation

The sixteen [code generation folders](../../cmd/backend-report/main.go)
contain 975 eligible drivers. BuildScripts contributes 51 `.dws` programs.
The other folders use `.pas` and exclude the three `array_element_var`
drivers. Choose the expectation before compiling the driver.

| Configuration | `.optimized.jstxt` | `.jstxt` | `.txt` | No file |
| --- | ---: | ---: | ---: | ---: |
| Optimized | 1 | 61 | 892 | 21 |
| Unoptimized | 0 | 62 | 892 | 21 |

Read left to right, using the first existing file. An empty file requires
silence, as does a missing expectation. An unreadable file invalidates the
comparison. Only `SimpleScripts/compare_ints_table` has the optimized override.
The production `js-dwscript` comparison always uses the ordinary `.txt` file.

## Reading the results

A compilation row lowers the checked program, verifies its intermediate
representation, emits a nonempty script and parses the generated JavaScript
with esbuild. It never starts Node. An execution row starts a fresh Node
process per program and compares the output. Both modes count matching
frontend rejections separately. A failure identifies the stage that failed.

In execution mode the fixture runner sets `TZ=Europe/Berlin` in the child.
The default compilation and execution deadline is 20 seconds per driver.
The host limits stdout and stderr separately to 1 MiB. A normal return to
the test host confirms completion, even for an empty result. Missing tools,
a timeout, a truncated run or excess output invalidate the measurement.

The upstream harness wraps compiler messages with `Errors >>>>` and puts
`Result >>>>` before any executed output. An uncaught exception adds a
second envelope around the output produced before the exception. Expected
lines get the final terminator used by DWScript's `TStringList.Text`.
The comparison normalizes CRLF and preserves spaces, tabs and blank lines.

## Regression checks

Run the complete profile check with Go and Node.js 22 on `PATH`.

```sh
just js-profile-check
go run ./cmd/backend-report --target js --js-profile ExecutionOptimized \
  --category SimpleScripts --check --list-fails
```

The first command measures all nine rows and seven production runs.
It checks each of the 16 folders independently. The production control
uses the ordinary compiler. Six more runs select the execution rows'
generator options while keeping the production frontend, host and
`.txt` expectations. They must reproduce the control's results by filename,
including the stage and text of every difference. The existing per-folder
90% requirement still applies to production.

The second command checks one upstream row against its
[recorded floor](../../testdata/backend/js-profiles/). Every folder has a
single sorted driver list. Each row lists its matching diagnostics and
unmatched drivers with their failure stage. The remaining names must
each be a verified emission or a matching execution as appropriate.
An improvement elsewhere cannot replace a missing driver or an execution
that became a diagnostic.

The `expectations` field is a SHA-256 digest of the selections made during
that run. Each entry contains the filename, selected suffix and expected
text with the harness's line endings. This detects a lost override even
when the fallback contains identical text. A missing runtime or an
incomplete run returns exit code 2. A completed check that misses its
floor returns 1.

For a proposed baseline change, compare the affected names and output
first. Replace `--check --list-fails` with `--print-floor` to print the
selected row and the inventory for review. A single-row candidate only
describes that row. Keep the other profiles when updating a folder. The
command never writes baseline files. The [comparison notes](../decisions/compiler-backends.md#phase-18-comparisons)
explain the current differences by name.

## Embedded JavaScript in the fixture runner

Only trusted code generation fixtures and templates may include JavaScript
`asm` blocks. In the standalone harness, `@name` refers to a checked
DWScript variable or callback. Integer bindings convert between DWScript
integers and JavaScript numbers. An external variable aliases a property of
`globalThis`. An external routine can refer to a function declared in a
top-level JavaScript block, even when called indirectly or stored in a
callback. A local override in a branch, loop or exception block ends when
the block exits. For raw JavaScript data shared across separate `asm`
blocks, use a function-scoped `var` or an explicit `globalThis` property.
Generated cleanup blocks can give `let` and `const` separate lexical scopes.

The host retains each exported callback view until the synchronous run
ends, including when a script raises an exception. Replacing a managed
variable through a binding releases its previous value. Native JavaScript
exceptions expose their message to DWScript handlers. An uncaught error
preserves the output already printed.

Node provides no DOM. The harness supplies `Print` and `PrintLn` for raw
JavaScript and keeps runtime checks and synchronous cleanup. Async routines
are unsupported in this host. A `return`, `break` or `continue` that would
leave an `asm` block is a backend error. Functions and loops inside the
block can use their own control flow. Embedded code executes with the
privileges of the Node process. Defining `JS_CODEGEN` in an ordinary script
does not enable the extension.

## Generator options

Inside the repository, `js.EmitWithOptions(module, js.Options{})` is
byte-for-byte equivalent to `js.Emit(module)`. A standalone program always
uses the checked Node host. The fixture harness applies the same transforms
with its own Variant conventions. The browser compiler shares folding and
the esbuild transform and controls its page wrapper separately.

The six switches are independent. `Optimize` folds constants and simplifies
syntax, `InlineMagics` selects builtin expansions, `SmartLink` removes dead
declarations, `Devirtualize` specializes proven method calls, `Obfuscate`
renames private identifiers and `OptimizeForSize` removes unnecessary
whitespace. Compiling a driver with different settings reuses no mutable
generator state.

Every module must pass verification. Without smart linking, an unsupported
builtin fails emission even in an unused routine. With smart linking, the
backend checks support for the declarations reachable from the program.
Errors return no partial artifact.

### Inline builtins

`InlineMagics` expands integer `Odd` and `Abs`, floating-point `Floor`
and `Ceil`, and the ordinary unsigned form of `HexToInt`. The generator
uses the checked overload, after argument conversion and evaluation. It
keeps signed 64-bit results, including the minimum integer's absolute value.

One through thirteen hexadecimal digits fit exactly in a JavaScript
`Number`. The fast path parses those digits in base 16 and immediately
converts the result to `BigInt`. Signs, whitespace, prefixes and longer
values use the full parser. Invalid digits and overflow still raise a
script error at the call site. For example, `HexToInt('FF')` returns 255
and `HexToInt('1FQ')` fails on the invalid suffix.

### Checked expressions

The optimizer substitutes scalar constants for addition, subtraction,
multiplication, negation and nonnegative integer shifts. It uses signed
64-bit integers on both 32-bit and 64-bit hosts. A negative shift still
raises a script error. Checked division and modulo retain their divisor
checks even when the program ignores the result.

The emitter keeps reads, writes, calls and reference-count operations in
program order. Floating-point constants preserve negative zero and NaN.
The production host still reports the original DWScript source position
if an operation throws.

### Smart linking

The linker starts at the entry procedure, which contains unit startup
and cleanup. It follows calls, captured functions, globals and typed
operands, including callbacks referenced only by an `asm` block. A live
class keeps its parent, field layouts, destructor, interface bindings and
dispatch targets. For example, a method called only through an interface
still runs on the concrete receiver.

An alias keeps its underlying record constructor. Live records in a linked
program have named layout helpers until renaming. Unreachable records,
classes, globals and their private routines need no generated code. Removing
a declaration never changes the remaining type IDs or dispatch keys.
External class tests also retain the native constructor used by `instanceof`.

### Direct calls

`ExecutionOptimizedAndSmartLinked` also enables devirtualization. The generator
can call an instance method directly when the declaring class binds the
slot to that method and every other binding agrees. It checks the complete
module before using this proof. A binding on a subclass alone is insufficient.
Interface calls, metaclass calls and overridden slots keep dynamic dispatch.

The receiver and arguments are evaluated once in their original order.
The standalone host checks the receiver at the original call position,
including when invoking a captured method later. Smart linking alone
does not enable this transformation.

### Private names and size

Obfuscation shortens private JavaScript identifiers. Published field names,
external property keys and DWScript routine names in stack traces remain
readable. The standalone harness reserves imported names before allocating
locals. It captures the helpers used by typed expressions outside the scope
of embedded declarations. For example, an external `parseInt` can call a
local JavaScript function while an inlined `HexToInt` still uses the built-in
conversion. When an external name starts with `$`, an explicit `globalThis`
binding takes precedence over a same-named runtime helper. Dotted imports
preserve the receiver.

Size optimization removes whitespace independently of renaming. Neither
setting changes the module format. Run `go test -count=1 -v -run
'^TestObfuscate_' ./internal/backend/js` to print the byte counts for a
fixed closure example and execute the CommonJS and ES module controls.
