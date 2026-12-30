package filter

import (
	"github.com/cwbudde/go-dws/internal/frontend"
)

// LineEnding is the terminator appended by the upstream HTML result unit.
const LineEnding = "\r\n"

// Options configures one template compilation.
type Options struct {
	Frontend frontend.Options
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
	result := frontend.ParseWithOptions(source.Text, opts.Frontend)
	if result.Program != nil {
		// The HTML unit's historical aliases use the normal Print builtins.
		// Parse them separately so they neither shift positions nor run
		// through a caller's include resolver.
		aliases := frontend.Parse("procedure Send(s: Variant); begin Default.Print(s); end; procedure SendLn(s: Variant); begin Default.PrintLn(s); end;")
		result.Program.Statements = append(aliases.Program.Statements, result.Program.Statements...)
	}
	frontend.AnalyzeParsed(result, source.Text, opts.Frontend)
	source.remap(result.Diagnostics, doc.Name)
	return result, nil
}

func (s Source) remap(diags []frontend.Diagnostic, main string) {
	for i, d := range diags {
		if file := d.SourceFile(); file != "" && file != main {
			continue
		}
		file, pos := s.Location(d.Line, d.Column)
		diags[i] = d.At(file, pos)
	}
}
