// Package lexer provides lexical analysis for DWScript source code.
// This file implements source inclusion directives:
//
//	{$INCLUDE 'file'}       / {$I 'file'}   — splice the file's contents inline
//	{$INCLUDE_ONCE 'file'}                  — splice only the first time seen
//
// Inclusion is handled entirely at the lexer level: when an include directive is
// encountered, the current scan state is pushed onto an include stack and the
// referenced file becomes the active input. When the included input is exhausted,
// the parent file resumes exactly where it left off. This mirrors DWScript, where
// includes are a pure textual substitution performed before parsing.
package lexer

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/cwbudde/go-dws/internal/encoding"
	"github.com/cwbudde/go-dws/internal/sourcefs"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// MaxIncludeDepth bounds the include stack to guard against runaway recursion via
// plain {$INCLUDE} (which, unlike {$INCLUDE_ONCE}, has no self-reference guard).
const MaxIncludeDepth = 1024

// IncludeResolver loads the source referenced by an include directive.
//
// name is the (unquoted) file name exactly as written in the directive. fromPath
// is the canonical path of the file that contains the directive (empty for the
// top-level source), so relative includes can be resolved against the including
// file's own directory — matching DWScript, where nested includes resolve relative
// to the file they appear in rather than the entry point.
//
// The resolver returns the decoded file contents together with a canonical path
// used both to de-duplicate {$INCLUDE_ONCE} references and to resolve any further
// relative includes nested inside the returned content. A non-nil error reports
// that the file could not be resolved or read.
type IncludeResolver func(name, fromPath string) (content string, canonical string, err error)

// includeFrame captures the lexer's scan state at the point an included file was
// entered, so the parent file can be resumed once the include is exhausted.
type includeFrame struct {
	name         string // Logical name of the child, as requested by the directive.
	input        string
	path         string
	occurrence   int // Child sequence number, stable across lexer rewinds.
	ch           rune
	position     int
	readPosition int
	line         int
	column       int
}

// NewFileIncludeResolver returns an IncludeResolver that reads include files from
// the filesystem. Relative names are resolved against the directory of the file
// containing the directive (fromPath); at the top level, where no including file
// exists yet, they resolve against baseDir. Files are decoded with the same
// BOM/UTF-16 handling as top-level sources so included content matches DWScript's
// file reading.
func NewFileIncludeResolver(baseDir string) IncludeResolver {
	return SourceIncludeResolver(baseDir, nil)
}

// SourceIncludeResolver uses the compiler's directory grants for every level
// of inclusion. An anonymous main source has no base for file directives.
func SourceIncludeResolver(baseDir string, roots *sourcefs.Roots) IncludeResolver {
	return func(name, fromPath string) (string, string, error) {
		if roots != nil && baseDir == "" {
			return "", "", fmt.Errorf("source access denied: file includes require a source path")
		}
		path := name
		if !filepath.IsAbs(path) {
			dir := baseDir
			if fromPath != "" {
				dir = filepath.Dir(fromPath)
			}
			path = filepath.Join(dir, name)
		}
		if roots != nil {
			path = filepath.Clean(path)
			data, err := roots.ReadFile(path)
			if err != nil {
				return "", "", err
			}
			content, err := encoding.DecodeBytes(data)
			return content, path, err
		}
		content, err := encoding.DecodeFile(path)
		if err != nil {
			return "", "", err
		}
		canonical, absErr := filepath.Abs(path)
		if absErr != nil {
			canonical = path
		}
		return content, canonical, nil
	}
}

// A relative name can resolve to different files in different directories.
type includeRequest struct {
	dir, name string
}

// handleInclude processes an {$INCLUDE}/{$I}/{$INCLUDE_ONCE} directive. content is
// the full directive body (e.g. `include 'foo.inc'`); name is the lower-cased
// directive keyword.
func (l *Lexer) handleInclude(name, content string, parentActive bool, startPos, closePos Position) {
	if !parentActive {
		return
	}

	filename := extractIncludeArg(content)
	if filename == "" {
		l.addDirectiveDiagnostic("Name of include file expected", closePos, SeverityError, "")
		// A statement boundary at the missing argument preserves the parser's
		// Expression expected stop inside a call, while a standalone include
		// retains just its missing-file-name diagnostic.
		tok := NewToken(SEMICOLON, ";", closePos)
		l.directiveToken = &tok
		return
	}

	// Expression macros for {$I}/{$INCLUDE} are processed before this file path.
	// Other include variants retain their previous handling of percent arguments.
	if strings.HasPrefix(filename, "%") {
		return
	}

	if l.includeResolver == nil {
		return
	}

	// Check the source name before opening it. A differently cased repeat
	// may not exist on a case-sensitive filesystem.
	request := includeRequest{filepath.Dir(l.currentIncludePath), ident.Normalize(filename)}
	if original, seen := l.includeNames[request]; name == "include_once" && seen {
		if original != filename && l.severityEnabled(SeverityWarning) {
			pos := directiveNameColumn(startPos)
			message := fmt.Sprintf(`Filename case does not match: "%s" already included as "%s"`, filename, original)
			rendered := fmt.Sprintf("Warning: %s [line: %d, column: %d]", message, pos.Line, pos.Column)
			l.addDirectiveDiagnostic(message, pos, SeverityWarning, rendered)
		}
		return
	}

	includeContent, canonical, err := l.includeResolver(filename, l.currentIncludePath)
	if err != nil {
		l.addIncludeError("cannot open include file '"+filename+"': "+err.Error(), startPos)
		return
	}

	// Keep canonical identity as well, so aliases and recursive includes
	// from another directory still resolve to a single source file.
	if l.includedPaths == nil {
		l.includedPaths = make(map[string]struct{})
		l.includeNames = make(map[includeRequest]string)
	}
	if _, seen := l.includeNames[request]; !seen {
		l.includeNames[request] = filename
	}
	if _, seen := l.includedPaths[canonical]; name == "include_once" && seen {
		return
	}
	l.includedPaths[canonical] = struct{}{}

	if len(l.includeStack) >= MaxIncludeDepth {
		l.addIncludeError("include nesting too deep (possible cyclic {$INCLUDE})", startPos)
		return
	}

	l.enterInclude(includeContent, canonical, filename)
}

// enterInclude pushes the current scan state and switches the lexer to lex the
// included content. The saved state points at the first character following the
// directive's closing '}', so the parent resumes there once the include ends.
// canonical is the resolved path of the included file, tracked so that relative
// includes nested inside it resolve against its own directory.
func (l *Lexer) enterInclude(content, canonical, name string) {
	l.includeCount++
	l.includeStack = append(l.includeStack, includeFrame{
		occurrence:   l.includeCount,
		name:         name,
		input:        l.input,
		path:         l.currentIncludePath,
		position:     l.position,
		readPosition: l.readPosition,
		line:         l.line,
		column:       l.column,
		ch:           l.ch,
	})

	l.input = content
	l.currentIncludePath = canonical
	l.position = 0
	l.readPosition = 0
	l.line = 1
	l.column = 0
	l.readChar()
}

// popInclude restores the scan state saved when the current included file was
// entered, resuming the parent file.
func (l *Lexer) popInclude() {
	frame := l.includeStack[len(l.includeStack)-1]
	l.includeStack = l.includeStack[:len(l.includeStack)-1]
	l.input = frame.input
	l.currentIncludePath = frame.path
	l.position = frame.position
	l.readPosition = frame.readPosition
	l.line = frame.line
	l.column = frame.column
	l.ch = frame.ch
}

// extractIncludeArg returns the file-name argument of an include directive body,
// stripped of surrounding quotes. content is the directive text with the leading
// keyword still present (e.g. `include 'foo.inc'` or `i "bar.inc"`).
func extractIncludeArg(content string) string {
	trimmed := strings.TrimSpace(content)
	// Drop the leading directive keyword.
	if idx := strings.IndexFunc(trimmed, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\r' || r == '\n'
	}); idx >= 0 {
		trimmed = strings.TrimSpace(trimmed[idx+1:])
	} else {
		return ""
	}
	return unquoteIncludeArg(trimmed)
}

// unquoteIncludeArg removes a matching pair of surrounding single or double quotes.
func unquoteIncludeArg(s string) string {
	if len(s) >= 2 {
		first, last := s[0], s[len(s)-1]
		if (first == '\'' && last == '\'') || (first == '"' && last == '"') {
			return s[1 : len(s)-1]
		}
	}
	return s
}
