package dwscript

import (
	"errors"
	"io"
	"os"

	"github.com/cwbudde/go-dws/internal/interp"
	"github.com/cwbudde/go-dws/pkg/platform"
)

// CompileMode selects which execution engine the DWScript runtime uses.
type CompileMode int

const (
	// CompileModeAST executes programs using the existing AST interpreter.
	CompileModeAST CompileMode = iota
	// CompileModeBytecode compiles programs to bytecode and executes them on the VM.
	// This experimental mode requires type checking, resolves imported units
	// at compile time and rejects calls to registered Go functions and methods.
	// Use [CompileModeAST] for scripts that need these host bindings.
	CompileModeBytecode
)

func (m CompileMode) String() string {
	switch m {
	case CompileModeAST:
		return "ast"
	case CompileModeBytecode:
		return "bytecode"
	default:
		return "unknown"
	}
}

// Options configures the behavior of the DWScript engine.
type Options struct {
	// Capabilities is nil for the unrestricted default. See [WithCapabilities].
	Capabilities *Capabilities
	// Output controls forwarding and capture. See [WithOutput].
	Output            io.Writer
	ExternalFunctions *interp.ExternalFunctionRegistry
	// Platform supplies the filesystem, console and clock the script sees.
	// Nil means the build default: the real OS natively, an in-memory
	// virtual filesystem under WASM.
	Platform platform.Platform
	// UnitSearchPaths lists directories used to resolve uses clauses.
	UnitSearchPaths   []string
	MaxRecursionDepth int
	CompileMode       CompileMode
	TypeCheck         bool
	// Trace records the value supplied by [WithTrace].
	//
	// Deprecated: Neither execution mode uses this field.
	Trace bool
	// DWScriptCompatibility applies upstream restrictions during compilation.
	DWScriptCompatibility bool
	// JSONQueries enables the in-memory JSON query extension.
	JSONQueries bool
}

// Option is a function that configures an Engine's Options.
type Option func(*Options) error

// defaultOptions returns the default options for a new engine.
func defaultOptions() Options {
	return Options{
		TypeCheck:         true,
		Output:            os.Stdout,
		Trace:             false,
		MaxRecursionDepth: 1024, // Default matches DWScript's cDefaultMaxRecursionDepth
		CompileMode:       CompileModeAST,
	}
}

// WithDWScriptCompatibility enables DWScript restrictions on closure capture,
// local delegates, statement lambda syntax, lazy callbacks and compound property
// assignments. It defaults to false. Semantic checks require type checking.
func WithDWScriptCompatibility(enabled bool) Option {
	return func(opts *Options) error {
		opts.DWScriptCompatibility = enabled
		return nil
	}
}

// WithJSONQueries enables contextual from expressions for JSONVariant data
// in the parser and checked AST interpreter. It defaults to false. It does
// not register a database provider or grant access to any host service.
func WithJSONQueries(enabled bool) Option {
	return func(opts *Options) error {
		opts.JSONQueries = enabled
		return nil
	}
}

// WithTypeCheck enables or disables semantic type checking. Compile still
// resolves unit imports and specializes generic types in either mode.
// A missing unit therefore fails compilation even with type checking off.
// Both [CompileModeBytecode] and the [WithJSONQueries] extension require checks.
//
// Example:
//
//	engine, err := dwscript.New(dwscript.WithTypeCheck(false))
func WithTypeCheck(enabled bool) Option {
	return func(opts *Options) error {
		opts.TypeCheck = enabled
		return nil
	}
}

// WithOutput sets the destination for Print and PrintLn. By default, the
// engine writes to os.Stdout and leaves [Result.Output] empty.
//
//   - With nil, the engine captures output in [Result.Output] only.
//   - With a *bytes.Buffer, the engine appends to the buffer and also
//     captures just this run's script output in [Result.Output].
//   - With any other writer, including io.Discard, the engine forwards
//     output to the writer and leaves [Result.Output] empty.
//
// Capture includes partial output on execution errors. Writers shared by
// concurrent runs must support concurrent writes. Serialize runs that share
// a *bytes.Buffer and any other access to that buffer.
//
// Example:
//
//	var buf bytes.Buffer
//	engine, err := dwscript.New(dwscript.WithOutput(&buf))
func WithOutput(w io.Writer) Option {
	return func(opts *Options) error {
		opts.Output = w
		return nil
	}
}

// WithTrace sets [Options.Trace] for compatibility with existing options.
// Neither the AST interpreter nor the bytecode VM emits execution traces
// through [Engine.Run] or [Engine.Eval]. Both settings leave standard
// streams, the script output writer and [Result.Output] unchanged.
//
// Deprecated: The Go API does not support execution tracing. Omit this
// option unless another [Option] reads [Options.Trace].
func WithTrace(enabled bool) Option {
	return func(opts *Options) error {
		opts.Trace = enabled
		return nil
	}
}

// WithMaxRecursionDepth sets the maximum recursion depth for function calls.
// This prevents infinite recursion and stack overflow errors. When the call
// stack reaches this depth, the interpreter raises an EScriptStackOverflow exception.
//
// The default value is 1024, which matches DWScript's default limit.
//
// Example:
//
//	engine, err := dwscript.New(dwscript.WithMaxRecursionDepth(2048))
func WithMaxRecursionDepth(depth int) Option {
	return func(opts *Options) error {
		opts.MaxRecursionDepth = depth
		return nil
	}
}

// WithCompileMode selects which execution engine should be used (AST or bytecode VM).
func WithCompileMode(mode CompileMode) Option {
	return func(opts *Options) error {
		opts.CompileMode = mode
		return nil
	}
}

// GetExternalFunctions returns the external function registry.
func (o *Options) GetExternalFunctions() *interp.ExternalFunctionRegistry {
	return o.ExternalFunctions
}

// GetPlatform returns the configured platform, or nil to accept the default.
func (o *Options) GetPlatform() platform.Platform {
	return o.Platform
}

// GetMaxRecursionDepth returns the maximum recursion depth for function calls.
func (o *Options) GetMaxRecursionDepth() int {
	return o.MaxRecursionDepth
}

// WithUnitSearchPaths sets directories searched for units, in priority order.
// Each [New] call copies paths when it applies this option. Keep the slice
// stable while applying the option, including when reusing it. With an
// explicit [Capabilities] policy each path must be inside a source root.
func WithUnitSearchPaths(paths ...string) Option {
	return func(opts *Options) error {
		opts.UnitSearchPaths = append([]string(nil), paths...)
		return nil
	}
}

// WithPlatform installs the platform used by the script. File built-ins such
// as LoadTextFromFile and SaveTextToFile use its filesystem. Date and time
// built-ins read its clock, converting the instant to the host's local time
// for Now, Date and Time or to UTC for UTCDateTime. Sleep forwards positive
// delays up to 9,223,372,036,854 milliseconds to the platform. Larger values
// raise a script error. Zero and negative delays have no effect.
//
// Without it the engine uses the build's default platform — the real operating
// system for a native build, an in-memory virtual filesystem for a WASM one.
//
// Use [WithCapabilities] to select which operations scripts can perform.
// Compiler dependencies use the host filesystem independently of this
// platform. For example, to allow runtime reads on a custom platform
// while disabling file writes and compiler file access, use
//
//	engine, err := dwscript.New(
//	    dwscript.WithPlatform(myPlatform),
//	    dwscript.WithCapabilities(dwscript.Capabilities{ReadFiles: true}),
//	)
func WithPlatform(p platform.Platform) Option {
	return func(opts *Options) error {
		if p == nil {
			return errors.New("platform must not be nil")
		}
		opts.Platform = p
		return nil
	}
}
