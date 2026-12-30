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
	offsets    map[int]int
	trivia     map[int]sourceGap
	conditions map[int]*ast.IfExpression
	newline    string
	indent     string
	parts      []sourcePart
	finalLines int
}

type sourcePart struct {
	text string
	gap  string
	token.Token
	mate        int  // matching delimiter, or -1
	lines       int  // required line breaks before the token
	depthChange int  // indentation change at this boundary
	padding     int  // extra spaces to align a leading binary operator
	parameters  bool // opening parenthesis of a routine header
	array       bool // opening bracket of an array constant
	typeName    bool // already indented, including implicit set enumerations
	unarySign   bool // + or - introducing an operand, including range endpoints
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
	s.boundaries()
	s.applyRules(program)
	result := s.render()
	if text != source {
		result = "\uFEFF" + result
	}
	return result, nil
}

func newSourceLayout(text string, active []token.Token, opts Options) (*sourceLayout, error) {
	s := &sourceLayout{
		parts:      make([]sourcePart, len(active)),
		offsets:    make(map[int]int, len(active)),
		conditions: make(map[int]*ast.IfExpression),
		newline:    "\n",
		indent:     opts.indentation(1),
		finalLines: 1,
	}
	if i := strings.IndexByte(text, '\n'); i > 0 && text[i-1] == '\r' {
		s.newline = "\r\n"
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

func (s *sourceLayout) pair(open, closing int) {
	s.parts[open].mate = closing
	s.parts[closing].mate = open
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

func (s *sourceLayout) normalizeKeywords() {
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
}

func (s *sourceLayout) markSyntax(program *ast.Program) {
	s.normalizeKeywords()
	ast.Inspect(program, func(node ast.Node) bool {
		s.markExpression(node)
		switch n := node.(type) {
		case *ast.Identifier:
			// Contextual keywords can also name variables and members.
			if i := s.index(n.Token.Pos); i >= 0 && s.kind(i).IsKeyword() {
				s.parts[i].text = s.parts[i].Literal
			}
		case *ast.FunctionDecl:
			s.markParameters(n.Name)
			if len(n.ClassTypeParams) > 0 && n.ClassName != nil {
				s.markAngles(s.index(n.ClassName.Pos()) + 1)
			}
		case *ast.InterfaceMethodDecl:
			s.markParameters(n.Name)
		case *ast.ClassDecl:
			s.markTypeBody(n.Name, n.End(), token.CLASS)
		case *ast.RecordDecl:
			s.markTypeBody(n.Name, n.End(), token.RECORD)
		case *ast.InterfaceDecl:
			s.markTypeBody(n.Name, n.End(), token.INTERFACE)
		case *ast.HelperDecl:
			s.markTypeBody(n.Name, n.End(), token.HELPER)
		case *ast.AnonymousRecordExpression:
			s.markEnd(s.index(n.Pos()), n.End())
		}
		return true
	})
	s.pairBlocks()
}

// BEGIN also occurs in routines with locals whose synthetic BlockStatement
// starts on a separator. Pair the remaining statement blocks after marking
// the ends belonging to structured types.
func (s *sourceLayout) pairBlocks() {
	var stack []int
	for i := range s.parts {
		if s.kind(i-1) == token.DOT || s.kind(i-1) == token.QUESTION_DOT {
			continue
		}
		switch s.kind(i) {
		case token.BEGIN, token.TRY, token.CASE:
			stack = append(stack, i)
		case token.END:
			if len(stack) > 0 && s.parts[i].mate < 0 {
				s.pair(stack[len(stack)-1], i)
				stack = stack[:len(stack)-1]
			}
		}
	}
}

func (s *sourceLayout) applyRules(program *ast.Program) {
	for i := range s.parts {
		switch s.kind(i) {
		case token.CLASS, token.RECORD, token.INTERFACE:
			if end := s.parts[i].mate; end > i {
				s.members(s.afterAncestry(i, end), end)
			}
		}
	}
	// Helper declarations can expose a member through two lists. Apply
	// indentation once even when the visitor reaches a shared child twice.
	seen := make(map[ast.Node]bool)
	ast.Inspect(program, func(node ast.Node) bool {
		if seen[node] {
			return false
		}
		seen[node] = true
		s.declaration(node)
		s.statement(node)
		s.initializer(node)
		return true
	})
}

// next finds a token at the current nesting level. Matched groups can
// contain the same punctuation as their enclosing declaration.
func (s *sourceLayout) next(start, limit int, kind token.TokenType) int {
	for i := max(0, start); i < min(limit, len(s.parts)); i++ {
		if s.kind(i) == kind {
			return i
		}
		if end := s.parts[i].mate; end > i {
			i = end
		}
	}
	return -1
}

func (s *sourceLayout) join(i int) {
	if i >= 0 && i < len(s.parts) {
		s.parts[i].lines = 0
	}
}

func (s *sourceLayout) needsSpace(i int) bool {
	left, right := s.kind(i-1), s.kind(i)
	if needsTokenSeparator([]byte(s.parts[i-1].text), s.parts[i].text) {
		return true
	}
	if s.parts[i-1].unarySign || (left == token.LESS && s.parts[i-1].mate >= 0) {
		return false
	}
	switch right {
	case token.LESS, token.GREATER, token.GREATER_GREATER:
		return s.parts[i].mate < 0
	case token.SEMICOLON, token.COMMA, token.RPAREN, token.RBRACK, token.DOT, token.DOTDOT, token.QUESTION_DOT:
		return false
	case token.LPAREN, token.LBRACK:
		if left == token.IDENT || left == token.RPAREN || left == token.RBRACK ||
			((left == token.GREATER || left == token.GREATER_GREATER) && s.parts[i-1].mate >= 0) {
			return false
		}
	}
	switch left {
	case token.LPAREN, token.LBRACK, token.DOT, token.DOTDOT, token.QUESTION_DOT, token.AT:
		return false
	}
	return true
}
