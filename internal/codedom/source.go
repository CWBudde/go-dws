// Package codedom builds syntax-only Pascal source outlines. It does not
// resolve names, evaluate directives, load dependencies or execute code.
package codedom

import (
	"cmp"
	"slices"
	"strings"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/parser"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

type source struct {
	program  *ast.Program
	parts    []piece
	messages []diagnostic
}

type diagnostic struct {
	text string
	pos  token.Position
}

// A piece covers exactly the source bytes of a token, before decoding.
// Several pieces can share one AST literal. Comments and switches have no
// corresponding AST node.
type piece struct {
	text              string
	pos, end          token.Position
	kind              token.TokenType
	preLine, lineFeed bool
}

func parseSource(code string) *source {
	// Both passes disable the preprocessor. Let the language parser see
	// joined literals and ordinary (comment-free) token boundaries.
	p := parser.NewForOutline(code)
	s := &source{program: p.ParseProgram()}
	for _, e := range p.Errors() {
		s.messages = append(s.messages, diagnostic{e.Message, e.Pos})
	}

	// Use the raw pass for lexical diagnostics, including inactive text. All
	// reported byte offsets are relative to the source after the initial BOM.
	text := strings.TrimPrefix(code, "\uFEFF")
	l := lexer.New(code, lexer.WithRawComments(), lexer.WithLiteralPieces())
	for tok := l.NextToken(); tok.Type != token.EOF; tok = l.NextToken() {
		raw := text[tok.Pos.Offset:tok.End().Offset]
		part := piece{text: raw, pos: tok.Pos, end: tok.End(), kind: tok.Type}
		switch {
		case tok.Type == token.COMMENT && strings.HasPrefix(raw, "{$"):
			s.addSwitch(part)
		case tok.Type == token.ILLEGAL && strings.HasPrefix(raw, "{$"):
			s.messages = append(s.messages, diagnostic{"Unterminated directive", tok.Pos})
			s.add(part)
		case tok.Type == token.ILLEGAL && (strings.HasPrefix(raw, "/*") || strings.HasPrefix(raw, "(*") || strings.HasPrefix(raw, "{")):
			// CodeDOM treats a comment still open at EOF as a tail comment.
			part.kind = token.COMMENT
			s.add(part)
		default:
			s.add(part)
		}
	}
	for _, e := range l.Errors() {
		s.messages = append(s.messages, diagnostic{e.Message, e.Pos})
	}
	// Keep the parser's order for messages at the same physical position.
	slices.SortStableFunc(s.messages, func(a, b diagnostic) int {
		return cmp.Compare(a.pos.Offset, b.pos.Offset)
	})
	return s
}

// A token owns the line break after it. An intervening empty line is
// recorded on the next token as well. A final comment ends its own line.
func (s *source) add(p piece) {
	if n := len(s.parts); n > 0 {
		prev := &s.parts[n-1]
		gap := p.pos.Line - prev.end.Line
		prev.lineFeed = gap > 0
		p.preLine = gap > 1
	}
	p.lineFeed = p.kind == token.COMMENT
	s.parts = append(s.parts, p)
}

// A raw directive is one comment to the Go lexer. Expose its introducer,
// arguments and closing brace as separate spans without processing it.
func (s *source) addSwitch(p piece) {
	rebase := func(pos token.Position) token.Position {
		pos.Offset += p.pos.Offset + 2
		if pos.Line == 1 {
			pos.Column += p.pos.Column + 1
		}
		pos.Line += p.pos.Line - 1
		return pos
	}
	body := p.text[2 : len(p.text)-1]
	l := lexer.New(body, lexer.WithRawComments(), lexer.WithLiteralPieces())
	head := l.NextToken()
	if head.Pos.Offset != 0 || (head.Type != token.IDENT && !head.Type.IsKeyword()) {
		s.messages = append(s.messages, diagnostic{"Switch name expected", p.pos})
		p.kind = token.ILLEGAL
		s.add(p)
		return
	}
	s.add(piece{kind: token.SWITCH, text: p.text[:2+head.End().Offset], pos: p.pos, end: rebase(head.End())})
	for tok := l.NextToken(); tok.Type != token.EOF; tok = l.NextToken() {
		s.add(piece{kind: tok.Type, text: body[tok.Pos.Offset:tok.End().Offset], pos: rebase(tok.Pos), end: rebase(tok.End())})
	}
	// Only this lexer sees the arguments. Give its messages the same
	// source coordinates as the raw tokens before merging diagnostics.
	for _, e := range l.Errors() {
		s.messages = append(s.messages, diagnostic{e.Message, rebase(e.Pos)})
	}
	closePos := p.end
	closePos.Offset--
	closePos.Column--
	s.add(piece{kind: token.RBRACE, text: "}", pos: closePos, end: p.end})
}
