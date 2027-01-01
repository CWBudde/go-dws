# Contributing to go-dws

Thank you for your interest in contributing to go-dws! This document provides guidelines and instructions for contributing.

## Getting Started

1. **Read the documentation**
   - [PLAN.md](PLAN.md) - Open work
   - [goal.md](goal.md) - High-level project goals
   - [README.md](README.md) - Project overview

2. **Study the reference**
   - Review the original DWScript source in `reference/dwscript-original/`
   - Understand the language features and semantics

3. **Set up your development environment**
   ```bash
   git clone https://github.com/cwbudde/go-dws.git
   cd go-dws
   go mod download
   ```

## Development Workflow

### 1. Choose a Task

- Check [PLAN.md](PLAN.md) for open tasks and [docs/decisions/v1-compatibility-target.md](docs/decisions/v1-compatibility-target.md) for the acceptance rules
- Look for issues labeled "good first issue" or "help wanted"
- Coordinate with maintainers to avoid duplicate work

### 2. Create a Branch

```bash
git checkout -b feature/your-feature-name
# or
git checkout -b fix/bug-description
```

### 3. Make Your Changes

- Follow the project structure and package organization
- Write idiomatic Go code
- Add comprehensive tests for all new functionality
- Update documentation as needed

### 4. Test Your Changes

Start with the [regression checks](#regression-checks) for the behaviour you are changing.

```bash
# Run tests
go test ./...

# Run tests with race detector
go test -race ./...

# Run tests with coverage
go test -coverprofile=coverage.txt ./...

# Check formatting
gofmt -s -w .

# Run linter
golangci-lint run

# Run vet
go vet ./...
```

### 5. Commit Your Changes

Use clear, descriptive commit messages:

```
Add lexer support for hex literals

- Implement hex number parsing ($FF format)
- Add tests for various hex patterns
- Update lexer documentation

Relates to PLAN.md <task ID>
```

### 6. Submit a Pull Request

- Push your branch to your fork
- Create a pull request against the `main` branch
- Fill out the PR template completely
- Reference any related issues

## Code Style Guidelines

### Go Style

- Follow [Effective Go](https://golang.org/doc/effective_go.html)
- Use `gofmt` and `goimports` for formatting
- Follow [Go Code Review Comments](https://github.com/golang/go/wiki/CodeReviewComments)
- Write clear, self-documenting code with appropriate comments

### Documentation

- Add GoDoc comments for all exported types, functions, and methods
- Use complete sentences in comments
- Provide usage examples where helpful

### Testing

- Write table-driven tests where appropriate
- Test both success and error cases
- Use descriptive test names: `TestLexer_HexLiterals`
- Aim for >85% code coverage

### Error Handling

- Always handle errors explicitly
- Provide context in error messages
- Use `fmt.Errorf` with `%w` for error wrapping

## Project Structure

```
go-dws/
├── cmd/            # Command-line applications
│   └── dwscript/   # CLI tool
├── internal/       # Private implementation
│   ├── lexer/      # Tokenization
│   ├── parser/     # Parsing and AST building
│   ├── ast/        # Internal AST
│   ├── types/      # Type system
│   ├── interp/     # AST Interpreter
│   ├── bytecode/   # Bytecode VM
│   └── semantic/   # Semantic analysis
├── pkg/            # Public APIs
│   ├── ast/        # Public AST types
│   ├── token/      # Public token types
│   └── dwscript/   # Embedding API
├── testdata/       # Test scripts
├── docs/           # Documentation
└── reference/      # Original DWScript (read-only)
```

## Parser-Specific Guidelines

If you're working on the parser, please read these additional resources:

### Required Reading

1. **[docs/architecture/token-cursor.md](docs/architecture/token-cursor.md)** - Token cursor navigation and parser architecture
2. **[AGENTS.md](AGENTS.md)** - Parser design (Pratt parser, precedence levels) and code style
3. **[docs/README.md](docs/README.md)** - Documentation index (guides, architecture notes, decisions)

### Parser Conventions

**PRE/POST Documentation**: All parse functions must document token consumption:

```go
// parseIfStatement parses an if-then-else statement.
// Syntax: if <condition> then <statement> [else <statement>]
// PRE: curToken is IF
// POST: curToken is last token of consequence or alternative statement
func (p *Parser) parseIfStatement() *ast.IfStatement {
    // Implementation
}
```

**Block Context**: Track block context for better error messages:

```go
func (p *Parser) parseWhileStatement() *ast.WhileStatement {
    p.pushBlockContext("while", p.curToken.Pos)
    defer p.popBlockContext()

    // Parse...
}
```

**Error Recovery**: Use synchronization for robust error handling:

```go
if !p.expectPeek(lexer.THEN) {
    p.addErrorWithContext("expected 'then'", ErrMissingThen)
    p.synchronize([]lexer.TokenType{lexer.THEN, lexer.ELSE, lexer.END})
    if !p.curTokenIs(lexer.THEN) {
        return nil
    }
}
```

**Position Tracking**: Always set EndPos on AST nodes:

```go
stmt := &ast.IfStatement{
    BaseNode: ast.BaseNode{Token: p.curToken},
    // ... parse fields
}
stmt.EndPos = stmt.Consequence.End()
```

### Parser Testing Requirements

- **Coverage**: Aim for >80% coverage (>90% for new code)
- **Table-driven tests**: Use for similar test cases
- **Error cases**: Test error recovery and synchronization
- **Edge cases**: Empty, nested, malformed input
- **Integration**: Test interaction with other constructs

Example test structure:

```go
func TestParseWhileStatement(t *testing.T) {
    tests := []struct {
        name    string
        input   string
        want    string
        wantErr bool
    }{
        {
            name:  "simple while loop",
            input: "while x > 0 do x := x - 1;",
            want:  "while (x > 0) (x := (x - 1))",
        },
        {
            name:    "missing do keyword",
            input:   "while x > 0 x := x - 1;",
            wantErr: true,
        },
    }
    // ... test implementation
}
```

## Testing Strategy

### Regression checks

1. Reproduce the problem in a named test in the owning package. Use the same
   public compiler, runtime, formatter or host API as the report. Include a passing
   control. Run `go test -count=1 -run '^TestName$' ./path/to/package` with the
   actual test name and package, and record the result before changing the code.
   If the suspected defect does not reproduce, keep the control and document the finding.
2. Fix the owning implementation, respecting the
   [evaluator boundaries](docs/architecture/interp-evaluator-steady-state.md).
   Rerun the focused test and affected packages. Check successful and rejected
   inputs, including exact output, diagnostics, side effects and exit status where relevant.
3. For language changes, compare the failing filenames in both runners before and
   after the fix. Run these commands from the repository root.

   ```bash
   just fixture-check
   FIXTURE_LIST_FAILS=1 go test -count=1 -v ./internal/interp -run '^TestDWScriptFixtures$'
   just fixture-report --in-scope --list-fails
   ```

   Compare the same [in-scope suites](docs/decisions/v1-compatibility-target.md#target)
   and keep [intentional divergences](docs/decisions/known-divergences.md) visible.
   Use `just fixture-update` only for confirmed stable gains or
   [intentional coverage changes](testdata/fixtures/README.md#registering-a-suite-or-changing-coverage).
4. Update affected examples, GoDoc and guides in the same change. Record the
   result in [history](docs/history/). For planned work, link the PR beside the
   checked task in [PLAN.md](PLAN.md) and retire the checklist when the group closes.

For [optional host libraries](docs/guide/host-units.md), run `just host-check`
and `go test -count=1 -race ./pkg/dwscript ./internal/testutil/hosttest`.
Keep the source inventory, required per-library counts and planned phases
in sync. Test each installation through the public embedding API with
network and host files disabled. Never count a support unit as a driver.

For [backend comparisons](docs/decisions/compiler-backends.md#running-backend-fixtures),
use the AST evaluator as the language reference. If it is wrong, pin the intended
result in a regression and fix the evaluator before using it to check generated code.
Share applicable [operation cases](internal/testutil/equivalence/cases.go) across
the Go API, CLI and compiler targets.

For integer width and bounds changes, run the reproducer on Linux with
`CGO_ENABLED=0` on both `GOARCH=386` and `GOARCH=amd64`. Compare the results
using identical fixtures, expectations and pass thresholds.

For concurrency changes, run the CI race checks with `just test-unit`. For the
[WASM interpreter bridge](docs/wasm/BUILD.md#go-and-nodejs-integration-tests),
run `just wasm-test-unit` and `just wasm-smoke`.

For [standalone JavaScript](docs/guide/javascript.md#regression-checks),
run `just js-profile-check` with Node.js 22 on `PATH`. It checks all nine
upstream rows and compares each set of execution options with the production
control. Use `go run ./cmd/backend-report --target js --js-profile
CompilationNormal --corpus --check` for one compile-only row without Node.

For [template filters](testdata/fixtures/README.md#template-filter-checks),
install the pinned test dependencies once with `just filter-setup`. Run
`just filter-check` with Node.js 22 on `PATH`. The command runs trusted
fixtures in Chromium and requires a result for each driver in each profile.
The ordinary Go suite runs the HTML and compile-only tests without a browser.

### Unit Tests

- Place tests in `*_test.go` files in the same package
- Test individual functions and methods
- Mock dependencies where appropriate

### Integration Tests

Install Node.js on `PATH` for the CLI, JavaScript backend and full test suites.
CI uses Node.js 22. The Go compiler can build the CLI without Node.

Run `go test -count=1 ./cmd/dwscript` to exercise the CLI. The package builds
one temporary executable per test process. Use `testCLI` in new integration
tests and leave `bin/dwscript` untouched. Formatter subprocesses re-enter
the test binary so that `go test -race` also instruments their CLI path.

- Test complete workflows (lex → parse → execute)
- Use real DWScript programs from `testdata/`
- Compare outputs with expected results

### Formatter checks

Run the [formatter profiles](docs/decisions/formatter-style-guide.md) and
the upstream compatibility checks from the repository root.

```bash
go test -count=1 ./pkg/printer ./cmd/dwscript/cmd ./cmd/dwscript
go test -count=1 -v -run '^TestAutoFormat' ./internal/interp
```

The CLI tests write to temporary copies. Keep the upstream `.fmt.pas`
expectations unchanged. The corpus test executes only inventoried fixtures
and checks each accepted file twice. Report a newly refused file by name
and investigate the cause before changing the allowed refusals.

### Pascal outline checks

Run `just codedom-check` for changes to source spans, the raw scanner,
the outline parser or the [Pascal outline comparisons](docs/guide/pascal-outlines.md#running-the-checks).
The full run checks the names of all 23 verbose pairs, 46 compact assertions
and 870 parse-only inputs. Use the guide's Go subtest commands to inspect
a single tree or reproduce an error. Keep these results separate from the
interpreter scores and run the [formatter checks](#formatter-checks) too.

### Bounded fuzz tests

Ordinary `go test` runs the deterministic seeds. For mutation testing,
run each target separately from the repository root.

```bash
go test -run '^$' -fuzz '^FuzzLexerRanges$' -fuzztime=30s ./internal/lexer
go test -run '^$' -fuzz '^FuzzFormatRoundTrip$' -fuzztime=30s ./cmd/dwscript/cmd
go test -run '^$' -fuzz '^FuzzCollectionBounds$' -fuzztime=30s ./internal/interp/evaluator
go test -run '^$' -fuzz '^FuzzJSONNumbers$' -fuzztime=30s ./internal/jsonvalue
go test -run '^$' -fuzz '^FuzzGenericNesting$' -fuzztime=30s ./internal/generics
```

Use `-parallel=2` on resource-constrained hosts. The lexer and recursive
generic cases send a bounded input to a fresh test process with a five-second
timeout and a 64 MiB soft Go memory limit. Their child processes do not feed
coverage back to the fuzz worker. Include explicit seeds for new scanner
branches and recursion patterns. Other cases run directly in the fuzz worker.

Keep generated programs small and never execute them. The formatter tests
all four profiles using fixed syntax with up to 96 bytes of text. Additional
upstream cases vary nested calls, handlers, case labels, arrays, conditional
expressions, lambdas and directives at fixed depth. The lexer accepts up to 1 KiB
with fixed in-memory includes and the generic tests cap expansion depth
and name size. The collection target calls operations on small fixed
values. JSON input is limited to 256 bytes of number-like text.
Replay a failure with the command Go prints, then retain the minimized
input in `testdata/fuzz` or as a named regression or `f.Add` seed.

### Reference Tests

- Port tests from DWScript's test suite when possible
- Ensure behavior matches original implementation

## Incremental Development

This project follows an incremental development approach:

1. Each stage builds on previous stages
2. All features are tested thoroughly before moving forward
3. Maintain backward compatibility within stages
4. Don't break existing tests when adding features

## Communication

- **Issues**: Report bugs, request features, ask questions
- **Pull Requests**: Propose code changes
- **Discussions**: General discussions about design and architecture

## Code Review Process

1. Automated checks must pass (CI, tests, linters)
2. At least one maintainer review required
3. Address review feedback promptly
4. Maintain a collaborative and respectful tone

## Release Process

Releases follow [Semantic Versioning](https://semver.org/):

- **0.x.y**: Pre-1.0 development releases
- **1.0.0**: First stable release (after Stage 6 completion)
- **Patch (x.y.Z)**: Bug fixes only
- **Minor (x.Y.0)**: New features, backward compatible
- **Major (X.0.0)**: Breaking changes

## License

By contributing, you agree that your contributions will be licensed under the same license as the project (TBD - pending original DWScript license review).

## Questions?

Don't hesitate to ask! Open an issue or discussion if you need help.

## Recognition

Contributors will be acknowledged in:
- README.md contributors section
- Release notes
- Git commit history

Thank you for contributing to go-dws! 🎉
