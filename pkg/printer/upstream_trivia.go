package printer

import (
	"fmt"
	"strings"

	"github.com/cwbudde/go-dws/pkg/token"
)

// Ordinary comments are attached to a boundary between two active tokens.
// Directives and the source hidden by them share a single opaque gap.
type sourceGap struct {
	comments            []sourceComment
	fixed               string
	after               int
	endsWithLineComment bool
}

type sourceComment struct {
	text   string
	before int
}

// Match by physical range, not by spelling (which may repeat). Refuse a
// synthesized or overlapping token rather than guessing which text it owns.
func (s *sourceLayout) attachTrivia(text string, raw []token.Token) error {
	s.trivia = make(map[int]sourceGap)
	start, j := 0, 0
	for i := 0; i <= len(s.parts); i++ {
		end := len(text)
		if i < len(s.parts) {
			end = s.parts[i].Pos.Offset
		}
		first := j
		for j < len(raw) && raw[j].Pos.Offset < end {
			j++
		}
		if first != j {
			g, err := readGap(text, start, end, raw[first:j])
			if err != nil {
				return err
			}
			s.trivia[i] = g
		}
		if i == len(s.parts) {
			break
		}
		part := &s.parts[i]
		if j == len(raw) || raw[j].Type != part.Type || raw[j].Pos.Offset != end || raw[j].End().Offset != part.End().Offset {
			return fmt.Errorf("cannot place comments around token at %s", part.Pos)
		}
		start = part.End().Offset
		j++
	}
	return nil
}

func readGap(text string, start, end int, raw []token.Token) (sourceGap, error) {
	var g sourceGap
	cursor := start
	for _, tok := range raw {
		if tok.Type != token.COMMENT {
			return g, fmt.Errorf("cannot place skipped token at %s", tok.Pos)
		}
		if strings.HasPrefix(tok.Literal, "{$") {
			// An inactive body may itself contain nested switches, quotes,
			// comments, invalid grammar and intentional extra whitespace.
			g.fixed = directiveGap(text, start, end, raw)
			last := raw[len(raw)-1]
			g.endsWithLineComment = last.Type == token.COMMENT && strings.HasPrefix(last.Literal, "//")
			return g, nil
		}
		g.comments = append(g.comments, sourceComment{tok.Literal, breakCount(text[cursor:tok.Pos.Offset])})
		cursor = tok.End().Offset
	}
	g.after = breakCount(text[cursor:end])
	return g, nil
}

// Preserve inactive source verbatim. For a single inline conditional,
// separate the two outer switches from the body (Conditionals).
func directiveGap(text string, start, end int, raw []token.Token) string {
	first, last := raw[0], raw[len(raw)-1]
	if len(raw) < 3 || !strings.HasPrefix(first.Literal, "{$") || !strings.HasPrefix(last.Literal, "{$") {
		return text[start:end]
	}
	left, right := first.End().Offset, last.Pos.Offset
	body := text[left:right]
	if strings.Contains(body, "\n") || strings.Contains(body, "{$") {
		return text[start:end]
	}
	if left == raw[1].Pos.Offset {
		body = " " + body
	}
	if right == raw[len(raw)-2].End().Offset {
		body += " "
	}
	return text[start:left] + body + text[right:end]
}

func breakCount(gap string) int { return min(2, strings.Count(gap, "\n")) }

func (s *sourceLayout) render() string {
	var out strings.Builder
	depth := 0
	for i := range s.parts {
		p := &s.parts[i]
		depth += p.depthChange
		if gap, ok := s.trivia[i]; ok {
			s.writeTrivia(&out, gap, i, p.lines, depth)
		} else {
			lines := max(p.lines, breakCount(p.gap))
			s.separate(&out, lines, depth, i > 0 && s.needsSpace(i), false)
		}
		out.WriteString(p.text)
	}
	if g, ok := s.trivia[len(s.parts)]; ok {
		s.writeTrivia(&out, g, len(s.parts), 1, 0)
	} else if out.Len() > 0 {
		out.WriteString(s.newline)
	}
	return out.String()
}

// A requested break belongs after a trailing comment and before any leading
// comment. Keep a blank line on its existing side of a section banner.
func (s *sourceLayout) writeTrivia(out *strings.Builder, g sourceGap, i, lines, depth int) {
	eof := i == len(s.parts)
	if g.fixed != "" {
		out.WriteString(g.fixed)
		if eof && !strings.HasSuffix(g.fixed, "\n") {
			s.separate(out, 1, 0, false, g.endsWithLineComment)
		}
		return
	}
	afterLineComment := false
	commentDepth := depth
	if s.kind(i) == token.END {
		commentDepth++
	}
	if !eof && g.after >= lines {
		lines = 0
	}
	for _, c := range g.comments {
		breaks := c.before
		if breaks > 0 && !eof {
			breaks = max(breaks, lines)
			lines = 0
		}
		s.separate(out, breaks, commentDepth, true, afterLineComment)
		out.WriteString(c.text)
		afterLineComment = strings.HasPrefix(c.text, "//")
	}
	if !eof {
		lines = max(lines, g.after)
		if afterLineComment && s.kind(i).IsOperator() {
			depth++
		}
	}
	s.separate(out, lines, depth, !eof, afterLineComment)
}

// The raw lexer includes a carriage return in a // token. Complete its line
// with LF exactly once, including in files that mix LF and CRLF.
func (s *sourceLayout) separate(out *strings.Builder, lines, depth int, space, afterLineComment bool) {
	if out.Len() == 0 {
		return
	}
	if lines == 0 {
		if space {
			out.WriteByte(' ')
		}
		return
	}
	if afterLineComment {
		out.WriteByte('\n')
		lines--
	}
	for range lines {
		out.WriteString(s.newline)
	}
	for range depth {
		out.WriteString(s.indent)
	}
}
