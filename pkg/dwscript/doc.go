// Package dwscript provides a high-level API for embedding the DWScript interpreter
// in Go applications.
//
// DWScript is a full-featured Object Pascal-based scripting language, originally
// written in Delphi. The default engine checks types during compilation and
// runs scripts with the AST interpreter.
//
// # Basic Usage
//
// The simplest way to use dwscript is with the Eval method:
//
//	engine, err := dwscript.New(dwscript.WithOutput(nil))
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	result, err := engine.Eval(`
//	    var x: Integer := 42;
//	    PrintLn('The answer is ' + IntToStr(x));
//	`)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Print(result.Output) // The answer is 42
//
// # Script Output
//
// By default, Print and PrintLn write to os.Stdout and [Result.Output] is
// empty. Use [WithOutput] with nil to capture output without forwarding it.
// Pass a *bytes.Buffer to append to it and also capture each call's output
// separately. Other writers receive the output without capture. Use
// io.Discard to discard it.
//
// [Engine.Run] and [Engine.Eval] return a nil result for errors before
// execution, including compile errors. If execution fails, even during unit
// initialization or finalization, they return an error and a result with
// Success false. Output still holds any text captured during that call.
// The AST interpreter reports the first write error even when the script
// catches the exception. Use errors.Is to check the underlying cause.
//
// # Compiling and Running
//
// [Engine.Compile] accepts unnamed source. Use [Engine.CompileNamed] with a
// file path to enable relative file includes and script-relative unit lookup.
// The compiler reads dependencies from the host filesystem. [WithPlatform]
// supplies runtime services. Use [WithCapabilities] to grant source roots
// and runtime operations separately.
//
// Use [Engine.CompileTemplate] to process trusted templates on the AST
// interpreter. Expressions write raw HTML. Page scripts are emitted as
// JavaScript for the browser. Ordinary scripts never enable these filters.
//
// For better performance when running the same script multiple times,
// compile once and run many times:
//
//	engine, _ := dwscript.New(dwscript.WithOutput(nil))
//
//	// Compile once
//	program, err := engine.Compile(`
//	    function Fibonacci(n: Integer): Integer;
//	    begin
//	        if n <= 1 then
//	            Result := n
//	        else
//	            Result := Fibonacci(n-1) + Fibonacci(n-2);
//	    end;
//	    PrintLn(IntToStr(Fibonacci(10)));
//	`)
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	// Run many times
//	for i := 0; i < 10; i++ {
//	    result, err := engine.Run(program)
//	    if err != nil {
//	        log.Fatal(err)
//	    }
//	    fmt.Print(result.Output)
//	}
//
// # Structured Errors
//
// The package provides structured error information with precise position data,
// perfect for IDE integration and error reporting:
//
//	engine, _ := dwscript.New()
//	_, err := engine.Compile(`
//	    var x: Integer := "not a number"; // Type error
//	`)
//
//	if compileErr, ok := err.(*dwscript.CompileError); ok {
//	    for _, e := range compileErr.Errors {
//	        fmt.Printf("Error at line %d, column %d: %s\n",
//	            e.Line, e.Column, e.Message)
//	        fmt.Printf("  Severity: %s, Code: %s\n", e.Severity, e.Code)
//	    }
//	}
//
// All positions use 1-based line and column numbering, matching most editors
// and IDEs. The Length field indicates the span of the error in characters.
//
// # AST Access
//
// Access the Abstract Syntax Tree for advanced use cases like code analysis,
// refactoring tools, or custom linters:
//
//	program, _ := engine.Compile(`
//	    var x: Integer := 42;
//	    if x > 0 then
//	        PrintLn('positive');
//	`)
//
//	// Get the AST
//	tree := program.AST()
//
//	// Traverse using the visitor pattern
//	ast.Inspect(tree, func(node ast.Node) bool {
//	    if fn, ok := node.(*ast.FunctionDecl); ok {
//	        fmt.Printf("Found function: %s at line %d\n",
//	            fn.Name.Value, fn.Pos().Line)
//	    }
//	    return true // continue traversal
//	})
//
// All AST nodes include both Pos() and End() methods that return precise
// position information for the entire node span.
//
// # Symbol Information
//
// Extract symbol table information for features like autocomplete, go-to-definition,
// and hover information:
//
//	program, _ := engine.Compile(`
//	    var count: Integer := 0;
//
//	    function Increment(): Integer;
//	    begin
//	        count := count + 1;
//	        Result := count;
//	    end;
//	`)
//
//	// Get all symbols
//	symbols := program.Symbols()
//	for _, sym := range symbols {
//	    fmt.Printf("%s (%s): %s at line %d\n",
//	        sym.Name, sym.Kind, sym.Type, sym.Position.Line)
//	}
//
// # Type Information
//
// Query type information at specific positions in the code:
//
//	program, _ := engine.Compile(`
//	    var x: Integer := 42;
//	    var y := x + 10;
//	`)
//
//	// Get type at position (line 2, column 5)
//	pos := token.Position{Line: 2, Column: 5}
//	if typeStr, ok := program.TypeAt(pos); ok {
//	    fmt.Printf("Type at position: %s\n", typeStr) // "Integer"
//	}
//
// # Parse-Only Mode
//
// For LSP servers and IDEs that need fast syntax checking without full
// type checking, use the Parse method:
//
//	engine, _ := dwscript.New()
//
//	// Parse without type checking (faster)
//	tree, err := engine.Parse(`
//	    var x: Integer := 42;
//	    if x > 0 then
//	        PrintLn('positive');
//	`)
//
//	if err != nil {
//	    // Only syntax errors, no type errors
//	    if compileErr, ok := err.(*dwscript.CompileError); ok {
//	        for _, e := range compileErr.Errors {
//	            fmt.Printf("Syntax error: %s\n", e.Message)
//	        }
//	    }
//	}
//
//	// AST is still available even if there were errors
//	if tree != nil {
//	    // Use for syntax highlighting, outline view, etc.
//	}
//
// # LSP Integration
//
// This package is designed to support Language Server Protocol (LSP) implementations.
// For a complete LSP server implementation, see: https://github.com/cwbudde/go-dws-lsp
//
// Key features for LSP support:
//   - Structured errors with precise position information
//   - Fast parse-only mode (Parse method)
//   - Complete AST access with position metadata
//   - Symbol table extraction
//   - Type information at position
//   - Visitor pattern for AST traversal
//
// # Configuration Options
//
// Without a policy, native scripts have access to the host filesystem
// and Wasm scripts have an engine-local virtual filesystem. To start
// with no host services and capture output, use
//
//	engine, err := dwscript.New(
//	    dwscript.WithCapabilities(dwscript.Capabilities{}),
//	    dwscript.WithOutput(nil),
//	)
//
// [Capabilities] governs the compilation and execution steps performed by
// this engine. Compiled programs keep their inputs. Reusing them on another
// engine applies that engine's runtime grants. A Go function registered and
// allowed by the host can use any resource available to the process.
//
// [WithPlatform] supplies the script filesystem, clock and sleeper.
// Wrap a platform with [ShareGlobalVars] to share a private global-variable
// store across runs or engines. Use the same wrapper for each engine.
// [WithTrace] is deprecated. Neither execution mode emits a trace through
// the Go API. The CLI handles its own --trace flag.
//
// Configure the engine with functional options:
//
//	engine, _ := dwscript.New(
//	    dwscript.WithMaxRecursionDepth(2048),
//	    dwscript.WithOutput(os.Stdout), // Forward to stdout (the default)
//	    dwscript.WithTypeCheck(true), // Enable type checking
//	    dwscript.WithCompileMode(dwscript.CompileModeBytecode), // Use bytecode VM (experimental)
//	)
//
// [CompileModeBytecode] uses verified SSA and supports a subset of DWScript.
// It requires type checking. The experimental VM matched 973 of 976 scored
// backend scripts, including 13 compiler diagnostics. The default evaluator
// has a separate fixture suite. Use [CompileModeAST] for registered Go calls.
// On five [benchmark programs] the VM compiled more slowly and ran faster.
// Measure both costs on your workload before selecting a mode.
//
// # Foreign Function Interface (FFI)
//
// Register Go functions before compiling or evaluating a script. By
// default, the compiler checks calls against the registered signatures.
// For type-checked programs, [Engine.Run] verifies that the executing
// engine has compatible bindings before running any script code.
//
//	engine, err := dwscript.New()
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	err = engine.RegisterFunction("GoAdd", func(a, b int64) int64 {
//	    return a + b
//	})
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	_, err = engine.Eval(`
//	    var x := GoAdd(10, 32);
//	    PrintLn(IntToStr(x)); // Writes 42 to stdout
//	`)
//	if err != nil {
//	    log.Fatal(err)
//	}
//
// # Position Coordinate System
//
// All position information uses 1-based indexing for both lines and columns:
//   - Line numbers start at 1 (not 0)
//   - Column numbers start at 1 (not 0)
//   - This matches most text editors and IDEs
//
// Example positions for the string "var x := 42;":
//   - 'v' is at Line: 1, Column: 1
//   - 'x' is at Line: 1, Column: 5
//   - '4' is at Line: 1, Column: 10
//
// # Error Codes and Severity
//
// Structured errors include severity levels:
//   - SeverityError: Compilation errors that prevent execution
//   - SeverityWarning: Warnings that don't prevent execution
//   - SeverityInfo: Informational messages
//   - SeverityHint: Suggestions for code improvement
//
// Common error codes:
//   - "E001": Syntax error
//   - "E002": Type mismatch
//   - "E003": Undefined variable
//   - "W001": Unused variable
//   - "W002": Deprecated feature
//
// # Thread Safety
//
// With the default AST interpreter, goroutines can share a configured [Engine]
// for Parse, Compile, CompileNamed, Eval and Run. Each Eval compiles a separate program.
// Use a distinct [Program] for each concurrent Run. Serialize access to a
// shared Program, including AST inspection, Symbols and TypeAt. Synchronize
// access to a shared [Result] if any caller modifies it.
//
// Finish [Engine.RegisterFunction], [Engine.RegisterMethod] and
// [Engine.SetOutput] before starting concurrent work. Serialize configuration
// changes with each other and with engine use. A custom [Option] must not
// retain the *Options pointer or mutate shared configuration later through
// aliases, including slices supplied by the option.
// [WithUnitSearchPaths] copies the paths when [New] applies the option.
//
// WithOutput(nil) captures output separately for each execution. Shared
// writers must support concurrent writes, which may interleave. Serialize
// calls that share a *bytes.Buffer and any other access to that buffer.
// The host must synchronize mutable state shared by platform services,
// registered functions and method receivers. Invoke script callbacks
// synchronously in the calling goroutine during the host call. Do not
// retain them.
//
// Each Run starts with fresh ordinary unit variables, even after a failed
// run. Host state and the evaluator's process-wide GlobalVar and PrivateVar
// stores can persist across executions. By default bytecode uses a fresh
// global-variable store per run.
//
// # Compatibility
//
// This implementation aims for 100% compatibility with the original DWScript
// language specification. See https://www.delphitools.info/dwscript/ for
// the complete language reference.
//
// The module requires Go 1.24.0 or later. Its preferred toolchain is
// go1.24.7.
//
// [benchmark programs]: https://github.com/CWBudde/go-dws/blob/main/docs/decisions/bytecode-vm.md#performance
package dwscript
