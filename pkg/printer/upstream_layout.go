package printer

import (
	"strings"
	"unicode/utf16"

	"github.com/cwbudde/go-dws/pkg/token"
)

// The upstream column counter uses UTF-16 code units and adds three for
// each tab. Byte offsets are reserved for indexing the original source.
const (
	desiredWidth = 80
	tabWidth     = 3
)

func columns(text string) int {
	n := 0
	for _, r := range text {
		if r == '\t' {
			n += tabWidth
		} else {
			n += utf16.RuneLen(r)
		}
	}
	return n
}

// Each rule adds a minimum separation. A rule for a more specific construct
// can also join two tokens (e.g. THEN BEGIN). A line comment still wins.
func (s *sourceLayout) breakBefore(i, lines int) {
	if i == len(s.parts) {
		s.finalLines = max(s.finalLines, lines)
	} else if i >= 0 && i < len(s.parts) {
		s.parts[i].lines = max(s.parts[i].lines, lines)
	}
}

// Indent a half-open range. Apply changes only at its endpoints so nested
// blocks and groups compose without visiting every token in each scope.
func (s *sourceLayout) indentRange(start, end int) {
	if start < 0 || start >= end || end > len(s.parts) {
		return
	}
	s.parts[start].depthChange++
	if end < len(s.parts) {
		s.parts[end].depthChange--
	}
}

func (s *sourceLayout) boundaries() {
	nesting := 0
	for i := range s.parts {
		p := &s.parts[i]
		if _, ok := s.trivia[i]; !ok {
			s.breakBefore(i, breakCount(p.gap))
		}
		switch p.Type {
		case token.LPAREN, token.LBRACK:
			nesting++
		case token.RPAREN, token.RBRACK:
			nesting--
		case token.SEMICOLON:
			if nesting == 0 {
				s.breakBefore(i+1, 1)
			}
		case token.BEGIN:
			if p.mate > i {
				s.breakBefore(i+1, 1)
				s.breakBefore(p.mate, 1)
				s.indentRange(i+1, p.mate)
			}
		}
	}
}

// fits reports whether [first, end) fits on the current line. Even for a
// deeply nested list the probe only looks ahead by one line of tokens.
func (s *sourceLayout) fits(first, end, col int) bool {
	for i := first; i < end; i++ {
		p := &s.parts[i]
		if p.lines > 0 || strings.Contains(p.text, "\n") {
			return false
		}
		if g, ok := s.trivia[i]; ok {
			if strings.Contains(p.gap, "\n") {
				return false
			}
			if g.fixed != "" {
				col += columns(g.fixed)
			} else {
				for _, c := range g.comments {
					col += 1 + columns(c.text)
				}
				col++
			}
		} else if i > 0 && s.needsSpace(i) {
			col++
		}
		col += columns(p.text)
		if col > desiredWidth {
			return false
		}
	}
	return true
}

func (s *sourceLayout) group(open, col, depth int) {
	p := &s.parts[open]
	closing := p.mate
	if closing <= open+1 {
		return
	}
	end := closing + 1
	if s.kind(end) == token.SEMICOLON {
		end++
	}
	if s.fits(open+1, end, col) {
		return
	}

	if p.array {
		s.arrayRows(open+1, closing, depth+1)
	}
	s.breakBefore(open+1, 1)
	s.breakBefore(closing, 1)
	sep, after := token.COMMA, closing
	if p.parameters {
		sep, after = token.SEMICOLON, closing+1
	}
	s.indentRange(open+1, after)
	if p.array {
		return
	}
	for i := open + 1; i < closing; i++ {
		if match := s.parts[i].mate; match > i && match < closing {
			i = match
		} else if s.kind(i) == sep {
			s.breakBefore(i+1, 1)
		}
	}
}

func (s *sourceLayout) render() string {
	var out strings.Builder
	depth, col := 0, 0
	for i := range s.parts {
		p := &s.parts[i]
		start := out.Len()
		depth += p.depthChange
		if gap, ok := s.trivia[i]; ok {
			s.writeTrivia(&out, gap, i, p.lines, depth)
		} else {
			s.separate(&out, p.lines, depth, i > 0 && s.needsSpace(i), false)
		}
		if p.padding > 0 {
			out.WriteString(strings.Repeat(" ", p.padding))
		}
		out.WriteString(p.text)

		added := out.String()[start:]
		if last := strings.LastIndexByte(added, '\n'); last >= 0 {
			col = 0
			added = added[last+1:]
		}
		col += columns(added)
		if p.Type == token.LPAREN || p.Type == token.LBRACK {
			s.group(i, col, depth)
		} else if n := s.conditions[i]; n != nil {
			s.conditional(i, col, n)
		}
	}
	if g, ok := s.trivia[len(s.parts)]; ok {
		s.writeTrivia(&out, g, len(s.parts), s.finalLines, 0)
	} else if out.Len() > 0 {
		s.separate(&out, s.finalLines, 0, false, false)
	}
	return out.String()
}
