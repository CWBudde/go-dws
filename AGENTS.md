# Repository Guidelines

This file provides guidance for AI agents and developers working with code in this repository.

## Project Overview

go-dws is a Go port of DWScript (Delphi Web Script), a full-featured Object Pascal-based scripting language. The project aims for 100% language compatibility with the original DWScript while using idiomatic Go patterns.

## Common Commands

### Building

```bash
# Using just (recommended)
just build             # Build the CLI tool to bin/dwscript
just tidy              # Tidy dependencies
just clean             # Clean build artifacts

# Development workflows
just dev               # Format, lint, test, and build
just ci                # Run CI checks (lint + test with coverage)
just setup             # Full setup (tidy + install tools)

# Direct commands
go build ./cmd/dwscript  # Build the CLI tool
go install ./cmd/dwscript # Build and install globally
go mod tidy              # Tidy dependencies
```

### Testing

```bash
# Using just (recommended)
just test              # Run all tests
just test-verbose      # Run tests with verbose output
just test-coverage     # Run tests with coverage and generate HTML report
just test-unit         # Run tests with race detection (CI)

# Direct commands
go test ./...          # Run all tests
go test -v ./...       # Run tests with verbose output
go test ./lexer        # Run tests for a specific package
go test ./parser
go test ./ast

# Run tests with coverage
go test -cover ./...
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out

# Run a single test
go test -run TestLexer ./lexer
go test -run TestIntegerLiteral ./parser
```

### Linting

```bash
# Using just (recommended)
just lint              # Run golangci-lint
just lint-fix          # Fix linting issues automatically
just fmt               # Format code with go fmt and goimports
just check-fmt         # Check if code is formatted (CI)

# Direct commands
golangci-lint run      # Run golangci-lint (project uses .golangci.yml config)
golangci-lint run --fix # Fix issues automatically
go vet ./...           # Run standard Go vet
go fmt ./...           # Run standard Go formatter
```

### CLI Usage

```bash
# Using just (convenient shortcuts)
just lex testdata/hello.dws    # Tokenize a file
just parse testdata/hello.dws  # Parse and display AST
just run testdata/hello.dws    # Run a script

# Direct CLI commands
./bin/dwscript lex testdata/simple.dws
./bin/dwscript lex -e "var x: Integer := 42;"

# Parse and display AST
./bin/dwscript parse testdata/simple.dws
./bin/dwscript parse -e "3 + 5 * 2"

# Run a script (AST interpreter - default)
./bin/dwscript run script.dws

# Run checked code on the experimental DWC 2.0 VM
./bin/dwscript run --bytecode script.dws

# Show disassembled bytecode
./bin/dwscript run --bytecode --trace script.dws

# Compile to bytecode (.dwc file)
./bin/dwscript compile script.dws

# Compile with custom output file
./bin/dwscript compile script.dws -o output.dwc

# Run precompiled bytecode
./bin/dwscript run script.dwc

# Run with custom recursion limit (default: 1024)
./bin/dwscript run --max-recursion 2048 script.dws

# Diagnostics in the DWScript wire format (one message per line, no colors)
./bin/dwscript run --diagnostics=plain script.dws

# Test-harness modes (imply --diagnostics=plain): compile without running, or wrap the
# output in DWScript's "Errors >>>>" / "Result >>>>" framing
./bin/dwscript run --compile-only --hints pedantic script.dws
./bin/dwscript run --test-envelope --hints pedantic script.dws

# Show version
./bin/dwscript version
```

## Architecture Overview

### Pipeline

```plain
                                    ┌→ AST Interpreter → Output
                                    │
Source Code → Lexer → Parser → AST → Semantic Analyzer
                                    │
                                    └→ Verified SSA → Bytecode compiler → VM → Output
                                                                       (experimental)
```

### Package Structure

The project follows standard Go project layout with `cmd/`, `internal/`, and `pkg/` directories:

**cmd/** - Command-line applications

- `cmd/dwscript/` - CLI tool for running DWScript programs
  - `lex` command: Tokenize and display tokens
  - `parse` command: Parse and display AST
  - `run` command: Execute scripts (source or compiled bytecode)
  - `compile` command: Compile source to bytecode (.dwc files)
  - `version` command: Show version info

- `cmd/gen-visitor/` - Code generator for AST visitor pattern
  - Parses AST node definitions from `pkg/ast/*.go`
  - Generates `pkg/ast/visitor_generated.go` with type-safe walk functions
  - Features: type-aware field handling, embedded field support, custom traversal order
  - Run: `go run cmd/gen-visitor/main.go` or `go generate ./pkg/ast`

**internal/** - Private implementation (not importable by external projects)

- `internal/lexer/` - Tokenization
  - `lexer.go`: Main lexer implementation with `NextToken()` method
  - `token.go`: Token types and Position tracking
  - `token_type.go`: Complete enumeration of 150+ DWScript tokens
  - Handles case-insensitive keywords, hex/binary numbers, escaped strings

- `internal/parser/` - Parsing and AST construction
  - `parser.go`: Pratt parser with precedence climbing
  - Uses prefix/infix parse functions for extensibility
  - Precedence levels: LOWEST, ASSIGN, OR, AND, EQUALS, LESSGREATER, SUM, PRODUCT, PREFIX, CALL, INDEX, MEMBER

- `internal/ast/` - Abstract Syntax Tree node definitions
  - `ast.go`: Base Node, Expression, and Statement interfaces
  - `expressions.go`: Expression nodes (literals, binary/unary ops, identifiers)
  - `statements.go`: Statement nodes
  - All nodes implement `String()` for debugging and `TokenLiteral()` for error reporting

- `internal/semantic/` - Semantic analysis and type checking
  - `analyzer.go`: Type checker and semantic analyzer
  - `symbol_table.go`: Symbol table for scope management

- `internal/types/` - Type system implementation
  - Integer, Float, String, Boolean, Array, Record, Enum, Class types
  - Type checking and conversion

- `internal/interp/` - AST interpreter/runtime engine
  - **Interpreter** (`interpreter.go`): engine facade and bootstrap/orchestration shell
    - owns construction, engine-facing API, unit integration, and runtime orchestration
    - production entry should flow through the evaluator for AST execution
  - **Evaluator** (`evaluator/`): visitor-pattern execution core for AST semantics
    - owns expression, statement, declaration, call, property, and dispatch semantics
  - **Runtime** (`runtime/`): values, environment, execution context, call stack, and runtime metadata
  - **Type System** (`types/`): centralized registry for classes, records, interfaces, functions, and helpers
  - **Contracts** (`contracts/`): narrow neutral cross-package coordination types
  - See `docs/architecture/interp-evaluator-steady-state.md` for the current steady-state boundary
  - See `docs/history/progress-log-2026-09.md` for the completed shell cleanup and type-model consolidation

- `internal/bytecode/` - Experimental register VM for verified SSA
  - `program.go` emits typed register code from `internal/lower` output
  - `execute.go` and `calls.go` run fresh frames with shared runtime values
  - `registry.go` binds checked calls to the builtin registry and compiled runtime
  - `artifact.go`, `load.go` and `limits.go` write and validate DWC 2.0
  - `listing.go` disassembles verified programs
  - See [the VM decision](docs/decisions/bytecode-vm.md) for migration and coverage

- `internal/backend/compiled/` supplies storage and dispatch shared with LLVM
- `internal/hostplatform/` selects the default platform for both execution engines

- `internal/errors/` - Error handling utilities
  - Error formatting and reporting

**pkg/** - Public APIs (importable by external projects)

- `pkg/dwscript/` - High-level embedding API
  - `dwscript.go`: Engine, Program, Result types
  - `options.go`: Configuration options
  - Public API for embedding DWScript in Go applications
  - See [README.md](README.md) for usage examples

- `pkg/ast/` - Public AST types and utilities
  - Full AST node definitions (expressions, statements, declarations)
  - Visitor pattern implementation for tree traversal
  - Position tracking and type information support

- `pkg/token/` - Public token types
  - Token types, Position, and TokenType definitions
  - 150+ DWScript token constants
  - Case-insensitive keyword lookup utilities

- `pkg/ident/` - Case-insensitive identifier utilities
  - `Normalize()`: Canonical form for map keys
  - `Equal()`: Case-insensitive comparison (use instead of `strings.EqualFold`)
  - `HasPrefix()`, `HasSuffix()`: Case-insensitive prefix/suffix matching
  - `Contains()`, `Index()`: Case-insensitive slice operations
  - See "Case Insensitivity" in Development Guidelines for usage

- `pkg/platform/` - Platform abstraction layer (planned for Stage 10.15)
  - Abstracts filesystem, console, and platform-specific functionality
  - Enables native and WebAssembly builds with consistent behavior

- `pkg/wasm/` - WebAssembly support (planned for Stage 10.15)
  - JavaScript/Go interop
  - Browser API bindings

### Key Design Patterns

**Pratt Parser**: Used for expression parsing with operator precedence. Register prefix/infix parse functions for each token type that can start or continue an expression.

**AST Visitor Pattern**: The project uses a generated visitor pattern for tree traversal. The visitor code is automatically generated from AST node definitions, eliminating 83.6% of manually-written boilerplate code while maintaining zero runtime overhead.

**Visitor Code Generation**: The visitor generator (`cmd/gen-visitor/main.go`) parses all AST node definitions and generates `pkg/ast/visitor_generated.go`. Key features:

- **Type-aware field handling**: Only walks fields that are Node types (Expression, Statement, etc.). Primitive fields (strings, ints, bools) are automatically skipped. For example, `BinaryExpression.Operator` (string) is skipped, but `AddressOfExpression.Operator` (Expression) is walked.

- **Embedded base types**: A struct is recognised as a node when it embeds `BaseNode`. The generator skips embedded fields when collecting walkable children, because `BaseNode` holds no `Node` fields of its own — type information lives in `SemanticInfo`, not on the node — so an embedded base contributes no traversal code.

- **Helper type support**: Non-Node helper types like `Parameter`, `CaseBranch`, `ExceptClause` get their own walk functions that are called by the main walker.

- **Custom traversal order**: Support for `ast:"order:N"` tags to control the order of field traversal.

To regenerate the visitor after modifying AST nodes:
```bash
go run cmd/gen-visitor/main.go
# or
go generate ./pkg/ast
```

**Interpreter Architecture Guardrails**:

- `ExecutionContext` is the canonical owner of per-run mutable state.
- Production bootstrap is centralized in `internal/interp/new.go`.
- `internal/interp` must not import `internal/interp/evaluator` outside construction and tests.
- New AST execution semantics belong in `internal/interp/evaluator`, not in new `Interpreter.eval*` helpers.
- When touching old interpreter-side evaluators in `internal/interp`, assume they may be residual migration code. Prefer deleting or migrating them into evaluator-owned paths rather than fixing them in place unless the helper is still a deliberate engine-shell responsibility.
- Runtime metadata should prefer typed runtime structures over AST-shaped compatibility maps where possible.

**Symbol Tables**: Will use nested scope chain for variable/function resolution (Stage 5).

## Development Guidelines

### DWScript Language Specifics

**Case Insensitivity**: DWScript is a case-insensitive language. All identifiers, keywords, type names, and member names are compared without regard to case.

Use the `pkg/ident` package for all case-insensitive identifier operations:

```go
import "github.com/cwbudde/go-dws/pkg/ident"

// Comparing identifiers (preferred over strings.EqualFold)
if ident.Equal(name1, name2) { ... }

// Normalizing for map keys
variables[ident.Normalize("MyVar")] = value

// Case-insensitive prefix/suffix matching
if ident.HasPrefix(typeName, "array") { ... }
if ident.HasSuffix(typeName, "Type") { ... }

// Slice operations
if ident.Contains(keywords, name) { ... }
idx := ident.Index(items, name)
```

**Important**: Avoid direct `strings.ToLower()` or `strings.EqualFold()` calls - use the `ident` helpers instead for consistency.

**Operators**:

- Assignment: `:=` (not `=`)
- Equality: `=` (not `==`)
- Inequality: `<>`
- Integer division: `div` (keyword, not operator)
- Modulo: `mod` (keyword)
- Boolean: `and`, `or`, `xor`, `not` (keywords)
- Compound: `+=`, `-=`, `*=`, `/=`

**Comments**:

- Block: `{ ... }` or `(* ... *)`
- Line: `// ...`

**String Literals**:

- Single or double quotes
- Escape quotes by doubling: `'it''s'` → `it's`
- Multi-line strings: double-quoted, `'''` triple-apostrophe and `#'...'` strings may span lines
  (the latter two lose their common indentation); a single-quoted string may not

**Number Literals**:

- Integers: `42`, `-5`
- Hex: `$FF` or `0xFF`
- Binary: `%1010`
- Floats: `3.14`, `1.0e10`

### Testing Philosophy

The project maintains high test coverage (>90% for lexer, >80% for parser) and includes the complete DWScript test suite (~2,100 tests in `testdata/fixtures/`). When adding features:

1. Write tests first using the [regression checks](CONTRIBUTING.md#regression-checks)
2. Test both success and error cases
3. Include edge cases (empty input, malformed syntax, boundary values)
4. Use table-driven tests for multiple similar cases
5. Run fixture tests to verify compatibility with original DWScript
6. Update `testdata/fixtures/TEST_STATUS.md` as tests pass

Keep build caches and temporary files off the project drive.

**Running Fixture Tests**:

```bash
# Run all fixture tests
go test -v ./internal/interp -run TestDWScriptFixtures

# Run specific category
go test -v ./internal/interp -run TestDWScriptFixtures/SimpleScripts

# See testdata/fixtures/README.md for more options
```

Use Go's `testing` package and favor table-driven tests to mirror DWScript scenarios. Place fixture scripts in `testdata/<feature>` and load them with `os.ReadFile` to keep tests data-driven. Name test files `*_test.go` and keep coverage above the current baseline when touching lexer or parser logic.

### Error Handling

- Parser accumulates errors (doesn't stop at first error)
- All errors include line:column position information
- Use `addError()` and `peekError()` methods in parser
- Lexer marks illegal tokens with `ILLEGAL` type

### Code Style

Follow idiomatic Go style:

- Tabs for indentation
- `UpperCamelCase` for exported symbols
- `lowerCamelCase` for internals
- `TestName_Subject` for test functions
- Run `gofmt` (or `go fmt ./...`) before committing
- Import blocks grouped with `goimports` conventions
- Comprehensive GoDoc comments on all exported types/functions
- Keep functions focused and small
- Prefer explicit error handling over panics

Lexer and parser tokens use the `TokenKind` and `NewToken` patterns established in `lexer/token.go`—mirror existing naming when extending enums or node types. Keep package-specific helper files in the same directory to avoid circular imports.

## Implementation Roadmap (PLAN.md)

When implementing new stages/tasks:

- Create AST nodes first
- Extend parser with new syntax
- Consider semantic analysis needs
- Implement runtime support (interpreter & bytecode VM)
- Add comprehensive tests
- Update CLI if applicable
- Record what shipped in `docs/history/progress-log-<date>.md` and update the relevant `docs/guide/` page
- Check the closed task in `PLAN.md`; remove the checklist once its whole group closes

Before large refactors, add the affected items to `PLAN.md`. New work must meet the acceptance rules in `docs/decisions/v1-compatibility-target.md`. When an item is closed by a passing fixture, record what shipped in `docs/history/progress-log-<date>.md` and check it in `PLAN.md` (with a link to the PR); checked tasks stay visible while their group is open and are deleted when the whole group closes; ratchet `testdata/fixtures/baselines.json` with `just fixture-update`.

## Important Files

- `PLAN.md`: Open work only (open groups keep their checked tasks for progress tracking), ordered by what unblocks what
- `docs/decisions/v1-compatibility-target.md`: The compatibility target, scope and acceptance rules for new work
- `goal.md`: Detailed strategy and rationale for the port
- `README.md`: User-facing documentation
- `CONTRIBUTING.md`: Contribution guidelines
- `docs/README.md`: Documentation index (guides, architecture, decisions, history, archive)

## Reference Material

- Original DWScript source: `reference/dwscript-original/` (for reference only)
- DWScript language reference: https://www.delphitools.info/dwscript/
- Test scripts: `testdata/*.dws` (custom test scripts)
- Comprehensive test suite: `testdata/fixtures/` (~2,100 tests from original DWScript)
  - See `testdata/fixtures/README.md` for test structure and usage
  - See `testdata/fixtures/TEST_STATUS.md` for current pass/fail status

## Commit & Pull Request Guidelines

Commits follow a Conventional Commit style seen in history (`feat(parser): ...`, `fix: ...`, `docs: ...`). Keep them focused, include relevant stage or task identifiers from `PLAN.md` when applicable, and document behavioral changes in the message body.

PRs should:

- Summarize the change set
- List manual or automated tests (copy the `go test` command you ran)
- Link any tracked issues or plan tasks
- Attach CLI output or screenshots if the user-facing behavior changes

## Documentation & Planning

Revise `docs/` or `README.md` when interfaces, flags, or directory layout shift. Small tooling tips belong in the `docs/` directory, while high-level strategy updates go to `goal.md`; keep each artifact synchronized.

## Notes for Future Development

**Simulating Delphi Features in Go**: Since Go lacks classes, inheritance, and method overloading:

- Use ClassInfo structs for class metadata
- ObjectInstance structs with field maps for instances
- Method tables for dynamic dispatch and overriding
- Type checking at semantic analysis phase (Stage 6)

**Memory Management**: Go's GC handles cleanup; no manual reference counting needed like Delphi.

**Performance**. The AST evaluator is the only production engine. The bytecode VM is experimental. See [the VM decision](docs/decisions/bytecode-vm.md) for measured coverage and benchmark scope.
