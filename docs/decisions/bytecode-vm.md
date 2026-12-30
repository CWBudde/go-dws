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
