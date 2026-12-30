package printer

import (
	"fmt"
	"sort"
	"strings"

	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

// A source layout has exactly one entry for each active token, in physical
// source order. The AST supplies roles, never replacement punctuation. Gaps
// between tokens also contain comments, directives and disabled source.
type sourceLayout struct {
	parts   []sourcePart
	offsets map[int]int
	newline string
	indent  string
	trivia  map[int]sourceGap
}

type sourcePart struct {
	token.Token
	text        string
	gap         string
	mate        int  // matching delimiter, or -1
	parameters  bool // opening parenthesis of a routine header
	lines       int  // required line breaks before the token
	depthChange int  // indentation change at this boundary
}

func formatUpstream(source string, program *ast.Program, raw, active []token.Token, opts Options) (string, error) {
	text := strings.TrimPrefix(source, "\uFEFF")
	s, err := newSourceLayout(text, active, opts)
	if err != nil {
		return "", err
	}
	if len(raw) != len(active) {
		if err := s.attachTrivia(text, raw); err != nil {
			return "", err
		}
	}
	s.markSyntax(program)
	s.blocks()
	result := s.render()
	if text != source {
		result = "\uFEFF" + result
	}
	return result, nil
}

func newSourceLayout(text string, active []token.Token, opts Options) (*sourceLayout, error) {
	s := &sourceLayout{
		parts:   make([]sourcePart, len(active)),
		offsets: make(map[int]int, len(active)),
		newline: "\n", indent: "\t",
	}
	if i := strings.IndexByte(text, '\n'); i > 0 && text[i-1] == '\r' {
		s.newline = "\r\n"
	}
	if opts.UseSpaces {
		s.indent = strings.Repeat(" ", opts.IndentWidth)
	}
	end := 0
	var stack []int
	for i, tok := range active {
		start, stop := tok.Pos.Offset, tok.End().Offset
		if start < end || stop <= start || stop > len(text) {
			return nil, fmt.Errorf("cannot locate token at %s", tok.Pos)
		}
		s.offsets[start] = i
		s.parts[i] = sourcePart{Token: tok, gap: text[end:start], text: text[start:stop], mate: -1}
		end = stop
		switch tok.Type {
		case token.LPAREN, token.LBRACK:
			stack = append(stack, i)
		case token.RPAREN, token.RBRACK:
			if len(stack) == 0 {
				return nil, fmt.Errorf("unmatched delimiter at %s", tok.Pos)
			}
			j := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if (s.kind(j) == token.LPAREN) != (tok.Type == token.RPAREN) {
				return nil, fmt.Errorf("mismatched delimiters at %s", tok.Pos)
			}
			s.pair(j, i)
		}
	}
	if len(stack) > 0 {
		return nil, fmt.Errorf("unmatched delimiter at %s", active[stack[0]].Pos)
	}
	return s, nil
}

func (s *sourceLayout) pair(open, close int) {
	s.parts[open].mate = close
	s.parts[close].mate = open
}

func (s *sourceLayout) kind(i int) token.TokenType {
	if i < 0 || i >= len(s.parts) {
		return token.EOF
	}
	return s.parts[i].Type
}

func (s *sourceLayout) index(pos token.Position) int {
	if i, ok := s.offsets[pos.Offset]; ok && pos.IsValid() {
		return i
	}
	return -1
}

// last returns the last token before an exclusive source end. A declaration's
// span may include its separator, while its block ends on the END keyword.
func (s *sourceLayout) last(end token.Position) int {
	return sort.Search(len(s.parts), func(i int) bool { return s.parts[i].Pos.Offset >= end.Offset }) - 1
}

func (s *sourceLayout) markSyntax(program *ast.Program) {
	for i := range s.parts {
		p := &s.parts[i]
		if p.Type.IsKeyword() && s.kind(i-1) != token.DOT && s.kind(i-1) != token.QUESTION_DOT {
			switch p.Type {
			case token.TRUE:
				p.text = "True"
			case token.FALSE:
				p.text = "False"
			default:
				p.text = token.GetKeywordLiteral(p.text)
			}
		}
	}
	ast.Inspect(program, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.Identifier:
			// Contextual keywords can also name variables and members.
			if i := s.index(n.Token.Pos); i >= 0 && s.kind(i).IsKeyword() {
				s.parts[i].text = s.parts[i].Literal
			}
		case *ast.FunctionDecl:
			if n.Name != nil {
				open := s.last(n.Name.End()) + 1
				if s.kind(open) == token.LPAREN {
					s.parts[open].parameters = true
				}
			}
		case *ast.BlockStatement:
			start, end := s.index(n.Pos()), s.last(n.End())
			if s.kind(start) == token.BEGIN && s.kind(end) == token.END {
				s.pair(start, end)
			}
		case *ast.ClassDecl:
			start, end := s.index(n.Pos()), s.index(n.CompletionPos)
			if s.kind(start) == token.CLASS && s.kind(end) == token.END {
				s.pair(start, end)
			}
		}
		return true
	})
}

func (s *sourceLayout) blocks() {
	for i, p := range s.parts {
		if p.Type == token.BEGIN && p.mate > i {
			s.parts[i+1].lines = 1
			s.parts[i+1].depthChange++
			s.parts[p.mate].lines = 1
			s.parts[p.mate].depthChange--
		}
	}
}

func (s *sourceLayout) needsSpace(i int) bool {
	left, right := s.kind(i-1), s.kind(i)
	if needsTokenSeparator([]byte(s.parts[i-1].text), s.parts[i].text) {
		return true
	}
	switch right {
	case token.SEMICOLON, token.COMMA, token.RPAREN, token.RBRACK, token.DOT, token.DOTDOT, token.QUESTION_DOT:
		return false
	case token.LPAREN, token.LBRACK:
		if left == token.IDENT || left == token.RPAREN || left == token.RBRACK {
			return false
		}
	}
	switch left {
	case token.LPAREN, token.LBRACK, token.DOT, token.DOTDOT, token.QUESTION_DOT, token.AT:
		return false
	}
	return true
}
