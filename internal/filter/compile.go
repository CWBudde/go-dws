package filter

import (
	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// LineEnding is the terminator appended by the upstream HTML result unit.
const LineEnding = "\r\n"

// Options configures one template compilation.
type Options struct {
	Frontend frontend.Options
	// MaxDepth bounds nested includes. Zero uses the lexer limit.
	MaxDepth int
	// Optimize simplifies generated JavaScript expressions.
	Optimize bool
	// SmartLink removes unreachable code from the browser program.
	SmartLink bool
	// Obfuscate shortens private JavaScript identifiers.
	Obfuscate bool
	// Release enables the complete upstream filter release profile.
	// It also omits browser guards, contract checks and unit finalizers.
	Release bool
}

// Compile translates a template into one checked program. Diagnostics
// remain in compiler order and point into the unmodified template.
func Compile(input string, opts Options) (*frontend.Result, error) {
	doc, err := Scan(opts.Frontend.Filename, input, DefaultPatterns())
	if err != nil {
		return nil, err
	}
	files := newFiles(opts)
	source, err := files.template(doc, includeSite{})
	if err != nil {
		if files.failure != nil {
			return files.failure, nil
		}
		return nil, err
	}
	return files.analyze(source), nil
}

func newScriptFiles(opts Options) *files {
	// Page code cannot call the server's Go bindings. Its lowering needs a
	// checked program even when server-side type checking was disabled.
	opts.Frontend.HostCalls = nil
	opts.Frontend.HostFunctions = nil
	opts.Frontend.SkipTypeCheck = false
	opts.Frontend.FilterScript = true
	opts.Frontend.UnitExtensions = []string{".pas"}
	opts.Frontend.VariablesAsVarOnly = true
	f := newFiles(opts)
	f.script = true
	return f
}

func (f *files) analyze(source Source) *frontend.Result {
	source, err := f.expand(source, f.opts.Frontend.Filename, f.site)
	if err != nil {
		return f.failure
	}
	cfg := f.config()
	result := frontend.ParseWithOptions(source.Text, cfg)
	var synthetic []ast.Statement
	if !f.script && result.Program != nil {
		// The HTML unit's historical aliases use the normal Print builtins.
		// Parse them separately so they neither shift positions nor run
		// through a caller's include resolver.
		aliases := frontend.Parse("procedure Send(s: Variant); begin Default.Print(s); end; procedure SendLn(s: Variant); begin Default.PrintLn(s); end;")
		synthetic = aliases.Program.Statements
		result.Program.Statements = append(synthetic, result.Program.Statements...)
	}
	frontend.AnalyzeParsed(result, source.Text, cfg)
	if f.failure != nil {
		return f.failure
	}
	f.remap(result.Diagnostics)
	if len(f.messages) > 0 {
		result.Diagnostics = append(f.messages, result.Diagnostics...)
	}
	if !f.script && !result.HasFatalDiagnostics() && (cfg.SkipTypeCheck || result.SemanticSuccessful) {
		f.restorePositions(result, source, synthetic)
	}
	return result
}

func (f *files) remap(diags []frontend.Diagnostic) {
	for i, d := range diags {
		name := d.SourceFile()
		if name == "" {
			name = f.opts.Frontend.Filename
		}
		s, ok := f.sources[name]
		if !ok {
			continue
		}
		file, pos := s.Location(d.Line, d.Column)
		diags[i] = d.At(file, pos)
	}
}
