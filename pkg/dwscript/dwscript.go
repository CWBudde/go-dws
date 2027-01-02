package dwscript

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/cwbudde/go-dws/internal/bytecode"
	"github.com/cwbudde/go-dws/internal/filter"
	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/hostplatform"
	"github.com/cwbudde/go-dws/internal/interp"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/lower"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/internal/sourcefs"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/internal/units"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/platform"
)

// Engine is the main entry point for the DWScript interpreter.
// It provides a high-level API for compiling and executing DWScript programs.
type Engine struct {
	hostSources       units.HostSources
	hostUnits         map[string]map[string]interp.ExternalFunctionWrapper
	access            *hostplatform.Access
	sources           *sourcefs.Roots
	externalFunctions *interp.ExternalFunctionRegistry
	options           Options
}

// New creates a new DWScript engine with the given options.
// Without [WithPlatform], each engine gets its own default platform.
// On WASM its in-memory files persist across runs of that engine.
func New(opts ...Option) (*Engine, error) {
	options := defaultOptions()
	for _, opt := range opts {
		if err := opt(&options); err != nil {
			return nil, fmt.Errorf("failed to apply option: %w", err)
		}
	}
	engine := &Engine{options: options, externalFunctions: interp.NewExternalFunctionRegistry()}
	if err := engine.configureCapabilities(); err != nil {
		return nil, err
	}
	if engine.options.JSONQueries && !engine.options.TypeCheck {
		return nil, errors.New("JSON queries require type checking, remove WithTypeCheck(false)")
	}
	if engine.options.CompileMode == CompileModeBytecode && !engine.options.TypeCheck {
		return nil, errors.New("bytecode requires type checking, remove WithTypeCheck(false)")
	}
	if engine.options.Platform == nil {
		engine.options.Platform = hostplatform.Default()
	}

	return engine, nil
}

// Compile compiles an unnamed string into a reusable [Program]. File
// includes in the main source are disabled. Use [Engine.CompileNamed]
// when the source has a path.
func (e *Engine) Compile(source string) (*Program, error) {
	return e.CompileNamed("", source)
}

// CompileNamed compiles the supplied source using filename for %MAINFILE%,
// relative includes and unit lookup. It does not read the main file. A path
// enables includes from the host filesystem during compilation, independent
// of [WithPlatform]. Use [WithCapabilities] to limit all source dependencies.
// With a policy, relative names start at the first granted root and file
// includes in unnamed or display sources such as "<eval>" are errors.
// Without one, such includes are ignored.
//
// Unless [WithUnitSearchPaths] specifies directories, unit lookup uses the
// source directory when permitted, followed by any granted source roots.
// Dependencies are resolved once. The returned program can run after the
// source files are removed.
func (e *Engine) CompileNamed(filename, source string) (*Program, error) {
	return e.CompileWithDiagnostics(filename, source, nil)
}

// Diagnostic contains the source location, structured error and the compiler's
// complete single-line message for one diagnostic.
type Diagnostic struct {
	Filename string
	Rendered string
	Error
}

// CompileWithDiagnostics is like [Engine.CompileNamed]. It calls report in
// source diagnostic order, including warnings and hints on successful builds.
// A nil callback discards these notifications. Run never replays them.
func (e *Engine) CompileWithDiagnostics(filename, source string, report func(Diagnostic)) (*Program, error) {
	opts := e.compileOptions(filename)
	result := frontend.CompileWithOptions(source, opts)
	reportDiagnostics(result, report)
	return e.program(result, opts, false)
}

func reportDiagnostics(result *frontend.Result, report func(Diagnostic)) {
	if report != nil {
		for _, d := range result.Diagnostics {
			report(Diagnostic{Filename: d.SourceFile(), Rendered: d.Render(), Error: *publicDiagnostic(d)})
		}
	}
}

func (e *Engine) sourceOptions(filename string) frontend.Options {
	opts := frontend.OptionsForFile(filename)
	opts.DWScriptCompatibility = e.options.DWScriptCompatibility
	opts.JSONQueries = e.options.JSONQueries
	if e.access != nil {
		opts.SourceRoots = e.sources
		opts.IncludeDir = e.sources.Anchor(opts.IncludeDir)
		opts.MacroClock = func() (time.Time, error) { return e.access.ReadClock(e.options.Platform) }
	}
	return opts
}

func (e *Engine) compileOptions(filename string) frontend.Options {
	opts := e.sourceOptions(filename)
	opts.HostCalls = make(map[*ast.Identifier]*types.FunctionType)
	opts.HintsLevel = semantic.HintsLevelPedantic
	opts.SkipTypeCheck = !e.options.TypeCheck
	opts.UnitSearchPaths = e.options.UnitSearchPaths
	opts.HostFunctions = e.externalFunctions.FunctionTypes()
	opts.HostUnits = e.hostSources
	return opts
}

func (e *Engine) program(result *frontend.Result, opts frontend.Options, template bool) (*Program, error) {
	if result.HasFatalDiagnostics() || template && result.SemanticAttempted && !result.SemanticSuccessful {
		return nil, compileErrorFromFrontend(result)
	}

	// The lazy bytecode compiler also retains result until its first use.
	if result.UnitRegistry != nil {
		result.UnitRegistry.Seal()
	}
	program := &Program{
		template:     template,
		hostCalls:    opts.HostCalls,
		ast:          result.Program,
		unitRegistry: result.UnitRegistry,
		analyzer:     result.Analyzer,
		semanticInfo: result.SemanticInfo,
	}
	if result.UnitRegistry != nil && len(e.hostUnits) > 0 {
		program.hostUnits = result.UnitRegistry.HostUnits()
	}
	if !template && result.SemanticSuccessful && result.SemanticAttempted {
		// AST callers can pass a checked program to another engine. Cache the
		// immutable module, never the first engine's settings or mutable state.
		program.bytecode = sync.OnceValues(func() (*bytecode.Program, error) {
			module, err := lower.Lower(result)
			if err != nil {
				return nil, newBytecodeCompileError(err)
			}
			code, err := bytecode.Compile(module)
			if err != nil {
				return nil, newBytecodeCompileError(err)
			}
			return code, nil
		})
	}
	if e.options.CompileMode == CompileModeBytecode {
		if _, err := program.checkedBytecode(); err != nil {
			return nil, err
		}
	}
	return program, nil
}

// Parse parses the given DWScript source code and returns the AST without
// performing semantic analysis or type checking.
//
// This method is designed for use cases where you need the AST quickly,
// such as in Language Server Protocol (LSP) implementations, code formatters,
// syntax highlighters, or other editor tooling. It provides:
//
//   - Fast parsing without expensive semantic checks
//   - Best-effort AST construction (returns partial AST even with syntax errors)
//   - Structured syntax error information for diagnostics
//
// Unlike Compile(), Parse() will return a (potentially partial) AST even when
// syntax errors are present. This allows editors to provide features like
// syntax highlighting, code folding, and outline views even for invalid code.
//
// The returned AST should not be used for execution, as it has not been
// type-checked and may be incomplete. Use Compile() instead if you need to
// execute the code.
//
// Example usage in an LSP server:
//
//	engine, _ := dwscript.New()
//	tree, errs := engine.Parse(documentText)
//
//	// Tree is available even if there are errors
//	// Provide syntax highlighting based on the AST
//	highlightCode(tree)
//
//	// Report syntax errors to the editor
//	if errs != nil {
//	    if compileErr, ok := errs.(*dwscript.CompileError); ok {
//	        for _, err := range compileErr.Errors {
//	            reportDiagnostic(err.Line, err.Column, err.Message)
//	        }
//	    }
//	}
func (e *Engine) Parse(source string) (*ast.Program, error) {
	result := frontend.ParseWithOptions(source, e.sourceOptions(""))
	program := result.Program

	// Always return the AST (even if there are errors)
	// This is the key difference from Compile() - best-effort parsing

	// If there are parse errors, convert them to structured errors
	if result.HasFatalDiagnosticsInPhase(frontend.PhaseParsing) {
		// Return both the partial AST and the errors
		// This allows editors to work with incomplete code
		return program, compileErrorFromFrontend(result)
	}

	// No errors - return the complete AST
	return program, nil
}

func compileErrorFromFrontend(result *frontend.Result) *CompileError {
	errors := make([]*Error, 0, len(result.Diagnostics))
	for _, diag := range result.Diagnostics {
		errors = append(errors, publicDiagnostic(diag))
	}

	stage := "parsing"
	if result.HasFatalDiagnosticsInPhase(frontend.PhaseParsing) {
		stage = "parsing"
	} else if result.HasFatalDiagnosticsInPhase(frontend.PhaseSemantic) {
		stage = "type checking"
	}

	return &CompileError{
		Stage:  stage,
		Errors: errors,
	}
}

func publicDiagnostic(diag frontend.Diagnostic) *Error {
	return NewError(diag.Message, diag.Line, diag.Column, diag.Length, severityFromFrontend(diag.Severity), diag.Code)
}

func severityFromFrontend(sev frontend.Severity) ErrorSeverity {
	switch sev {
	case frontend.SeverityWarning:
		return SeverityWarning
	case frontend.SeverityInfo:
		return SeverityInfo
	case frontend.SeverityHint:
		return SeverityHint
	default:
		return SeverityError
	}
}

func newBytecodeCompileError(err error) *CompileError {
	d := &Error{Message: err.Error(), Severity: SeverityError, Code: "E_BYTECODE_COMPILE"}
	var gap *lower.UnsupportedError
	if errors.As(err, &gap) {
		d.Line, d.Column = gap.Pos.Line, gap.Pos.Column
		d.Message = gap.Construct + " not lowered"
		if gap.File != "" {
			d.Message = gap.File + ": " + d.Message
		}
	}
	return &CompileError{Stage: "bytecode", Errors: []*Error{d}}
}

// extractPositionFromError extracts position information from an error string.
// Returns (line, column, message) where line and column are 0 if not found.
// Handles error formats like:
//   - "error message at 10:5"
//   - "error message [line: 3, column: 19]"
//   - "error message"
func extractPositionFromError(errStr string) (int, int, string) {
	// First try to extract position from [line: X, column: Y] format
	lineIdx := strings.Index(errStr, "[line: ")
	if lineIdx != -1 {
		// Extract the bracketed position part
		closeBracket := strings.Index(errStr[lineIdx:], "]")
		if closeBracket != -1 {
			posPart := errStr[lineIdx : lineIdx+closeBracket+1]
			message := strings.TrimSpace(errStr[:lineIdx])

			// Try to parse "[line: X, column: Y]"
			var line, column int
			n, err := fmt.Sscanf(posPart, "[line: %d, column: %d]", &line, &column)
			if err == nil && n == 2 {
				return line, column, message
			}
		}
	}

	// Fall back to " at line:column" pattern
	idx := strings.LastIndex(errStr, " at ")
	if idx == -1 {
		return 0, 0, errStr
	}

	// Extract the position part
	posPart := errStr[idx+4:] // Skip " at "
	message := errStr[:idx]

	// Try to parse "line:column"
	var line, column int
	n, err := fmt.Sscanf(posPart, "%d:%d", &line, &column)
	if err != nil || n != 2 {
		// Couldn't parse position, return original message
		return 0, 0, errStr
	}

	return line, column, message
}

// Run executes a previously compiled Program using the engine's current
// [WithOutput] settings. Errors before execution return a nil result.
// If execution fails, including during unit initialization or finalization,
// Run returns both the error and a result with Success false and any
// output captured during this call.
//
// A failed Print or PrintLn raises a script error.
// Run still reports the first write failure if the script handles it. Use
// errors.As to obtain a *RuntimeError and errors.Is to check the writer's
// error (io.ErrShortWrite for a short write with no error). The writer keeps
// any bytes it accepted and receives no further writes during this run.
func (e *Engine) Run(program *Program) (*Result, error) {
	if program == nil {
		return nil, fmt.Errorf("program is nil")
	}

	if err := e.validateHostUnits(program.hostUnits); err != nil {
		return nil, err
	}
	if err := e.validateHostCalls(program.hostCalls); err != nil {
		return nil, err
	}

	var capture strings.Builder
	output := e.options.Output
	switch output.(type) {
	case nil:
		output = &capture
	case *bytes.Buffer:
		// Record only script writes, even if a host call also writes to the buffer.
		output = io.MultiWriter(output, &capture)
	}

	var result *Result
	var err error
	if e.options.CompileMode == CompileModeBytecode {
		result, err = e.runBytecode(program, output)
	} else {
		result, err = e.runInterpreter(program, output)
	}
	if result != nil {
		result.Output = capture.String()
	}
	return result, err
}

func (e *Engine) runInterpreter(program *Program, output io.Writer) (result *Result, err error) {
	options := e.options
	options.ExternalFunctions = e.externalFunctions
	interpreter := interp.NewWithOptions(output, &options)
	interpreter.SetHostAccess(e.access)
	for _, unit := range program.hostUnits {
		interpreter.BindHostUnit(unit.Name, e.hostUnits[unit.NormalizedName()])
	}
	if program.template {
		interpreter.SetLineEnding(filter.LineEnding)
	}
	if program.semanticInfo != nil {
		interpreter.SetSemanticInfo(program.semanticInfo)
		interpreter.SetHostCalls(program.hostCalls)
	}
	order, err := loadProgramUnits(interpreter, program)
	if err != nil {
		return nil, &RuntimeError{Message: err.Error()}
	}

	// Importing symbols can execute unit declarations. Check for a write
	// failure on every exit, including handled exceptions and cleanup errors.
	defer func() {
		if cleanup := interpreter.CloseHostObjects(); cleanup != nil && err == nil {
			result = &Result{}
			err = &RuntimeError{Message: cleanup.Error()}
		}
		if failure := interpreter.OutputFailure(); failure != nil {
			result = &Result{}
			err = &outputError{RuntimeError: &RuntimeError{Message: failure.ScriptError.String()}, cause: failure.Cause}
		}
	}()

	for _, name := range order {
		unit, _ := interpreter.GetUnitRegistry().GetUnit(name)
		if err := interpreter.ImportUnitSymbols(unit); err != nil {
			return &Result{}, &RuntimeError{Message: err.Error()}
		}
	}
	if err := interpreter.InitializeUnits(); err != nil {
		return &Result{}, &RuntimeError{Message: err.Error()}
	}
	value := interpreter.Eval(program.ast)
	if err := interpreter.FinalizeUnits(); err != nil {
		return &Result{}, &RuntimeError{Message: err.Error()}
	}
	if value != nil && runtime.KindOf(value) == runtime.KindError {
		return &Result{}, &RuntimeError{Message: value.String()}
	}
	return &Result{Success: true}, nil
}

func (e *Engine) runBytecode(program *Program, output io.Writer) (*Result, error) {
	code, err := program.checkedBytecode()
	if err != nil {
		return nil, err
	}
	failure, err := code.Execute(context.Background(), bytecode.Options{
		Access:            e.access,
		Platform:          e.options.Platform,
		Output:            output,
		MaxRecursionDepth: e.options.MaxRecursionDepth,
	})
	if failure != nil {
		message := failure.Diagnostic()
		if failure.UnitPhase == 0 {
			message = "ERROR: " + message
		}
		script := &RuntimeError{Message: message}
		if err != nil {
			return &Result{}, &outputError{RuntimeError: script, cause: err}
		}
		return &Result{}, script
	}
	if err != nil {
		return &Result{}, &RuntimeError{Message: "ERROR: " + err.Error()}
	}
	return &Result{Success: true}, nil
}

// Eval compiles and runs the source code. Compilation errors return a nil
// result. Output and execution errors follow the same rules as [Engine.Run].
//
// To execute the same code repeatedly, call [Engine.Compile] once and then
// [Engine.Run] for each execution.
func (e *Engine) Eval(source string) (*Result, error) {
	program, err := e.Compile(source)
	if err != nil {
		return nil, err
	}

	return e.Run(program)
}

// Program represents a compiled DWScript program.
// It retains compiled dependencies and checked signatures. Each [Engine.Run]
// supplies its own permissions, platform, output and Go implementations.
// Serialize uses of the same program, including [Program.AST] inspection.
type Program struct {
	hostUnits    []*units.Unit
	hostCalls    map[*ast.Identifier]*types.FunctionType
	unitRegistry *units.UnitRegistry
	ast          *ast.Program
	analyzer     *semantic.Analyzer
	semanticInfo *ast.SemanticInfo
	bytecode     func() (*bytecode.Program, error)
	template     bool
}

// AST returns the Abstract Syntax Tree of the compiled program.
//
// Treat the returned tree as read-only. The AST interpreter executes this
// same tree, and cached semantic information refers to its nodes. Serialize
// inspection with other uses of the program, including [Engine.Run].
//
// Example usage:
//
//	program, _ := engine.Compile("var x: Integer := 42;")
//	tree := program.AST()
//	for _, stmt := range tree.Statements {
//	    fmt.Printf("Statement: %s\n", stmt.String())
//	}
func (p *Program) AST() *ast.Program {
	return p.ast
}

func (p *Program) checkedBytecode() (*bytecode.Program, error) {
	if len(p.hostUnits) > 0 {
		return nil, newBytecodeCompileError(errors.New("host units require the AST interpreter"))
	}
	if p.template {
		return nil, errTemplateBytecode
	}
	if p.bytecode == nil {
		return nil, newBytecodeCompileError(errors.New("bytecode requires a successful type check, recompile without WithTypeCheck(false)"))
	}
	return p.bytecode()
}

// Result represents the result of executing a DWScript program.
type Result struct {
	// Output holds only the text captured by this run, even on failure.
	// It is empty by default. See [WithOutput] for capture options.
	Output string

	// Success indicates whether the program completed without runtime errors.
	Success bool
}

// CompileError is returned when source code fails to compile or type-check.
type CompileError struct {
	// Stage indicates which compilation stage failed ("parsing", "type checking" or "bytecode").
	Stage string

	// Errors contains one or more structured errors describing what went wrong.
	// Each error includes position information, severity, and error codes for LSP integration.
	Errors []*Error
}

func (e *CompileError) Error() string {
	if len(e.Errors) == 1 {
		return fmt.Sprintf("%s error: %s", e.Stage, e.Errors[0].Error())
	}

	// Format multiple errors
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "%s errors (%d):\n", e.Stage, len(e.Errors))
	for i, err := range e.Errors {
		if i < 10 || i == len(e.Errors)-1 { // Show first 10 and last error
			fmt.Fprintf(&buf, "  - %s\n", err.Error())
		} else if i == 10 {
			fmt.Fprintf(&buf, "  ... and %d more errors\n", len(e.Errors)-11)
		}
	}
	return buf.String()
}

// HasErrors returns true if there are any errors (not just warnings).
func (e *CompileError) HasErrors() bool {
	for _, err := range e.Errors {
		if err.IsError() {
			return true
		}
	}
	return false
}

// HasWarnings returns true if there are any warnings.
func (e *CompileError) HasWarnings() bool {
	for _, err := range e.Errors {
		if err.IsWarning() {
			return true
		}
	}
	return false
}

// Only output failures wrap a host writer error. Keep the public RuntimeError
// layout and the concrete type of other interpreter errors unchanged.
type outputError struct {
	*RuntimeError
	cause error
}

func (e *outputError) Unwrap() []error { return []error{e.RuntimeError, e.cause} }

// RuntimeError is returned when a program fails during execution.
type RuntimeError struct {
	// Message describes the runtime error.
	Message string
}

func (e *RuntimeError) Error() string {
	return fmt.Sprintf("runtime error: %s", e.Message)
}

// Platform returns the platform selected by [New] for all runs of this engine.
func (e *Engine) Platform() platform.Platform {
	if e.options.Platform == nil {
		// Preserve filesystem access for a zero-value Engine constructed without New.
		return hostplatform.Default()
	}
	return e.options.Platform
}

// FS returns the active filesystem used by the engine's file built-ins.
// It calls Platform().FS() each time so host filesystem changes take effect.
func (e *Engine) FS() platform.FileSystem {
	return e.Platform().FS()
}

// SetOutput sets the writer where program output (PrintLn, etc.) will be written.
// It affects subsequent runs, including runs of previously compiled programs.
// Serialize changes with other uses of the engine. See [WithOutput].
func (e *Engine) SetOutput(w io.Writer) {
	e.options.Output = w
}

func loadProgramUnits(interpreter *interp.Interpreter, program *Program) ([]string, error) {
	registry := program.unitRegistry.CloneForExecution()
	interpreter.SetUnitRegistry(registry)
	for _, name := range units.ProgramImports(program.ast) {
		if _, err := interpreter.LoadUnit(name.Value, nil); err != nil {
			return nil, err
		}
	}
	return registry.ComputeInitializationOrder()
}
