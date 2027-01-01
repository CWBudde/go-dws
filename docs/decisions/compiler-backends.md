# Compiler Backends

**Status:** Adopted. [`internal/ir`](../../internal/ir/) implements the SSA graph,
builder, verifier and text dump. [`internal/lower`](../../internal/lower/)
lowers checked programs into typed SSA. The
[fixture runner](../../cmd/backend-report/) can execute scalar SSA.
[`internal/structure`](../../internal/structure/) recovers structured control flow.
The [JavaScript](../../internal/backend/js/) and [WebAssembly](../../internal/backend/wasm/)
emitters produce Node.js scripts. The [LLVM emitter](../../internal/backend/llvm/)
generates native executables for Linux on amd64.

## Context

go-dws compiles a checked DWScript subset to JavaScript, WebAssembly, native code
through LLVM and [experimental bytecode](bytecode-vm.md). The AST evaluator
remains the production engine.

Every target has to make the same language decisions: overload selection, implicit calls of
parameterless routines, property reads and writes, helper receivers, default parameters,
by-reference parameters, unit-qualified names and compile-time conditionals. The evaluator
resolves several of these at run time. A compiler has to fix all of them before it emits
anything.

## Decision

All backends share **one target-neutral mid-level IR in SSA form** that is lowered from the
analyzed AST. No backend walks the AST itself.

```plain
Source → frontend (lexer, parser, semantic analyzer) → frontend.Result
       → lowering → SSA IR → verifier
                          ├→ structuring (out of SSA, control-flow recovery)
                          │     ├→ JavaScript emitter
                          │     └→ WebAssembly emitter
                          ├→ register bytecode → VM or DWC 2.0
                          └→ LLVM emitter
```

The first bytecode VM duplicated the evaluator's language decisions, values
and builtins. The implementations drifted apart. Shared lowering now lets the
backends use one set of verified semantics and regression tests.

The [archived Stage 11 design](../archive/CodeGenTODO.md) (its "MIR") is design input for the
IR. Its task list and numbering are not used.

## IR scope

- **Explicit**: every call names its resolved target (routine, overload, method slot or
  interface method), every implicit conversion, implicit call and default argument is spelled
  out, and every variable has a resolved type.
- **SSA control-flow graph**: basic blocks per routine, values in static single assignment
  form with phi nodes, and exception regions for `try`/`except`/`finally`. LLVM consumes this
  form directly.
- **Structuring for JS and WebAssembly**: neither has `goto`, so one shared pass leaves SSA
  (phi nodes become variable copies) and recovers `if`, loops, `break`/`continue` and `try`
  from the graph (relooper or stackifier), with a fallback for irreducible flow. Both emitters
  read its output, not the raw CFG.
- **Target-neutral**: no JavaScript, WebAssembly or LLVM concepts. Memory management
  (reference counting, as in [`refcounting-design.md`](refcounting-design.md)) is expressed as
  IR operations. A backend whose host has a garbage collector may drop only bookkeeping without
  an observable effect. When the last reference to an object is released, the runtime calls
  its `Destroy` (`internal/interp/runtime/refcount.go`), so every backend keeps that release
  and its destructor call at the same point, also on JavaScript and WasmGC.
- **Checkable**: a verifier rejects malformed IR (types, dominance, phi operands), and a
  readable text dump is the format for golden tests.

## Building and checking SSA

The [IR package](../../internal/ir/) represents a program as one module
with ordered type, global and routine declarations. It has no dependency
on the evaluator or the experimental VM. Lowering is a separate step.
The following Go function builds a graph that selects the larger
of two signed integers. Import `github.com/cwbudde/go-dws/internal/ir`
from within the repository.

```go
func maximum() (*ir.Module, error) {
	m := new(ir.Module)
	f := m.AddFunction("Maximum", ir.Int)
	a := f.AddParam("a", ir.Int)
	b := f.AddParam("b", ir.Int)
	entry := f.AddBlock("entry")
	left := f.AddBlock("left")
	right := f.AddBlock("right")
	join := f.AddBlock("join")

	start := ir.NewBuilder(entry)
	start.Branch(start.Emit(ir.OpGt, ir.Bool, a, b), left, right)
	takeA := ir.NewBuilder(left)
	takeA.Jump(join)
	takeB := ir.NewBuilder(right)
	takeB.Jump(join)
	end := ir.NewBuilder(join)
	result := end.Phi(ir.Int, ir.Input{From: left, Value: a}, ir.Input{From: right, Value: b})
	if err := end.Err(); err != nil {
		return nil, err
	}
	end.Return(result.Result)

	for _, builder := range []*ir.Builder{start, takeA, takeB, end} {
		if err := builder.Err(); err != nil {
			return nil, err
		}
	}
	if err := ir.Verify(m); err != nil {
		return nil, err
	}
	return m, nil
}
```

- **Types and storage.** `ir.Int` holds a signed 64-bit integer.
  Custom type IDs refer to entries in one module's type table. Lowering
  must reuse the declared IDs and emit conversions explicitly. Writable
  arguments carry a typed address. Loads and stores are distinct operations.
  Use address projections to update a field in a record or an element in
  a static array in place. Load the reference first for a class or dynamic
  array. Storage addresses are temporary. They may flow through phis and
  by-reference parameters, but cannot be stored, boxed or returned.
- **Bindings.** Routine, block and value references use pointer identity.
  Source names may repeat. A call carries the selected declaration and
  explicit arguments. Dynamic dispatch also carries a method slot.
  Verification checks the receiver kind, signature and nonnegative slot.
  The lowering step must supply the actual slot from the resolved method.
  Retain and release appear in instruction order because a release may
  run a destructor.
- **Control flow.** The first block is the entry. A phi selects one value
  per distinct predecessor. Its inputs are read on incoming edges, so a
  loop header can refer to a value defined on a backedge. Build the phi
  first and call `AddInput` once the latch value exists.
- **Exceptions.** Each protected block points to its innermost region.
  The verifier assumes an exception can escape just after the block's
  phis, before its first ordinary instruction. A handler begins with
  `OpException` and runs in the parent region. For a combined
  `try … except … finally`, nest the catch inside the cleanup region.
  Emit cleanup on normal exits explicitly. On the exceptional path,
  rethrow the saved exception after cleanup unless another transfer
  supersedes it.
- **Verification.** Check builder errors, then call `ir.Verify` on the
  whole module after all forward references are filled. Repeat verification
  after rewriting a graph. Use `ir.BuildCFG` for connectivity and dominance
  and `ir.Dump` for reproducible text. The [goldens](../../internal/ir/testdata/)
  show representative graphs. Run `go test -count=1 ./internal/ir` to
  check them.

## Lowering input

The lowering reads only the frontend's result:

- `frontend.Result` (`internal/frontend/result.go`): `Program`, `SemanticInfo`, `UnitRegistry`
  and the diagnostics. Lowering runs only when the result has no fatal diagnostics.
- `*ast.SemanticInfo` (`pkg/ast/metadata.go`): the resolved types, enum element bindings,
  property reads and writes, implicit record writers, resolved indexed properties, callable-read
  kinds (implicit call, method reference, method member), helper receivers, unit routines and
  receivers, default-namespace reads, conditional defines and folded predicates.
- The type model in `internal/types`.

It does **not** read `internal/interp` or its runtime structures. Where `SemanticInfo` does not
record a decision, the semantic analyzer is extended to record it. The lowering does not repeat
the analysis.

`SemanticInfo.GetOverload` returns the checked signature for an overloaded
call. Look it up on the original node or its callee identifier. Both keys
resolve to the same selection when the analyzer checked a temporary call.
The binding can also identify the source declaration, declaring owner,
method, helper index or builtin. A forward and its implementation share
a signature binding. Virtual dispatch can override the implementation
within that signature. The [language guide](../guide/dwscript-features.md)
illustrates the difference between checked and unchecked evaluation.

For a class property, [`SemanticInfo.PropertyRead` and `PropertyWrite`](../../pkg/ast/metadata.go)
identify the declaration selected at the use site, including a helper
when applicable. `PropertyReadBinding` remains an alias for `PropertyBinding`.
For a method accessor, `Method.Arguments` contains the arguments in call
order, including the `index` constant, any assigned expression and trailing
defaults. `Supplied` counts the arguments before those defaults. For a
combined write, [lowering](../../internal/lower/property_methods.go)
uses `Getter` for the read and `Method` for the write. It captures the
shared operands once and applies each method's own defaults.

`SemanticInfo.RecordIndex` binds a named or default record property to
one bracket group. In `box.Items[0][i]` the receiver of the second group
already includes `Items[0]`. `Property` supplies the public signature.
`Reader` and `Writer` supply the parameter names inside each accessor,
including through [forwarding](../guide/records.md#expressions-and-forwarding).
`WriterByRef` tracks the assigned value independently of any `var` indices.

## Lowering checked programs

Pass a successful checked `*frontend.Result` to `lower.Lower`. A successful
return contains a verified module. Call `Functions[0]` (`$program`) once
to initialize global storage and execute the main statements. Direct calls
carry the callee pointer, materialized arguments and conversions. Virtual and interface
calls refer to checked slots. Closures bind typed leading arguments.
Escaping captured locals use shared boxes. A reference parameter that
cannot outlive its stack frame is rejected when it would escape. Arithmetic, conversions and calls
can carry source positions for runtime diagnostics. Integer `/=` uses
`OpIntDiv`. Float `/=` uses `OpCheckedDiv` and raises on zero, while
ordinary `/` uses IEEE division.

An unsupported construct returns a positioned `*lower.UnsupportedError`
and no module. A verifier error is a compiler bug. To see the first gap
in each scored execution fixture, run

```sh
DWS_LIST_NOT_LOWERED=1 go test -count=1 -v -run '^TestExecutionCorpus$' ./internal/lower
```

The test shares the interpreter's fixture options and skips compile-only
suites and unscored inputs. It reports frontend diagnostics separately,
including expected errors in execution suites. It checks every successful
module again and protects [previously verified programs](../../internal/lower/testdata/lowered.txt)
by name. Add newly supported paths there in sorted order. The baseline covers
998 verified programs. They include array and record layouts, maps,
enums, sets, classes, interfaces, properties, helpers, callbacks and
exception handlers. The structuring tests check every listed graph,
including declaration-only methods. Execution scores require a backend
and its runtime.

Unit declarations have separate globals and routine signatures. The entry
procedure calls each unit's declaration routine in dependency order, then
its initialization routine in the same order, then runs the main program.
Shared dependencies appear once. Checked routine bindings distinguish
qualified and imported calls from private names. `SemanticInfo.UnitStorage`
identifies an imported variable's declaring unit even through a namespace
or a later declaration of the same name. Interfaces are published before
compiling routine bodies in implementation cycles. Initialized units
finalize in reverse order, including on exceptional exits.

## Structured control flow

JavaScript and WebAssembly emitters call `structure.Build(m)`. It
verifies the input before building a tree and leaves the original SSA
module available to LLVM. Each function keeps its signature and declares
one local per source definition plus any temporary needed to schedule
copies. Use pointer identity for declarations. The tree borrows the
module's instructions and values, so keep the input immutable.

The pass schedules the incoming phi copies on the chosen edge. A swap
uses a temporary of the destination type. A copy reads its source and
writes its destination immediately. Preserve the order of copies, calls,
retains and releases. An exception raised by an instruction can skip the
remainder of that block.

After removing edges to dominators, the remaining graph determines the
forward order. Natural back edges become labeled `continue` statements.
A labeled `break` exits a loop or skips to a forward join. Adjacent arms
can fall through. A large continuation follows the conditional to keep
flat sequences of guards shallow. If a cycle survives edge removal, the
function gets a dispatcher with case zero as its entry. Each `Next`
immediately transfers to the selected case.

A `Try` protects its body and binds its exception variable on unwind.
Its handler runs outside that protection. A region can cover separate
parts of a graph, so several protected sequences can transfer to the
same handler. Both catch and finally regions take this exceptional edge.
Normal cleanup and rethrow instructions are explicit. Emitting an
additional native finally for a cleanup handler would run it twice.

Inspect the [structured dumps](../../internal/structure/testdata/) and
exercise the pass with the following commands.

```sh
go test -count=1 -run 'TestBuild|TestPlanCopies' ./internal/structure
go test -count=1 -run 'TestDump|TestLoweredCorpus' ./internal/structure
```

## JavaScript output

Compile and run from the repository root with Node.js on `PATH`.

```sh
go run ./cmd/dwscript compile --target js -o /tmp/fibonacci.js testdata/fixtures/Algorithms/fibonacci.pas
node /tmp/fibonacci.js
go test -count=1 ./internal/backend/js ./internal/testutil/jsexec
```

`js.Emit` takes the same module as the IR runner. It calls `structure.Build`
and emits an isolated strict-mode function that works in CommonJS and ES
modules. Each artifact includes its runtime and needs no imports.
It calls the entry procedure once. By default the emitter checks builtin
signatures even in uncalled functions. An unsupported operation fails
compilation. The [four CLI switches](../guide/javascript.md#command-line)
enable transformations independently. With smart linking, only reachable
operations need emitter support. The whole module must still pass IR
verification.

The `fn_`, `g_` and `v_` prefixes distinguish routine, global and local
names from JS keywords and runtime helpers. Repeated names get suffixes.
Writable arguments share a storage cell with their caller. Loads capture
the value at the time of the instruction. Integer operations use BigInt
with signed 64-bit wrapping, Float uses Number and strings use UTF-16.
This intentionally preserves full-width integers even where upstream JS
expectations reflect 32-bit bitwise operators.

Records and static arrays copy their inline fields. Dynamic arrays,
maps and class instances use shared storage. Managed locals and
temporaries have explicit ownership operations and cleanup handlers.
A new instance stays live through the constructor and a call result
through later argument evaluation. A method can release the caller's
reference without prematurely destroying its own receiver.

When `dwscript compile --target js` boxes an interface in a Variant,
printing it produces `nil` for an empty interface and `TInterfaceSymbol`
for a populated one. An explicit `Null` prints `Null`. Native
`JSON.Parse('null')` prints `null`. These follow DWScript's distinct
representations and share the WebAssembly host's interface boxing.
Ordinary equality compares interface views by the object they refer to.
A nil view compares equal to `Null` or `Unassigned`, but remains distinct
in a strict comparison. Neither view equals its display text.

The emitter handles typed catches, explicit cleanup, rethrows and
irreducible control flow. It includes math, text, date and Variant
operations. The Node fixture runner fixes the timezone to Europe/Berlin
for local date conversions. Direct execution uses the host timezone.
Generated scripts use the Node process for output. Run only trusted programs. The test runner applies a deadline
and limits each output stream to 1 MiB. Running the file directly with
Node has no such limits.

### Browser templates

[`Engine.CompileTemplate` and `dwscript run --template`](../guide/templates.md)
use a separate browser host. [Browser lowering](../../internal/lower/browser.go)
keeps page bindings beside the checked SSA module. The [browser emitter](../../internal/backend/js/browser.go)
binds external names and output functions to the page and resumes the shared
program at each script block. Release transformations apply to this generated
code only. Neither standalone JavaScript report below measures template drivers.
Run [`just filter-check`](../../testdata/fixtures/README.md#template-filter-checks)
for the ordinary and release comparisons in Chromium.

## JavaScript fixture scores

From the repository root with Node.js 22 on `PATH`, run

```sh
go run ./cmd/backend-report --target js --corpus --check
go run ./cmd/backend-report --target js-dwscript --corpus --check
go run ./cmd/backend-report --target js --category ArrayPass --list-fails
```

`--corpus` runs the 16 folders below. Use `--category` for one folder,
including when reviewing a new floor with `--print-floor`. The two options
are mutually exclusive. The two commands measure different contracts.
Each scores all 975 drivers and runs compiled programs in Node.js.
CI checks separate files for each report and distinguishes executions
from matching compiler diagnostics.

| Report target | Question | Expectation | Gate |
| --- | --- | --- | --- |
| [`js`](../../testdata/backend/js/) | Does the upstream JS test configuration match? | `.jstxt` with `.txt` fallback | Keep named matches and cap failures in each folder |
| [`js-dwscript`](../../testdata/backend/js-dwscript/) | Does production JavaScript match DWScript? | `.txt` only | Keep named matches and require at least 90% in every folder |

Both require the recorded population or larger. A matching diagnostic
cannot replace a previous execution. Neither report uses the better of
two outputs. Select the profile once before compiling any program.
`js-dwscript` is a report name. The compiler option remains `--target js`.

The `js` runner follows [UJSCodeGenTests.ExecutionNonOptimized](../../testdata/fixtures/UJSCodeGenTests.pas).
It takes `.dws` drivers in BuildScripts and `.pas` programs elsewhere and
excludes the three filenames containing `array_element_var`. It defines
`CONDITION` and `JS_CODEGEN`, leaves `INLINE_MAGICS` undefined, and enables
symbol dictionary diagnostics. Setup uses pedantic hints. Execution switches
to strict hints for Algorithms and the four Functions folders. The main
filename is the basename. Includes come from SimpleScripts, then BuildScripts.
Units come from `.pas` files in BuildScripts. These settings apply to the
fixture runner only. The profile enables
`coVariablesAsVarOnly` for declared reference parameters. Passing a field
or index reports the upstream diagnostic except for records, which have
inline storage. The [JS profiles](../guide/javascript.md#upstream-compiler-profiles)
also collect lexical contexts and enable captures in the driver and its units.
The [checked bindings](../guide/javascript.md#embedded-javascript-in-the-fixture-runner)
connect embedded JavaScript to the standalone Node host. Other compatibility
checks remain in force.

The initial corpus has 62 `.jstxt` expectations and 892 `.txt` fallbacks.
An empty override counts. The remaining 21 programs must print nothing.
The comparison converts CRLF to LF and terminates the last expected line
as upstream's `TStringList.Text` does. It preserves actual whitespace and
requires exact diagnostics. Compiler errors use the `Errors >>>>` envelope.
An uncaught exception puts its message before the partial output without
adding source coordinates. Compiler hints wrap that entire result.

### Phase 18 comparisons

`just js-profile-check` runs each of the [nine upstream configurations](../guide/javascript.md#upstream-compiler-profiles)
and compares the production emitter with the seven execution settings. The
[profile floors](../../testdata/backend/js-profiles/) cover every driver.
The two original reports below remain independent checks.

| Configuration | Drivers per row | Emissions | Matching executions | Matching diagnostics | Differences |
| --- | ---: | ---: | ---: | ---: | ---: |
| Both compilation rows | 975 | 958 | 0 | 17 | 0 |
| Each upstream execution row | 975 | 0 | 923 | 17 | 35 |
| Production, including each transformed run | 975 | 0 | 935 | 13 | 27 |

The 13 BuildScripts rejections match across both hosts. The upstream
`var` restriction also rejects `SimpleScripts/field_as_var`,
`SimpleScripts/var_param_rec_field`, `ArrayPass/array_element_byref` and
`AssociativePass/by_ref2`. Each counts as a matching compiler diagnostic
in all nine upstream rows. The [full run](../history/progress-log-2027-01.md#1812-profile-gates)
includes the control counts and command lines.

#### Upstream differences

All 35 differences are output comparisons. The same 35 names differ in
each execution row. The table gives the observed distinction for each
source stem. The runner keeps the selected file even if another expectation
would give a pass.

| Folder | Drivers | Observation |
| --- | --- | --- |
| Algorithms | `maze_generation` | A different pseudorandom path changes the printed maze. |
| FunctionsMath | `randseed` | The seeded sequence starts with 1234 and 47687. The JS file starts with 0 and 485023. |
| FunctionsMath | `divmod`, `maxint` | Full-width arithmetic preserves the remainder 3456789 and signed 64-bit bounds. The JS text rounds large integers. |
| FunctionsString | `chr` | The fixture checks one character per supplementary code point. JavaScript length counts two UTF-16 code units. |
| FunctionsString | `float_precision_neg` | Formatting handles negative precision. The JS file expects a `toFixed` range error. |
| FunctionsVariant | `varisarray`, `varisclear` | The harness prints `Null` and `[]` for interface values. These native fallbacks expect `nil` and `TInterfaceSymbol`. |
| InterfacesPass | `interface_lifetime`, `interface_lifetime_scope`, `interface_lifetime_scope_ex1`, `interface_lifetime_scope_ex2`, `interface_lifetime_simple` | Deterministic cleanup prints `Destroy` before `end`. The JS files omit that line. |
| OverloadsPass | `arrays`, `many_class_methods` | The upstream files include unused-result hints absent from the checked frontend. |
| SimpleScripts | `assigned_funcresult`, `exceptobj`, `exceptobj2` | The handler can access `ExceptObject`. The JS files expect a missing-symbol error. |
| SimpleScripts | `compare_ints_table` | Signed shifts preserve all 64 bits. Of 36 lines, 26 differ with `.jstxt` and 18 with `.optimized.jstxt`. The first changed operands are −4294967296 and 4294967295 respectively. |
| SimpleScripts | `int_hex_constant` | A shift produces 34359738368 where the JS expectation has zero. |
| SimpleScripts | `for_step_overflow`, `low_high`, `mult_by2` | The generated program prints exact integers where the JS files contain rounded values. |
| SimpleScripts | `const_block`, `inference2` | Constant-block hints name different variables. The inferred object adds an unused-variable hint. |
| SimpleScripts | `include_expr` | The active include and main-file macros produce extra file and line information. |
| SimpleScripts | `destroy` | The checked runtime reports access to an already destroyed object. The JS expectation continues reading it. |
| SimpleScripts | `div_by_zero_int`, `mod_by_zero_int`, `re_raise` | Checked integer division and remainder throw. The JS files expect infinity, NaN or silence after a rethrow. |
| SimpleScripts | `ignore_result` | Ignored expressions still run conversion and character checks. The empty override expects silence. |
| SimpleScripts | `raise_nil` | A caught missing-object error replaces a raw JavaScript null-property exception. |
| SimpleScripts | `for_step_sign`, `string_bounds2` | The first output has nested hint and error envelopes. The second lacks the expected index error coordinates. |
| SimpleScripts | `variant_ops` | Rounding 16.5 to even gives 16 twice. The JS file expects 17. |

#### Production differences

All seven production runs had the same 27 differences, including the same
failure stage and text. The 25 output differences and two implementation
gaps remain visible. Every folder meets the production threshold, including
FunctionsTime at exactly 27/30.

| Folder | Drivers | Observation |
| --- | --- | --- |
| Algorithms | `lu_factorization` | Matrix output includes negative zero where the expectation prints `0.00`. |
| ArrayPass | `array_element_byref` | The backend rejects the lowered `LeftStr` signature. |
| ArrayPass | `array_index_of_func_ptr` | Method references compare unequal in `IndexOf`, yielding −1 for the last four searches. |
| ArrayPass | `array_variant_index` | An empty string index converts without the expected Variant-to-integer error. |
| FunctionsMath | `nans` | Special values print as `NaN` and `Infinity` instead of `NAN` and `INF`. |
| FunctionsString | `case`, `compare_locale` | Uppercasing changes an accented letter and French comparison orders one pair differently. |
| FunctionsString | `chr` | The UTF-16 length checks differ as in the upstream run. |
| FunctionsString | `format_typecheck` | The exception class and formatting error text differ from Delphi's. |
| FunctionsString | `strtofloat_exc` | Parsing the invalid string produces no expected conversion message. |
| FunctionsTime | `iso8601`, `iso8601.errors` | Empty ISO input fails instead of producing the zero date. Malformed strings have different error text. |
| FunctionsTime | `strto_fail` | The three expected date and time parsing diagnostics are absent. |
| InterfacesPass | `interface_cast_to_obj`, `intf_in_record` | A caught cast loses its location. The nil-interface error names the record method and omits the caller frame. |
| SetOfPass | `set_to_integer2` | The second result prints as `[3]` instead of `3`. |
| SimpleScripts | `external` | Production lowering rejects the external declaration. This driver supplies a function only under `JS_CODEGEN`. |
| SimpleScripts | `class_cast`, `classname_nil_call` | The caught cast error lacks coordinates. The nil call reports an uninstantiated object instead of a nil class type. |
| SimpleScripts | `coalesce_dynarray` | An empty left array wins over the populated fallback, producing zero lengths. |
| SimpleScripts | `div_by_zero_float` | Infinity prints as `Infinity` instead of `INF`. |
| SimpleScripts | `exception_nested_call`, `exception_nested_call2`, `exceptobj2` | The uncaught message lacks the native user-defined exception prefix. |
| SimpleScripts | `format_incorrect_params` | The formatter returns a JavaScript argument error with different wording. |
| SimpleScripts | `ignore_result` | The integer and character errors appear. The floating-point conversion error is missing. |
| SimpleScripts | `re_raise` | The original error location survives. The two rethrow and caller positions are absent. |

### Initial measurements for PLAN 2.2

| Folder | Scored | Executions matched | Diagnostics matched | Failed | Score |
| --- | ---: | ---: | ---: | ---: | ---: |
| Algorithms | 53 | 4 | 0 | 49 | 7.5% |
| SimpleScripts | 443 | 103 | 0 | 340 | 23.3% |
| ArrayPass | 112 | 0 | 0 | 112 | 0% |
| AssociativePass | 27 | 0 | 0 | 27 | 0% |
| BuildScripts | 51 | 9 | 13 | 29 | 43.1% |
| InterfacesPass | 33 | 0 | 0 | 33 | 0% |
| InnerClassesPass | 2 | 0 | 0 | 2 | 0% |
| OverloadsPass | 39 | 2 | 0 | 37 | 5.1% |
| HelpersPass | 27 | 0 | 0 | 27 | 0% |
| LambdaPass | 6 | 0 | 0 | 6 | 0% |
| PropertyExpressionsPass | 19 | 0 | 0 | 19 | 0% |
| SetOfPass | 25 | 0 | 0 | 25 | 0% |
| FunctionsMath | 40 | 7 | 0 | 33 | 17.5% |
| FunctionsString | 58 | 2 | 0 | 56 | 3.4% |
| FunctionsTime | 30 | 0 | 0 | 30 | 0% |
| FunctionsVariant | 10 | 0 | 0 | 10 | 0% |
| **Total** | **975** | **127** | **13** | **835** | **14.4%** |

Of the 835 failures, 5 were frontend diagnostics, 783 were unsupported
during lowering, 38 lacked backend support and 9 produced different output.
The [upstream comparison](#feature-coverage-for-plan-23) and
[production measurement](#production-javascript-for-plan-23b) report coverage
separately. The 90% target applies to **each** folder in the production report.

### Feature coverage for PLAN 2.3

The historical table below describes the checked-in floors. Since then
`ArrayPass/aliased_array_element` and `SimpleScripts/external` have started
matching, bringing the default report to 923 executions plus 17 rejections.
See [Phase 18](../history/progress-log-2027-01.md#184-checked-javascript-bindings).

The [upstream JS floors](../../testdata/backend/js/) protect 921 executions
and 17 expected compiler diagnostics. The total is 938/975 (96.2%). A folder
meets the target when ten times its matching count is at least nine times
its scored count. Fourteen folders meet that criterion.

| Folder | Scored | Executions matched | Diagnostics matched | Failed | Score |
| --- | ---: | ---: | ---: | ---: | ---: |
| Algorithms | 53 | 52 | 0 | 1 | 98.1% |
| ArrayPass | 112 | 110 | 1 | 1 | 99.1% |
| AssociativePass | 27 | 26 | 1 | 0 | 100% |
| BuildScripts | 51 | 38 | 13 | 0 | 100% |
| FunctionsMath | 40 | 37 | 0 | 3 | 92.5% |
| FunctionsString | 58 | 56 | 0 | 2 | 96.6% |
| FunctionsTime | 30 | 30 | 0 | 0 | 100% |
| FunctionsVariant | 10 | 8 | 0 | 2 | 80.0% |
| HelpersPass | 27 | 27 | 0 | 0 | 100% |
| InnerClassesPass | 2 | 2 | 0 | 0 | 100% |
| InterfacesPass | 33 | 28 | 0 | 5 | 84.8% |
| LambdaPass | 6 | 6 | 0 | 0 | 100% |
| OverloadsPass | 39 | 37 | 0 | 2 | 94.9% |
| PropertyExpressionsPass | 19 | 19 | 0 | 0 | 100% |
| SetOfPass | 25 | 25 | 0 | 0 | 100% |
| SimpleScripts | 443 | 420 | 2 | 21 | 95.3% |

The original upstream comparison falls short in two folders. All seven
differences remain failures in that report.

- **InterfacesPass needs 30 of 33.** All five `interface_lifetime*` programs
  call `Destroy` before printing `end`. The two `scope_ex` cases transfer
  the last reference through a writable argument or function result.
  The interpreter's `.txt` files include that line. The JS overrides omit it.
  Suppressing destruction would violate the [IR lifetime rule](#ir-scope).
- **FunctionsVariant needs 9 of 10.** Compare `varisclear.pas` and
  `varisnumeric.pas` in [FunctionsVariant](../../testdata/fixtures/FunctionsVariant/).
  Both print the Variant before testing it. The `.txt` fallbacks for
  `varisclear` and `varisarray` expect `nil`, `TInterfaceSymbol` and `null`
  for a nil interface, a populated interface and parsed JSON null. The JS
  expectations for `varisnumeric` and `varisstr2` require `Null`, `[]` and
  `Null` for the same values. The upstream profile consistently emits
  the latter. The shared [upstream printer](../../testdata/fixtures/UJSCodeGenTests.pas#L337-L344)
  treats arrays and null uniformly. A later predicate cannot change an
  earlier `Print(v)`. Either consistent convention misses at least two
  of these four expectations.

The other 30 failures group as follows. Names without a folder are in
SimpleScripts. Use `--list-fails` for the exact text on both sides.

| Cause | Programs |
| --- | --- |
| Random sequence | Algorithms/maze_generation, FunctionsMath/randseed |
| Alias helper dispatch after an explicit cast | ArrayPass/aliased_array_element |
| Full-width integer arithmetic and output | FunctionsMath/divmod, FunctionsMath/maxint, compare_ints_table, for_step_overflow, int_hex_constant, low_high, mult_by2 |
| UTF-16 length and numeric formatting | FunctionsString/chr, FunctionsString/float_precision_neg |
| Hints and include metadata | OverloadsPass/arrays, OverloadsPass/many_class_methods, const_block, include_expr, inference2 |
| Checked errors and object lifetime | destroy, div_by_zero_int, ignore_result, mod_by_zero_int, raise_nil, re_raise |
| Exception support where the JS expectation reports a missing symbol | assigned_funcresult, exceptobj, exceptobj2 |
| Diagnostic framing or location | for_step_sign, string_bounds2 |
| Inline host code rejected by the parser | external |
| Rounding ties in Variant arithmetic | variant_ops |

### Production JavaScript for PLAN 2.3b

The [language target](v1-compatibility-target.md#outside-the-v10-target)
uses the evaluator as the reference for compiled programs. We apply the
90% feature requirement to this comparison. The upstream JS harness
remains an independent compatibility measurement. Its original 90% goal
cannot be met in the two folders above while preserving the language rules.

`js-dwscript` uses the **same 975 source paths** and the same three
exclusions as `js`. It compiles each one with the evaluator fixture's
defines, hints, unit paths and diagnostic settings. In particular,
`JS_CODEGEN` is absent, so a conditional import of `JS_JSON` leaves the
native JSON parser in use. The verified IR goes to `js.Emit`, equivalent to the default
`dwscript compile --target js` call to `js.EmitWithOptions`. The upstream profile uses `js.EmitHarness`
with the Variant conventions of `js.EmitForUJSCodeGen`. Both retain
observable destructor calls.

The runner reads 952 unmodified `.txt` expectations. All 23 remaining
drivers require silence, including both BuildScripts drivers without a
`.txt` file. No driver is skipped. Compiler diagnostics use the native
envelope for the category and a final line ending. Runtime failures
retain their source coordinates. Both JavaScript comparisons preserve
whitespace, including the final newline of actual output.

Node.js 22.22.1 and 24.17.0 gave identical results on 2026-12-25.
The original [named floors](../../testdata/backend/js-dwscript/) cover the following
executions and diagnostics. CI compares the integer counts before rounding.

| Folder | Scored | Executions matched | Diagnostics matched | Failed | Score |
| --- | ---: | ---: | ---: | ---: | ---: |
| Algorithms | 53 | 52 | 0 | 1 | 98.1% |
| ArrayPass | 112 | 108 | 0 | 4 | 96.4% |
| AssociativePass | 27 | 27 | 0 | 0 | 100% |
| BuildScripts | 51 | 38 | 13 | 0 | 100% |
| FunctionsMath | 40 | 39 | 0 | 1 | 97.5% |
| FunctionsString | 58 | 53 | 0 | 5 | 91.4% |
| FunctionsTime | 30 | 27 | 0 | 3 | 90.0% |
| FunctionsVariant | 10 | 10 | 0 | 0 | 100% |
| HelpersPass | 27 | 27 | 0 | 0 | 100% |
| InnerClassesPass | 2 | 2 | 0 | 0 | 100% |
| InterfacesPass | 33 | 31 | 0 | 2 | 93.9% |
| LambdaPass | 6 | 6 | 0 | 0 | 100% |
| OverloadsPass | 39 | 39 | 0 | 0 | 100% |
| PropertyExpressionsPass | 19 | 19 | 0 | 0 | 100% |
| SetOfPass | 25 | 24 | 0 | 1 | 96.0% |
| SimpleScripts | 443 | 430 | 0 | 13 | 97.1% |
| **Total** | **975** | **932** | **13** | **30** | **96.9%** |

All five interface lifetime cases match. The two remaining interface
differences involve the position of a caught cast error in
`interface_cast_to_obj` and the routine name and caller position in
`intf_in_record`. All ten Variant programs match. The 30 failures include
one unsupported lowering (`SimpleScripts/external`), one unsupported
backend signature (`ArrayPass/array_element_byref`) and 28 output
differences. Run the following to inspect every mismatch.

```sh
go run ./cmd/backend-report --target js-dwscript --corpus --check --list-fails
```

### Variant expressions across compiler targets

The [shared examples](../../internal/testutil/equivalence/variant.go)
pin the behavior of production JavaScript, the Wasm host and LLVM.
Given two Variants holding the integers 7 and 2, `not (a or b)` yields
the integer complement `-8`. If a typed Variant holds the same result,
`not v` yields `False`. A conditional or an inferred local can pass
along the integer result. Typed parameters and array cells box it.
Numeric functions such as `Round` receive the number in either case.

Strict equality distinguishes integer and floating-point values.
Ordinary equality lets a fresh Variant slot or a missing JSON member
equal zero, false or empty text. Explicit `Unassigned`, `nil` and `Null`
remain distinct from scalar zero. Array searches use ordinary equality.
An associative array still distinguishes a nil key from an empty slot.
A JSON value used as a key matches by its text, so two equal members
of a document share one entry.

The runtime keeps JSON values identifiable through calls. For example,
`Integer(JSON.Parse('2'))` reads the numeric leaf, while
`VarToIntDef(JSON.Parse('2'), 7)` returns the fallback. A JSON null
concatenated with text contributes `null`. It raises a script error
when explicitly cast to an integer.

## WebAssembly output

The experimental [WasmGC emitter](../../internal/backend/wasm/) writes
one Node.js script containing the module bytes and their matching host.
The default filename is `<stem>.wasm.js`. The output also works in an ES
module. To try it from the repository root with Node.js 22 or 24, run

```sh
go run ./cmd/dwscript compile --target wasm -o /tmp/fibonacci.wasm.js testdata/fixtures/Algorithms/fibonacci.pas
node /tmp/fibonacci.wasm.js
```

In the compiler, `wasm.Compile` returns the raw binary and JavaScript
host function separately. `wasm.Emit` packages them together. The host
instantiates the module and calls its `run` export once. Every invocation
gets a new instance and new globals. No Go runtime or external assembler
is needed to run the output.

- The structured pass supplies local copies, scopes and loop targets.
  The emitter lowers these into Wasm locals and branches. A dispatcher
  uses a local program counter for irreducible graphs. Direct calls use
  function indices resolved after import collection. For compiled virtual
  and interface methods the host resolves the receiver and Wasm uses
  `call_ref` to invoke the typed target.
- Integer operations use signed `i64`, floats use `f64`, and booleans
  cross the host boundary as `i32`. Division guards preserve DWScript
  errors and wrapping. Shift counts of 64 or more saturate.
- Mutable WasmGC structs hold local and global cells. The host manages
  UTF-16 strings, objects, arrays, maps, function values and boxed
  Variants via `externref`. For an element type whose address can refer
  to a projected field or a host slot, all its addresses use the same
  host cell representation. This preserves aliases through callbacks,
  assignments and `var` arguments. The IR's retain and release operations
  still determine when a destructor runs.
- The JavaScript and Wasm targets share intrinsic implementations, output,
  class metadata and diagnostics. `Print` spells floats like DWScript on
  Wasm and like JavaScript on the JS target. A private exception tag
  carries only script errors through Wasm handlers and cleanup blocks. An uncaught
  script error leaves preceding output intact, writes a single JSON
  diagnostic to stderr and exits with status 1.

The Node target rejects signatures above 1,000 parameters and routines
above 50,000 combined parameters and locals. The tested engines support
the legacy Wasm exception instructions. Other engines may differ.
Recursion through function values, including method pointers, re-enters
the host on every call. With the default Node.js 24 stack it fails after
about 700 levels, before the script recursion limit of 1,024. Very large
frames can also exhaust the host stack early. Host failures are reported
separately from script failures.

### WebAssembly fixture scores

Run `go run ./cmd/backend-report --target wasm --corpus --check` from the
repository root. The [fixture workflow](../../.github/workflows/test-fixtures.yaml)
enforces at least 90% in each folder before rounding. It also checks
the [scored counts and matching filenames](../../testdata/backend/wasm/)
separately for executions and diagnostics.

The native profile uses the same 16 folders as JavaScript. It uses
`.txt` expectations and includes all three `array_element_var` drivers.
Of 978 sources, 976 are scored. Two BuildScripts drivers lack expected
output under the native rules (`ImplUsesA.dws` and `InitFactoryMain.dws`).

| Folder | Scored | Executions matched | Diagnostics matched | Failed | Score |
| --- | ---: | ---: | ---: | ---: | ---: |
| Algorithms | 53 | 52 | 0 | 1 | 98.1% |
| ArrayPass | 115 | 111 | 0 | 4 | 96.5% |
| AssociativePass | 27 | 27 | 0 | 0 | 100% |
| BuildScripts | 49 | 36 | 13 | 0 | 100% |
| FunctionsMath | 40 | 39 | 0 | 1 | 97.5% |
| FunctionsString | 58 | 53 | 0 | 5 | 91.4% |
| FunctionsTime | 30 | 27 | 0 | 3 | 90.0% |
| FunctionsVariant | 10 | 10 | 0 | 0 | 100% |
| HelpersPass | 27 | 27 | 0 | 0 | 100% |
| InnerClassesPass | 2 | 2 | 0 | 0 | 100% |
| InterfacesPass | 33 | 31 | 0 | 2 | 93.9% |
| LambdaPass | 6 | 6 | 0 | 0 | 100% |
| OverloadsPass | 39 | 39 | 0 | 0 | 100% |
| PropertyExpressionsPass | 19 | 19 | 0 | 0 | 100% |
| SetOfPass | 25 | 24 | 0 | 1 | 96.0% |
| SimpleScripts | 443 | 430 | 0 | 13 | 97.1% |
| **Total** | **976** | **933** | **13** | **30** | **96.9%** |

Use `--list-fails` for the expected and actual output. Of the 30 failures,
28 differ in output, including formatting, dates, exception traces
and array aliases. `SimpleScripts/external.pas` stops in
lowering. `ArrayPass/array_element_byref.pas` uses an unsupported `LeftStr`
signature.

In the native profile, an interface boxed as a Variant keeps the interface
view even for a nil receiver. The built-in `JSON.Parse(String)` distinguishes
JSON null, an absent member and ordinary Variant Null. An external
`JS_JSON` property retains JavaScript's conversion behavior. A shadowing
declaration keeps its own binding.

The evaluator, production JavaScript, Wasm and native executables use
the [same connector examples](../../internal/testutil/equivalence/json.go).
Native JSON containers compare by compact DWScript text, preserving
member order, escaped UTF-16 units and exact 64-bit integers. The
`Length` member counts array elements or Unicode code points in a JSON
string. It returns a JSON number (`VarType` 5). A field named `length`
on an object remains an ordinary case-sensitive key. Comparing a
missing member or a JSON null for equality is valid. Ordering either
one with `<`, `<=`, `>` or `>=` raises a script error at the operator.

## Running backend fixtures

`dwscript compile --target ir script.dws` writes verified SSA as text
to `script.ir`. Inspect the file to see the chosen overloads and explicit
conversions. The fixture runner executes verified in-memory graphs directly.
It has no text loader or fallback to the AST evaluator.

Run these commands from the repository root.

```sh
go run ./cmd/backend-report --target ir --category SimpleScripts --check
go run ./cmd/backend-report --target ir --category FunctionsMath --list-fails
go run ./cmd/backend-report --target bytecode --corpus --check
go run ./cmd/backend-report --target bytecode-reload --corpus --list-fails
go test -count=1 -v -run '^TestBackendOperations$' ./cmd/backend-report
go test -count=1 -tags llvm -run '^TestBackendOperationsLLVM$' ./cmd/backend-report
```

The IR, bytecode, Wasm and LLVM runners use the frontend options and output
normalization from `fixture-report`. JavaScript has [two targets](#javascript-fixture-scores).
The `js` target accepts the [nine upstream profiles](../guide/javascript.md#upstream-compiler-profiles)
through `--js-profile`. The `js-dwscript` target runs the production compiler.
Execution suites report matching compiler diagnostics separately from
passing executions. The two compile-only profiles count verified emissions
and matching diagnostics without invoking Node. Unsupported language features
and mismatches count as failures. A broken tool, invalid IR or timeout
invalidates the run.
Each target compiles and runs in a private directory with a shared
`--timeout` per fixture (20 seconds by default). A target must honor the
context when launching external processes.

The [IR test executor](../../internal/testutil/irexec/) supports scalar
storage, branches, calls and selected intrinsics. It limits call depth
to 512, execution to one million steps, output to 1 MiB and string
operations to a 16 MiB budget. It rejects unsupported instructions even
in untaken branches. It has no host filesystem. The shared operation
tests report the two unavailable file controls for IR, JS, Wasm and LLVM.
The [scalar cases](../../internal/testutil/equivalence/cases.go) include
the unevaluated `SizeOf` operand and frontend rejection. The compiled
targets and evaluator also run the array and record cases. The tests
check frontend rejections and run each compiled program twice with fresh
state. These controls have no effect on fixture scores.

To add a backend, implement [`backend.Target`](../../internal/backend/),
register it in `cmd/backend-report` and check its operation controls. Set
`CheckRuntime` for an external runtime that must be available even when
every driver in a category fails frontend checks.

Optimized `js` profiles look for `.optimized.jstxt` first. All `js` profiles
then try `.jstxt` and finally `.txt`. The first existing file wins, including
an empty override. Other targets use `.txt`.

Review each suite with `--list-fails`. For one category, `--print-floor`
prints candidate JSON in one of two formats.

- Without `--js-profile`, review the candidate against
  [`testdata/backend/<target>/<category>.json`](../../testdata/backend/).
- With `--js-profile`, check the shared driver list and merge only the
  reviewed row into [`testdata/backend/js-profiles/<category>.json`](../../testdata/backend/js-profiles/).
  Preserve the other rows, including the production control. The single-row
  candidate cannot replace the complete file or the original `js` floor.

Include the corresponding check in the
[fixture workflow](../../.github/workflows/test-fixtures.yaml). This protects
the scored population and each passing filename in its original group.
A new success cannot hide a lost pass.

## Relation to the bytecode VM and `pkg/wasm`

- The [bytecode VM](bytecode-vm.md) and LLVM share storage and dispatch in
  `internal/backend/compiled`. The IR remains independent of each emitter.
- Checking `--target bytecode` also runs `bytecode-reload`. Both must meet the
  [same named floors](../../testdata/backend/bytecode/) and the raw 90% threshold
  in every folder. Use `--target bytecode-reload` to inspect just the reloaded path.
- `dwscript compile` defaults to `--target bytecode` and writes `.dwc` files.
- [`pkg/wasm`](../wasm/BUILD.md) compiles the interpreter itself to WebAssembly for the
  browser. The WebAssembly backend compiles DWScript programs to modules and shares no code
  with it.

## Consequences for the backends

- Backend tests compare compiled output with the upstream expectation
  for the selected profile. Only the `js` report prefers `.jstxt` over `.txt`.
  The production JavaScript, WebAssembly and LLVM reports use `.txt`.
- Backends consume verified IR only. A construct the lowering cannot handle yet is reported as
  "not lowered", never emitted partially.
- Backend fixture floors are kept separate from the interpreter's
  [`baselines.json`](../../testdata/fixtures/baselines.json).

## Backend decisions

- **JavaScript strings** (PLAN 2.4): generated code uses native JS strings, which are UTF-16 as
  in upstream DWScript and its `.jstxt` expectations. On non-ASCII text, `Length`, indexing and
  `Copy` can therefore differ from the interpreter's [UTF-8 strings](string-encoding.md). Such
  fixtures are listed in the [non-ASCII output comparison](known-divergences.md#non-ascii-output-in-generated-javascript).
- **WebAssembly** (PLAN 3.1): modules use WasmGC, so objects, strings and arrays are managed by
  the engine and no allocator is shipped. Host access (output, time, builtins that need the
  host) goes through JS imports. Tests run modules with Node.js, which the JavaScript backend
  needs anyway.
- **LLVM** (PLAN 4.1): IR text is emitted with `github.com/llir/llvm`, so the compiler builds
  without CGo. The runtime library (strings, dynamic arrays, objects, interfaces, reference
  counting, exceptions) is written in Go. Use the standard Go compiler's
  `-buildmode=c-archive` and Clang as the [native linker driver](#native-toolchain).

## Native output

On Linux/amd64 with Go 1.24 or newer, Clang and system build tools on
`PATH`, run the following from the repository root.

```sh
go run ./cmd/dwscript compile --target llvm testdata/hello.dws -o /tmp/hello.native
/tmp/hello.native
go run ./cmd/backend-report --target llvm --corpus --check --list-fails
```

Without `-o`, the CLI replaces the input extension with `.native`.
It rejects aliases of the source file and publishes the completed binary
with a rename in the output directory. Neither Go nor Clang is needed to
run it. The default `compile` target remains experimental bytecode.
The LLVM path makes no performance guarantee.

[`llvm.Compile`](../../internal/backend/llvm/emit.go) checks the shared SSA
graph and emits LLVM functions with typed parameters, basic blocks, native
phi nodes and direct arithmetic. It guards division by zero, signed overflow
in the minimum integer divided by −1, and shifts outside the word width.
The compiler resolves every builtin signature before linking. Native
callbacks use a dispatch table for closures, virtual and interface methods,
and destructors. Runtime metadata contains declarations and layouts only.
Unsupported code produces a compilation error.

## Native fixture scores

The [LLVM runner](../../internal/testutil/llvmexec/) builds one archive
per invocation. It links and executes each checked program in its own
temporary directory, then removes that directory. The same subprocess
controls as Node.js limit output and execution time and set the time
zone to Europe/Berlin. The runner compares against the native `.txt`
files in all 16 folders. Two BuildScripts drivers lack expected output.

The [recorded matches](../../testdata/backend/llvm/) protect 952 executions
and 13 compiler diagnostics. The [CI job](../../.github/workflows/test-llvm.yaml)
checks each filename in its original group and requires at least 90% in
each folder using integer arithmetic.

| Folder | Scored | Executions matched | Diagnostics matched | Failed | Score |
| --- | ---: | ---: | ---: | ---: | ---: |
| Algorithms | 53 | 53 | 0 | 0 | 100% |
| ArrayPass | 115 | 113 | 0 | 2 | 98.3% |
| AssociativePass | 27 | 27 | 0 | 0 | 100% |
| BuildScripts | 49 | 36 | 13 | 0 | 100% |
| FunctionsMath | 40 | 40 | 0 | 0 | 100% |
| FunctionsString | 58 | 57 | 0 | 1 | 98.3% |
| FunctionsTime | 30 | 30 | 0 | 0 | 100% |
| FunctionsVariant | 10 | 10 | 0 | 0 | 100% |
| HelpersPass | 27 | 27 | 0 | 0 | 100% |
| InnerClassesPass | 2 | 2 | 0 | 0 | 100% |
| InterfacesPass | 33 | 32 | 0 | 1 | 97.0% |
| LambdaPass | 6 | 6 | 0 | 0 | 100% |
| OverloadsPass | 39 | 39 | 0 | 0 | 100% |
| PropertyExpressionsPass | 19 | 19 | 0 | 0 | 100% |
| SetOfPass | 25 | 25 | 0 | 0 | 100% |
| SimpleScripts | 443 | 436 | 0 | 7 | 98.4% |
| **Total** | 976 | 952 | 13 | 11 | 98.9% |

Eleven programs still differ. The score includes all eleven failures.

| Area | Remaining differences |
| --- | --- |
| SimpleScripts | `external` stops in lowering. Uncaught exception formatting, more than one source location or call frames differ for `exception_nested_call`, `exception_nested_call2`, `exceptobj2`, `for_step_sign` and `re_raise`. `string_bounds2` reports the opening bracket column. |
| ArrayPass | `aliased_array_element` selects the alias helper after an explicit cast. `array_element_byref` reports a different column for bounds failures. |
| InterfacesPass | `intf_in_record` differs in the uncaught error's routine name and caller position. |
| FunctionsString | `chr` expects a supplementary character to have length one. UTF-16 uses two code units. |

## Native toolchain

The initial target is Linux on amd64. The [toolchain package](../../internal/backend/llvm/toolchain/)
has two build steps. The compiler constructs an `llir/llvm` module in Go.
It can run with `CGO_ENABLED=0`. A separate Go build enables cgo for a
runtime package with a small exported C ABI. This keeps Go's garbage
collector, standard library and compiler available to the runtime without
requiring a second Go toolchain.

1. `BuildRuntime` builds an archive and its C header in a private directory.
   The caller keeps that directory alive and can reuse the archive across
   independent links. C ABI declarations must match the generated header.
   Keep Go-managed references in the runtime and exchange fixed-width
   integers or handles across calls.
2. `Archive.Link` writes `program.ll` to a new directory, compiles it with
   Clang and validates the `-fstack-usage` report before linking the object
   against the archive and system libraries. Clang handles code generation,
   startup objects and the system linker. The result is a native executable
   with the Go runtime linked in. It still uses system libraries. The caller
   owns all build directories and can inspect the IR on a failed link.
   Temporary files of the Go and Clang processes stay there too, so removing
   the directory also cleans up after a canceled build.

The [CI job](../../.github/workflows/test-llvm.yaml) installs Clang 18 and
the system build tools on Ubuntu 24.04. A developer with Go and Clang on
`PATH` can run the same integration test from the repository root.

```sh
CGO_ENABLED=0 go test -count=1 -tags=llvm -v ./internal/backend/llvm/... ./internal/backend/compiled/... ./cmd/dwscript/cmd ./cmd/backend-report ./internal/testutil/llvmexec
```

`TestNativeLink` emits two modules, links them against one small test archive,
then executes both outside the build directory. It verifies a signed
integer larger than 2⁵³ in both directions and checks that a missing
entry point produces a link diagnostic. Ordinary Go tests cover argument
validation and cancellation without requiring Clang.

## Native runtime

The compiler embeds [Go runtime sources](../../internal/backend/compiled/rt/)
and the [C archive entry points](../../internal/backend/llvm/bridge/).
`llvm.BuildRuntime` extracts them into a private module with the standard
library, the shared identifier comparison and the project's pinned
`golang.org/x/text` dependency. The build needs that module in the Go cache
or network access to download it. `TestArchiveDependencies` checks the
version and checksums. Workspace discovery is disabled so a script's directory
cannot supply the runtime. Only the build requires Go and Clang.

Each executable runs one program on a single thread. At startup it supplies
the ABI version, type layouts, globals, routine signatures, virtual slots
and a callback into its compiled functions. The runtime validates these
declarations before allocating globals. Method lookup uses the signature
and slot on the most derived class, then walks its parents. A class and its
interface views share the same object and reference count.

The [LLVM declarations](../../internal/backend/llvm/abi.go) use 32-bit
indices and 64-bit words. Integers and floating-point values cross as raw
bits. All other references use temporary handles into a table of Go roots.
Zero is nil. A routine reserves a slot for each reference-valued definition
and reuses it on each loop iteration. Phi inputs move together. On return
the caller gets a fresh binding and the callee's slots are cleared. Native
code may borrow an argument buffer for a synchronous callback only.

Strings use UTF-16 code units, including unpaired surrogates. Records and
static arrays copy by value. Dynamic arrays share storage and element
addresses follow the current index through resizes. Go reclaims memory.
Explicit retain and release operations separately govern DWScript
destructors. The last release invokes the nearest destructor and releases
owned fields even when it raises. The runtime keeps a pending exception
until the compiled handler takes it. Rethrowing preserves the original
object and position. An unhandled exception yields exit code 1 and a
JSON diagnostic on standard error.

Typed handlers use class IDs for script-defined exceptions. For built-in
faults they look up the class name without regard to case and follow its
declared ancestors in each unit. A root `Exception` handler catches a built-in
fault if the program omitted its concrete class from the layout. A
recursion error reports the caller's position at the rejected call.

An owning field or array element acquires and stores its replacement
before releasing the old value. This lets a destructor resize the array,
assign the same field again or raise an exception without leaving a stale
write behind. An inline assignment publishes every leaf before calling
any destructor. Each cleanup keeps the list of releases still due, even
when a callback changes the underlying storage.

The initial limits are 1,024 nested script calls, 1,024 levels of inline
layout and 1,048,576 cells per array, instance or global storage area.
Nested inline cells count toward the allocation limit. A native frame may
use up to 1,048,576 temporary slots with an aggregate root limit of about
four million. Programs raising an allocation or recursion error can catch
it in script code. Invalid static layouts fail initialization.

A call or a group of reference phi nodes can use up to 1,024 argument
words. Strings are limited to 16,777,216 UTF-16 code units during expansion.
The linker rejects dynamic stack frames and static frames above 256 KiB,
including register spills. At startup the runtime queries the Linux thread
stack bounds. A 1.25 MiB reserve covers an in-progress call, callback,
dispatcher, next frame and C transitions. A large recursive frame can
therefore raise a catchable stack exception before reaching 1,024 calls.
An insufficient startup stack prevents execution.

`TestNativeABI` compares the LLVM function types with every exported Go
signature. `TestRuntimeLink` links two modules with the production archive.
Both recover from an invalid index, raise and inspect a typed exception,
then shrink an array of interfaces to invoke a compiled destructor. One
rethrows the original bounds exception. The
test checks stdout including a NUL and a supplementary character, exit
status and the source location on stderr.

`TestNativeExecution` builds executables for control flow, scalar boundary
cases, closures, aggregate snapshots, nested writes, borrowed ownership,
checked Variant conversions and large recursive frames. Each run uses a
fresh directory. The operation tests also check timeouts, output limits,
partial output and the one-line diagnostic protocol.
