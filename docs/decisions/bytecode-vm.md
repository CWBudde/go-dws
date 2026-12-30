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
engine's platform, recursion limit and output policy. Platform files and
explicitly shared global variables can persist between runs.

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
