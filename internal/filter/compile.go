package filter

import (
	"github.com/cwbudde/go-dws/internal/frontend"
)

// LineEnding is the terminator appended by the upstream HTML result unit.
const LineEnding = "\r\n"

// Options configures one template compilation.
type Options struct {
	Frontend frontend.Options
	// MaxDepth bounds nested includes. Zero uses the lexer limit.
	MaxDepth int
}

// Compile translates a template into one checked program. Diagnostics
// remain in compiler order and point into the unmodified template.
func Compile(input string, opts Options) (*frontend.Result, error) {
	doc, err := Scan(opts.Frontend.Filename, input, DefaultPatterns())
	if err != nil {
		return nil, err
	}
	source, err := doc.HTML(nil)
	if err != nil {
		return nil, err
	}
	return opts.analyze(source, true), nil
}

func (opts Options) analyzeScript(source Source) *frontend.Result {
	opts.Frontend.UnitExtensions = []string{".pas"}
	return opts.analyze(source, false)
}

func (opts Options) analyze(source Source, server bool) *frontend.Result {
	files := newFiles(opts)
	source, err := files.expand(source, opts.Frontend.Filename)
	if err != nil {
		return files.failure
	}
	cfg := files.config()
	result := frontend.ParseWithOptions(source.Text, cfg)
	if server && result.Program != nil {
		// The HTML unit's historical aliases use the normal Print builtins.
		// Parse them separately so they neither shift positions nor run
		// through a caller's include resolver.
		aliases := frontend.Parse("procedure Send(s: Variant); begin Default.Print(s); end; procedure SendLn(s: Variant); begin Default.PrintLn(s); end;")
		result.Program.Statements = append(aliases.Program.Statements, result.Program.Statements...)
	}
	frontend.AnalyzeParsed(result, source.Text, cfg)
	if files.failure != nil {
		return files.failure
	}
	files.remap(result.Diagnostics)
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
