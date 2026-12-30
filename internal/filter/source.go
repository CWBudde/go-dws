package filter

import (
	"errors"
	"sort"
	"strings"

	"github.com/cwbudde/go-dws/pkg/token"
)

// Source pairs a compiler input with a sparse map to the original files.
type Source struct {
	Text  string
	lines []int
	spans []span
}

type span struct {
	doc           *Document
	start, origin int
	copied        bool
}

type builder struct {
	out   strings.Builder
	spans []span
}

func (b *builder) add(d *Document, offset int, text string, copied bool) {
	if text == "" {
		return
	}
	b.spans = append(b.spans, span{d, b.out.Len(), offset, copied})
	b.out.WriteString(text)
}

func (b *builder) source() Source {
	s := b.out.String()
	return Source{s, lineStarts(s), b.spans}
}

// Location translates a compiler line and column. Generated wrapper tokens
// point at their delimiter. Copied code maps exactly, even across newlines.
func (s Source) Location(line, column int) (string, token.Position) {
	if line < 1 || line > len(s.lines) || column < 1 || len(s.spans) == 0 {
		return "", token.Position{}
	}
	offset := s.lines[line-1]
	end := len(s.Text)
	if line < len(s.lines) {
		end = s.lines[line] - 1
	}
	at := end
	for i := range s.Text[offset:end] {
		if column == 1 {
			at = offset + i
			break
		}
		column--
	}
	a := s.at(at)
	return a.doc.Name, a.doc.Position(a.origin)
}

func (s Source) at(offset int) span {
	i := sort.Search(len(s.spans), func(i int) bool { return s.spans[i].start > offset }) - 1
	a := s.spans[i]
	if a.copied {
		a.origin += offset - a.start
	}
	return a
}

// appendRange preserves the maps on both sides of an include or replacement.
func (b *builder) appendRange(s Source, start, end int) {
	if start >= end {
		return
	}
	a := s.at(start)
	b.spans = append(b.spans, span{a.doc, b.out.Len(), a.origin, a.copied})
	i := sort.Search(len(s.spans), func(i int) bool { return s.spans[i].start > start })
	for ; i < len(s.spans) && s.spans[i].start < end; i++ {
		next := s.spans[i]
		next.start += b.out.Len() - start
		b.spans = append(b.spans, next)
	}
	b.out.WriteString(s.Text[start:end])
}

// Script selects all pas2js blocks as one program. Mask the rest to keep
// line and column positions and keep tokens on either side separated.
func (d *Document) Script() Source {
	var b builder
	last := 0
	for _, part := range d.Blocks {
		if part.Kind != JavaScript {
			continue
		}
		gap := mask(d.text[last:part.From])
		if last != 0 {
			// Each region ends a statement list even without an explicit
			// semicolon. Reuse the closing delimiter's first column.
			gap = ";" + gap[1:]
		}
		b.add(d, last, gap, false)
		b.add(d, part.From, d.Body(part), true)
		last = part.To
	}
	b.add(d, last, mask(d.text[last:]), false)
	return b.source()
}

// HTML emits a single server-side program, inserting each compiled browser
// fragment as literal text. Never scan JS output for more template tags.
func (d *Document) HTML(scripts []string) (Source, error) {
	var b builder
	for _, part := range d.Blocks {
		body := d.Body(part)
		switch part.Kind {
		case Expression:
			b.add(d, part.Start, "Print(", false)
			b.add(d, part.From, body, true)
			b.add(d, part.To, ");", false)
		case Statement:
			b.add(d, part.From, body, true)
			// A tag is a token boundary. In particular, "do?>text" must
			// remain "do Print(...)" without inserting a statement terminator.
			if part.End < len(d.text) && body != "" && !strings.ContainsRune("; \t\r\n", rune(body[len(body)-1])) {
				b.add(d, part.To, " ", false)
			}
		case JavaScript:
			if len(scripts) == 0 {
				return Source{}, errors.New("missing compiled script")
			}
			b.add(d, part.Start, printText(scripts[0]), false)
			scripts = scripts[1:]
		case Text:
			b.add(d, part.Start, printText(body), false)
		}
	}
	if len(scripts) != 0 {
		return Source{}, errors.New("unexpected compiled script")
	}
	return b.source(), nil
}

// Keep one Print call per literal so a single-statement loop or conditional
// owns the entire region. Do not let control characters enter quoted tokens.
func printText(text string) string {
	if text == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString("Print('")
	b.WriteString(literalEscapes.Replace(text))
	b.WriteString("');")
	return b.String()
}

var literalEscapes = strings.NewReplacer("'", "''", "\t", "'#9'", "\r", "'#13'", "\n", "'#10'", "\x00", "'#0'")
