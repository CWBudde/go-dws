// Package filter translates templates into source for the ordinary DWScript
// compiler and the browser JS backend. Scanning never resolves directives.
package filter

import (
	"errors"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/token"
)

// Patterns configures the three non-empty HTML filter delimiters.
type Patterns struct{ Open, Close, Eval string }

// DefaultPatterns matches TdwsHtmlFilter.
func DefaultPatterns() Patterns { return Patterns{"<?pas", "?>", "="} }

// Kind identifies the compiler that owns a region.
type Kind int

// The four template region kinds. Text emits literally, statements and
// expressions run on the server and JavaScript is compiled for the page.
const (
	Text Kind = iota
	Statement
	Expression
	JavaScript
)

const (
	scriptOpen  = "<%pas2js"
	scriptClose = "%>"
)

// Block is a half-open range [Start,End) in the decoded, BOM-free template.
// [From,To) excludes the delimiter pair. An unclosed block runs to EOF.
type Block struct {
	Kind                 Kind
	Start, From, To, End int
}

// Document retains the original template for diagnostic mapping.
type Document struct {
	Name   string
	text   string
	lines  []int
	Blocks []Block
}

// Scan separates literal text, HTML statements and expressions, and pas2js
// blocks. Only the literal regions can start new blocks.
func Scan(name, input string, p Patterns) (*Document, error) {
	if p.Open == "" || p.Close == "" || p.Eval == "" {
		return nil, errors.New("template open, close and evaluation patterns must be nonempty")
	}
	input = strings.TrimPrefix(input, "\ufeff")
	d := &Document{Name: name, text: input, lines: lineStarts(input)}
	start := 0
	for start < len(input) {
		i := start
		for i < len(input) && !strings.HasPrefix(input[i:], p.Open) && !strings.HasPrefix(input[i:], scriptOpen) {
			i++
		}
		if i > start {
			d.Blocks = append(d.Blocks, Block{Text, start, start, i, i})
		}
		if i == len(input) {
			break
		}
		k, from, closePattern := Statement, i+len(p.Open), p.Close
		if strings.HasPrefix(input[i:], scriptOpen) {
			k, from, closePattern = JavaScript, i+len(scriptOpen), scriptClose
		} else if strings.HasPrefix(input[from:], p.Eval) {
			k = Expression
			from += len(p.Eval)
		}
		to := from + closingOffset(input[from:], closePattern, k == JavaScript)
		start = min(len(input), to+len(closePattern))
		d.Blocks = append(d.Blocks, Block{k, i, from, to, start})
	}
	return d, nil
}

// Find a delimiter outside strings and comments with the same lexer that
// reads the program. In particular, do not interpret a directive twice.
func closingOffset(body, closePattern string, script bool) int {
	offset := strings.Index(body, closePattern)
	if offset < 0 {
		return len(body)
	}
	l := lexer.New(body, lexer.WithRawComments(), lexer.WithFilterScript(script))
	skip := len(body) - len(strings.TrimPrefix(body, "\ufeff"))
	for {
		t := l.NextToken()
		if t.Type == token.EOF || t.Pos.Offset+skip > offset {
			return offset
		}
		end := t.End().Offset + skip
		if end <= offset {
			continue
		}
		if t.Type != token.STRING && t.Type != token.COMMENT && t.Type != token.ILLEGAL && (!script || t.Type != token.ASM) {
			return offset
		}
		next := strings.Index(body[end:], closePattern)
		if next < 0 {
			return len(body)
		}
		offset = end + next
	}
}

// Body returns the bytes between a block's delimiters.
func (d *Document) Body(b Block) string { return d.text[b.From:b.To] }

// Position returns a one-based rune location, matching pkg/token.
func (d *Document) Position(offset int) token.Position {
	offset = max(0, min(offset, len(d.text)))
	line := sort.Search(len(d.lines), func(i int) bool { return d.lines[i] > offset })
	col := utf8.RuneCountInString(d.text[d.lines[line-1]:offset]) + 1
	return token.Position{Line: line, Column: col, Offset: offset}
}

func lineStarts(s string) []int {
	starts := []int{0}
	for i, c := range s {
		if c == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

// Editor replaces non-Pascal regions by whitespace and leaves expressions
// parenthesized in their original columns, as in TdwsHtmlFilter.EditorMode.
func (d *Document) Editor() string {
	var out strings.Builder
	for _, b := range d.Blocks {
		switch b.Kind {
		case Statement:
			out.WriteString(mask(d.text[b.Start:b.From]))
			out.WriteString(d.Body(b))
			out.WriteString(mask(d.text[b.To:b.End]))
		case Expression:
			out.WriteString(strings.Repeat(" ", utf8.RuneCountInString(d.text[b.Start:b.From])-1))
			out.WriteByte('(')
			out.WriteString(d.Body(b))
			out.WriteString(strings.Repeat(" ", max(0, utf8.RuneCountInString(d.text[b.To:b.End])-2)))
			out.WriteString(");")
		default:
			out.WriteString(mask(d.text[b.Start:b.End]))
		}
	}
	return out.String()
}

func mask(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\t', '\r', '\n':
			return r
		}
		return ' '
	}, s)
}
