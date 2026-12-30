# Experimental bytecode VM

## Migration contract

Phase 11 replaces the version 1 compiler and VM. The public commands still
use version 1 until the replacement passes the compatibility checks below.
The AST evaluator remains the default and the reference for program
behaviour. Its [fixture results](../../testdata/fixtures/TEST_STATUS.md)
measure the evaluator alone.

The new compiler takes a checked frontend result through
[lowering](compiler-backends.md#lowering-checked-programs) and verified SSA.
One emitter serves CLI execution, saved files, backend measurements and
the Go API. It must reject unsupported constructs during compilation,
including in uncalled functions. VM execution must never invoke the
evaluator to run the source. Keep execution state separate from immutable
code. Use the shared runtime value model and builtin registry.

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

### Compatibility checks before switching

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
  Replace temporary rejections in `TestBytecodeUnsafeRoutineCalls` and
  `TestBytecodeVarArguments` with exact results only when the replacement
  implements those calls. Keep an explicit unchecked-mode rejection test.
- The [version 1 sample](../../cmd/dwscript/testdata/v1.dwc) prints 42 on
  version 1. Verify rejection with no script output on version 2. Keep the
  supported-version round trip independent of this sample.
- Check every [backend folder](compiler-backends.md#running-backend-fixtures)
  in memory and after reload against DWScript expectations. Require at least
  90% in each folder, with passing executions and diagnostics protected
  separately by name. Publish fair benchmarks only after these checks.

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

## Version 1 inventory

`internal/bytecode` is about 12,900 non-test lines across 21 files (plus about 17,000 lines of tests):

| Area | Files |
|---|---|
| Compiler | `compiler_core.go`, `compiler_statements.go`, `compiler_expressions.go`, `compiler_functions.go`, `optimizer.go` |
| Bytecode format | `bytecode.go` (32-bit instructions: 8-bit opcode, 24 bits of operands; constant pools; line info), `instruction.go` |
| VM | `vm_core.go`, `vm_exec.go`, `vm_ops.go`, `vm_calls.go`, `vm_stack.go`, `runtime_error.go` |
| Forked builtins | `vm_builtins*.go`, `builtins.go` (about 2,600 lines) |
| Tooling | `disasm.go`, `serializer.go` (`.dwc` files) |

Two design choices make it a fork rather than a backend:

- It has its own tagged-union `Value`, `ObjectInstance`, and `Closure` types instead of the `internal/interp/runtime` value model.
- It reimplements builtins by hand and does not import `internal/builtins` (which registers about 241 functions).

The `.dwc` container is a small binary format: an 8-byte header (`DWC\0`, major/minor/patch, reserved) followed by the chunk name, local count, instructions, constants, line info, exception-handler table, and helper metadata. The serializer enforces semantic versioning (major must match; older minor versions load on newer VMs). Only nil, bool, int64, float64, string, function objects, and builtin references can appear in the constant pool.

## What it cannot do

Verified on 2026-09-06 with `dwscript run --bytecode -e ...`:

- `for` statements: `bytecode compile error: unsupported statement type *ast.ForStatement`.
- `case` statements: `unsupported statement type *ast.CaseStatement`.
- Classes: a `TA.Create` call fails with `unknown identifier "TA"`.
- Local function declarations: `local function declarations are not supported yet` (`compiler_statements.go:439`).
- Constructors with arguments: `constructors with arguments are not supported in bytecode yet` (`compiler_expressions.go:444`).

The compiler handles 18 of the 44 statement node types in `pkg/ast`; the evaluator's dispatch handles 35. Interfaces, virtual methods, external functions, and most of the OOP surface are absent.

Additional compiler checks (2026-12-25, PLAN 7.16) reject two forms
that previously produced incorrect bytecode. A bare named routine
statement could load the procedure and discard it without calling it.
The same applied to bare builtins, methods and routine variables; the
last two are only recognized where type checking recorded a type.
A direct call to a user routine inside another routine could use an
index from the enclosing chunk's constant pool. These checks apply to
the main source and imports. The VM, opcodes and artifact format are
unchanged. Existing `.dwc` files bypass source checks.

## Performance

There is no verified speedup. The "5 to 6 times faster" figure that older documents quoted came from a benchmark that re-bootstrapped the whole interpreter (`runner.New(nil)`) inside the interpreter-side loop, which manufactured the ratio. A fair comparison on the subset of programs the VM can run showed roughly 2.4x, and that excludes compile time. See `docs/history/CODEBASE_REVIEW_2026-07.md`, section 4.6.

Do not cite a speed figure for the VM until it runs the fixture corpus.

## How to use it anyway

Only for experiments. Expect compile errors on ordinary programs.

```bash
dwscript run --bytecode script.dws              # execute via the VM
dwscript run --bytecode --trace script.dws      # print the disassembly while running
dwscript compile script.dws                     # write script.dwc
dwscript compile script.dws -o out.dwc          # custom output path
dwscript compile script.dws --disassemble       # also show the bytecode
dwscript compile script.dws --skip-type-check   # skip semantic analysis
dwscript run script.dwc                         # run a precompiled file
```

Library API:

```go
engine, _ := dwscript.New(dwscript.WithCompileMode(dwscript.CompileModeBytecode))
```

Tests: `go test ./internal/bytecode` passes; `TestVMParity` covers the subset the VM supports.

## Public surfaces that still expose it

- `cmd/dwscript run --bytecode` (`cmd/dwscript/cmd/run.go`)
- the `dwscript compile` subcommand (`cmd/dwscript/cmd/compile.go`)
- `pkg/dwscript.CompileModeBytecode` and `WithCompileMode` (`pkg/dwscript/options.go`, `dwscript.go`)

Their help text and godoc mark them as experimental. They must not be presented as a production mode.

## Design history

The original design documents are archived and describe the intended instruction set and value layout, not the current state:

- [`../archive/bytecode-vm-design.md`](../archive/bytecode-vm-design.md)
- [`../archive/bytecode-vm-quick-reference.md`](../archive/bytecode-vm-quick-reference.md)
- [`../archive/bytecode-value-optimization.md`](../archive/bytecode-value-optimization.md)

## Version 1 reference arguments

The version 1 compiler rejects routines and lambdas with `var` parameters,
including imported implementations and unchecked compilation. It copies
arguments into local slots, which can silently lose writes. Existing
`.dwc` files bypass source checks. Recompile from source and run affected
programs on the AST evaluator.
