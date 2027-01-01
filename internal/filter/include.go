package filter

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/cwbudde/go-dws/internal/encoding"
	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// files is private to one compiler invocation, including its units.
type files struct {
	sources  map[string]Source
	failure  *frontend.Result
	messages []frontend.Diagnostic
	site     includeSite
	opts     Options
	script   bool
	nextID   uint
}

func newFiles(opts Options) *files {
	if opts.MaxDepth <= 0 || opts.MaxDepth > lexer.MaxIncludeDepth {
		opts.MaxDepth = lexer.MaxIncludeDepth
	}
	return &files{opts: opts, sources: make(map[string]Source)}
}

func (f *files) config() frontend.Options {
	cfg := f.opts.Frontend
	if len(cfg.UnitSearchPaths) == 0 && cfg.SourceRoots == nil {
		// An unnamed template must not implicitly search the process CWD.
		cfg.UnitSearchPaths = []string{cfg.IncludeDir}
	}
	cfg.UnitReader = f.unit
	// Do not let the ordinary lexer reopen dependencies relative to CWD
	// or to an imported unit after the mapped expansion pass.
	cfg.IncludeResolver = func(name, _ string) (string, string, error) {
		return "", "", fmt.Errorf("unexpanded include %q", name)
	}
	return cfg
}

// Keep the template directory constraint inside any compiler source grant.
func (f *files) readWithin(root, name string) (string, error) {
	data, err := f.opts.Frontend.SourceRoots.ReadWithin(root, name)
	if err != nil {
		return "", err
	}
	return encoding.DecodeBytes(data)
}

func rawSource(name, text string) Source {
	d := &Document{Name: name, text: text, lines: lineStarts(text)}
	return Source{text, d.lines, []span{{doc: d, copied: true}}}
}

func (f *files) unit(path string) ([]byte, error) {
	text, err := f.readWithin(filepath.Dir(path), filepath.Base(path))
	if err != nil {
		return nil, err
	}
	var site includeSite
	if f.opts.Frontend.SourceRoots != nil {
		// A granted unit can live in a different directory from the page.
		site.root = filepath.Dir(path)
	}
	s, err := f.expand(rawSource(path, text), path, site)
	if err != nil {
		return nil, err
	}
	return []byte(s.Text), nil
}

// A filtered include starts a separate page compiler. Retain the include's
// directory and depth in that compiler while keeping the original root.
type includeSite struct {
	root, path, name string
	depth            int
}

type included struct {
	includeSite
	code   Source
	cursor int
}

// expand walks active file directives in the lexer's own nesting order.
// The second pass parses one source, so a declaration in a child is
// visible to its caller and diagnostics are still ordered by execution.
func (f *files) expand(s Source, name string, site includeSite) (Source, error) {
	if !strings.Contains(s.Text, "{$") {
		f.sources[name] = s
		return s, nil
	}
	var out builder
	stack := []included{{includeSite: site, code: s}}
	seen := make(map[string]bool)
	finish := func(depth int) {
		for len(stack) > depth {
			top := stack[len(stack)-1]
			out.appendRange(top.code, top.cursor, len(top.code.Text))
			stack = stack[:len(stack)-1]
			if len(stack) > 0 {
				// Separate tokens and stop a trailing line comment in the child.
				parent := stack[len(stack)-1]
				pos := parent.code.at(parent.cursor)
				out.add(pos.doc, pos.origin, "\n", false)
			}
		}
	}
	cfg := f.opts.Frontend
	err := lexer.WalkIncludes(s.Text, cfg.Defines, f.script, cfg.MacroClock, func(d lexer.IncludeDirective) (string, error) {
		finish(d.Depth + 1)
		parent := &stack[d.Depth]
		out.appendRange(parent.code, parent.cursor, d.Start)
		parent.cursor = d.End
		pos := parent.code.at(d.Start)
		if d.Macro != "" {
			if d.Err != nil {
				// The directive diagnostic is anchored just after "{$".
				f.failAt(parent.code.at(d.Start+2), d.Err.Error())
				return "", d.Err
			}
			out.add(pos.doc, pos.origin, macro(d, parent.name, pos), false)
			return "", nil
		}
		child, err := f.open(d, stack, seen)
		if err != nil {
			if f.failure != nil {
				return "", err
			}
			f.failAt(pos, fmt.Sprintf("cannot include %q: %v", d.Name, err))
			return "", err
		}
		out.add(pos.doc, pos.origin, " ", false)
		if child.code.Text != "" {
			stack = append(stack, child)
		}
		return child.code.Text, nil
	})
	if err != nil {
		return Source{}, err
	}
	finish(0)
	result := out.source()
	f.sources[name] = result
	return result, nil
}

func (f *files) failAt(pos span, message string) {
	diag := frontend.Diagnostic{Message: message, Phase: frontend.PhaseParsing, Fatal: true, BlocksSemantic: true, Stop: true}
	f.failure = &frontend.Result{Diagnostics: []frontend.Diagnostic{diag.At(pos.doc.Name, pos.doc.Position(pos.origin))}}
}

func macro(d lexer.IncludeDirective, name string, pos span) string {
	switch d.Macro {
	case "time", "date":
		// Freeze the value that selected the active includes. The final
		// parse must see the same constant without a second clock read.
		return " '" + d.Value + "' "
	case "timestamp":
		return " " + d.Value + " "
	case "file":
		if name == "" {
			name = "*MainModule*"
		}
		return "'" + literalEscapes.Replace(name) + "'"
	}
	n := strconv.Itoa(pos.doc.Position(pos.origin).Line)
	if d.Macro == "linenum" {
		return n
	}
	return "'" + n + "'"
}

func (f *files) open(d lexer.IncludeDirective, stack []included, seen map[string]bool) (included, error) {
	if d.Name == "" {
		return included{}, errors.New("name of include file expected")
	}
	rel := filepath.FromSlash(strings.ReplaceAll(d.Name, "\\", "/"))
	if filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return included{}, errors.New("path outside configured root")
	}
	parent := stack[d.Depth].includeSite
	rel = filepath.Join(filepath.Dir(parent.path), rel)
	key := ident.Normalize(rel)
	if d.Once && seen[key] {
		return included{}, nil
	}
	if parent.depth >= f.opts.MaxDepth {
		return included{}, fmt.Errorf("maximum include depth %d exceeded", f.opts.MaxDepth)
	}
	for _, frame := range stack {
		if frame.path == rel {
			return included{}, errors.New("cyclic include")
		}
	}
	root := parent.root
	if root == "" {
		root = f.opts.Frontend.IncludeDir
	}
	data, err := f.readWithin(root, rel)
	if err != nil {
		return included{}, err
	}
	seen[key] = true
	path := filepath.Join(root, rel)
	child := included{includeSite: includeSite{root: root, path: rel, name: d.Name, depth: parent.depth + 1}}
	if d.Filtered {
		if f.script {
			return included{}, errors.New("filtered includes require an HTML block")
		}
		doc, err := Scan(path, data, DefaultPatterns())
		if err != nil {
			return included{}, err
		}
		child.code, err = f.template(doc, child.includeSite)
		if err != nil {
			return included{}, err
		}
	} else {
		child.code = rawSource(path, data)
	}
	return child, nil
}
