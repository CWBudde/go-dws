# Progress log — January 2027

## Phase 18. Standalone JavaScript profiles

At [1aeae5da](https://github.com/CWBudde/go-dws/commit/1aeae5dac885b1a466acc3fb403775eaab9c7ace)
the two checked JavaScript reports reproduced 922 executions and 17
diagnostic matches for `js`, 935 and 13 for `js-dwscript`. Each ran against
975 drivers with no skips. Both interpreter runners had only `for_in_str`
and `for_in_str2` failing in scope. Measurements used Go 1.24.13 and Node
24.17.0 on Linux amd64 unless noted.

### 18.1. Independent compilers

[UJSCodeGenTests](../../testdata/fixtures/UJSCodeGenTests.pas) starts from
[optimization and assertions](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L38).
The [compiler](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L7686)
permits local routine addresses with `coAllowClosures` and skips
[the capture restriction](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L11701).
`TestAnalyzeJavaScript_AllowClosures` initially rejected both `@Local` at
6:20 and captured `n` at 8:32. The JS harness now accepts both while ordinary
compatibility checking still rejects them. The optional context map indexes
the enclosing AST scope of each use across driver and units. It is local to
that compilation.

`TestJavaScriptProfiles` ran all nine [configurations](../guide/javascript.md#upstream-compiler-profiles)
in forward and reverse order. It checked the conditional symbols in nested
includes and a unit, lookup priority, the strict and pedantic hints, captures,
the context map and rejected array-element `var` storage inside a unit.

### 18.2. Expectation selection

`TestJavaScriptExpectationPopulation` initially selected the unoptimized
table with `-1` in the second block of `SimpleScripts/compare_ints_table`
in all seven optimized profiles. `TestJavaScriptExpected` also exposed
fallback past an unreadable override. Selecting by the row's optimization
setting before analysis now picks the `-4294967296` table in those profiles,
preserves empty `ignore_result.jstxt`, whitespace and line endings, and
rejects unreadable files. All nine enumerations agreed on the [driver and
expectation counts](../guide/javascript.md#selecting-a-fixture-expectation).
The only excluded ArrayPass names were `array_element_var.pas`,
`array_element_var2.pas` and `array_element_var3.pas`.

### 18.3. Verified emission and execution

`TestRun_RequiresCompletion` reproduced a false match for a silent process
that called `process.exit(0)`. `TestJavaScriptExecutionRequiresRuntime`
also reproduced a diagnostic-only run succeeding without Node. The execution
runner now probes Node and checks a completion marker outside script output.
`TestRun_CompletionDoesNotConsumeDiagnosticBudget` caught the marker using
part of the 1 MiB limit. Full-size stdout and script errors pass and larger
writes invalidate the run. The same host protocol covers the Wasm shim.

`TestJavaScriptCompilationOnly` emitted a nonterminating script with an
empty `PATH`. `TestVerifyEmission` rejected empty and malformed artifacts.
The execution tests matched nested compiler and runtime envelopes with partial
output, detected trailing whitespace, and discarded partial reports after
cancellation, timeouts, excess output and unreadable expectations. The timezone
control retained winter and summer UTC offsets of +1 and +2 hours.

Before adding `asm`, each compilation row produced 957 verified emissions,
17 matching rejections and a single frontend failure in `SimpleScripts/external`.
The two errors were `Expression expected before ASM` at 12:1 and
`Colon ":" expected` at 13:20. These are intermediate measurements before
the generator transformations.

### 18.4. Checked JavaScript bindings

`TestJavaScriptGuardedASM` reproduced the parser errors in
`SimpleScripts/external` and the inline branch of `FunctionsString/hextoint_err`.
Enabling parsing alone left both the external declaration and the embedded
block unsupported in lowering. The named harness and the default `js` report
now share checked template bindings with a synchronous Node host. A clean
ordinary frontend still rejects `asm`, even with both defines. Tests cover
a missing name at 1:14, a callback, unit-local writes, a throwing program
that releases its global and two former reference errors when a global
initializer wrote an external or cleanup enclosed a function declaration.
The shared callback control prints `called 42` then `released`.

For comparison I ran the [upstream console wrapper](../../testdata/fixtures/UJSCodeGenTests.pas#L337-L352)
in offline Chromium 161.0.8219.4. I inserted the two actual `asm` bodies,
substituted the bound variable `i` and used the [pinned hexadecimal
operations](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/JSCodeGen/dwsJSRTL.pas#L901-L906)
and [inline expression](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/JSCodeGen/dwsJSRTL.pas#L1594).
This checks framing independently of a Delphi build. Every console result
was followed by the separate `HF7dGrJxgqfa7VPz` marker. After normalizing
CRLF, Chromium produced the following results.

| Input | Output |
| --- | --- |
| `Dummy(12)` | `Fake: Unhandled call to external symbol "Dummy" from [line: 25, column: 4]\n` |
| `JKL`, ordinary and inline | `Except\n0\n` |
| `FF`, ordinary and inline | `255\n` |
| Boolean, array and null | `True\n[1,2]\nNull\n` |

Node matched the two driver expectations. Its checked conversion throws on
`JKL` before the JavaScript guard. A separate control verifies writes to `@i`.
Compilation reached 958 emissions plus 17 rejections. Execution gained
`external` with no lost matches, reaching 923 executions plus 17 rejections.

### 18.5. Independent emission options

`TestEmitWithOptions_RepeatedEmissions` initially retained the subtraction,
the unused routine and the private name, and size reduction had no effect.
`TestEmitWithOptions_DeadUnsupported` also failed on an unreachable builtin.
The [standalone options](../guide/javascript.md#generator-options) now drive
a per-emission constant table and shared esbuild transform. Smart linking
starts after full IR verification and before generating intrinsic adapters.
The reachable and malformed controls both reject without returning code.

Eight configurations of one verified graph produced the same bytes in
forward and reverse order. A pre-phase CLI and this compiler generated
identical 99,096-byte programs for a boxed interface, subtraction and final
release. Both printed `TInterfaceSymbol`, `12341` and `released` on separate
lines. With a division by zero at 7:11, the optimized linked and renamed
program retained the error coordinates and cleanup. The upstream Variant
control printed `[]` where production printed `TInterfaceSymbol`.

Both compilation profiles emitted all 43 InterfacesPass and FunctionsVariant
drivers. Each execution profile kept the same 36 matches and seven output
differences. The release and ordinary browser profiles kept all 129 template
results on Node 22.22.1. Separate controls for builtin expansions and direct
method calls follow below.

### 18.6. Typed builtin expansion

The [pinned magic table](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/JSCodeGen/dwsJSRTL.pas#L1575-L1613)
includes integer absolute value and parity, ceiling, floor and hexadecimal
conversion. Before implementation, `TestInlineMagics_Calls` still found four
helper calls and no direct parse in the entry body with inlining enabled.
`TestCompileFixture_Transforms` found no parse in any of the six inline
artifacts, including `CompilationNormal` which has no inline define.

After expansion all nine artifacts select the expected code. With optimization
and inlining toggled independently, four calls with side effects printed
`11`, `2False`, `3-3`, `4255` and a final count of `4`. Controls covered a
Variant converted to String, both hexadecimal prefixes, the 13-digit boundary,
the maximum integer and the minimum integer's absolute value. Empty, `JKL`,
`1FQ` and `8000000000000000` preserved `before\n` and the checked error
at 2:9. The [bounded parse](../guide/javascript.md#inline-builtins) avoids
upstream JavaScript's partial parses, rounded wide values and unchecked NaN.

The evaluator reproduced both successful programs and the invalid suffix
error. All four combinations matched the same 93 of 98 FunctionsMath and
FunctionsString drivers. All five other outputs were identical across runs.
The focused tests passed on Linux amd64 and 386 with CGO disabled.

### 18.7. Checked constant expressions

`TestOptimize_ConstantExpressions` initially found the folded `12341n` but
also calls to `$shift` for constant nonnegative shifts. The shared optimizer
now folds numeric negation and known safe shifts on the per-emission tree.
The evaluator, production code and optimized code all printed `12341`,
`-9223372036854775808`, `4294967296`, `0`, `-1`, `-1`, `0`, `0`, `0`
on separate lines. The inputs include counts of 32, 64, 4294967296 and
9223372036854775807. The checks passed on Linux amd64 and 386.

Dividing one by two forms of negative zero produced negative infinity twice.
Both forms of NaN survived and self-equality remained false. Negative shifts,
integer division and modulo by zero, and checked division by negative zero
still threw at 9:17 between `before` and an unreachable `after`. The real
source control retained an interface alias, printed `alive call 42\ndrop 0\n`
and threw `Division by zero` at 13:11 in the evaluator and both production
configurations. These observations also held with every transform enabled
except devirtualization.

On Node 22.22.1, production matched 144 of 151 Algorithms, FunctionsMath
and FunctionsString drivers. Optimization alone and the combined transforms
preserved those matches and all seven differing outputs. All 129 template
results also matched.

### 18.8. Smart linking

The [upstream controls](../../testdata/fixtures/UJSSmartLinkerTests.pas#L102-L219)
now run with the standalone runtime checks intact. Tests inspect the output
before renaming, then run it in Node. The reachability walk follows IR
identities through both routine bodies and type metadata.

| Control | Initial observation | Verified result |
| --- | --- | --- |
| `ClassSimple` | `TClass2` was registered | Its class row is gone. Using `TClass1` prints `live`. |
| `AliasedRecord` | No `TRec` name in the generated code | The linked constructor carries `TRec`. Overwriting the source leaves 42 in the copy. |
| `UnusedRecord` | A separator was required at EOF, then the unused record layout remained | The JS parser accepts the last routine without a trailing semicolon. The unused `r` hint remains at 6:5. No record helper or `Bogus` remains. |
| `AnonymousProc` | The initial function walk already retained both callbacks | The bodies keep 123 and 789 and discard 456. Calling the exported and local fields prints 123 then 789. |

Taking `@Show` from an imported unit lost the implementation at 1:35 in
the shared case. Semantic analysis now preserves the unit binding for
non-overloaded addresses. The linked lifecycle control printed
`init new called final drop`. Further tests cover a callback visible only
to embedded code, a native class used only in an `is` test, interface
and virtual calls, nested record arrays, unused storage and a dead class
with a virtual method and destructor. A static array too large for JavaScript
fails emission only if its layout is needed or linking is off.

Both smart-linked profiles preserved every result in the pre-transform
optimized comparison, including the text of the 35 differences. Each
matched 923 executions and 17 rejections. Neither skipped a driver. Parser
coverage stayed at 79.5%. Both interpreter runners retained the same two
intentional differences and Chromium reproduced all 129 template results.

### 18.9. Direct calls with checked receivers

`TestDevirtualize_Slots` initially still found a dynamic lookup in the unique
case and `TestCompileFixture_Transforms` found its table in
`ExecutionOptimizedAndSmartLinked`. The [slot proof](../guide/javascript.md#direct-calls)
now selects the direct implementation only for a complete match on declaration
identity and slot. The unique call printed `B`. The overridden base,
interface and metaclass calls retained lookup and each printed `C`. Two
slots of one declaration printed `BC` in both registration orders.

The receiver lifetime test printed `receiver arg 42 drop end` even though
the argument cleared the original variable. The captured receiver printed
`called drop`. Nil and destroyed receivers and a missing base mapping
preserved the partial output `before` and their errors at 11:7 with and
without devirtualization. Of the nine artifacts only the requested profile
removed the single-method table.

The complete 975-driver report for `ExecutionOptimizedAndSmartLinked`
was byte-identical before and after the change, including all 35 failure
details. The 129 browser checks also passed.

### 18.10. Obfuscation and size

Two standalone external calls initially resolved to generated names.
An external `$write` sent a number to the Node output stream. A routine
named `fn_Hidden` invoked the DWScript routine with an unconverted number.
The emitter now reserves external roots and resolves host bindings that
collide with runtime helpers. An inline `parseInt` still shadows Node's
function. These cases, a dotted receiver, a reserved word and a published
record field all printed 42 in CommonJS and ES modules.

[TestObfuscate_PrivateNamesAndSize](../../internal/backend/js/obfuscate_test.go)
measured the complete program in bytes with optimization, inlining and
linking off. Repeated emissions were identical for each option set.

| Private identifiers | Original spacing | Size optimization |
| --- | ---: | ---: |
| Readable | 100,016 | 68,012 |
| Renamed | 69,543 | 47,784 |

The captured local changed before invocation. All four programs printed
42 followed by the shadowed global 10. The renamed exception control
retained `HiddenProcedure` at 3:19 and its caller at 5:5.

Both obfuscated profiles kept all 923 executions and 17 matching compiler
diagnostics and reproduced the 35 differing outputs exactly. Neither
skipped a driver. The focused race tests on Node 22 and all 129 browser
comparisons passed.

### 18.11. Production flags and upstream profile selection

The [compile command](../../cmd/dwscript/cmd/compile.go) and
[report command](../../cmd/backend-report/main.go) initially rejected all
five new options. Each production switch now selects only its own transform.
The CLI tests inspect generated calls, constants, private names and a dead
routine, then run each emitted module in Node. Every combination tested
printed 12341 and 255. Explicit false values preserved the default bytes.

The default Fibonacci output file matched the pre-phase compiler byte for
byte at 98,076 bytes. The four flags together produced 63,611 bytes. Both
printed the ten lines from `F2 = 1` through `F11 = 89`. The CLI rejected
a reachable array of length 4,294,967,296 after linking and left the old
output intact. A malformed trusted block exercised an esbuild parse error
through the same output path and also preserved the old file.

`--js-profile` accepts exact upstream names for the `js` target. Unknown
names, empty names and invalid targets fail before any report. A two-driver
test distinguishes the optimized expectation from the unoptimized one and
counts a matching compiler rejection separately in all nine rows.

With Node absent from `PATH`, the CLI scored 958 emissions and 17 matching
rejections in each of the two full compile-only rows, with no failures or
skips. All seven execution names also ran both `InnerClassesPass` drivers
through the CLI.

### 18.12. Profile gates

The [profile check](../../cmd/backend-report/js_corpus_test.go) runs as a
separate CI job. Each [folder](../../testdata/backend/js-profiles/) records
one sorted driver list, the outcomes for each profile and a digest of its
chosen expectations. The tests removed a failing driver, replaced a matching
execution with a diagnostic and removed an optimized expectation whose
fallback had identical contents. All three changes failed the check.
Missing Node, timeouts and early exits invalidate execution reports.

A malformed embedded block initially aborted the entire folder. It now
counts as a backend failure for that driver, and the next program still
runs. A local `$write` also swallowed output and a local `$pageBinding`
prevented a write to `@i`. The two programs now print 42 in CommonJS and
ES modules. Separate controls verify that `parseInt`, `Math` and `$i64`
declared in embedded code cannot redirect the tested scalar operations.

Each row below scored all 975 drivers in 16 folders, with zero skips.
Diagnostics are matching frontend rejections. Differences are executed
programs whose output differs from the selected expectation.

| Upstream test | Verified emissions | Matching executions | Diagnostics | Differences |
| --- | ---: | ---: | ---: | ---: |
| `CompilationNormal` | 958 | 0 | 17 | 0 |
| `CompilationWithMapAndSymbols` | 958 | 0 | 17 | 0 |
| `ExecutionNonOptimized` | 0 | 923 | 17 | 35 |
| `ExecutionNonOptimizedWithInlineMagics` | 0 | 923 | 17 | 35 |
| `ExecutionOptimized` | 0 | 923 | 17 | 35 |
| `ExecutionOptimizedWithInlineMagics` | 0 | 923 | 17 | 35 |
| `ExecutionOptimizedAndSmartLinked` | 0 | 923 | 17 | 35 |
| `ExecutionOptimizedAndObfuscated` | 0 | 923 | 17 | 35 |
| `ExecutionOptimizedObfuscatedSmartLinked` | 0 | 923 | 17 | 35 |

The 1,950 compilation outcomes comprise 1,916 emissions and 34 diagnostics.
The 6,825 execution outcomes comprise 6,461 matching runs, 119 diagnostics
and 245 output differences. All profiles kept every applicable named match
from [c53be22e](https://github.com/CWBudde/go-dws/commit/c53be22e).
`SimpleScripts/external` raised `js` from 939 to 940 matches.

Ordinary production and the six transformed production runs each matched
935 executions and 13 diagnostics. All 27 remaining differences agreed
by driver, stage and text. Every folder reached 90%, with FunctionsTime
at 27/30. The [comparison notes](../decisions/compiler-backends.md#phase-18-comparisons)
explain each upstream and production difference by name.

```sh
just js-profile-check
go run ./cmd/backend-report --target js --corpus --check
go run ./cmd/backend-report --target js-dwscript --corpus --check
go run ./cmd/backend-report --target wasm --corpus --check
just filter-check
just fixture-check
just fixture-report --in-scope --list-fails
```

Wasm repeated its 938 matching executions, 13 diagnostics, 25 differences
and two unscored drivers. The Node 22 browser checks kept all 129 results
across HTML (10), ordinary JS (57), release JS (57) and diagnostics (5).
Both interpreter runners kept the same two in-scope failures,
`SimpleScripts/for_in_str` and `SimpleScripts/for_in_str2`. The CLI
reported 1,793 passes and 26 skips out of 1,821.

### Phase 18 review fixes

The [JavaScript interop tests](../../internal/backend/fixture/javascript_interop_test.go)
exercise the checked fixture runner with a second driver after each case.
They run a compilation profile, ordinary execution, inline execution and
optimized, obfuscated, linked execution.

- A native `TypeError` aborted a folder or added the JavaScript error class
  to its message. The host now uses the [upstream message rule](../../testdata/fixtures/UJSCodeGenTests.pas#L337-L352)
  and preserves earlier output, handlers and cleanup.
- Taking the address of an external routine produced an invalid closure.
  A typed adapter per declaration preserves identity and dotted receivers.
  Dynamic calls now convert integer and callback arguments before losing
  their type information. A side-effecting argument ran exactly once.
- A method exposed to JavaScript kept its receiver alive after the driver
  ended. Each exported callback view now releases its reference on normal
  and exceptional exit. Managed slot writes and array replacements, appends,
  deletions and truncations now retain and release the affected values.
  A fixed array assignment preserves value semantics.
- A raw `return` skipped cleanup and a raw `continue` bypassed the loop
  increment. Parsing each live block separately rejects transfers to the
  surrounding program while allowing local JavaScript functions and loops.
- Shadowed helpers changed assignments, exception handling and call depth.
  The controls now preserve record writes, a regular expression's end
  anchor and 1,025 consecutive calls. Local declarations affect external
  calls in their own lexical scope, including a loop or exception block.
  A separately declared routine retains its original binding. This follows
  the [pinned generator's call-site lookup](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/JSCodeGen/dwsJSCodeGen.pas#L4829-L4842).

`TestJavaScriptProductionRequiresRuntime` reproduced a successful
`BuildScripts` report with one matching rejection and no Node executable.
All Node execution targets now probe the runtime even for a folder of
rejections. Compilation-only reports continue to work with an empty `PATH`.

The `InnerClassesPass` control checked both `--print-floor` formats. The
ordinary candidate matched the original `js` file. Naming
`CompilationNormal` produced its two drivers and one of the ten stored
rows. The [update instructions](../decisions/compiler-backends.md#running-backend-fixtures)
now distinguish the two paths and protect the other rows.

The earlier per-block check caught the malformed source in
`TestCompileJS_TransformFailure` before it reached the whole-program
transform. The test now supplies two individually valid blocks that
declare the same constant. The transform rejects the combined program
and leaves the existing output unchanged. The separate malformed-block
control still checks rejection of an individual driver.

### Phase 18 verification

The final switch check compiled the following program twice per setting.
All 64 combinations of the six generator options used the same verified
module. Each pair of artifacts was byte-identical and the module dump never
changed. Each program ran as both CommonJS and an ES module in Node 22.22.1.
All 16 combinations of the four public flags also went through the CLI.

```pascal
type TLease = class(IInterface)
  procedure Speak; virtual; begin PrintLn(HexToInt('2A')); end;
  destructor Destroy; override; begin PrintLn('released'); end;
end;
procedure Hidden; begin PrintLn('unreachable'); end;
var lease:=new TLease;
var held:IInterface:=lease;
lease.Speak;
PrintLn(12346-5);
PrintLn(1 div 0);
```

All runs printed `42`, `12341` and `released` in order, exited with code 1
and reported `Division by zero` at 10:11. Only linked programs removed the
unreachable body. The Linux 386 and amd64 controls passed with CGO disabled.

All 58 tested packages passed, including the race suite with Node 22.
The profile tests passed on Node 22.22.1 and 24.17.0. Both versions
produced identical reports for `js`, `js-dwscript` and `wasm`. Formatting,
`go mod tidy -diff`, `go vet -tags=jsprofiles ./...` and lint on the Phase 18
changes passed. The in-scope fixture report from a clean export matched the
pre-phase report byte for byte.

The [reviewed tree](https://github.com/CWBudde/go-dws/commit/43ec37374fd20fd383c5738698f427ee26781459)
also passed the eight shared callback cases with Clang 21.1.8 using
`CGO_ENABLED=0 go test -count=1 -tags=llvm -run '^TestBackendOperationsLLVM$/^callback' ./cmd/backend-report`.
An independent inventory check matched the 16 folder lists to the fixture
files and the two tables of differences to the unmatched names.

An additional race-instrumented corpus check on the [initial profile
gate](https://github.com/CWBudde/go-dws/commit/310f79e881498ef751378876ad8aa77abb6d18cd)
hit the per-driver deadline in the compilation rows under concurrent load.
Both passed separately. Repeating the complete instrumented run with two
parallel rows passed all 16 comparisons at the original 20-second limit.
The final checks above used the regular four-way profile command and the
separate race-enabled package suite.

## Phase 19. Pascal source outlines

At [87b8b9a8](https://github.com/CWBudde/go-dws/commit/87b8b9a89846673ccc512a136d9c1c2e1b1de135)
`go test ./...` passed all 58 packages with tests. The interpreter and
CLI reports both retained only `SimpleScripts/for_in_str` and `for_in_str2`
as in-scope failures. Checks used Linux amd64, Go 1.24.13 and Node 22.22.1.

### 19.1. Driver inventory

There was no Pascal outline check. The new `TestCodeDOM` inventories the
[three populations](../guide/pascal-outlines.md#inputs) independently of
interpreter results. `TestCodeDOMRejectsDrift` initially accepted a commented
folder, a commented exclusion and a loop stopping at index 1. The check now
compares selection tokens without comments. It rejects all three mutations,
missing partners, duplicate names and equal-count replacements. The original
test unit and files passed the inventory check. This measured the inputs only.

### 19.2. Source spelling and spans

`TestLiteralPieces` initially got one token for five adjacent literal parts.
The opt-in scanner now splits them, leaving both default lexing and formatter
lexing unchanged. `TestSourceComments` and `TestSourceSwitches` initially
lost line flags and returned whole directives. The [source reader](../guide/pascal-outlines.md#source-text)
now retains physical spans, including `const_comment`, all three tail comments
and all three conditionals. It follows the upstream [unfinished comment](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/SourceUtils/dwsCodeDOM.pas#L522-L545)
and [line flag](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/SourceUtils/dwsCodeDOM.pas#L1248-L1269)
rules. `{$}` and `{$42}` initially passed silently and now produce diagnostics.
Controls retained both conditional branches and parsed unresolved calls
after include and fatal directives. Lexer coverage went from 89.2% to 89.4%
and parser coverage stayed at 79.5%.

### 19.3. Expression and statement trees

The raw tree failed both `call.add.mult` and `call.mult.add` at line 2
with a name token where a call belonged. `TestCodeDOM` then matched all
16 non-declaration verbose trees and 29 inline expression and statement
examples. Tests cover grouped, indexed and dotted calls, right grouping
of equal-precedence operators, unary signs, ranges, nested conditionals
and loops. `TestOutlineTokenOrder` caught a lost comment before `not in`.
Attaching the second token now preserves the first token's leading comments.
`TestFirstDifference` reported node 5 instead of 4 for a comma followed by
digits inside a string. The comparison skips the delimited token spelling
when locating mismatches.

### 19.4. Declarations and diagnostics

The first full comparison failed seven verbose and 17 compact cases.
Ten inline declarations triggered compiler diagnostics about terminators
or incomplete class bodies. The [fragment parser](../guide/pascal-outlines.md#declarations-and-diagnostics)
now accepts the [upstream signatures and members](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/SourceUtils/dwsCodeDOMPascalParser.pas#L550-L713).
`TestOutlineDeclarationEnd` checks the same inputs through the compiler,
where the original diagnostics remain. Missing values and separators between
declarations still fail. `TestDeclarationBoundaries` caught a class starting
with a method rendered as a callable type. The parser's source positions now
distinguish class headers and routine bodies from standalone signatures.

`TestCodeDOM` matched all 23 verbose pairs and 46 compact assertions, including
the comments in `const_comment` and `type_section`, indexed properties, record
constants and forward declarations. `TestMalformedOutline` initially lost the
message for `a := ;`. Both layouts now start with the expression error at 1:6
and keep the recovery tokens. `TestOutlineMessages` verifies source order
across switch and parser diagnostics. Parser coverage rose to 79.9%.

### 19.5. Parse corpus and CI

The first `TestCodeDOM/ParseWithoutErrors` run accepted 869 of 870 inputs.
[`SimpleScripts/external.pas`](../../testdata/fixtures/SimpleScripts/external.pas)
failed with `Expression expected before ASM` at 12:1 and `Colon ":" expected`
at 13:20. The [upstream rule](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/SourceUtils/dwsCodeDOMPascalParser.pas#L445-L449)
accepts arbitrary tokens through the next `end` keyword. The outline parser
keeps that span and the tree retains its tokens. `TestOutlineAsm` verifies
the same input still fails ordinary compilation, quoted and commented
`end` tokens have no effect, and a missing terminator or malformed statement
after the block produces a diagnostic.

[The CI check](../guide/pascal-outlines.md#running-the-checks) now passes
23/23 verbose pairs, 46/46 compact assertions and 870/870 error-free parses.
The 14 folders contributed 874 Pascal files before the four upstream
exclusions. All 52 eligible BuildScripts inputs ran. A separate traversal
compared 113,581 physical tokens in those 870 trees with the raw spans in
source order. Only the 23 pairs and 46 assertions have expected tree layouts.

Using Go's `-skip` to omit `class_decl`, `SimpleAssignment/1` or
`SimpleScripts/external.pas` initially left each check green. With
`TestCodeDOM/Totals`, those runs failed separately at 22/23, 45/46 and
869/870, identifying the missing name each time. `TestCodeDOMRejectsDrift`
also caught missing published methods, shortened file loops and repeated
reads of file zero after the harness began checking those source tokens.
The interpreter's baseline files and both runners' failing names stayed
unchanged.

A declaration control for `type T = class F := 1 end;` initially produced
`FieldDeclaration` and a synthetic name list. It now uses the upstream
[inferred variable rule](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/SourceUtils/dwsCodeDOMPascalParser.pas#L657-L670).
`TestOutlineFieldBoundary` covers the source anchor on typed and inferred
fields with and without a final semicolon. Isolating that check removed a
new complexity warning identified by comparing the full lint reports.

### Phase 19 review fix

`TestSwitchArgumentMessages` reproduced a missing lexical error in
`{$I 'oops}`. The two outer lexers see a comment. Only the switch reader
tokenizes the quoted argument. It now moves that lexer's diagnostics to the
argument's position in the source before merging them with parser messages.
The error appeared at 1:5 on its own, at 2:7 after a Unicode line and before
the following error at 3:6, and at 3:3 inside a multiline directive. Both
tree layouts kept the switch. The valid quoted include required no file.

### Phase 19 verification

The [checked phase](https://github.com/CWBudde/go-dws/blob/9308435b838c2582054f20ffa90e5211e6e9600a/PLAN.md#phase-19-pascal-source-outlines)
passed `just codedom-check` with 23/23 verbose comparisons, 46/46 compact
comparisons and 870/870 error-free parses. The guide's three focused commands
each selected one driver. An independent check of 2,006 complete and truncated
source prefixes from the 69 examples found no dropped or reordered tokens.

- `go test -count=1 ./internal/lexer ./internal/parser ./internal/codedom ./internal/testutil/codedom`
  passed with and without the race detector. Statement coverage reached 89.4%
  in the lexer, 80.0% in the parser and 99.1% in `internal/codedom` across
  the two outline packages.
- Both [formatter checks](../../CONTRIBUTING.md#formatter-checks) passed.
  All five upstream pairs matched. The formatter accepted 819 of 820 inputs,
  preserving the nine runtime errors. Its sole refusal was still
  `SimpleScripts/include_expr.pas` at 1:9.
- `just fixture-check` passed. The Go and CLI [regression checks](../../CONTRIBUTING.md#regression-checks)
  kept `for_in_str` and `for_in_str2` as the only in-scope failures.
  The CLI reported 1,793 passes, two failures and 26 skips among 1,821.
  Across all categories the Go harness counted 1,793 passes, 221 failures
  and 27 skips among 2,041. No fixture expectations or scores changed.
- `just check-fmt`, `go vet ./...`, `go mod tidy -diff`, `actionlint` on
  the changed workflow and the CI lint comparison against `87b8b9a8` passed.
  Unrestricted lint with golangci-lint 2.14.0 still reports existing issues.
  Comparing the reports by file and rule found 1,083 after this phase and
  1,085 before, with no new findings.
- `go test -count=1 -timeout=25m ./...` and `just test-unit` passed all
  60 packages with tests. The race run used five concurrent packages and
  a 30-minute package timeout. Repeating it after the switch fix reran
  both changed packages. A separate inventory comparison matched the
  passing test names to the Pascal unit and fixture directories.

## Phase 20. Host capabilities

### 20.1 Host service inventory

At `4303ec85`, a `TestPlatformAloneControlsCompilation` probe put
`Print('disk');` in a disk-only include. With an empty platform filesystem
and a clock set to Unix second 42, `{$I 'only.inc'} Print({$I %TIMESTAMP%});`
still compiled and printed `disk1798809993` in all three modes. Neither
platform service recorded a call. A queue push and length printed `1`
and a unit-private write and read printed `9` on both interpreters.
The VM reported a bytecode compilation error on each unsupported builtin.

The permanent [timeline tests](../../pkg/dwscript/platform_test.go)
record the [default contract](../guide/host-capabilities.md#without-a-capability-policy).
A missing include fails before execution. Removing all three dependencies
after compiling still yielded `init427live` in each mode with two platform
reads, one write, one clock call and a 3 ms sleep. Both AST modes appended
`gopartgo` with two callback invocations. The VM rejected the call and
template before either could run. The unrestricted compiler and runtime
clocks remain distinct.

### 20.2 Policy construction

`TestCapabilitiesSnapshot` reproduced caller edits changing an engine's
lists. `TestCapabilityConfiguration` caught all 14 invalid configurations
with a pass-through option. `New` now copies grants and validates the
final options, including the search path in either order.
`TestCapabilityOutput` delivered exactly `7` to the writer for `Print(7)`
with default and explicit empty policies in all three modes. Supplying
the platform before or after the policy made no service calls.
The following items enforce the policy at each point of use.

### 20.3 Source dependencies

`TestSourceGrants` first showed all three modes compiling a disk include
with an empty policy. `TestSourceGrantLinks` followed a link outside the
root. Both server and page dependencies accepted ungranted template paths.
`TestRestrictedUnitReload` reused an old unit after replacing its path with
a link to a file having the same timestamp. The restricted compiler now
uses [rooted lookup](../guide/host-capabilities.md#source-access-during-compilation)
for metadata and content. Its per-compilation registry skips the ordinary
file timestamp cache. A real read inside the grant reached the operation
once and both ungranted controls reached it zero times.

The controls cover changed working directories, environment paths,
mixed case, ambiguous fallback, nested includes, implicit units, cycles,
inactive directives, replacement of a root and source exclusion when a
driver shares a unit's filename. Unit paths that point to files or escape
through symlinks now fail construction. A template unit with its own
include first failed without a page include directory. It now resolves
the dependency within that unit's directory. The js/wasm build rejects
host source roots because [Go documents a limitation](https://go.dev/blog/osroot)
on symlink confinement there.

`just filter-check` initially lost Chromium on launch in the sandbox,
including `TestFilterBrowser` on the pre-phase tree. The offline run
outside the sandbox passed 10/10 HTML, 57/57 ordinary and 57/57 release
JavaScript drivers, and 5/5 negative cases. Both interpreter reports
kept the same failing filenames.

### 20.4 Runtime file grants

`TestCapabilityFileAccess` first read `original` and replaced it with
`new` even with an empty policy. Both operations reached the platform.
The [file builtins](../../internal/builtins/file.go) now consult the
executing engine before requesting a filesystem. Across all four grant
pairs, both AST modes and the VM, each granted operation reached the file
once and denied operations made zero filesystem calls. Denials reported
line 2, column 9 for reads and column 3 for writes, preserving `before`
and the previous file contents. The same test ran on native and Wasm
defaults and injected filesystems. `TestSourceAndRuntimeFilesAreIndependent`
checks both directions of the [source and runtime split](../guide/host-capabilities.md#files-during-execution).

### 20.5 Clocks, delays and mutable state

With an empty policy, `TestCapabilityTime` initially recorded one clock
read and a 3 ms sleep. Granted time macros instead read the system clock,
ignoring the platform. Active macros now use the [compiling engine's
clock](../guide/host-capabilities.md#clock-and-sleep) under a policy.
`TestMacroClockRewind` first returned 4, 5 and 6 on replay of the main
source and two splices. It now replays 1, 2 and 3 without more calls.
Runtime denials include indirect reads for two-digit years, UTC conversion,
date defaults and random seeding. Positive delays have a separate grant.

`TestCapabilityStoreLifetime` initially printed `100100` after seeding the
process global with 99. Both units in `TestCapabilityPrivateUnits` read and
overwrote the process entries. Each restricted run now has [its own storage](../guide/host-capabilities.md#globals-private-variables-and-queues)
unless a host supplies a global store. The global control prints `11` on
every isolated run. The two private partitions start empty, even when
sharing globals. A private default runs exactly once per unit on a miss.
Denied state operations made zero provider calls, including queue reads
with writable arguments.

Timed entries previously allowed an ungranted clock read through the
shared store. The store now checks expiration while holding its lock.
The fake clock keeps a one-second entry live at 999 ms and expires it
at 1,000 ms. Snapshot round trips retain lifetimes. Clockless callers can
still round-trip untimed snapshots. Concurrent checked, unchecked and VM
runs produce 150 increments with explicit sharing and none visible to
the next isolated run. The race tests passed for all six affected runtime
and dependency packages. The Wasm clock and global tests passed under Node.

### 20.6 Registered Go calls

`TestCapabilityHostIdentity` reproduced a denied call printing `before42`
and invoking the Go function once. Two names for the same function or
bound method are now independent. A script alias uses the resolved
[registration name](../guide/host-capabilities.md#registered-calls).
Both AST modes check the actual registration at the wrapper boundary,
including on re-entry through a script callback. Denied direct calls
make zero Go calls. A granted unchecked outer call can already have
entered Go when a callback reaches a denied inner call.

Checked bindings are validated before initialization. With a policy
this includes selected `external` declarations, bare reads and script
references. A unit that supplied its external binding in the implementation
section initially invoked `BeforeRun` once before a denial. The public
header now carries that target. `TestCapabilityHostUnitExport` confirms
zero calls on denial and exactly two with both grants. Unused and shadowed
declarations are excluded. The tests cover missing and changed bindings,
overloads, registration after compilation and calls in finalization.

A declared dynamic array was initially rejected for a compatible Go slice.
It now counts as one argument and a changed variadic binding is rejected.
When two calls were denied, `TestCapabilityHostErrorOrder` sometimes
reported line 2. Validation now selects the earliest failing source offset
with a deterministic tie break. Host, overload and callback race tests
passed across the API, shell, evaluator and semantic packages. The host
tests also passed under Node and in five shuffled native runs.

### 20.7 Reusable programs and DWC

`TestCapabilityCompiledUnits` compiled a script and a template with
`uses Lib`. Both ran on an engine with no source roots, but the saved unit
registry and its execution copy could still discover `Extra.pas`. This
happened with both default and restricted compilers. Sealing the graph
after a successful compilation drops the source roots, file and include
readers, macro clock, search paths and parse cache before lazy lowering
can retain them. Execution can only resolve compiled dependencies.
`TestSealDropsCompilerServices` checks the compiler hooks and the empty
graph too.

`TestCapabilityProgramServices` switches grants in both directions for
reads, writes, shared state, clock and sleep, including the first VM
run of a checked AST. `TestCapabilityDWCServices` found identical bytes
for each pair of policies and verified denial, success and denial again
on the same reloaded artifact. Host counters stayed at zero on denial.
The [reuse guide](../guide/host-capabilities.md#reusing-a-program) explains
which values travel with the code. A unit still prints its compile-time
timestamp after the source disappears. Its finalizer uses the runner's
file grant and preserves earlier output on denial. A granted Go binding
works on the AST and in a template. VM `Eval` and lazy lowering both
reject it before entering Go. Targeted Node and race runs passed.

### 20.8 Host contract and exit checks

The [host guide](../guide/host-capabilities.md), package GoDoc and
[filesystem guidance](../../README.md#filesystem-access) now distinguish
compilation and execution, native and Wasm defaults, script output, Go
callbacks and code running in a separate host. The JavaScript adapter
continues to expose its existing filesystem controls.

The initial example check reported no tests. All three named examples
now pass with `go test -count=1 -v -run '^ExampleWithCapabilities_' ./pkg/dwscript`.
The [restricted evaluator and callback](../../pkg/dwscript/examples_test.go)
also passed under Node. The [unit example](../../pkg/dwscript/example_units_test.go)
uses a temporary native source directory and a separate runner without grants.

- `go test -count=1 -race ./pkg/dwscript ./internal/builtins ./internal/bytecode ./internal/units ./internal/filter`
  passed. The unconfigured-engine and VM checks passed in the full Go run
  with 61 tested packages. Both fixture runners retained the same failing
  names. The CLI matched 1,793 drivers with 26 unscored and the two
  [intentional string differences](../decisions/known-divergences.md#fixtures-that-cannot-pass-as-written).
- `just wasm-test-unit` passed, including explicit checks for reads, writes,
  output, default storage and host source roots. `just wasm-smoke` passed all
  five JavaScript and npm groups.
- `just filter-check` passed 10 HTML, 57 ordinary browser, 57 release
  browser and five diagnostic drivers using the offline Chromium runner.
- `go run ./cmd/backend-report --target bytecode --corpus --check` passed
  all 16 folders on both paths. Each matched 973 of 976 scored drivers
  out of 978, as in the [VM baseline](../decisions/bytecode-vm.md#corpus-checks).

### Phase 20 review fixes

The review of 20.1–20.8 found six functional issues. Each reproduced at
the Go API before the corresponding change.

- [`TestSourceGrantSearch`](https://github.com/CWBudde/go-dws/commit/e8723e930aa4966329207f8f63b85894acf12f20) selected the disk driver as a unit for absolute
  paths containing `/./`, repeated separators or `/sub/../`. The internal
  path is now cleaned for comparison. `%MAINFILE%` keeps the supplied name.
- [`TestCapabilityDeferredHostUnit`](https://github.com/CWBudde/go-dws/commit/665c413f386563db1667b311268107080de9a642) ran an initializer before rejecting a
  missing or denied external and accepted a changed result type. A unit in
  an implementation cycle can select a peer's public signature before the
  peer binds the external name. The compiler now resolves selected unit
  references after all implementations are bound. The rejected cases
  enter Go zero times. Both import orders and an unused alias are covered.
- [`TestCapabilityTemplateClockBranches`](https://github.com/CWBudde/go-dws/commit/79c791bd602ae7396f0e34e1f22b2995af9610c7) found different branches during
  expansion and parsing. Expansion used zero time and could read an inactive
  include. The walk now freezes the actual value at each active macro,
  including in nested sources. `TestCapabilityTemplateClockDenial` checks
  server, nested and page diagnostics before any dependent file lookup.
- [`TestCapabilitySnapshotExpiry`](https://github.com/CWBudde/go-dws/commit/e44d9396944bae0874e0c88cff0950b3ad1d29bb) restored a one-second global permanently
  when saving sampled time at 999 and 1,000 ms. Saving now checks liveness
  and remaining lifetime at the same instant, for both policies.
- [`TestCapabilityHostLazyPreflight`](https://github.com/CWBudde/go-dws/commit/9a24867cd90444ebe65bf9d7044260fbcf815b6f) wrote earlier output before an eager
  Go parameter rejected a lazy argument. Explicit checked bindings now
  reject that signature before execution. Default resolution is unchanged.
- [`TestCapabilityHostRecordMaps`](https://github.com/CWBudde/go-dws/commit/9a24867cd90444ebe65bf9d7044260fbcf815b6f) rejected compatible record inputs on
  declared external routines. Field checks now accept typed, dynamic
  and nested map parameters by value. Incompatible fields and a changed
  direct registration remain errors.

`TestCapabilityTemplateUnitSearch` confirms that `IncludeDir` alone
still permits granted unit roots. The GoDoc now states how to narrow
the search with `WithUnitSearchPaths`. An expanded Node run also caught
two configuration tests that assumed native source roots on js/wasm.
The portable name and option checks run on both platforms. Native tests
retain the directory checks and Node verifies that host roots are rejected.

### Phase 20 verification

After the review fixes, all [eight items](https://github.com/CWBudde/go-dws/blob/9a67665ffb74d7b0fff22e7c117759e03acd5fa3/PLAN.md#phase-20-host-capabilities)
passed the exit checks again. The tests pair granted and denied calls,
check service counts and repeat execution on different engines.

- `go test -count=1 -timeout=25m ./...` and `just test-unit` passed all 61
  packages with tests. The five-package race command in 20.8 and five
  shuffled runs of the focused tests passed. Statement coverage reached
  91.5% in the lexer, 92.4% in `pkg/dwscript` and 92.4% in `internal/sourcefs`
  across its own tests and the API, lexer, unit and filter packages.
- `just wasm-test-unit` passed both Wasm packages and 33 named API tests
  and examples under Node. `just wasm-smoke` passed all five groups.
  `just filter-check` again matched 10 HTML, 57 ordinary browser, 57
  release browser and five diagnostic drivers.
- `just fixture-check` and the [regression checks](../../CONTRIBUTING.md#regression-checks)
  kept the same failures as `4303ec85`. The in-scope CLI report was
  byte-for-byte identical, with 1,793 passes, 26 skips and only
  `for_in_str` and `for_in_str2` failing. The full Go harness retained
  1,793 passes, 221 failures and 27 skips across all categories.
  The VM and reloaded DWC each matched 973 of 976 scored drivers, with
  two unscored. No fixture expectations or baselines changed.
- `just check-fmt`, `go vet ./...`, `go build ./...` and `go mod tidy -diff`
  passed. The CI lint comparison against `4303ec85` reported zero new
  issues. Unrestricted lint still reports existing findings.

## Phase 21. Host units and callbacks

### 21.1 Optional fixture inventory

`TestHostInventory` first failed to build because there was no independent
runner. The [manifest](../../internal/testutil/hosttest/inventory_test.go)
now accounts for 73 drivers, four imports of one support unit and 30
excluded siblings. `TestInventoryRejectsIncompleteSuites` caught a silent
driver accepting an unexpected differently cased expectation. The inventory
now checks that directory entry explicitly. `TestHostOutcomes` distinguishes
setup, compilation, execution and whitespace failures from a successful
silent run. `TestHostReportRequiresEveryDriver` rejects omitted, duplicated
or substituted results, including future suites. All 62 tested Go packages
passed. The two interpreter reports matched the Phase 20 baseline by name.

### 21.2 Typed host units

`TestRegisterHostUnit` failed to build before the new API. The
[registration path](../../pkg/dwscript/host_unit.go) now checks complete
in-memory unit sources through the frontend and validates both public and
private bindings before installation. `TestHostUnitExternalDefaults` first
lost the external name in the saved defaults, then saw a missing argument
at runtime. The resolved implementation keeps both the binding and the
public defaults. The passing case applies a writable Go parameter to the
result and prints 12.

Tests cover dotted names, case collisions, private symbols, templates,
implicit imports in file units, dependency ordering (`AB42ba`), grant
snapshots, a conflicting global function and rejection before output when
an executing engine lacks the source or grant. A second implementation of
the same declarations printed `before47`.

### 21.3 Host object lifetime

`TestHostObjectIdentity` and `TestHostObjectConstructionFromGo` first
failed to build without `Object` and `CallContext`. The interpreter now
lends one handle per instance and releases attached state with the
instance's managed fields. The executing context revokes remaining
handles on exit. Constructors, methods, properties and inheritance use
normal script classes. A Go factory can run a parameterless constructor
during a call. `TestHostObjectSignatures` exposed a case-sensitive
comparison between `tCOUnter` and `TCounter`. Class equality now follows
DWScript identifier rules.

Tests cover nil, aliases, a derived class, field privacy, construction
failures on both sides, stale handles, mismatched return classes, final
release, double attachment, explicit destruction and cleanup panic. The
same program ran twice with different handles and one cleanup per run.
A leading context also works with writable and variadic Go parameters.

### 21.4 External

`TestExternal` first failed to build without the dedicated host setup.
The unchanged [simple.pas](../../testdata/fixtures/External/simple.pas)
now completes twice with no output. Each run passes its arguments in
order, gets the same boxed string back in both object calls, returns
6 from `TestReturnInt(1,5)` and releases one box. Separate controls
check both `EHost` messages, the upstream dynamic array mapping and
the absence of these names on a default engine. With an explicit
capability policy, missing or mismatched late declarations fail
before the first print or host call.

### 21.5 Delegate calls

`TestHostCallbackLifetime` initially printed `9live` after the Go
function returned or panicked. Call frames now invalidate all their
callback slots and drop references to the interpreter. Nested
`TestHostCallbackException` originally replaced a script exception
with two layers of `EHost`. A unit binding can propagate its own
callback's exception by returning its error. Separate registrations
retain the established `EHost` behaviour.

`CallMe` initially found the name but lacked a checked signature.
The analyzer records it on the declaration name, which survives the
runtime copy for forward defaults. The lookup excludes other scopes,
incompatible overloads and unchecked scripts. The original support
unit failed with `Dot "." expected` at 33:4. Allowing a final semicolon
for every unit lost `end_implementation2` and `end_implementation3`.
DWScript [warns after lifecycle code](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L2540-L2562)
and [reports an error after implementation](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L2679-L2688).
The parser now accepts a trailing semicolon only in the former case,
issues the warning unless disabled, and rejects more input after it.

All seven direct [delegate drivers](../../testdata/fixtures/DelegateLib/)
matched twice, including nested receivers, method and function pointer
calls, and named re-entry. Other tests check exception identity, stale
errors, nil senders and the support unit's initialization and finalization.

The two affected negative fixtures again pass. All 529 scored failure
scripts matched. The Go and CLI reports retained the same failures by
name. Lexer coverage was 1,581 of 1,728 statements and parser coverage
was 5,162 of 6,454, up from 1,580 of 1,727 and 5,155 of 6,446.

### 21.6 Retained handlers

`TestDelegateRetained` initially failed on the missing `TFoo` class.
The dedicated [delegate unit](../../internal/testutil/hosttest/delegate_test.go)
now retains `OnTest` in an ordinary managed field and crosses into Go
on each dispatch. All six remaining drivers matched twice, including
four using the original Factory unit. Each created and released one
sender per run. Separate tests replace and clear method receivers,
disable a failing handler, free a sender during its handler, and
reject dispatch on a freed sender.

`TestDelegateOwners` synchronizes two independent runs inside the
event binding, then swaps and repeats the programs on the executing
engines. Each engine saw its own state and three releases. No call
reached the compiling engine or an engine missing the grant.
`TestHostObjectLiveOwner` checks that even nested runs on one engine
cannot return another execution's live handle.

### 21.7 In-memory WebLib request

`TestWebRequest` and the public package tests first failed to build
without the request installer. The [System.Net subset](../../pkg/dwscript/weblib/)
exposes the [upstream static class](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/SimpleServer/dwsWebLibModule.dfm)
and its read-only header index. The unchanged [driver](../../testdata/fixtures/WebLib/webrequest.pas)
ran twice with the method and header from [UdwsWebLibModuleTest](../../testdata/fixtures/UdwsWebLibModuleTest.pas).
Both runs printed `GET` and `World` on separate lines.

The tests cover an absent header, missing request, protected getter,
duplicate names, a caller mutating the original map and concurrent GET
and POST requests using separate engines. Ten race-enabled repetitions
passed. Neither the request unit nor the comparison needs a network service.

### 21.8 Host checks in CI

`just host-check` first reported a missing recipe. The [fixture workflow](../../.github/workflows/test-fixtures.yaml)
now runs it using the same public embedding API as the package tests.
`TestHostSuites` requires one result per name. It matched 1/1 External,
13/13 DelegateLib and 1/1 offline WebLib drivers with the original
scripts, each compiled once and executed twice. All 58 future drivers
are reported separately. Factory is imported by four drivers and
has no result of its own.

`TestHostGateControls` removes the real `eventL1` result and disables
WebLib in separate comparisons. Both are rejected. All 15 drivers
failed compilation without their registrations. The runner grants
only the required units and named functions. Source roots and host
files are disabled, and the request has no network service.

### Phase 21 review fixes

The independent review of [21.1–21.8](https://github.com/CWBudde/go-dws/blob/8d60ee1a4c14ea406bef5d5dc2a70de0be3e6cdd/PLAN.md#phase-21-host-units-and-callbacks)
found three cases outside the original drivers. All three failed through
the public embedding API before the fixes.

- [`TestHostUnitBuiltinImports`](../../pkg/dwscript/host_unit_native_test.go)
  reproduced a host unit picking up a file after registration. An
  `Internal.pas` in the script's source directory hid `Internal.Abs`.
  Host imports now keep the compiler's built-in namespaces. The host
  still prints `42`. Explicit script imports in either order run the
  requested file initializer once and print `file42`.
- [`TestHostObjectResultType`](../../pkg/dwscript/host_object_test.go)
  initially required an explicit variable type to access a Go factory's
  result. Checking now resolves the named result in the current program.
  Direct reads, inferred variables, inherited members and assignment to a
  base class work. The same registration can serve a second program with
  a different class declaration without exposing the first one's members.
- [`TestHostObjectStaticClass`](../../pkg/dwscript/host_object_test.go)
  constructed both a static class and its descendant through Go. Factories
  now reject both before allocation, including in unchecked scripts using
  `RegisterFunction`. A concrete control still constructs normally. A
  caught `EHost` preserves the factory diagnostic and call position.

### Phase 21 verification

The [eight completed tasks](https://github.com/CWBudde/go-dws/blob/8d60ee1a4c14ea406bef5d5dc2a70de0be3e6cdd/PLAN.md#phase-21-host-units-and-callbacks)
were checked against `46f8f3b6` on Linux amd64. After the review fixes,
the checks gave the following results.

- `just host-check` matched 1/1 External, 13/13 DelegateLib and 1/1
  WebLib. The 15 drivers each ran twice. The other 58 were reported
  as planned. Four drivers imported Factory, which was never counted as
  a driver. The default CLI's compile-only mode rejected all 15 sources
  and accepted a control. A separate Go module combined a typed box
  with the in-memory request. It printed `GET`, `World` and `42` on
  separate lines and released the box once on each of two runs.
- `go test -count=1 -timeout=25m ./...` and `just test-unit` passed all
  63 packages with tests. The [required race check](../../CONTRIBUTING.md#regression-checks)
  and `just host-check` passed on Go 1.24.13 and 1.26.8. The focused
  tests passed five shuffled runs under the race detector. Across the
  API, WebLib, host, interpreter, runtime and unit packages, statement
  coverage reached 93.3% in `pkg/dwscript` and 100% in `pkg/dwscript/weblib`.
- `just fixture-check` passed. Both ordinary interpreter reports kept
  the same failures by name. The in-scope CLI report was byte-for-byte
  identical with 1,793 passes, 26 skips and the two [intentional string
  differences](../decisions/known-divergences.md#fixtures-that-cannot-pass-as-written).
  The full Go harness retained 1,793 passes, 221 failures and 27 skips.
  Fixture sources, expectations, status and baselines stayed unchanged.
- Under Node 22.22.1, the host and WebLib tests passed on js/wasm,
  `just wasm-test-unit` passed both Wasm packages and 33 API tests and
  examples, and `just wasm-smoke` passed all five groups. The filter
  checks matched 10 HTML, 57 ordinary JS, 57 release JS and five
  diagnostic drivers. The outline checks matched 23 verbose pairs,
  46 compact assertions and 870 parses. Both in-memory and reloaded
  bytecode matched 973 of 976 scored drivers, with two unscored.
- `just check-fmt`, `go vet ./...`, `go build ./...`, `go mod tidy -diff`
  and `actionlint .github/workflows/test-fixtures.yaml` passed.
  The lint comparison with `46f8f3b6` reported zero new findings.

## Phase 22. Collections and file helpers

### 22.1 Strings and builders

[The six original drivers](../../internal/testutil/hosttest/classes_test.go)
initially failed to compile in `TestClassesStrings` on `298fba40`. The
`VarToStr` control printed `3.14`. After registration, `TStrings2` exposed
an integer replacing the receiver of `+=` and `TStringBuilder` rejected a
string for the Variant operand. [The class operator test](../../pkg/dwscript/compound_class_test.go)
reproduced both in isolation. It also exposed a setter call and a restored
binding after a method cleared its own receiver.

The [pinned compiler](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompilerUtils.pas)
builds a method call for these operators. The evaluator now preserves
the method's effects and discards its result without a write to the
receiver. The checker and evaluator consider a compatible Variant method
after typed matches in each class. A further control initially dispatched
to a parent String method ahead of a child's Variant method. The runtime
now [searches each class in turn](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas)
without duplicating parent entries. Both checked and unchecked tests pass.

The opt-in [Classes unit](../guide/host-units.md#classes) uses managed
entries and per-instance builders. The [reference declarations](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/ClassesLib/dwsClassesLibModule.dfm),
[string list implementation](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/ClassesLib/dwsClasses.pas)
and [stream implementation](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsUtils.pas)
supply the field quoting, lookup and stream-size rules. Each original
`TStringBuilder`, `TStrings`, `TStrings2`, `TStrings_in`, `TStrings_names`
and `inference` driver compiled once and matched twice. Additional tests
check CRLF directly, empty fields, doubled quotes, chaining, duplicate
policies, sorted insertion, missing keys, failed edits and cross-engine
grants.

### 22.2 Object collections

At `920336a9`, `TestClassesObjects` passed `subclass1`. The other three
drivers failed to compile on the missing `TList`, `AddObject` and
`Objects`. The [Classes unit](../guide/host-units.md#objects-and-ownership)
now keeps object references in managed array slots and pairs strings
with their objects in a single record. The original `TList`,
`TStrings_objects`, `subclass1` and `contained` programs matched twice.

Two [smaller tests](../../pkg/dwscript/nil_collection_test.go) reproduced
the remaining failures after adding the methods. `TChild(obj).Show`
could not find the method when `obj` was a nil `TObject`. A statically
typed `TChild` worked. Both bare and explicit calls now use the cast's
type on nil. A nonvirtual method can inspect `Self` and update a `var`
parameter. A virtual call still reports `Object not instantiated`.
Object operators accepted an instance but rejected `nil`. They now match
a nil argument to a class parameter before falling back to Variant.

[Destructor traces](../../internal/testutil/hosttest/classes_test.go)
checked every release on both runs. Removing one of several references
keeps an object live. A destructor reading its replacement saw one entry
and the new ID. An exception released the last local owner before the
handler printed `caught`. An item retained until program exit printed
its destructor marker after the last script statement.

### 22.3 In-memory compression

At `583860ae`, `TestClassesCompression` passed the builder control and
failed to compile both ZIP drivers. The [pinned unit](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/ClassesLib/dwsZipLibModule.pas)
uses raw DEFLATE. For ten writes of `hello` at level 1, Go 1.24.13
`compress/flate` produced 34 bytes. zlib 1.3.1 with window bits `-15`
produced the exact ten bytes `CB48CDC9C9CF20850000` from the fixture.

[System.Zip](../guide/host-units.md#in-memory-compression) uses a final
fixed-code or stored block for inputs through 1 KiB and Go's streaming
encoder above that. The original `deflate_compressor` now matches the
initial zeroes, complete bytes, CRC `8DB41C1A` and sizes 50 and 10 on
both runs. Flipping one bit in a local copy of the expectation still
fails comparison. The `zip_in_memory` archive matches 220 bytes and the
two ordered entries. An independent [Go reader](../../pkg/dwscript/ziplib/zip_test.go)
verified headers, both raw payloads and decoded data.

The [bounds tests](../../pkg/dwscript/ziplib/archive_test.go) cover
truncated and malformed data, incorrect CRCs including zero, overstated
and understated lengths, aggregate size, metadata and entry limits.
The public API tests cover high bytes and NUL, repeated close, repeated
flush, a 100,005-byte input, unavailable file operations and cross-engine
grants. Linux amd64 and 386 passed.

### 22.4 In-memory INI files

At `d5a4dbf2`, the array control in `TestIniFileDrivers` printed `a,b`.
Both original drivers and all four editing cases failed on the unknown
`TIniFile`. The [pinned declarations](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/ClassesLib/dwsIniFileModule.dfm)
and [implementation](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/ClassesLib/dwsIniFileModule.pas)
use a separate memory document per instance, a default empty fallback
and string lists for input and output.

With [System.IniFiles](../guide/host-units.md#in-memory-ini-files),
`memory` and `erase_delete` matched twice. The latter kept all three
section names after deleting the only key in `test`, then reported
`test,test3` after erasing `test2`. [Editing cases](../../internal/testutil/hosttest/inifile_test.go)
checked exact CRLF output before line-ending normalization, updates,
deletion, reinsertion, missing and empty values, and isolated arrays and
instances. [Public API checks](../../pkg/dwscript/inifiles/inifiles_test.go)
also passed across engines, including denial before the first print
and rejection of file-backed operations. Checks ran on Linux amd64 and 386.

### 22.5 Pure path operations

At `f5995f46`, `TestPathDrivers` passed the unchanged path literal.
The two original scripts failed on unknown `ChangeFileExt` and
`ExtractFileExt`. The updated host gate reported 0/12 ClassesLib, 0/2
IniFileLib and 0/2 FunctionsFile before the three installations were
enabled.

[System.FilePaths](../guide/host-units.md#pure-path-operations) exposes
the four stateless string functions from the [upstream internal module](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsFileFunctions.pas).
The [original scripts](../../internal/testutil/hosttest/paths_test.go)
matched twice, preserving drive prefixes, UNC shares and trailing
separators. The platform recorded zero filesystem calls with both read
and write permissions enabled and with both denied. A separate
`LoadTextFromFile` control made one call with access and none without.
All ten [existing platform tests](../../pkg/dwscript/platform_test.go)
passed, including the read and write checks for both text built-ins.

The [host gate](../../internal/testutil/hosttest/report_test.go) now
requires all 31 installed results. It lists the 13 other FunctionsFile
sources separately by name. Removing any one of the 73 results, even
a planned one, failed the control. A [combined script](../../internal/testutil/hosttest/collections_test.go)
kept an INI document alive through its list, used a derived entry name
and read the contents back from ZIP. Denying any one of its four host
units on a separate executing engine prevented even the first print.

### Phase 22 review fixes

The independent review of [22.1–22.5](https://github.com/CWBudde/go-dws/blob/489a72600c46a4ffb8fcc4d7812b7a0e50dcead4/PLAN.md#phase-22-collections-and-file-helpers)
and follow-up lifetime checks exposed three cases outside the original
scripts. The [evaluator fix](https://github.com/CWBudde/go-dws/commit/3226e3765625b0ce1a88df0959fe40a7a4f9061a)
and [ZIP fix](https://github.com/CWBudde/go-dws/commit/c69213e02cb23bd48e1f928c0b16461cf165d628)
include reproductions for each case.

- In [checked compound assignments](../../pkg/dwscript/compound_class_test.go),
  a base-typed variable holding a derived instance called the child's
  Variant operator. A base-typed field correctly called the base Integer
  operator. The checker now records the target type when it binds the
  operator. The evaluator preserves virtual overrides of the selected
  method. Unchecked code still uses the runtime class.
- A right-hand side clearing its receiver's last owner invoked the
  destructor before the operator. [The builder test](../../internal/testutil/hosttest/classes_test.go)
  failed with `host object already released` while a direct call succeeded.
  Every target form now holds the receiver through argument evaluation
  and releases it at the end of the statement, including on exceptions.
  The trace changed from `drop arg push end` to `arg push drop end`.
- [The ZIP reader](../../pkg/dwscript/ziplib/zip_test.go) initially
  returned `abc` for a five-byte DEFLATE payload advertised as six bytes.
  A reader-local decoder now checks for an exact end at the last block.
  Changing the directory alone or both headers raises `EHost`. Valid
  entries with and without data descriptors still pass.

### Phase 22 verification

Checks used Go 1.24.13, Linux amd64 and Node 22.22.1. All four
[guide examples](../guide/host-units.md#classes) ran twice with only the
corresponding unit granted.

- `just host-check` matched all 31 installed drivers, including 12/12
  ClassesLib, 2/2 IniFileLib and 2/2 selected FunctionsFile results.
  Each original source compiled once and ran twice. The gate listed
  42 planned drivers and named the 13 excluded file-service drivers
  separately. A fresh engine without the units rejected the installed
  sources even with grants.
- `go test -count=1 -p=5 -timeout=25m ./...` and `just test-unit`
  with `-count=1 -p=4 -timeout=40m` each passed in 67 packages.
  `go test -count=1 -race ./pkg/dwscript ./internal/testutil/hosttest`
  passed for each new library. A separate race run shared one configured
  engine across four distinct programs and matched all 32 executions.
- A public API check round-tripped 16 MiB twice. An extra byte hit the
  raw compressor and expanded-size limits. A stored entry that would
  exceed the archive limit failed, and the same writer then accepted a
  smaller entry.
- Both interpreter reports matched `298fba40`, including all individual
  failing filenames. The Go and full CLI reports kept 1,793 passes,
  221 failures and 27 skips. The in-scope CLI kept 1,793 passes, 26 skips
  and only `SimpleScripts/for_in_str` and `SimpleScripts/for_in_str2`
  failing. `just fixture-check` passed. No baseline or status files changed.
- The focused platform, class, host and package tests passed with cgo
  disabled on Linux amd64 and 386. The host tests also ran under js/wasm.
  The four new packages and host tests cross-compiled for Windows amd64
  and macOS arm64. Those binaries were not executed.
- `just check-fmt`, goimports, `go vet ./...`, `go build ./...` and
  `go mod tidy -diff` passed. golangci-lint found no new issues across
  the phase. `just codedom-check`, `just wasm-test-unit` and
  `just wasm-smoke` passed. The six CI IR reports and both bytecode
  reports matched the base. Both VM paths kept 973/976 scored matches.
  `just filter-check` passed 10 HTML, 57 ordinary JS, 57 release JS
  and five diagnostic cases after running Chromium outside the sandbox.

## Phase 23. Script attributes and reflection

### 23.1. Attribute attachment

At [6b2785f6](https://github.com/CWBudde/go-dws/commit/6b2785f6c77c9b90034f3be088575f0cb5f8cbfd),
`TestCompile_MemberAttributes` accepted the type control but reported five
dangling attributes for five valid constructors on members. A unit containing
`TBox<T>` failed to parse for the same reason. After attaching the expressions,
`TestCompile_UnitAttributeBindings` still found no checked constructor on the
source node. The analyzer had checked a temporary copy. It now retains the
resolved class and overload on each source expression, including separate
Integer and String specializations. `TestCompile_QualifiedAttribute` also
caught the missing closing-bracket case for `[Tags.Mark]` without parentheses.

The [pinned compiler](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L14693-L14765)
bags constructors for type declarations. Member attachment is the Phase 23
extension. Constants and visibility boundaries keep the dangling diagnostic.
Both original `AttributesFail` lists still match, including positions.

`TestMemberAttributeFormatting` first reported parse errors in both profiles.
Detailed printing then lost the brackets and the static modifier. Both
profiles now pass token checks, a second formatting pass and AST traversal.
`TestAttributeGroupFormatting` also covers short classes and shared fields.
See the [guide](../guide/dwscript-features.md#attributes).

### 23.2. Typed class attributes

At [784945b8](https://github.com/CWBudde/go-dws/commit/784945b871d631138e51a57b8baec11f543f8d5e),
`TestRTTIAttributes` passed the scalar `TypeOf(42)` control but could
not compile `class_attribs`. The type identity and raw attribute array
were missing. With the new declarations alone the checker still rejected
`=` on the record. Only the installed identity type now has equality.
`Name()` and implicit `Name` agree. A method result cannot be assigned
like a field, and `Length(RTTIRawAttributes)` reads the function result.

The [pinned unit](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsRTTIFunctions.pas#L212-L302)
constructs attributes on first access. The [script unit](../../internal/units/rtti.pas)
owns those objects for one run and gives callers a shallow array copy.
The evaluator uses checked class identity and runs each constructor
in its declaring scope. The original driver now prints `MyAttribute`,
`TCustomAttribute` and `MyAttribute` on separate lines on both runs.

[Embedding tests](../../pkg/dwscript/rtti/) cover denied and permitted
cross-engine runs, concurrent programs, imported specializations, an
attached host object and recursive reads. Two private types named
`TItem` compare unequal and run the correct private `MarkAttribute`
constructors in unit initialization order. The [host tests](../../internal/testutil/hosttest/rtti_test.go)
check overloads, repeated reads and destructor order on success and
two failed construction attempts. See [script reflection](../guide/host-units.md#script-reflection).

### 23.3. Published fields and properties

At [4590b396](https://github.com/CWBudde/go-dws/commit/4590b396c33addbf4bf2538af9ed2de1fa7e3f76),
`TestRTTIProperties` passed an ordinary field write. Both upstream drivers
stopped at the unknown `RTTIPropertyAttribute`. With declarations alone,
each printed just the two class headers, `1` and `hello`. The interpreter
now collects the checked members of explicit published sections. The
declaring class and property metadata stay in a per-run table. Constructing
an object of the same descriptor class gives it no access to that table.

The [pinned property implementation](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsRTTIFunctions.pas#L373-L453)
uses a two-bit capability mask and the supplied receiver. The original
`field_enum` now ends with `2` and `hellohello`. In `property_enum` the
computed getter observes `20` after the direct write. Its setter leaves
the base value at `4` and the derived string ends at `hellohello`.

A separate inheritance control printed `1base4override` directly but
`3hidden4override` through the first implementation. Both now start at
the checked accessor owner and follow the same virtual chain. Other
[tests](../../internal/testutil/hosttest/rtti_test.go) cover read-only
and write-only directions, invalid receivers and values, private backing
fields, constant indices and exceptions. See the [guide](../guide/host-units.md#published-fields-and-properties).

Member parsing now shares the attachment path for all routine kinds.
[Parser tests](../../internal/parser/attributes_test.go) check the original
section positions, grouped declarations, interrupted lists and malformed
brackets. Parser statement coverage rose from 80.0% at the phase base to
80.7%. Both attribute functions reached 100%.

### 23.4. Method metadata and invocation

At [cee40bde](https://github.com/CWBudde/go-dws/commit/cee40bde61c1a45008b0d60bab1ba0c0c4a83195),
`TestRTTIMethods` passed the direct call but both original drivers
reported an unknown `RTTIMethodAttribute`. After adding the declarations
`method_enum` exposed an instance passed to a `TClass` parameter. It
then failed to find `infoClass` through a cast. `TestClassConstantThroughCast`
reproduced the missing static constant lookup without RTTI in both
compatibility modes.

The evaluator now binds descriptors to the exact runtime callable
while the prototype is available. The [pinned virtual table](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsSymbols.pas#L5667-L5708)
includes hidden methods. The [method flags and invocation](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsRTTIFunctions.pas#L458-L548)
are covered by the original scripts. `method_enum` now matches slots
1 through 4, including the reintroduced `Overlap`. `method_call` prints
123 and 246 on the base receiver, 492 and 984 on the subclass, then
`There`, `Sub` and `Base`.

Additional [controls](../../internal/testutil/hosttest/rtti_test.go)
cover same-arity overloads, partial classes, differently cased bodies,
defaults, conversions, abstract class methods, invalid arguments and
exception propagation. `TestPrivateMemberOwners` first accepted a second
unit's private `TItem` as an argument. Both arguments and receivers now
use their checked script identities. See [published methods](../guide/host-units.md#published-methods).

### 23.5. Event assignment

At [63fac094](https://github.com/CWBudde/go-dws/commit/63fac09404d81c582a2b43394b8175ff795eb03c)
the [original event driver](../../testdata/fixtures/FunctionsRTTI/property_event.pas)
already printed `1` then `4` through the reflected setter. The direct
assignment, `nil`, wrong signature, computed setter and bound method
lifetime controls also passed. `TestHostSuites` still reported 0/6
for FunctionsRTTI, with 31 installed drivers and 42 planned.

Two [unit tests](../../pkg/dwscript/rtti/unit_native_test.go) exposed
separate failures. `TestPrivateEventSignature` printed `firstsecond`.
The setter accepted a second unit's unrelated `TItem` in the handler
signature. It now checks the original signature and class identities
before changing the property, so the result is `firstrejectedfirst`.
`TestUnitEventBinding` printed `Second1Second2`. Taking `@Handle` now
uses the same lexical lookup as ordinary calls and prints `First1Second2`.

[Event tests](../../internal/testutil/hosttest/rtti_test.go) verify that
the binder releases a replaced target and keeps its replacement alive
until cleared. A rejected handler never enters the setter.
`TestRTTIEventOwnershipAcrossRuns` checks denial on an engine without
the grant and independent cleanup on two granted engines. All six
drivers now run under `just host-check`. The guide's
[event example](../guide/host-units.md#event-assignment) prints `1` and `4`.

### Phase 23 review fixes

Review of the [checked list](https://github.com/CWBudde/go-dws/blob/c9f88b4dfb8860985524daae4aebe2fb19c355cc/PLAN.md#phase-23-script-attributes-and-reflection)
found additional cases beyond the six drivers. The
[public engine tests](../../pkg/dwscript/rtti/rtti_test.go) exercise
each in both compatibility modes, compiling once and running twice.

- `TestRTTILaterDeclarations` printed `00` after an empty read, a class
  declaration and another read. It now prints `02`. The private unit
  extends its cache after new declarations. Only the new constructors
  run. Failed extensions clean up and can retry. Earlier descriptors
  still work after an extension, even when a partial declaration changes
  virtual slot order. [TestRTTIUnitInitialization](../../pkg/dwscript/rtti/unit_native_test.go)
  also changed from `1TFirst` to `1TFirstTSecond`.
- `TestRTTIForwardAttributes` produced `BC3TOtherTT`. A forward and
  its completion now share one checked identity and retain both tags
  in declaration order. The expected output is `ABC4TTOtherTT`.
- `TestRTTIClassAliases` stopped after `TC` and `TestRTTIMetaclassArguments`
  after `T`. A transparent alias now resolves to its underlying class.
  Both `TClass` and a restricted `class of TBase` use the actual inheritance
  chain when binding fields or method arguments.
- `TestRTTIVariantArguments` printed `43` from a direct call, then
  rejected the boxed numeric string in the reflected call. Both paths
  now print `43`. A numeric value also converts to string on assignment.
  Invalid text still fails before the target body runs.
- `TestRTTIBoundEvent` called the first handler directly but failed
  to reinstall it through the property. A method pointer now accepts a
  compatible bound method or `nil`. The test checks rejected free routines,
  mismatched signatures and release of the receiver.
- [TestAttributeGroupFormatting](../../pkg/printer/attributes_test.go)
  caught the detailed formatter emitting 23 tokens for a 15-token
  declaration. The parser identifies synthesized auto-property storage.
  The printer omits it and the implied accessors while preserving explicit
  fields. Both styles round-trip annotated instance and class properties.

### Phase 23 verification

Verified on Linux amd64 with Go 1.24.13 and Node 22.22.1, including
the [review fixes](https://github.com/CWBudde/go-dws/commit/21abe808923672b3ab77dd8bb0df99bd22ee6f69).

- `just host-check` matched all 37 installed drivers and listed 36
  planned. The six [FunctionsRTTI drivers](../../testdata/fixtures/FunctionsRTTI/)
  each compiled once and ran twice with network and host files disabled.
  The omission check removed each of 73 results in turn. Every installed
  driver failed compilation without its library. `TestRTTIExcludesHostObjects`
  confirmed a live host object contributed zero rows with the unit installed
  and that reflection was unavailable without it.
- A separate embedding check compiled all six sources in both compatibility
  modes on an engine without a runtime grant. Reuse on the compiler or
  an engine lacking the library failed in all 24 cases. A granted engine
  matched each plain `.txt` expectation twice per mode, 24/24 executions.
- `go test -count=1 ./internal/frontend ./pkg/ast ./pkg/printer ./pkg/dwscript`,
  both exact `AttributesFail` cases, the package race checks, `go test ./...`
  and `just test-unit` passed. Both full runs covered 68 test packages.
  All four [guide examples](../guide/host-units.md#script-reflection) ran
  successfully. The generated visitor matched the checked-in file.
- The CLI formatter cases and both profiles passed. The corpus retained
  819/820 stable and equivalent programs, including nine runtime errors.
  `SimpleScripts/include_expr.pas` still triggers the documented refusal.
- `just fixture-check` passed. Both ordinary runners kept the same counts
  and failing names as [6b2785f6](https://github.com/CWBudde/go-dws/commit/6b2785f6c77c9b90034f3be088575f0cb5f8cbfd).
  In scope, 1,793 passed, two failed and 26 were skipped. The failures
  remain `for_in_str` and `for_in_str2`. The full report kept 1,793 passes,
  221 failures and 27 skips. Optional host results stay separate.
  No baseline, expected output or status file changed.
- `just check-fmt`, goimports, `go vet ./...`, `go build ./...`,
  `go mod tidy -diff` and the new-issue lint check passed. The six
  CI IR reports and both bytecode reports matched the phase base exactly.
  Each VM path matched 973/976 scored drivers.
- The RTTI and host tests ran with cgo disabled on Linux amd64 and 386,
  and under Node on js/wasm. Windows amd64 and macOS arm64 test binaries
  cross-compiled without execution. `just codedom-check`, `just wasm-test-unit`
  and `just wasm-smoke` passed. `just filter-check` passed 10 HTML, 57 ordinary
  JS, 57 release JS and five diagnostic cases. Chromium and the Linux 386
  test binaries required execution outside the sandbox.

## Phase 24. Numeric libraries

### 24.1 Complex numbers

Before installation, `TestNumericDrivers/FunctionsMathComplex` failed
all six sources on unknown names. `TestNumericScalarControl` still printed
7, 0.25 and 1. The first script unit exposed three missing behaviors.
Imported operators were invisible to the checker, the stateless constructor
could not initialize a constant and integer components in a typed Float
record failed at `.ToString(2)`. Overloading `Abs` also changed scalar result
selection to Variant (`VVVF` in `TestComplex/typed_Abs`, now `IFVF`).

[`System.MathComplex`](../guide/host-units.md#complex-numbers) supplies real
record declarations and helper bodies. The compiler recognizes the exact
installed constructor and checks every constant argument without running
unit code. Checked unit operators carry their declaring routine or helper.
`TestUnitOperatorScope` catches private operators leaking into the caller
and a local operator colliding with an import. Aggregate Float slots now
widen integers at storage. `basic`, `abs`, `neg`, `mult`, `div` and `exp`
match their complete output on Linux amd64 and 386 with cgo disabled.

### 24.2 Vectors

`TestNumericDrivers/FunctionsMath3D` failed both sources on unknown
`TVector`, `Vector` and `VectorNormalize` before installation. The six
complex sources and scalar control stayed green. The first
[`System.Math3D` unit](../guide/host-units.md#vectors) brought out a
`Function expected` error on both operators bound to `VectorScale`.
The checker now selects the overload by operand order before checking
its exact signature. `TestOperatorRoutineOverload` also rejects a return
mismatch or a declaration that needs a widening conversion.
`TestVector/default_W` exposed constant checking ignoring the constructor
default. Nested constants, copies and normalization now pass too.

`basic` ends in 105. The comparison for
[`death_star`](../../testdata/fixtures/FunctionsMath3D/death_star.txt)
includes all 42 rows of 81 characters, every trailing space and each
newline. Both drivers run twice with only the vector unit installed.

### 24.3 Arbitrary-precision values

`TestNumericDrivers/BigInteger` first failed `basic_add`, `basic_mul_mod`,
`negate` and `float_cast` on unknown `BigInteger` or `ToBigInteger`.
The eight complex and vector drivers and the scalar control still passed.
The opt-in [`System.BigIntegers` unit](../guide/host-units.md#arbitrary-precision-integers)
exports its own checked scalar type. Each value owns its `math/big.Int`
storage. The evaluator operates on independent copies. An imported name
such as `System.BigIntegers.BigInteger` resolves before the implicit
`System.` prefix is stripped, as checked by `TestBigInteger/qualified`.

The [pinned integer unit](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/BigIntegersLib/dwsBigIntegerFunctions.GMP.pas)
uses truncated division and nonnegative modulo. Tests cover signed operands,
the exact 2^90 Float input, low bits dropped on conversion back to Float,
zero defaults, copy isolation and conversion failures. Invalid text,
non-finite inputs and signed 64-bit overflow raise script exceptions.

[`UBigIntegerTests`](../../testdata/fixtures/UBigIntegerTests.pas) prepends
compiler messages to each result. `Engine.CompileWithDiagnostics` reports
these once and keeps them out of `Result.Output`. All four drivers match
twice, including the ambiguous `--` warning at line 5, column 11 in
[`negate`](../../testdata/fixtures/BigInteger/negate.txt).

### 24.4 Bit and blob conversions

`TestNumericDrivers/BigInteger` first reported missing bit helpers,
`BlobFieldToBigInteger` and `ToBlobParameter` on all seven drivers.
The four arithmetic drivers remained green. The [bit and blob helpers](../guide/host-units.md#bits-and-blobs)
now match `bitlength`, `bitset`, `bittest`, `popcnt`, `blob`, `blob_format`
and `blob_format2` twice, without a database. Tests cover signed values,
indices across word boundaries, reads at 10,000,000,000 and High(Integer),
and both directions of the exact 00 and FF prefix encoding. The conversion
uses the existing DWScript byte-to-character mapping, including C2 A9
as two distinct bytes.

`TestFunctionHelperStorage` first printed 1, 0, 5, 3 instead of 1, 7, 6, 4.
A local function helper copied its `var` receiver and an imported helper
could not be found at all. The compiler now exports public function
helpers and checks writable receivers. Evaluation captures the storage
once. `TestBigIntegerBits/saved_helper` originally left 7 unchanged.
It now prints 5 after a saved `ClearBit` call. Regression cases cover
copies, forwarded variables, array indices with side effects, a callback
outliving its declaring function and rejection of temporary receivers.

### 24.5 Remaining numeric helpers

`TestNumericDrivers/BigInteger` initially failed on the five remaining
drivers. The first 11 still passed. `TestBigIntegerMath` and
`TestBigIntegerRandomSource` reproduced the missing operations through
the public API. The [numeric helpers](../guide/host-units.md#modular-arithmetic-and-random-values)
now use `math/big` and `crypto/rand.Int`. A signed regression caught
`(-3)^(-1)` modulo −11 returning 4 on Go 1.24.13. Reducing the base before
calling `Exp` gives 7 and leaves both operands unchanged.

The optional platform reader is created once per permitted run and shared
only by its call frames. Tests cover two engines running a program from a
third, denial before any draw, concurrent reuse, rejected samples, a missing
reader and exhaustion. `modinv`, `modpow`, `isprime`, `rabin_miller` and
`random` match their original text. The last two also match with each of
four independent ChaCha8 seeds (first byte 0, 1, 42 or 255, all others zero).
Each run starts with a new stream. No statistical threshold changed.

`TestHostSuites` first reported 37 installed and 36 planned drivers against
the new gate. It now requires 61 matches and lists 12 future drivers. The
controls omit every result in turn and remove each installed library.
`TestNumericDrivers` also compiles all 24 numeric programs on an ungranted
engine and runs each twice on a separate granted one.

`TestNumericCompatibility` checks 40 FunctionsMath, eight OperatorOverloadPass
and six OperatorOverloadFail scripts under all eight registration combinations.
The embedding API emitted five extra hints in four scripts with no numeric
units installed. The same compiler options on [the phase base](https://github.com/CWBudde/go-dws/commit/bdb50d247e52daa46ac9b3d9fdbe3c343c537c02)
confirmed the case hints in `lcm`, `nans` and `trigonometry` and the unused
result in `operator_overloading2`. The control checks the exact messages
alongside the original fixture outputs.

### Phase 24 review fixes

An independent review identified six cases outside the original driver
outputs. Each has a regression test that failed before the fix.

- [TestBigIntegerTextDigits](../../pkg/dwscript/biginteger/biginteger_test.go)
  caught Go and MPIR assigning opposite values to uppercase and lowercase
  letters above base 36. For example, `-Za` in base 62 means −2206.
  Parsing and formatting now follow MPIR's [input](https://github.com/wbhart/mpir/blob/mpir-3.0.0/mpz/set_str.c)
  and [output](https://github.com/wbhart/mpir/blob/mpir-3.0.0/mpz/get_str.c)
  digit tables. Grouped digits such as `1 234` also parse.
- `TestBigIntegerOperatorDeclarations` compiled a user-defined addition
  but failed to resolve the operand type at runtime. Checked operand and
  result types now reach the evaluator for binary and conversion operators.
- `TestBigIntegerVariantStorage` first printed −9223372036854775808 after
  assigning a boxed `High(Integer)` to a BigInteger and adding one.
  Converting at the destination gives 9223372036854775808. The same test
  checks arguments, results, record and class fields, array literals and
  indexed writes. Bad input leaves the previous value intact.
- [TestNumericRoutineReferences and TestInferredNumericCallbacks](../../internal/testutil/hosttest/numeric_controls_test.go)
  caught installed overloads taking over scalar callbacks. The checker
  keeps scalar signatures for `Abs`, `Odd` and `IsPrime` while preferring
  an exact script overload for a typed callback. [TestComplexAbsArgumentCount](../../pkg/dwscript/mathcomplex/mathcomplex_test.go)
  also checks the original diagnostics for zero and two arguments.
- [TestNumericMathDiagnostics](../../internal/testutil/hosttest/numeric_test.go)
  showed that a new warning could go unnoticed if the script output matched.
  The complex and vector drivers now check the [math runner's message framing](../../testdata/fixtures/UdwsFunctionsTests.pas).
  The public compiler's 16 additional field case hints in `death_star`
  are checked individually, including their line and column.
- [TestBigIntegerBits](../../pkg/dwscript/biginteger/bits_test.go) left 7
  in a replaced record after invoking a saved `ClearBit(0)`. It now reads
  6. The reference follows the record's storage, including nested fields
  and indexed records. Index expressions run once. A removed slot raises
  a catchable script exception. The first implementation held the owner
  of an ordinary nested record argument too long. The CLI comparison
  `TestBytecodeVarArguments/nested_record` printed `assigned`, `42`, `done`
  in the evaluator. Following owner slots only for helper receivers restores
  `0`, `assigned`, `done` on all paths.

### Phase 24 verification

Verified on Linux amd64 with Go 1.24.13 and Node 22.22.1, including
the [review fixes](https://github.com/CWBudde/go-dws/commit/2fc9725830b95f384fb54a226b63c7d255afcde1).

- `just host-check` matched all 61 installed drivers and listed 12 planned.
  The three [numeric units](../guide/host-units.md#numeric-libraries)
  accounted for 6/6 complex, 2/2 vector and 16/16 BigInteger matches.
  Each driver compiled once and ran twice with host files and network
  disabled. The gate rejected every missing result in the 73-driver
  inventory and checked compilation without each required library.
- The 54 ordinary math and operator controls matched in all eight
  combinations. A separate public API check tried both compatibility
  settings, each library alone and all six installation orders together.
  Across 336 programs, 672 authorized executions matched the original
  outputs. Another 672 executions on ungranted or unregistered engines
  failed before producing output. All five guide examples passed twice
  in both modes with separate and combined installations.
- A separate conversion check used repeated division with the MPIR
  alphabet to generate expected digits. All 2,013 pairs of 33 signed
  values and 61 bases converted in both directions twice in each mode.
  Inputs included zero, both signs of 2^63 and values above 2^213.
- `just fixture-check` and both ordinary runners kept the counts and
  failing filenames from [bdb50d24](https://github.com/CWBudde/go-dws/commit/bdb50d247e52daa46ac9b3d9fdbe3c343c537c02).
  In scope, 1,793 passed, two failed and 26 were skipped. The failures
  remain `SimpleScripts/for_in_str` and `SimpleScripts/for_in_str2`.
  The full report kept 1,793 passes, 221 failures and 27 skips. Optional
  units have their own results. No baseline, expected output or status
  file changed.
- The numeric and host packages passed on Linux amd64 and 386 with
  cgo disabled, on Go 1.27.4 on amd64 and under Node on js/wasm. Windows
  amd64 and macOS arm64 test binaries cross-compiled without execution.
  `just wasm-test-unit` and `just wasm-smoke` passed. `just filter-check`
  passed 10 HTML, 57 ordinary JS, 57 release JS and five diagnostic cases.
  Chromium and the 386 binaries required execution outside the sandbox.
- `just check-fmt`, goimports, `go vet ./...`, `go build ./...`,
  `go mod tidy -diff`, a visitor comparison and the new-issue lint check
  passed. `just codedom-check` matched 23 verbose and 46 compact outlines
  and parsed 870 sources. The formatter kept 819/820 stable and
  equivalent programs, including nine runtime errors.
- The six CI IR reports and both bytecode reports were identical to the
  phase base. Each VM path matched 973/976 scored drivers.
- `go test -count=1 ./...` and `just test-unit` passed all 71 test
  packages. With the full profile comparisons running concurrently,
  the initial race run hit the five-second subprocess limit in
  `TestMonomorphize_OversizedNameIsNotRendered`. It passed five isolated
  race runs on this revision and three on the phase base. A fresh full
  run with package parallelism limited to three passed, including that
  test in 3.44 seconds. The five-second limit is unchanged.
- `just js-profile-check` passed. All nine upstream profiles and seven
  production comparisons retained 975 drivers and zero skips. The two
  compilation profiles emitted 958 programs and matched 17 diagnostics
  each. Each upstream execution profile matched 923 outputs and 17
  diagnostics with 35 differences. Each production run matched 935
  outputs and 13 diagnostics with 27 differences. The conditional
  `JS_BIGINTEGER` suite remains outside this inventory.

## Phase 25. JSON queries

The [upstream harness](../../testdata/fixtures/ULinqJsonTests.pas) installs
a separate language extension. At [c9292df3](https://github.com/CWBudde/go-dws/commit/c9292df3609de3c9025f0eff4255ef0b9507a963)
all six drivers failed in both ordinary reports. JSONConnectorPass matched
82/82 and JSONConnectorFail matched 9/9. Measurements below use the original
scripts and expectations, Go 1.24.13 on Linux amd64 and the public checked
AST interpreter with host files and calls disabled unless noted.

### 25.1 Query source

`TestJSONQueryDrivers/base` originally stopped at 5:14 with
`Unknown name "from"`. Ordinary identifiers and calls to a function named
`From` worked. The [pinned parser](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/LinqLib/dwsLinq.pas#L468-L502)
checks the source and the [JSON extension](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/LinqLib/dwsLinqJson.pas#L196-L224)
clones it. [WithJSONQueries](../guide/json-type-mapping.md#in-memory-json-queries)
enables contextual parsing in scripts and units. It requires type checking.
The Go extension also accepts a JSON-returning source call so evaluation
count can be checked directly.

`base` now prints `[{"Value":0},{"Value":1},{"Value":2}]` on both runs.
`TestJSONQueryFrom` changes the nested copy to 99 and reads 1 from the
original. `TestJSONQuerySourceErrors` rejects missing sources, a bare type,
a non-JSON variable, missing fields, misplaced clauses and joins at the
offending tokens. A parameter named `JSONVariant` still binds as a value.
`TestJSONQueryVisitAndSpans` checks the Unicode source range and visitor
order. `TestJSONQuerySyntax` parses, visits and reformats all six drivers
in four styles and checks rejection with the extension off. Initially,
checked detailed, compact and multiline formatting refused all six because
the printer substituted `:=` for `=` in the source declaration. The AST
now retains that choice. The token comparison remains strict.

### 25.2 Filter and order

At [c4362080](https://github.com/CWBudde/go-dws/commit/c4362080376fc47e7bc2258768b88531bace6b9a)
`TestJSONQueryDrivers/where` and `/order` both reported
`Unsupported JSON query clause` at 5:14. The `base` control passed.
The [reference filter and sorter](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/LinqLib/dwsLinqJson.pas#L244-L382)
read fields from the current row. The analyzer records field bindings
on predicate operands. The evaluator snapshots the source, short-circuits
comparisons and applies a stable multi-key sort before materialization.
The two original scripts now produce `[{"Value":1}]` and
`[{"Value":2},{"Value":1}]` on both runs.

`TestJSONQueryFilterAndOrder` counts one source call, keeps both tied rows
in their original order and preserves the enclosing variable. A missing
field matches `Unassigned`, an explicit null matches `Null` and neither
matches zero. This distinction is local to queries. The ordinary Variant
comparison rules are unchanged. `TestJSONQueryPredicateScope` catches a
failure on the second predicate call and rejects a field used outside the
query. `TestJSONQueryFilterSnapshot` changes the source while filtering
and still reads the original second row. `TestJSONQueryNonfatalDirective` exposed an early
return when a source hint was present. A nonfatal compiler message now
leaves field resolution intact.

`TestJSONQueryOrderKeys` covers an empty input, mixed keys, boolean
comparisons and adjacent integers above 2⁵³. Pairwise numeric-string
coercion would break transitivity in a sort, so query ordering compares
kinds before comparing scalar values. An independent stable sort agreed
with both runs of 250 deterministic arrays using one or two keys,
including Unicode strings, missing fields and signed 64-bit boundaries.

### 25.3 Group and project

At [44798237](https://github.com/CWBudde/go-dws/commit/4479823751bb1bb0e448bcbb22cc060c4c60a38a)
`TestJSONQueryDrivers/group` and `/select` stopped at 5:14 with
`Unsupported JSON query clause`. The first three drivers matched.
Both new cases now match the [group](../../testdata/fixtures/LinqJSON/group.txt)
and [projection](../../testdata/fixtures/LinqJSON/select.txt) expectations
on both runs. The ordered rows first establish groups 2, 1, 0 with IDs
[5, 2], [4, 1], [3, 0]. Projecting `ID` keeps that structure and those
values.

The [reference grouper](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/LinqLib/dwsLinqJson.pas#L386-L492)
uses [immediate string values](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsJSON.pas#L2606-L2623)
for keys and `GROUP_FAIL` for a failed lookup. The
[reference projection](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/LinqLib/dwsLinqJson.pas#L494-L611)
matches field names case-insensitively. Two combinations have no upstream
driver. The pinned array selector loops over an initially empty list
and the nested grouper treats a successful intermediate lookup as a
failure. The Go extension consistently projects plain arrays and forms
nested groups for comma-separated keys. These are local choices.

`TestJSONQueryGroupAndProject` checks duplicates, empty results, missing
and mixed keys, an empty string key and field order. `TestJSONQueryGroupCollision`
rejects a conflicting `GROUP_FAIL` object and array in either input order.
`TestJSONQueryProjectionOwnership` mutates one nested projected row and
checks the other row and the source. `TestObjectRetainOrderedOwnership`
checks that discarding fields in one pass detaches only the omitted values.

### 25.4 Typed query callbacks

At [cec14723](https://github.com/CWBudde/go-dws/commit/cec1472390086034dcfd10a9f2ab216ea6e1e1e1)
five original drivers matched. `TestJSONQueryDrivers/into` stopped at
11:15 with `Unsupported JSON query clause`. Passing the filtered and
ordered rows to `processor` directly printed 2 then 1. The
[pinned compiler](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/LinqLib/dwsLinq.pas#L545-L605)
checks one parameter of the query type. Its
[JSON evaluator](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/LinqLib/dwsLinqJson.pas#L616-L652)
materializes the result before the call. The checked Go interpreter
uses its ordinary address resolver and callback dispatcher. The
[original program](../../testdata/fixtures/LinqJSON/into.pas) now prints
`2` and `1` on separate lines on both runs.

- `TestJSONQueryInto` verifies one call on both empty and populated input.
  A string added to the inferred array fails at 10:9 with an Integer
  parameter requirement. A grouped projection can also return a string.
- `TestJSONQueryIntoInvalidSignatures` rejects a procedure, a non-JSON
  type, an extra or missing parameter, `var` and `lazy` at the address
  token. Value and `const` parameters receive the completed result.
- `TestJSONQueryIntoBinding` covers a free overload, bound method and
  stored function pointer. Originally flipping method declarations
  either selected the Integer overload or rejected the JSON overload.
  `TestJSONQueryIntoMethodOverloads` now gets 2 from the JSON overload
  and −1 from the ordinary integer call in both declaration orders.
- `TestJSONQueryIntoExceptions` catches the callback failure once and
  verifies a source failure skips the callback. `TestJSONQueryIntoNil`
  locates an unassigned pointer at 5:23. `TestJSONQueryIntoEnginePolicy`
  verifies a second engine uses its own binding, and a denied call
  reaches neither the compiler's nor the denied engine's Go function.

`TestHostSuites` initially reported 61 installed and 12 planned drivers.
It now requires 67 matches including LinqJSON 6/6, with six remaining
in Phase 26. `TestJSONQueryExtraDiagnostic` caught an ignored compiler
message. The comparison now pins all three extra embedding hints in
`into` (`result`, `add`, `printLn`) and rejects any change.
`TestJSONQueryConnectorCompatibility` checks the ordinary connector
sources and expectations independently in both modes. It pins two
existing case hints in `as_const_param` and grants shared state only for
`global_var`. `TestJSONQueryDatabaseExcluded` rejects all seven `Linq`
scripts with either setting.

### Phase 25 review fixes

The independent review of [25.1–25.4](https://github.com/CWBudde/go-dws/compare/c9292df3609de3c9025f0eff4255ef0b9507a963...93c43099318dd5054bcfb260c6dba13867e73bf9)
found two cases where the query extension changed how a script reads a name.

- `TestJSONQueryLoopNames` printed 1, 3, 5 for `to from step 2` with
  queries off. With queries on, the compiler first reported an unknown
  `step` at 1:35. The parser now recognizes a complete stride before
  `do` in both counted loops and collection loops. Both settings produce
  the same output. `TestJSONQueryLoopBound` checks the other direction.
  A first lookahead fix rejected a grouped condition and `step[0]` at
  4:22. The loop can now read either query as its bound.
- `TestJSONQueryImplicitCallErrors` found that a bare procedure used
  as a threshold could run once per row. A function requiring an argument
  could also compile without one. The checker now reads query operands
  in a value context. It rejects both mistakes before execution, including
  inside nested parentheses. The same check fixes a valid source that
  originally failed with `JSONVariant expected` at 9:13.
  `TestJSONQueryImplicitValues` reads one row with `V` equal to 2 and
  counts one source call for explicit calls, implicit calls and a stored
  function pointer. These checks leave ordinary Variant comparisons intact.

### Phase 25 verification

Verified [the reviewed implementation](https://github.com/CWBudde/go-dws/commit/5f34fc07499f3ac431103f642ce36479cf5980bb)
on Linux amd64 with Go 1.24.13 and Node 22.22.1.

- `just host-check` matched all 67 installed drivers and listed six
  planned. The six [LinqJSON programs](../../testdata/fixtures/LinqJSON/)
  compiled once each and matched twice with no host services enabled.
  Removing any one result from the 73-driver inventory failed the gate.
  Both settings preserved all 82 JSONConnectorPass outputs and all
  nine JSONConnectorFail diagnostics.
- The ordinary Go harness and CLI retained the counts and failing
  filenames from [c9292df3](https://github.com/CWBudde/go-dws/commit/c9292df3609de3c9025f0eff4255ef0b9507a963).
  In scope, 1,793 passed, two failed and 26 were skipped.
  `SimpleScripts/for_in_str` and `SimpleScripts/for_in_str2` remain the
  intentional failures. The full report kept 1,793 passes, 221 failures
  and 27 skips. Optional query results are separate. No fixture source,
  expected result, baseline or status file changed.
- A separate comparison through the embedding API compiled all 2,041
  sources in compatibility mode. With the option off, outcomes and
  diagnostics were identical to the phase base. Enabling it changed
  only the six successful LinqJSON compilations and the diagnostics
  of the seven database-backed Linq scripts. All seven still failed.
- The parser, visitor and printer passed in both settings. A fresh visitor
  for 90 node types matched the checked-in source. The six drivers ran
  in four formatter styles on the compiling engine, on an engine with the
  option off, then on the original engine again. All 72 outputs matched.
  Each [query guide example](../guide/json-type-mapping.md#in-memory-json-queries)
  matched twice. The ordinary formatter corpus kept 819/820 stable and
  equivalent scripts, including nine runtime errors. It still refuses
  the expression include in `SimpleScripts/include_expr.pas`.
- Independent checks matched 250 mixed orderings, 160 predicates and
  160 grouping and projection cases twice each. Two larger cases also
  matched twice. One grouped 12,000 rows into 43 buckets. The other
  selected a single field from a 7,002-field object.
  The strict and default modes each processed 3,042 truncated and
  generated query inputs without a panic. Registered and source units
  respected the option, and an unprivileged runner could not use the
  compiler's host function.
- `go test -count=1 -p=5 ./...` passed all 71 packages with tests.
  The full race suite (`just test-unit` with `-p=3`) passed all 71 too.
  The separate embedding and host race checks passed. The focused
  tests passed with cgo disabled on Linux amd64 and 386, on Go 1.27.4
  on amd64 and on js/wasm under Node. The six test packages also
  cross-compiled for Windows amd64 and macOS arm64 without execution.
- Formatting, goimports, `go mod tidy -diff`, `go build ./...`,
  `go vet ./...`, new-issue lint and the JavaScript profile inventory
  passed. Parser coverage went from 80.7% to 80.8%, AST from 59.3%
  to 59.8% and printer from 91.7% to 92.6%. `just codedom-check`
  matched 23 verbose and 46 compact outlines and parsed 870 sources.
- `just wasm-test-unit` and `just wasm-smoke` passed. `just filter-check`
  passed 10 HTML, 57 ordinary JS, 57 release JS and five diagnostic cases.
  Chromium
  and the Linux 386 binaries required execution outside the sandbox.
  The six CI IR reports and both bytecode reports were identical to
  the phase base. Each VM path matched 973/976 scored drivers.

## Phase 26. Time series and tables

At [cba3e0fe](https://github.com/CWBudde/go-dws/commit/cba3e0fe70d86761f250ffca1c04efc9af098948),
`just host-check` matched 67 installed drivers and listed six pending.
All six local driver sources have the same Git blob IDs as the
[pinned DWScript tests](https://github.com/EricGrange/DWScript/tree/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Test).
The local [time series harness](../../testdata/fixtures/UdwsTimeSeriesTests.pas)
differs from the pin only in two Delphi unit name prefixes.

### 26.1. Time series binding

`TestTimeSeriesDrivers` passed the JSON array control and failed both
`basic_unnamed` and `next` with `Unknown unit "System.Data.TimeSeries"`
at 1:6. With [the unit](../guide/host-units.md#time-series) registered and
only its host grant, each original script compiled once in compatibility
mode and matched twice. `TestTimeSeriesCleanCompilation` exposed an
ignored compiler warning for `--a`. The runner now checks messages as
well as the entire output for this suite.

The extra expectations come from source inspection at the pin. The
following measurements used the Go embedding API.

- [StoreSample](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/DatabaseLib/dwsTimeSeries.pas#L748-L790) overwrites an
  existing pair. `TestTimeSeriesDuplicateTime` stores 8 then 2.5 at time
  9 in `A` and 3 in `a`. Extracting `A` after inserting time −5 yields
  two pairs, `[-5,9]` and `[1.5,2.5]`, and `a` still returns 3.
  [SequenceByName](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/DatabaseLib/dwsTimeSeries.pas#L872-L903) looks up
  exact names in creation order. The [binding](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/DatabaseLib/dwsTimeSeriesLibModule.pas#L79-L85)
  raises `Unknown sequence "test"` on write, read and extraction when only
  `Test` exists. Catching the error leaves both arrays intact.
- [Extraction](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/DatabaseLib/dwsTimeSeries.pas#L815-L844) appends in an
  inclusive range. With times 0, 5 and 10, ranges 5…5, 6…9, 5…0 and 0…4
  add 1, 0, 0 and 1 pairs. An alias sees the updates. An empty series
  supplies no timestamp and no pairs. [NextTimeStamp](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/DatabaseLib/dwsTimeSeries.pas#L1101-L1136)
  advances from −5 to −4 and then 10. Starting at 1 in the gap or at
  the final time returns false without changing the cursor. An indexed
  argument evaluates its subscript once.

### 26.2. Precision and optimization

The first two drivers and the array control still matched.
`TestTimeSeriesDrivers` initially rejected the missing `Optimize` in
`nans` at 30:4, `ranges` at 33:7 and `rounding` at 20:4.
`TestTimeSeriesPrecision` returned the six inputs unchanged.
[StoreSample](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/DatabaseLib/dwsTimeSeries.pas#L748-L756)
uses [RoundTo](https://docwiki.embarcadero.com/Libraries/Alexandria/en/System.Math.RoundTo)
on write. The new unit checks the supported −20…20 range when adding
a sequence. Invalid precisions previously consumed indices. Each now
raises a catchable error before insertion. With precision 0, 1 and −1,
the pairs (−2.5, 3.5), (1.25, −1.75) and (25, −35) now yield
(−2, 4), (1.2, −1.8) and (20, −40). The nearest binary Floats to
1.245 and 2.675 round to 1.25 and 2.67 at two decimal places.

All five drivers now match twice through the public host API.

- [nans](../../testdata/fixtures/TimeSeriesLib/nans.pas) returns 20 pairs
  with `tseoIgnoreNulls` and 230 with `[]`. Every time, value and JSON
  null matches before and after compaction.
- [ranges](../../testdata/fixtures/TimeSeriesLib/ranges.pas) checks the
  count and all 1,000 pairs at each of six ranges with seed 0. The widest
  input runs from 0 to 10¹⁵ scaled by tenths. No mismatches printed.
- [rounding](../../testdata/fixtures/TimeSeriesLib/rounding.pas) keeps
  `[0,0,0] / [1.2,1.23,1.234]` for 1.2345 at three precisions.

The [reference optimization](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/DatabaseLib/dwsTimeSeriesLibModule.pas#L198-L203)
splits and packs batches. The Go implementation releases each mutable
map in favour of sorted, sparse Float samples. It preserves full Integer
timestamps and handles repeated packing, replacement with NaN, late
inserts and reads across sequences. `TestTimeSeriesFiniteExtremes` found
that rescaling a rounded quotient at −20, −12, −7, −6 and −3 changed
the largest finite Float. Subtracting the IEEE remainder preserved
both signs at every supported precision, before and after compaction.

Two additional checks used the public engine in compatibility mode.

- At seeds 0, 7, 987654321 and 9999999999999, insert 2,048 timestamps
  in descending order with values drawn from −10¹⁵…10¹⁵ divided by ten.
  Times 199…2012 produced the same 1,814 pairs before and after each of
  two optimizations in both runs. Altering the expected count in memory
  for the two assertions in `ranges` separately failed at 24:4 and 39:4.
- A separate heap probe inserted `i + 0.5` at timestamps 0…65535 and
  `i` at even timestamps in a second sequence. A Go callback ran GC and
  read `runtime.MemStats.HeapAlloc` after insertion and after compaction.
  Each of two runs used 1,973,912 fewer live bytes after `Optimize` on
  Linux amd64 with Go 1.24.13. Extracting 2000…4000 with missing values
  filtered out still returned the 1,001 even pairs. The heap observation
  is specific to this workload.

### 26.3. In-memory columns

[UdwsTabularTests](../../testdata/fixtures/UdwsTabularTests.pas)
loads a database provider for the full suite. Only
[newcolumns_compute](../../testdata/fixtures/TabularLib/newcolumns_compute.pas)
starts with a standalone `TabularData`. `TestTabularDriver` passed the
Float array control. The original source failed on `TabularData` at
2:16 and then `tab` at 8:1. With [the implicit unit](../guide/host-units.md#in-memory-tables)
and its grant alone, both runs printed exactly `333333000` and a line
ending. The harness requires an empty diagnostic list.
`TestTabularCleanCompilation` caught an ignored `--a` warning before
that check was enabled.

- The [binding](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/DatabaseLib/dwsTabularLibModule.pas#L282-L300)
  checks names and lengths. [Column lookup](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/DatabaseLib/dwsTabular.pas#L646-L676)
  compares exact names. `TestTabularColumns` loads `v` and `V` from
  successive states of one array. Clearing it preserves sums of 1.5
  and 6.5. After dropping both inputs to the difference column, its
  sum remains 11.75. A second drop of `v` returns false.
- The standalone [postfix operations](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/DatabaseLib/dwsTabular.pas#L1010-L1107)
  are quoted field reads, `sqr` and `-`. The unit resolves the columns
  and checks stack depth before processing rows. A single scratch
  stack serves all rows in a call. `TestTabularPostfix` computes
  (a − (b − a))² as 9 and 4 and sums to 13. The
  [aggregate](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/DatabaseLib/dwsTabularLibModule.pas#L334-L369)
  is the full-table `sum`. The portable interface accepts String tokens.
- `TestTabularColumnErrors` and `TestTabularMalformedExpression` exercise
  missing and dropped columns, unequal lengths, bad quoting, unsupported
  tokens, missing operands and extra values. These fail even when there
  are no rows. The portable unit checks derived names with the same
  rules as input names to avoid ambiguous destinations.
  `TestTabularEmpty` sums an empty derived column to 0 and establishes a
  new length after dropping the last column.

### 26.4. Isolation and limits

`TestHostSuites` initially reported 0/5 for time series, 0/16 for tables
and six pending drivers. `TestHostInventory` still found all 73.
`TestHostReportRequiresEveryDriver` exposed a second gap. A duplicate
name in the expected driver list could mask a missing result. The
[report](../../internal/testutil/hosttest/report_test.go) now rejects
duplicate names on either side, requires 73 matches with no skips and
names the 15 excluded SQLite scripts. It checks each omission and
disabled installation separately.

The [data library checks](../../internal/testutil/hosttest/data_test.go)
use the checked embedding API in compatibility mode.

- Each of the six portable drivers compiles without a runtime grant and
  runs twice on a separate engine granted just the required host unit.
  No SQL driver was registered and neither engine requested the platform
  filesystem. `go list -deps` for the two packages included no database
  or SQLite package. File read and write controls failed before lookup.
  With both units installed, all 15 other table drivers still failed
  compilation on `DataBase`.
- A program using both units ran only with both registrations and both
  grants. Removing just one on the running engine failed before the
  first print. Across four parallel callers, each running twice, two
  time series retained their own precisions and two tables retained
  different lengths. After catching an unbalanced calculation the
  script reused the destination name, then printed 4, 4.5 and 3.5.
- During each of two failing runs the executing engine's callback saw
  live state on a new `TimeSeries` and `TabularData`. The unhandled
  `Unknown column "missing"` left both class names in the partial output.
  All borrowed handles reported release after the run. The compiling
  engine received no calls.
- `TestTabularDeepExpression` rejected a postfix program with two final
  values. Adding one subtraction left a single value after 4,097 tokens
  with a peak depth of 2,049. The computed column and direct sum both
  returned 5. `TestTabularCheckedSurface` rejected dataset, sharing,
  export and private binding calls, a String column and a Float opcode.
  The [guide](../guide/host-units.md#data-isolation-and-limits) describes
  resource costs. The host policy supplies no CPU or memory quota.

### Phase 26 review

An independent review of [26.1 through 26.4](https://github.com/CWBudde/go-dws/compare/cba3e0fe70d86761f250ffca1c04efc9af098948...39b77e8f6fb26549621f39d23a8b9c45feb26c12)
found no blocking issue. It identified a difference in how optimization
affects iteration. The following comparison uses the checked Go API
and the pinned Delphi source. The Delphi outcomes are inferred from
source, without executing a Delphi binary.

1. Store the integer value `i` at each time `i` from 1 through 500 in
   sequence `a` with precision 0. Repeat with 501 samples. In Go,
   `NextTimeStamp` advances from 250 to 251 before and after `Optimize`
   in both cases.
2. Add sequence `b` and store 44 at the final timestamp. Over the whole
   range, `ExtractSamples` with `[]` yields 500 and 501 rows respectively.
   The first value is NaN and the last is 44. Filtering with
   `[tseoIgnoreNulls]` yields just the final timestamp and 44 each time.
3. At 501 samples the [upstream binding](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/DatabaseLib/dwsTimeSeriesLibModule.pas#L198-L203)
   [splits the original batch](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/DatabaseLib/dwsTimeSeries.pas#L1140-L1196)
   at the [500-sample threshold](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/DatabaseLib/dwsTimeSeriesLibModule.pas#L69-L70).
   The [cursor check](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/DatabaseLib/dwsTimeSeries.pas#L1101-L1136)
   can then return False at 250, and [extraction](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/DatabaseLib/dwsTimeSeries.pas#L815-L844)
   can omit the first 250 rows for the newly added sequence, leaving 251.

The Go unit keeps the same logical timeline across optimization. Code
that depends on early termination or missing rows at a Delphi batch
boundary can observe different results. This comparison adds no fixture
to the score.

### Phase 26 verification

Verified [the data packages and host comparison](https://github.com/CWBudde/go-dws/commit/39b77e8f6fb26549621f39d23a8b9c45feb26c12)
on Linux amd64 with Go 1.24.13 and Node 22.22.1. The
[completed checklist](https://github.com/CWBudde/go-dws/blob/0b638a01baaa5fa47d742676832174f130def716/PLAN.md#phase-26-time-series-and-tables)
links the four implementation commits in order.

- `just host-check` matched 73/73 distinct drivers with no skips.
  TimeSeriesLib matched 5/5. TabularLib matched 1/16, with
  `newcolumns_compute` printing `333333000`. Each of the six programs
  compiled once and ran twice. The other 15 table programs need SQLite.
- A separate Linux executable embedded the six sources and their
  expectations and used separate compiling and executing engines.
  All 12 outputs matched. With cgo disabled, `strace` reported no path
  or network calls between starting the checks and printing the result.
  The Go runtime read the system huge-page size before the checks.
- The ordinary Go harness kept every category count and failing filename.
  Both CLI reports matched the phase base byte for byte. In scope,
  1,793 passed, two failed and 26 were skipped. The two intentional
  failures remain `SimpleScripts/for_in_str` and `SimpleScripts/for_in_str2`.
  The full report kept 1,793 passes, 221 failures and 27 skips. No fixture
  source, expected output, baseline or generated status file changed.
- A separate public API comparison compiled all 2,041 interpreter sources
  in compatibility mode. With the new packages unregistered, outcomes
  and diagnostics matched the base. Registering just time series changed
  the five TimeSeriesLib drivers. Registering just tables changed
  `newcolumns_compute`. With both units installed, exactly those six
  programs changed from errors to clean compilations.
- A three-sequence check with PCG seeds 1234 and 5678 compared 640
  updates, 192 extraction counts and array pairs, and 192 cursor steps
  against an independent ordered timeline. Each result matched twice
  with and without optimization after each group of 80 writes.
- A separate check generated 200 postfix expressions using Python's
  `Random(26)`, six named Float columns and 13 rows of small integers.
  Both the direct sum and the sum of a derived column matched the
  independent result twice in default and compatibility modes. Both
  guide examples also matched twice.
- The focused data and host tests passed on Linux amd64 and 386 with
  cgo disabled and on Linux amd64 with Go 1.27.4. The three test packages
  cross-compiled for Windows amd64 and macOS arm64 without execution.
  The focused data tests also passed on js/wasm under Node, along
  with `just wasm-test-unit` and `just wasm-smoke`. The 386 test runs
  and the system call trace ran outside the sandbox.
- `go test -count=1 -p=5 ./...` passed all 73 packages with tests.
  The full race suite (`just test-unit` with `-p=3`) also passed all 73.
  The focused race checks covered the engine, both data packages and
  the host test package. The isolation tests also passed four shuffled
  race runs. Package tests covered 92.7% of time series statements
  and 93.5% of table statements.
- Formatting, goimports, `go mod tidy -diff`, `go build ./...`,
  `go vet ./...` and lint on the phase diff passed. `just codedom-check`
  matched 23 verbose and 46 compact outlines and parsed 870 sources.
