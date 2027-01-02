# go-dws

A port of [DWScript](https://github.com/EricGrange/DWScript) (Delphi Web Script) from Delphi to Go.

## Overview

go-dws is an in-progress port of the DWScript scripting language to Go, leveraging Go's modern language features and ecosystem. Full compatibility with DWScript is the goal, not the current state: the lexer, parser, semantic analyzer, and AST interpreter cover a substantial subset of the language, but many features are still incomplete. The measured per-category status is in [TEST_STATUS.md](testdata/fixtures/TEST_STATUS.md), the target in [docs/decisions/v1-compatibility-target.md](docs/decisions/v1-compatibility-target.md) and open work in [PLAN.md](PLAN.md).

**DWScript** is a full-featured Object Pascal-based scripting language featuring:

- Strong static typing with type inference
- Object-oriented programming (classes, interfaces, inheritance)
- Functions and procedures with nested scopes
- **Design by Contract** (preconditions, postconditions, `old` keyword)
- Operator overloading
- Exception handling
- Comprehensive built-in functions
- And much more...

## Project Status

🚧 **Work in Progress** - This project is under active development.

See [PLAN.md](PLAN.md) for open work and [TEST_STATUS.md](testdata/fixtures/TEST_STATUS.md) for current progress.

## 🚀 Try It Online - Web Playground

**Try DWScript right now in your browser!** No installation needed.

👉 **[Open the DWScript Playground](https://cwbudde.github.io/go-dws/)** 👈

The Web Playground features:

- **Monaco Editor** (VS Code's editor) with DWScript syntax highlighting
- **WebAssembly-powered execution** - Run DWScript code at native speeds in your browser
- **Interactive examples** - Fibonacci, Factorial, Classes, and more
- **Code sharing** - Share your code via URL
- **Auto-save** - Your code persists in localStorage
- **Light & Dark themes** - Choose your preferred editor theme

Perfect for learning DWScript, testing code snippets, or experimenting with the language!

**Quick Start:**

1. Visit the [playground](https://cwbudde.github.io/go-dws/)
2. Try one of the example programs from the dropdown
3. Click "Run" or press `Ctrl+Enter`
4. Read the output in the console when execution finishes.

For local development or running the playground offline, see [playground/README.md](playground/README.md).

## Installation

### Option 1: Use the Web Playground (Recommended for Quick Start)

No installation needed! Just visit **[https://cwbudde.github.io/go-dws/](https://cwbudde.github.io/go-dws/)** and start coding.

### Option 2: Install the CLI Tool

```bash
# Clone the repository
git clone https://github.com/cwbudde/go-dws.git
cd go-dws

# Build the CLI tool
go build -o bin/dwscript ./cmd/dwscript

# Run a DWScript program
./bin/dwscript run script.dws
```

### Option 3: Use as a Go Library

The module requires Go 1.24.0 or later. The preferred toolchain in
[`go.mod`](go.mod) is `go1.24.7`.

```bash
# Add to your Go project
go get github.com/cwbudde/go-dws/pkg/dwscript
```

Then import and use in your Go code:

```go
package main

import (
    "log"

    "github.com/cwbudde/go-dws/pkg/dwscript"
)

func main() {
    engine, err := dwscript.New()
    if err != nil {
        log.Fatal(err)
    }
    // The default engine writes directly to stdout.
    if _, err := engine.Eval(`PrintLn('Hello from Go!');`); err != nil {
        log.Fatal(err)
    }
}
```

## Usage

The CLI tool is functional for running DWScript programs with variables, expressions, control flow, and functions.

```bash
# Build the CLI tool
go build -o bin/dwscript ./cmd/dwscript

# Run a DWScript file
./bin/dwscript run script.dws

# Evaluate inline code
./bin/dwscript run -e "PrintLn('Hello, World!');"

# Parse and display AST (for debugging)
./bin/dwscript parse script.dws

# Diagnostics in the DWScript wire format (one message per line, no colors)
./bin/dwscript run --diagnostics=plain script.dws

# Check for DWScript restrictions on callbacks, lambdas and property writes
./bin/dwscript run --dwscript-compatibility --compile-only script.dws

# Resolve top-level include files from a shared directory
./bin/dwscript run --include-dir shared script.dws

# Predefine a conditional-compilation symbol for the script and imported units
./bin/dwscript run --define CONDITION script.dws

# Test-harness modes (imply --diagnostics=plain): compile without running, or wrap the
# output in DWScript's "Errors >>>>" / "Result >>>>" framing
./bin/dwscript run --compile-only --hints pedantic script.dws
./bin/dwscript run --test-envelope --hints pedantic script.dws

# Tokenize source code
./bin/dwscript lex script.dws

# Compile to bytecode (experimental — see note below)
./bin/dwscript compile script.dws

# Inspect verified SSA for the supported subset (writes script.ir)
./bin/dwscript compile --target ir script.dws

# Compile the checked subset to standalone JavaScript (experimental)
./bin/dwscript compile --target js script.dws
node script.js

# Compile the checked subset to WasmGC with its host (experimental, Node.js 22+)
./bin/dwscript compile --target wasm script.dws
node script.wasm.js

# Build a native executable on Linux/amd64 (experimental, Go and Clang)
./bin/dwscript compile --target llvm script.dws
./script.native

# Run precompiled bytecode
./bin/dwscript run script.dwc

# Show version
./bin/dwscript version
```

The [standalone JavaScript compiler](docs/guide/javascript.md#command-line)
accepts `--js-optimize`, `--js-inline-magics`, `--js-smart-link` and
`--js-obfuscate` independently with `--target js`. All four are off by default.

The [LLVM target](docs/decisions/compiler-backends.md#native-output)
requires Go and Clang to build. The resulting executable runs without
those tools. The experimental emitters handle a checked subset and report
unsupported constructs during compilation.

### Rendering trusted templates

```bash
./bin/dwscript run --template -e '<p><?pas=6*7?></p>'
# <p>42</p>
./bin/dwscript run --template page.html > rendered.html
```

In Go, use `engine.CompileTemplate(source, dwscript.TemplateOptions{})` and
`engine.Run(program)`. Both entry points execute server blocks on the AST
interpreter and leave generated JavaScript for the page. Expressions write raw
HTML. See the [template guide](docs/guide/templates.md) for escaping, includes,
browser bindings and the release profile.

### Formatting source files

Preview changes with `dwscript fmt -d script.dws`. Use `dwscript fmt -w script.dws`
to apply supported changes. The default `detailed` style uses two spaces.
Choose `--style compact` for minimal spacing, `--style multiline` for statement
breaks or `--style upstream` for the layout in DWScript's AutoFormat examples.

The upstream profile uses tabs and preserves literal spelling and optional
punctuation. To use spaces, pass `--indent=N` (1–16). An explicit `--tabs` or
`--tabs=false` takes precedence in either order. For example, running
`printf '%s' 'BeGiN PrintLn(1) END;' | dwscript fmt --style upstream --indent 2`
prints the following block.

```pascal
begin
  PrintLn(1)
end;
```

The formatter keeps comments, conditional branches and includes in place
without opening included files. All writes and all upstream previews, lists
and diffs [check the tokens and reparse the result](docs/guide/error-messages.md#formatter-refusals).
Plain previews in other styles can contain rewrites that write mode refuses.
See the [formatter profiles](docs/decisions/formatter-style-guide.md) for details.

| Command | When formatting differs | When unchanged |
| --- | --- | --- |
| `dwscript fmt -d` | Prints a unified diff and exits 1 | Silent, exits 0 |
| `dwscript fmt -l` | Prints the filename and exits 0 | Silent, exits 0 |

Without paths, both modes read standard input and use `<stdin>` as the filename.
With standard input, `-w` sends the result to standard output.
Errors go to stderr and cause a nonzero exit. With `-r`, the formatter continues
through the other `.dws` files, so a failed run can still update supported files.

### Bytecode Compilation (experimental)

The default runtime is the AST evaluator. The experimental VM compiles
checked source and imported units through verified SSA. In the 16-folder
backend suite, both live and reloaded bytecode matched **973 of 976** scored
scripts. These results include 960 executions and 13 compiler diagnostics.
See [VM coverage and limitations](docs/decisions/bytecode-vm.md#corpus-checks)
for the three mismatches, two unscored drivers and additional differences
observed outside that corpus.

In [five Go benchmarks](docs/decisions/bytecode-vm.md#performance), bytecode
compilation took 35% to 71% longer. The evaluator took 2.1 to 11.7 times as
long on repeated runs. Results depend on the script and machine.

```bash
./bin/dwscript run --bytecode script.dws
./bin/dwscript compile script.dws --disassemble
./bin/dwscript run script.dwc
```

**Recompile version 1 files from source.** The loader accepts DWC 2.0 and
validates a file before tracing or executing it. Only run trusted programs.
Remove `--skip-type-check` or `--type-check=false` when using bytecode.
In Go, use `dwscript.WithCompileMode(dwscript.CompileModeBytecode)` with
type checking enabled. Keep the AST evaluator for registered Go calls.
The [migration guide](docs/decisions/bytecode-vm.md#upgrading) covers flags
and embedding options.

### Execution Mode

Use the **AST interpreter** — the default and only fully-supported execution mode:

```bash
./bin/dwscript run script.dws
```

**Runtime notes**:

- Small sets (≤64 elements) use an optimized bitmask implementation.
- Primitive values (Integer, Float, Boolean) are pooled to reduce allocations.

### Quick Examples

**Hello World**:

```bash
./bin/dwscript run -e "PrintLn('Hello, World!');"
```

**Variables and Arithmetic**:

```bash
./bin/dwscript run -e "var x := 5; var y := 10; PrintLn('Sum: ', x + y);"
```

**Control Flow**:

```bash
./bin/dwscript run -e "for var i := 1 to 5 do PrintLn(i);"
```

**Functions**:

```bash
./bin/dwscript run -e "function Add(a, b: Integer): Integer; begin Result := a + b; end; begin PrintLn(Add(5, 3)); end."
```

**Contracts (Design by Contract)**:

```bash
./bin/dwscript run -e "function Divide(a, b: Float): Float; require b <> 0; begin Result := a / b; end; begin PrintLn(Divide(10.0, 2.0)); end."
```

## Configuration

### DWScript compatibility

Use `run --dwscript-compatibility` or pass `dwscript.WithDWScriptCompatibility(true)`
to the Go engine to check scripts and imported units against the
[DWScript rules for callbacks, lambdas and property assignments](docs/guide/dwscript-features.md).
Both fixture runners use these checks. Normal builds allow the go-dws extensions
by default. Keep type checking enabled for semantic diagnostics.

### Recursion Limits

go-dws protects against infinite recursion by limiting the maximum call stack depth. By default, the limit is set to **1024** (matching DWScript's default), but you can configure it:

**CLI Usage:**

```bash
# Run with custom recursion limit
./bin/dwscript run --max-recursion 2048 script.dws
```

**API Usage:**

```go
import "github.com/cwbudde/go-dws/pkg/dwscript"

engine, _ := dwscript.New(
    dwscript.WithMaxRecursionDepth(2048),
)
```

When the recursion limit is exceeded, the interpreter raises an `EScriptStackOverflow` exception, which can be caught using try/except:

```pascal
procedure DeepRecursion;
begin
    DeepRecursion;  // Infinite recursion
end;

begin
    try
        DeepRecursion;
    except
        on E: EScriptStackOverflow do
            PrintLn('Maximum recursion depth exceeded');
    end;
end.
```

### Compiler Hints & Warnings

DWScript is **case-insensitive**: identifiers, keywords, and member names resolve
regardless of case, so a program always compiles no matter how its identifiers are
cased. The compiler can, on request, report *informational* hints and warnings
(such as an identifier whose casing differs from its declaration). These are never
fatal and never change execution.

Use `--hints` to print them to **stderr** (program output on stdout is unaffected):

```bash
# Off by default — no hint/warning output
./bin/dwscript run script.dws

# Warnings + hints (deduplicated, sorted by source position)
./bin/dwscript run --hints normal script.dws     # warnings (deprecations, unreachable code, …)
./bin/dwscript run --hints pedantic script.dws    # also case-mismatch hints
```

Levels: `off` (default), `normal`, `strict`, `pedantic`. Example output:

```text
Hint: "printLn" does not match case of declaration ("PrintLn") [line: 3, column: 1]
```

## Embedding in Go Applications

go-dws can be used as a library to embed the DWScript interpreter in your Go applications:

```go
package main

import (
    "fmt"
    "log"

    "github.com/cwbudde/go-dws/pkg/dwscript"
)

func main() {
    // Capture this evaluation's output in result.Output.
    engine, err := dwscript.New(dwscript.WithOutput(nil))
    if err != nil {
        log.Fatal(err)
    }

    // Evaluate DWScript code
    result, err := engine.Eval(`
        var x: Integer := 42;
        PrintLn('The answer is ' + IntToStr(x));
    `)
    if err != nil {
        log.Fatal(err)
    }

    fmt.Print(result.Output) // "The answer is 42"
}
```

By default, the engine prints to stdout and leaves `Result.Output` empty.
Use `WithOutput(nil)` to capture text for each run, as above. Passing a
`*bytes.Buffer` appends to the buffer and returns only the current run's
text, including partial output on execution errors. The default AST
interpreter reports [failed writes](docs/guide/ffi.md#failed-writes) even
when the script handles the exception.

The Go API does not emit execution traces. You can omit the deprecated
[`WithTrace` option](docs/guide/ffi.md#execution-tracing). The CLI's
`--trace` flag operates independently.

Register Go functions and methods before compiling or evaluating scripts.
The default type checker validates calls against their Go signatures.
Before executing a type-checked program, `Run` checks that the engine
has compatible bindings. Try `go run ./examples/ffi` to see
[checked calls and error handling](examples/ffi/).

With the AST interpreter, goroutines can share a [configured engine](docs/guide/ffi.md#sharing-a-configured-engine).
Use a distinct program for each concurrent `Run`, or serialize access to a
shared program. Protect shared host state and writers, including buffers.
Call script callbacks synchronously during the host call.

Use `engine.CompileNamed(filename, source)` to compile source text with a
file's context. The compiler uses the supplied string for the main program,
sets `%MAINFILE%` and uses the file's directory for relative includes and
unit lookup. These reads use the host filesystem independently of
`WithPlatform`. Limit them with [source roots](docs/guide/host-capabilities.md#source-access-during-compilation).
`engine.Compile(source)` disables file includes in the main string. With
an explicit policy an active file include there is a compilation error.

To select unit directories explicitly, pass
`dwscript.WithUnitSearchPaths("./scripts", "./lib")` to `dwscript.New`.
This overrides the default unit directory and leaves include paths unchanged.
Both execution modes reuse the compiled dependencies and run unit
initialization and finalization on each call.

On the command line, `dwscript -I <dir>` (repeatable) adds unit search paths. The
full search order is:

1. the directory of the script being run — only when no `-I` flag is given, since
   an explicit `-I` list states the search order the caller wants
2. every `-I` directory, in the order given on the command line
3. the current directory (`.`)
4. every existing directory listed in the `DWSCRIPT_PATH` environment variable
   (separated by `:` on Unix, `;` on Windows)
5. the user library directory `~/.dwscript/lib`
6. the system library directories — `/usr/local/share/dwscript/lib` then
   `/usr/share/dwscript/lib` on Unix, `%ProgramData%\dwscript\lib` on Windows

Entries 3 to 6 are the defaults, and they are appended whether or not `-I` was
given. Directories that do not exist are skipped, and duplicates are removed.
Inline code passed with `-e` has no script directory, so it starts at entry 2.

### Filesystem access

**Native scripts can read and overwrite host files by default.** On Wasm
the default runtime filesystem is in memory. Files written through
`engine.FS()` or by scripts persist across runs on that engine. A second
Wasm engine starts with empty virtual files.

To start with no host grants and capture script output, use

```go
engine, err := dwscript.New(
    dwscript.WithCapabilities(dwscript.Capabilities{}),
    dwscript.WithOutput(nil),
)
```

Omitting `WithCapabilities` keeps the defaults. With a policy, grant
`SourceRoots` to read dependencies during compilation. Grant `ReadFiles`
for `LoadTextFromFile` or `WriteFiles` for `SaveTextToFile` during execution.
Each file grant covers the **whole runtime filesystem**. Use
`dwscript.WithPlatform(myPlatform)` to supply a filesystem that limits
paths. Source roots never limit runtime file paths.

The [host guide and runnable examples](docs/guide/host-capabilities.md)
also cover shared state, clock, sleep and registered Go functions.
`Run` uses the executing engine's grants even for a program compiled
elsewhere. A Go callback runs with the host's authority. The policy
does not govern generated code running outside the engine.

For [typed in-memory units](docs/guide/host-units.md), call
`Engine.RegisterUnit` before compilation. With an explicit policy, grant
the loaded units in `Capabilities.HostUnits`. Optional Go packages supply
[collections and builders](docs/guide/host-units.md#classes),
[in-memory ZIP and DEFLATE](docs/guide/host-units.md#in-memory-compression),
[INI documents](docs/guide/host-units.md#in-memory-ini-files),
[pure path operations](docs/guide/host-units.md#pure-path-operations),
[request headers](docs/guide/host-units.md#weblib-request),
[script reflection](docs/guide/host-units.md#script-reflection),
[complex numbers, vectors and arbitrary-precision integers](docs/guide/host-units.md#numeric-libraries),
[time series](docs/guide/host-units.md#time-series) and
[table columns](docs/guide/host-units.md#in-memory-tables).
These packages need no filesystem or network access. For
[in-memory JSON queries](docs/guide/json-type-mapping.md#in-memory-json-queries),
enable `dwscript.WithJSONQueries(true)` on the checked AST interpreter.
Run `just host-check` for the separate host comparisons.

`myPlatform` implements `platform.Platform` (`FS`, `Console`, `Now`, `Sleep`)
from `pkg/platform`; `pkg/platform/native` is the native implementation and
`pkg/platform/wasm` the WASM one. `engine.FS()` returns the filesystem in
force, defaulting to the build's platform. Date and time functions read
the platform clock. [`Sleep`](docs/guide/date-time.md#host-clocks-and-delays)
forwards positive delays to the platform and raises a script error if the
duration is too large.

For a private store that survives multiple runs, pass the same
`dwscript.ShareGlobalVars(myPlatform)` result to `WithPlatform` on each
engine that should share it. The store uses the host clock for expiration.
Without a policy the VM defaults to empty script globals each run and the
evaluator uses a process-wide store. With a policy, grant `SharedState`
for per-run storage or explicit sharing, and `Clock` for expiration.
Ordinary script variables always start fresh.

Under WASM a host can install a JavaScript-backed filesystem at runtime
through `init({fs})` or [`setFileSystem(fs)`](docs/wasm/API.md#setfilesystemfs).
`setFileSystem(null)` restores the original virtual files.

In AST mode, `dwscript.WithTypeCheck(false)` skips semantic checking. Execution resolves
structured type declarations as needed, including nested arrays and function pointers;
it does not enable semantic analysis implicitly. Public external-function signatures
continue to use strings.

## LSP & IDE Integration

go-dws provides a rich API designed for Language Server Protocol (LSP) implementations and IDE tooling:

- **Structured Errors**: Precise error positions with line, column, length, severity, and error codes
- **AST Access**: Complete Abstract Syntax Tree with position metadata on all nodes
- **Symbol Table**: Extract all symbols (variables, functions, classes) with type information
- **Parse-Only Mode**: Fast syntax checking without type checking (`Parse()` method)
- **Type Information**: Query type at any position in the source code

**LSP Server**: A complete DWScript Language Server is available at [github.com/cwbudde/go-dws-lsp](https://github.com/cwbudde/go-dws-lsp)

**Example - Structured Errors**:

```go
engine, _ := dwscript.New()
_, err := engine.Compile(`var x: Integer := "not a number";`)

if compileErr, ok := err.(*dwscript.CompileError); ok {
    for _, e := range compileErr.Errors {
        fmt.Printf("Line %d, Col %d: %s\n", e.Line, e.Column, e.Message)
    }
}
```

**Example - AST Traversal**:

```go
program, _ := engine.Compile(`function Add(a, b: Integer): Integer; ...`)

// Visit all function declarations
ast.Inspect(program.AST(), func(node ast.Node) bool {
    if fn, ok := node.(*ast.FunctionDecl); ok {
        fmt.Printf("Function: %s at line %d\n", fn.Name.Value, fn.Pos().Line)
    }
    return true
})
```

For complete API documentation, see [pkg.go.dev/github.com/cwbudde/go-dws/pkg/dwscript](https://pkg.go.dev/github.com/cwbudde/go-dws/pkg/dwscript).

### Example Programs

**Factorial Calculator** (`examples/factorial.dws`):

```pascal
function Factorial(n: Integer): Integer;
begin
    if n <= 1 then
        Result := 1
    else
        Result := n * Factorial(n - 1);
end;

begin
    PrintLn('Factorial(5) = ', Factorial(5));
    PrintLn('Factorial(10) = ', Factorial(10));
end.
```

Run it:

```bash
./bin/dwscript run examples/factorial.dws
```

**FizzBuzz** (`examples/fizzbuzz.dws`):

```pascal
begin
    for var i := 1 to 20 do
    begin
        if (i mod 15) = 0 then
            PrintLn('FizzBuzz')
        else if (i mod 3) = 0 then
            PrintLn('Fizz')
        else if (i mod 5) = 0 then
            PrintLn('Buzz')
        else
            PrintLn(i);
    end;
end.
```

**Object-Oriented Example** (`examples/oop.dws`):

```pascal
type
  TShape = class abstract
  protected
    FColor: Integer;
  public
    constructor Create(color: Integer);
    function GetColor: Integer; virtual;
    function GetArea: Float; virtual; abstract;
  end;

  TCircle = class(TShape)
  private
    FRadius: Float;
  public
    constructor Create(color: Integer; radius: Float);
    function GetArea: Float; override;
  end;

  TRectangle = class(TShape)
  private
    FWidth, FHeight: Float;
  public
    constructor Create(color: Integer; width, height: Float);
    function GetArea: Float; override;
  end;

implementation

constructor TShape.Create(color: Integer);
begin
  FColor := color;
end;

function TShape.GetColor: Integer;
begin
  Result := FColor;
end;

constructor TCircle.Create(color: Integer; radius: Float);
begin
  inherited Create(color);
  FRadius := radius;
end;

function TCircle.GetArea: Float;
begin
  Result := 3.14159 * FRadius * FRadius;
end;

constructor TRectangle.Create(color: Integer; width, height: Float);
begin
  inherited Create(color);
  FWidth := width;
  FHeight := height;
end;

function TRectangle.GetArea: Float;
begin
  Result := FWidth * FHeight;
end;

// Main program
var
  shapes: array[0..1] of TShape;
begin
  shapes[0] := TCircle.Create(255, 5.0);
  shapes[1] := TRectangle.Create(128, 10.0, 20.0);

  for var i := 0 to 1 do
  begin
    PrintLn('Shape color: ', shapes[i].GetColor);
    PrintLn('Shape area: ', shapes[i].GetArea);
  end;
end.
```

**Interface Example** (`examples/interfaces.dws`):

```pascal
type
  IDrawable = interface
    procedure Draw;
  end;

  IPrintable = interface
    function ToString: String;
  end;

  TDocument = class(IDrawable, IPrintable)
  private
    FTitle: String;
  public
    constructor Create(title: String);
    procedure Draw; virtual;
    function ToString: String; virtual;
  end;

implementation

constructor TDocument.Create(title: String);
begin
  FTitle := title;
end;

procedure TDocument.Draw;
begin
  PrintLn('Drawing: ', FTitle);
end;

function TDocument.ToString: String;
begin
  Result := 'Document: ' + FTitle;
end;

// Main program
var
  doc: TDocument;
  drawable: IDrawable;
  printable: IPrintable;
begin
  doc := TDocument.Create('My Document');

  // Use as object
  doc.Draw;

  // Cast to interfaces
  drawable := doc as IDrawable;
  drawable.Draw;

  printable := doc as IPrintable;
  PrintLn(printable.ToString);
end.
```

More examples available in the `testdata/` directory.

## Object-Oriented Programming Features

go-dws includes a complete implementation of DWScript's object-oriented programming capabilities:

### Classes

- **Declaration**: `type TClassName = class(TParent) ... end;`
- **Fields**: Private, protected, and public members
- **Methods**: Procedures and functions with `Self` reference
- **Constructors**: Standard `Create` method or custom constructors
- **Inheritance**: Single inheritance from parent classes
- **Visibility**: `public`, `protected`, and `private` access modifiers

### Advanced OOP Features

- **Virtual Methods**: Methods marked with `virtual` can be overridden
- **Method Override**: Use `override` keyword to replace parent implementation
- **Abstract Classes**: Classes marked `abstract` cannot be instantiated
- **Abstract Methods**: Virtual methods with no implementation (must be overridden)
- **Static Members**: Class-level fields (`class var`) and methods (`class function`/`class procedure`)
- **Polymorphism**: Dynamic method dispatch based on actual object type

### Interfaces

- **Declaration**: `type IInterfaceName = interface ... end;`
- **Inheritance**: Interfaces can inherit from other interfaces
- **Implementation**: Classes can implement multiple interfaces
- **Casting**: Safe casting between objects and interfaces using `as` operator
- **Type Checking**: Use `is` operator to check interface compatibility
- **Method Dispatch**: Polymorphic method calls through interface references

### External Integration

- **External Classes**: Declare classes implemented in Go runtime
- **External Interfaces**: Interface to external Go code
- **[Foreign Function Interface](docs/guide/ffi.md)**: Call registered Go functions and methods from scripts

For detailed documentation on OOP features, see:

- [Documentation index](docs/README.md)
- [Delphi-to-Go Mapping Guide](docs/decisions/delphi-to-go-mapping.md)
- [Interfaces Implementation Guide](docs/guide/interfaces-guide.md)

## Project Structure

```text
go-dws/
├── internal/
│   ├── lexer/          # Lexical analyzer (tokenizer)
│   ├── parser/         # Parser and AST builder
│   ├── ast/            # Abstract Syntax Tree node definitions
│   ├── types/          # Type system implementation
│   ├── semantic/       # Semantic analyzer
│   └── interp/         # Interpreter/runtime engine
├── pkg/
│   ├── dwscript/       # Public embedding API
│   ├── platform/       # Platform abstraction (native/WASM)
│   └── wasm/           # WebAssembly bridge code
├── cmd/
│   ├── dwscript/       # CLI application
│   └── dwscript-wasm/  # WASM entry point
├── playground/         # Web playground (Monaco Editor + WASM)
├── build/wasm/         # WASM build scripts and output
├── docs/               # Documentation
│   ├── wasm/          # WASM-specific docs (API.md, BUILD.md, PLAYGROUND.md)
│   ├── guide/         # Language feature guides
│   ├── architecture/  # How the code is structured (steady-state boundary, audits)
│   ├── decisions/     # ADRs and scope decisions
│   ├── history/       # Completed-work log and dated snapshots
│   └── archive/       # Superseded notes (not maintained)
├── testdata/           # Test scripts and data
│   ├── fixtures/      # Comprehensive test suite (~2,100 tests from original DWScript)
│   └── *.dws          # Custom test scripts
├── reference/          # DWScript original source (read-only reference)
├── PLAN.md             # Open work only (see docs/README.md for everything else)
└── goal.md             # High-level project goals and strategy
```

## Development Roadmap

For the current, measured per-category compatibility status see [TEST_STATUS.md](testdata/fixtures/TEST_STATUS.md); open work is in [PLAN.md](PLAN.md). A detailed graded review of the codebase is in [docs/history/CODEBASE_REVIEW_2026-07.md](docs/history/CODEBASE_REVIEW_2026-07.md).

## Design Philosophy

1. **Full Language Compatibility (goal)**: Faithfully reproduce DWScript syntax and semantics — the target the project is working toward, tracked by fixture pass rate against the [v1.0 compatibility target](docs/decisions/v1-compatibility-target.md)
2. **Incremental Development**: Each stage produces testable, working components
3. **Idiomatic Go**: Use Go best practices while honoring the original design
4. **Comprehensive Testing**: Mirror DWScript's extensive test suite
5. **Clear Documentation**: Maintain thorough docs for users and contributors

## Contributing

Contributions are welcome! This project is in very early stages.

### Getting Started

1. Read [PLAN.md](PLAN.md) for open work
2. Review the [reference/](reference/) directory for DWScript original source
3. Check open issues for tasks marked "good first issue"
4. Follow Go best practices and [write tests for all changes](CONTRIBUTING.md#regression-checks)

### Development Setup

```bash
# Clone the repository
git clone https://github.com/cwbudde/go-dws.git
cd go-dws

# Install dependencies
go mod download

# Run all tests
go test ./...

# Run comprehensive DWScript fixture tests (~2,100 tests)
go test -v ./internal/interp -run TestDWScriptFixtures

# Run specific test category
go test -v ./internal/interp -run TestDWScriptFixtures/SimpleScripts

# See testdata/fixtures/README.md for more test options

# Build CLI
go build ./cmd/dwscript
```

## Architecture

The compiler/interpreter follows a traditional architecture:

```text
Source Code → Lexer → Parser → AST → Semantic Analyzer → Interpreter
                                                            ↓
                                                         Output
```

### Multi-Platform Support

go-dws runs on multiple platforms:

**Native (Go):**

```text
CLI Tool (cmd/dwscript)
    ↓
DWScript Engine (pkg/dwscript)
    ↓
Native Platform (pkg/platform/native)
    ↓
OS (filesystem, console, etc.)
```

**WebAssembly (Browser):**

```text
Web Playground (playground/)
    ↓
Monaco Editor → JavaScript API (pkg/wasm/api.go)
                    ↓
            DWScript WASM Module
                    ↓
            WASM Platform (pkg/platform/wasm)
                    ↓
            Browser APIs (console.log, etc.)
```

The platform abstraction layer (`pkg/platform/`) enables DWScript to run seamlessly in both native Go environments and in the browser via WebAssembly, with identical language behavior.

### Future Optimizations

Planned enhancements may include:

- Reducing the [experimental VM](docs/decisions/bytecode-vm.md) execution and allocation costs
- JIT compilation (if feasible in Go)
- Additional platform targets (mobile, embedded)

## WebAssembly & Browser Support

go-dws compiles to WebAssembly, enabling it to run in any modern web browser at near-native speeds.

### Web Playground Features

The [DWScript Playground](https://cwbudde.github.io/go-dws/) provides:

- **Monaco Editor**: Full VS Code-style editor experience
  - Syntax highlighting for DWScript
  - Auto-indentation and code formatting
  - Find/replace, multi-cursor editing
  - Error markers for compilation errors
  - Minimap and line numbers

- **WASM Execution**: Run DWScript code in your browser
  - No server required - everything runs client-side
  - 50-80% of native Go performance
  - Instant feedback on code execution
  - Full access to DWScript language features

- **Developer Tools**:
  - 7 built-in example programs
  - URL-based code sharing (base64-encoded)
  - localStorage auto-save and restore
  - Light and dark themes
  - Keyboard shortcuts (Ctrl+Enter to run)
  - Split-pane UI with resizable panels

### Building for WebAssembly

Run `just wasm` from the repository root with Go 1.24 or later, Bash,
`just` and `bc` installed. The optional `just wasm-opt` build uses
Binaryen's `wasm-opt`. To serve the playground locally with Python 3, run

```bash
just wasm
python3 -m http.server 8080 --directory playground
```

Open [the local playground](http://localhost:8080/). See the
[WASM build guide](docs/wasm/BUILD.md) for all build options.

### JavaScript API

Serve `dwscript.wasm` and `wasm_exec.js` from `build/wasm/dist/` alongside
your HTML page. Load `<script src="wasm_exec.js"></script>` first, then
run the following code in a `<script type="module">` block.

```javascript
const go = new Go();
const { instance } = await WebAssembly.instantiateStreaming(
    fetch('dwscript.wasm'),
    go.importObject
);
go.run(instance);

const dws = new DWScript();
if (dws instanceof Error) throw dws;
try {
    await dws.init();
    const result = dws.eval(`
        var x: Integer := 42;
        PrintLn('The answer is ' + IntToStr(x));
    `);
    if (result instanceof Error) throw result;
    if (!result.success) throw result.error;
    console.log(result.output); // "The answer is 42\n"
} finally {
    dws.dispose();
}
```

For complete API documentation, see [docs/wasm/API.md](docs/wasm/API.md).

## License

**To be determined** - Pending review of DWScript's license and agreement with original author.

This project is a port/reimplementation and will respect the original DWScript license.

## Credits

- **Original DWScript**: [Eric Grange](https://github.com/EricGrange) and contributors
- **go-dws Port**: Christian Budde and contributors

## References

### DWScript Resources

- [DWScript Original Repository](https://github.com/EricGrange/DWScript)
- [DWScript Website](https://www.delphitools.info/dwscript/)

### go-dws Documentation

- [Open work (PLAN.md)](PLAN.md)
- [Project Goals](goal.md)

### Web Playground & WebAssembly

- [🚀 Try the Playground](https://cwbudde.github.io/go-dws/)
- [Playground Documentation](docs/wasm/PLAYGROUND.md)
- [JavaScript API Reference](docs/wasm/API.md)
- [WASM Build Guide](docs/wasm/BUILD.md)
- [Playground Quick Start](playground/README.md)

### Language Features

- [Contracts (Design by Contract)](docs/guide/contracts.md) - Preconditions, postconditions, and `old` keyword

### OOP Features

- [Documentation index](docs/README.md)
- [Delphi-to-Go Mapping Guide](docs/decisions/delphi-to-go-mapping.md)
- [Interfaces Implementation Guide](docs/guide/interfaces-guide.md)

## Contact

- GitHub Issues: [Report bugs or request features](https://github.com/cwbudde/go-dws/issues)

---

**Status**: 🚧 In Development - Not yet ready for production use

✅ **Web Playground**: [Try it now!](https://cwbudde.github.io/go-dws/) - Fully functional with WebAssembly execution
