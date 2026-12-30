package filter

import (
	"errors"
	"fmt"
	"strings"

	"github.com/cwbudde/go-dws/internal/backend/js"
	"github.com/cwbudde/go-dws/internal/lower"
	"github.com/cwbudde/go-dws/pkg/token"
)

// template runs the subfilter first. The server sees the resulting fragments
// only as literal text, even when they contain template delimiters.
func (f *files) template(d *Document, site includeSite) (Source, error) {
	var ends []int
	for _, part := range d.Blocks {
		if part.Kind == JavaScript {
			ends = append(ends, part.To)
		}
	}
	if len(ends) == 0 {
		return d.HTML(nil)
	}
	opts := f.opts
	opts.Frontend.Filename = d.Name
	client := newScriptFiles(opts)
	client.site = site
	result := client.analyze(d.Script())
	if result.HasFatalDiagnostics() || !result.SemanticSuccessful {
		f.failure = result
		return Source{}, errors.New("pas2js compilation failed")
	}
	f.messages = append(f.messages, result.Diagnostics...)
	source := client.sources[d.Name]
	stops := boundaries(source, d, ends[:len(ends)-1])
	if len(stops) != len(ends)-1 {
		return Source{}, errors.New("pas2js section boundary lost during preprocessing")
	}
	m, err := lower.Browser(result, stops, f.opts.Release)
	if err != nil {
		var unsupported *lower.UnsupportedError
		if errors.As(err, &unsupported) && unsupported.File == "" {
			file, loc := source.Location(unsupported.Pos.Line, unsupported.Pos.Column)
			return Source{}, fmt.Errorf("%s:%s: %s not lowered", file, loc, unsupported.Construct)
		}
		return Source{}, fmt.Errorf("pas2js: %w", err)
	}
	for strings.Contains(d.text, js.ResumeName(f.nextID)) {
		f.nextID++
	}
	parts, err := js.EmitBrowser(m, len(ends), f.nextID, js.BrowserOptions{
		Optimize: f.opts.Optimize, SmartLink: f.opts.SmartLink, Obfuscate: f.opts.Obfuscate,
	})
	f.nextID++
	if err != nil {
		return Source{}, fmt.Errorf("pas2js: %w", err)
	}
	return d.HTML(parts)
}

// Locate masked closing delimiters again after expanding includes. The
// original offsets in the sparse source map are stable across insertions.
func boundaries(s Source, d *Document, ends []int) []token.Position {
	var stops []token.Position
	expanded := Document{text: s.Text, lines: s.lines}
	for _, a := range s.spans {
		if len(ends) == 0 {
			break
		}
		if a.doc == d && !a.copied && a.origin == ends[0] {
			stops = append(stops, expanded.Position(a.start))
			ends = ends[1:]
		}
	}
	return stops
}
