package dwscript

import (
	"errors"
	"fmt"

	"github.com/cwbudde/go-dws/internal/filter"
	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/semantic"
)

var errTemplateBytecode = errors.New("templates require the AST interpreter")

// TemplateOptions configures a single [Engine.CompileTemplate] call.
// The zero value compiles an unnamed template without file includes.
type TemplateOptions struct {
	// OnDiagnostic receives each compiler message in order, even on success.
	OnDiagnostic func(TemplateDiagnostic)
	// Filename supplies the source identity and default include directory.
	// The engine never reads the main file. A display name such as "<eval>"
	// does not implicitly grant access to the current directory.
	Filename string
	// IncludeDir overrides the root for ordinary and filtered includes.
	// Unless [WithUnitSearchPaths] replaces the unit search path, lookup
	// tries the include directory and then any granted source roots.
	IncludeDir string
	// Defines predefines conditional compilation symbols in both languages.
	Defines []string
	// MaxIncludeDepth limits nested file includes. Zero selects 1024.
	MaxIncludeDepth int
	// Release optimizes, smart-links and obfuscates page JavaScript. This
	// profile also omits browser runtime guards, contracts and unit finalizers.
	Release bool
}

// TemplateDiagnostic includes the original file and position and the
// compiler's complete single-line message.
type TemplateDiagnostic struct {
	Filename string
	Rendered string
	Error
}

// CompileTemplate compiles a trusted HTML template for repeated [Engine.Run]
// calls. Literal text is preserved. <?pas ... ?> runs on the server and
// <?pas= ... ?> writes raw output. Escape untrusted HTML explicitly.
// <%pas2js ... %> emits JavaScript for the page. Go never executes that code.
//
// Includes and units are read from the host filesystem at compile time,
// independently of [WithPlatform]. [WithCapabilities] limits both server
// and browser dependencies. Browser code always requires type checking
// and cannot call registered Go functions. Templates require [CompileModeAST].
func (e *Engine) CompileTemplate(source string, options TemplateOptions) (*Program, error) {
	if e.options.CompileMode == CompileModeBytecode {
		return nil, errTemplateBytecode
	}
	if options.MaxIncludeDepth < 0 || options.MaxIncludeDepth > lexer.MaxIncludeDepth {
		return nil, fmt.Errorf("template include depth must be between 0 and %d", lexer.MaxIncludeDepth)
	}
	opts := e.compileOptions(options.Filename)
	opts.HintsLevel = semantic.HintsLevelDisabled
	opts.Defines = options.Defines
	if options.IncludeDir != "" {
		opts.IncludeDir = options.IncludeDir
		if e.sources != nil {
			dir, err := e.sources.IncludeDir(options.IncludeDir)
			if err != nil {
				return nil, err
			}
			opts.IncludeDir = dir
		}
	}
	r, err := filter.Compile(source, filter.Options{Frontend: opts, MaxDepth: options.MaxIncludeDepth, Release: options.Release})
	if err != nil {
		return nil, err
	}
	if report := options.OnDiagnostic; report != nil {
		for _, d := range r.Diagnostics {
			report(TemplateDiagnostic{Filename: d.SourceFile(), Rendered: d.Render(), Error: *publicDiagnostic(d)})
		}
	}
	return e.program(r, opts, true)
}
