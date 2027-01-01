# Experimental bytecode VM

## Migration contract

The experimental VM compiles checked source to DWC 2.0. The AST evaluator
remains the default and the reference for program behaviour. Its
[fixture results](../../testdata/fixtures/TEST_STATUS.md) measure the
evaluator alone. See the [VM results and limitations](#corpus-checks)
for the separate backend population.

```bash
dwscript run --bytecode script.dws
dwscript run --bytecode --trace script.dws
dwscript compile --target bytecode script.dws --disassemble -o script.dwc
dwscript run script.dwc
```

Both listing flags write to stderr. `--trace` lists the verified program
once before execution. It does not record every instruction as it runs.
A source or artifact error stops execution. An uncaught script error leaves
prior output intact and reports the fault location and available callers.

The [emitter](../../internal/bytecode/program.go) consumes
[verified SSA](compiler-backends.md#lowering-checked-programs) across the
CLI, Go API and backend harness. It checks every routine, including uncalled
ones. Each execution has fresh frames, slots, globals and random state.
The VM uses the shared runtime value model, builtin registry and compiled
storage and dispatch code. It never falls back to the AST evaluator.

In Go, select `dwscript.WithCompileMode(dwscript.CompileModeBytecode)`.
`Compile` eagerly checks and emits a reusable program. A bytecode engine
can also run an AST program compiled with type checking. It builds the VM
code once, using the original checked units. `Run` applies the executing
engine's platform, [service grants](../guide/host-capabilities.md#reusing-a-program),
recursion limit and output policy. Neither cached code nor a DWC file
carries runtime grants. Platform files and explicitly shared global
variables can persist between runs.

For a file-backed program, pass its text to `engine.CompileNamed(filename, source)`.
The filename sets `%MAINFILE%`, distinguishes the driver from a same-named
unit and roots relative includes. Compilation reads dependencies from the
host filesystem independently of the runtime platform. Use `Compile` for
unnamed source with main-file includes disabled. Neither route rereads
dependencies when a checked program is later lowered or executed.

To share `ReadGlobalVar` and `WriteGlobalVar` across engines, create
`shared := dwscript.ShareGlobalVars(host)` once and pass
`dwscript.WithPlatform(shared)` to each engine. Passing `nil` for `host`
wraps a new default platform. Each wrapper owns its store and uses the
wrapped clock for expiration. Scalar results keep their types, boxed nil
becomes Null, and JSON strings keep their decoded content. Other JSON
values are stored as compact JSON text. A store never holds a VM object.
With an explicit policy, grant `SharedState` to access the store and
`Clock` for expiring entries.

Use the AST evaluator for calls to Go functions and methods registered with
the embedding API. The VM rejects those calls during lowering. It also checks
for missing or changed bindings before execution, including a registration
that would shadow a builtin. Unused registrations do not prohibit compilation.

### Upgrading

| Surface | Version 1 | Version 2 |
| --- | --- | --- |
| `run` and `dwscript.New()` | AST by default | Unchanged |
| `run --bytecode`, `compile`, `compile --target bytecode` | Experimental AST-to-bytecode compiler | Checked SSA compiler |
| `compile -o`, `--disassemble`, `run --trace` | Write an artifact or display instructions on stderr | Same options, new instruction listing |
| `run file.dwc` | Reads 1.0 artifacts | Validate 2.0 artifacts before disassembly or execution |
| `--skip-type-check`, `--type-check=false` in VM mode | Skip semantic analysis | Reject explicitly. Remove these flags and fix reported source errors |
| `WithCompileMode(CompileModeBytecode)` | In-memory compilation, no unit assembly in the Go API | Checked compilation with unit resolution. Omit `WithTypeCheck(false)` |
| `WithOutput`, `WithTrace` | Per-run capture and forwarding, deprecated trace option has no effect | Preserve both contracts |
| Unit paths, compatibility diagnostics, platform and recursion limits | Vary by entry point | Resolve units during compilation, apply host settings at execution |

Version 2 rejects old files with a recompile instruction. Keep the original
source and unit dependencies. Run `dwscript compile --target bytecode app.dws -o app.dwc`
with the same unit paths, then `dwscript run app.dwc`. Rebuilding matters
because an old file may already contain an incorrect call. Renaming a file
or changing its header cannot recover the missing information. A failed
compilation must leave an existing destination intact. Only execute trusted
programs. Validation does not isolate a program from host services.

### Compatibility checks

- Preserve the observable results of the [record method](../../testdata/bytecode_vm_record_static.dws),
  [array](../../testdata/test_array_bytecode.dws) and
  [field initializer](../../testdata/test_field_initializers_bytecode.dws) examples.
  The two `test_math_medium_bytecode*.dws` examples already fail frontend
  checks on the AST and VM paths. Keep those diagnostics visible.
- Keep the scalar arithmetic, strings, short-circuiting, loops, bitwise
  operators and Boolean `is` cases from `TestVMParityBasic` and
  `TestVMParityIsExpressions` where the checked frontend accepts the input.
  The legacy parser-only test also accepts Integer operands for `is True`.
  Checked source reports `Object expected`. Retain the checked diagnostic.
  Check the CLI and API against independent
  expected outputs, including partial output on failure.
- Preserve `TestBytecodeUnitOrder`, source and include diagnostics, output
  alias checks and [Go capture behaviour](../../pkg/dwscript/output_test.go).
  `TestBytecodeUnsafeRoutineCalls` and `TestBytecodeVarArguments`
  compare exact results across the evaluator, VM, artifact and Go API.
  `TestBytecodeCheckedOnly` covers incompatible options.
- The [version 1 sample](../../cmd/dwscript/testdata/v1.dwc) prints 42 on
  version 1. Verify rejection with no script output on version 2. Keep the
  supported-version round trip independent of this sample.
- Check every [backend folder](compiler-backends.md#running-backend-fixtures)
  in memory and after reload against DWScript expectations. Require at least
  90% in each folder, with passing executions and diagnostics protected
  separately by name. Publish fair benchmarks only after these checks.

## Execution boundary

Production code under `internal/bytecode` receives a verified module or a
complete DWC file. The [dependency check](../../internal/bytecode/boundary_test.go)
keeps source handling out of the VM. The interpreter and VM share the
[runtime value types](../../internal/interp/runtime/) and
[builtin registry](../../internal/builtins/). The evaluator can supply a
current AST node for a diagnostic. The VM uses the instruction position.

The [compiled runtime](../../internal/backend/compiled/) provides typed
storage, dispatch, exception metadata and operations shared with LLVM.
[Platform selection](../../internal/hostplatform/) works without loading
the unit resolver, parser, semantic analyzer or evaluator. Run
`go list -deps ./internal/bytecode` to check transitive dependencies.

Unit declarations precede initialization. On exit, successfully initialized
units finalize in reverse dependency order before program, unit and static
variables release their references. Cleanup also covers partial declarations
and failed initializers. A unit section is a top-level scope. It contributes
no artificial frame to `GetStackTrace` or to the recursion limit. Faults that
escape a section identify its unit and stage, and script routine names in
traces retain their unit qualifier.

## DWC 2.0 format

The [writer](../../internal/bytecode/artifact.go) and [reader](../../internal/bytecode/load.go)
use little-endian integers with no padding. A word is an unsigned 32-bit integer.
A vector starts with a word containing its length. A string is a byte vector.
Positions are pairs of words giving one-based line and column, or two zeros for
a synthetic site. Signed 64-bit values use two's complement. The discriminants
for types, operations, regions and terminators are the byte values in the
[SSA model](../../internal/ir/model.go). Changing an existing wire value or
layout requires a format version change.

1. The eight header bytes are `44 57 43 00 02 00 00 00` (magic, major, minor,
   patch, reserved). Check the full header before decoding a table. Reject
   incompatible versions, unknown flags, truncation and trailing bytes.
2. Write the routine count, the user type vector, the vector of global type
   IDs, then each routine. Use declaration order throughout. The primitive
   types occupy IDs 1–7. User types start at 8. Routine, region and register
   IDs start at 1. Zero means absent. Globals, blocks, fields and dispatch
   slots start at 0. Routine 1 is the parameterless entry procedure.
3. A type has a kind byte, name, element, key, parent, return and destructor
   IDs, then signed 64-bit lower bound and length. Five vectors follow in
   order, holding parameter type IDs, fields (name and type), enum members
   (name and signed 64-bit ordinal), interfaces (type and indirect byte),
   and methods (signature ID, slot and target ID). A length of −1 denotes a
   dynamic array. Each class stores only its own declarations.
4. A routine starts with a flags byte (1 builtin, 2 abstract, 4 record method),
   source name, unit name, return ID, parameter count and register type vector.
   The parameters occupy the first registers. Next come the block and region
   counts, all regions (kind byte, handler block, parent region), all block
   headers (region, first phi register, phi count), then all block bodies.
5. A block body holds an instruction vector, terminator byte, result or test
   register, explicit raise position and edge vector. An edge contains its
   target block and the input register vector for that block's consecutive
   phi registers. Transfer them simultaneously. Branch edges are ordered
   true then false.
6. Each instruction contains an opcode byte, destination register, position,
   callee ID, index and operand register vector. The index selects a global,
   field or dispatch slot. Unused fields are zero. Constants append a tag byte
   and payload. Tag 0 is nil, 1 a Boolean byte (0 or 1), 2 a signed 64-bit
   integer, 3 the exact IEEE 754 binary64 bits and 4 a string.

Loading temporarily reconstructs the typed graph for verification. The loader
resolves every builtin against its full signature and links the same execution
tables as source compilation. Only immutable instructions and metadata survive.
The file contains no source text, host pointers or mutable execution state.
See `TestArtifactVersionTwoLayout` for the minimal encoding and
`TestArtifactOtherProcess` for a source-free reload with an imported routine.

### Validation and resource limits

The loader checks the header before reading the body and caps a file at 32 MiB.
Every count is checked against the remaining bytes before allocation. The whole
file shares a budget of 262,144 table entries, including nested fields, parameters,
registers, instructions, operands, regions, blocks, phis and edge transfers. The
[compiler limits](../../internal/bytecode/limits.go) also cap types and routines at
16,384 each, blocks at 16,384 per routine, operands at 4,096 per instruction and
the frame at 65,536 slots including the reserved slot and parallel-copy scratch.
Names allow up to 4,096 UTF-8 bytes and exclude control characters. Class chains,
inline layouts and nested exception handlers are limited to 256 levels.

The verifier checks definition order, use and dominance, types, call signatures,
branch and handler targets, dispatch and destructor declarations, and all builtin
bindings before returning a program. Only a successfully loaded program can be
listed or executed. This bounds decoding and verification. Executing a valid
program can still consume resources and use the host's granted services.

Run `go test ./internal/bytecode -run '^$' -fuzz '^FuzzLoad$' -fuzztime=2m -parallel=4`
to exercise arbitrary files and mutations inside valid modules. The fuzz target
checks byte-for-byte re-encoding and disassembly without executing fuzz inputs.

## Corpus checks

Run `go run ./cmd/backend-report --target bytecode --corpus --check` from the
repository root. The command checks all 16 folders twice, first in memory,
then after serializing and loading each program. Add `--list-fails` for the
individual differences. To inspect just the second pass, use
`--target bytecode-reload`. Each pass runs in fresh directories against the
DWScript expectations and must independently reach 90% in every folder.
Unsupported sources count as failures. Timeouts and invalid artifacts
invalidate the run.

The report command sets its local time zone to
[`Europe/Berlin`](../../testdata/fixtures/README.md#fixed-timezone)
before running either VM path. The four upstream date scripts that depend
on Central European time then use the same offsets as the interpreter and
other backends. Normal `dwscript` and Go API execution use the host zone.

Both paths matched **973 of 976** scored drivers in Phase 11. The
[shared floors](../../testdata/backend/bytecode/) protect all 978 driver names,
including 960 executions, 13 matching frontend diagnostics, three unmatched
scripts and two drivers without expectations. Each execution must remain an
execution and each diagnostic must continue to match. An unmatched script
can improve but must remain scored.

- `SimpleScripts` matched 440 of 443. `external.pas` declares an external
  routine that checked lowering rejects. `for_in_str.pas` and `for_in_str2.pas`
  expect UTF-16 code units during iteration where go-dws uses
  [Unicode code points](string-encoding.md).
- `BuildScripts` matched 36 executions and 13 diagnostics. `ImplUsesA.dws`
  and `InitFactoryMain.dws` have no corresponding `.txt` expectation and
  remain unscored under the shared fixture policy.
- All 14 other folders matched every scored driver. These results cover the
  backend corpus only. The interpreter compatibility report is separate.

### Differences outside the scored corpus

The shared compiler and the evaluator can produce different results on the
following inputs. These observations come from separate source comparisons.
They do not change the DWScript scores above.

| Input | AST evaluator | Bytecode VM |
| --- | --- | --- |
| Assign `s[Change()] := '-'` when `s` starts as `'abc'` and `Change` sets `s := 'xyz'` and returns 2 | Leaves `xyz` | Updates the new string to `x-z` |
| Pass `r.n` and `r` by reference. Replace the whole record with one containing 2, then write 42 through the first argument | Writes to the old field. The new record holds 2 | The address still refers to the same storage. The new record holds 42 |
| Pass `m['missing'].item.n` by reference and assign 42 through it, where `item` is a nested record | Leaves the map empty | Inserts the record with `n = 42` |
| A class helper property forwards a write through a nil instance to another class helper property that uses only class storage | Reports `Object not instantiated` | Calls the class accessor |
| Run a unit with a finalization section as the main file | Skips that section | Runs it on successful exit before imported units finalize |
| A program body and a unit finalizer both fail | Reports the finalizer error | Preserves the original error during unwinding |

For code that runs on both engines, evaluate side-effecting indices before
assignment, avoid overwriting the parent of a live field argument, and
initialize a missing map entry before passing a nested field by reference.
See the [storage model](compiler-backends.md) and the existing
[string assignment](../../internal/lower/operand_lifetime_test.go),
[helper](../../internal/lower/helpers_test.go) and
[unit](../../internal/lower/units_test.go) controls.

## Performance

The [benchmarks](../../pkg/dwscript/compile_mode_bench_test.go) cover five
small programs. Run from the repository root on an otherwise idle machine.

```bash
go test -count=1 -run '^TestCompileModeWorkloads$' ./pkg/dwscript
go test -run '^$' -bench '^BenchmarkCompileModes$' -benchmem -cpu=1 -benchtime=500ms -count=7 -timeout=30m ./pkg/dwscript
```

| Script | One execution | Expected line |
| --- | --- | ---: |
| Loops | Sum 1 through 1,000 in a counted loop | 500500 |
| Calls | Invoke a two-argument script function 200 times | 20100 |
| Strings | Format 200 integers, append two Unicode characters, copy and count characters | 591 |
| Collections | Append 128 integers to a dynamic array, then sum them with `for in` | 8256 |
| Objects | Create a derived counter and make 100 virtual calls through its base type | 10100 |

Before timing, the benchmark checks each result twice on the evaluator, VM
and reloaded VM. Each timed execution also checks success and the captured
line. Both engines use type checking and `WithOutput(nil)`. Engine construction
is outside the timer. Every `Run` initializes fresh execution state.

- **compile** measures `Engine.Compile` from source. Both modes parse and
  type-check. VM mode also lowers, verifies and emits the register program.
- **first** measures one `Engine.Run` on a freshly compiled program. The timer
  is stopped for each compilation. This measures a program's first execution
  in an existing process. Process startup and CLI overhead are excluded.
- **repeat** measures `Engine.Run` after one untimed run of the same compiled
  program. This includes per-run initialization and output capture.
- **encode** measures `MarshalBinary` on the prepared VM program.
  **load** measures `bytecode.Load` from memory, including verification and
  linking. These operations exclude disk I/O and script execution.

The tables report independent medians of seven samples per measurement at
[commit f5f88565](https://github.com/CWBudde/go-dws/commit/f5f885656d301df8908ceba8a959ae50d130c737)
on Linux/amd64, AMD Ryzen 5 4600H, Go 1.26.8, one logical processor
(`-cpu=1`). Time is in microseconds per operation. Bytes and allocation counts
are heap allocations per operation. The byte counts measure allocation traffic.

On this machine the VM took **35% to 71% more time to compile** than the
evaluator. The evaluator took 2.2 to 11.3 times as long for the first run
and **2.1 to 11.7 times as long** on repeated runs. The VM allocated fewer
bytes on every execution, but its counted loop made 8,750 allocations
compared with 4,428 on the evaluator.
A script that spends little time executing may never recover the extra
compilation cost. Measure the actual workload before choosing an engine.
These small programs do not establish production readiness. The VM remains
experimental pending a separate review.

### Go API results

| Script | Stage | AST µs | VM µs | AST bytes | VM bytes | AST allocs | VM allocs |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Loops | compile | 236.03 | 318.56 | 193,136 | 226,728 | 2,244 | 2,582 |
| Loops | first | 1,198.35 | 550.40 | 201,174 | 79,088 | 4,428 | 8,750 |
| Loops | repeat | 1,190.23 | 554.98 | 201,163 | 79,088 | 4,428 | 8,750 |
| Calls | compile | 304.89 | 413.59 | 219,504 | 268,552 | 2,438 | 2,907 |
| Calls | first | 2,198.15 | 348.85 | 561,396 | 92,072 | 12,444 | 4,361 |
| Calls | repeat | 2,281.22 | 332.65 | 561,384 | 92,072 | 12,444 | 4,361 |
| Strings | compile | 287.92 | 390.60 | 207,616 | 253,264 | 2,371 | 2,798 |
| Strings | first | 3,980.95 | 351.93 | 681,987 | 65,600 | 28,735 | 4,544 |
| Strings | repeat | 3,956.56 | 337.79 | 681,977 | 65,600 | 28,735 | 4,544 |
| Collections | compile | 297.02 | 492.31 | 206,752 | 303,656 | 2,322 | 3,266 |
| Collections | first | 1,507.02 | 241.35 | 274,683 | 49,520 | 7,316 | 2,842 |
| Collections | repeat | 1,456.76 | 220.83 | 274,672 | 49,512 | 7,316 | 2,842 |
| Objects | compile | 425.83 | 727.01 | 266,975 | 378,287 | 2,859 | 4,055 |
| Objects | first | 2,079.58 | 199.36 | 668,767 | 54,760 | 14,704 | 2,126 |
| Objects | repeat | 2,111.98 | 200.29 | 668,778 | 54,752 | 14,704 | 2,126 |

### DWC 2.0 results

| Script | Encode µs | Load µs | Encode bytes | Load bytes | Encode allocs | Load allocs |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Loops | 4.25 | 32.10 | 3,320 | 23,440 | 9 | 202 |
| Calls | 6.50 | 45.55 | 5,368 | 32,096 | 10 | 269 |
| Strings | 6.85 | 46.69 | 5,368 | 31,128 | 10 | 255 |
| Collections | 14.94 | 102.50 | 12,536 | 62,568 | 12 | 569 |
| Objects | 20.61 | 124.22 | 17,912 | 70,856 | 13 | 686 |

## Version 1 history

The [version 1 inventory](https://github.com/CWBudde/go-dws/blob/94960023/docs/decisions/bytecode-vm.md#version-1-inventory)
records the previous stack VM, its independent compiler, values, builtins
and format. Earlier compilers could discard a bare call, look up a routine
in the wrong constant pool, lose `var` writes and count UTF-8 bytes in
strings. The final version 1 compiler rejected some of those unsafe calls.
Its checks cannot repair existing files. DWC 2.0 always requires recompilation
of old artifacts, including the [version 1 control](../../cmd/dwscript/testdata/v1.dwc).

The archived [design](../archive/bytecode-vm-design.md),
[quick reference](../archive/bytecode-vm-quick-reference.md) and
[value experiments](../archive/bytecode-value-optimization.md) describe
the previous implementation.
