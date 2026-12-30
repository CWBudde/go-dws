package parser

import (
	"strings"
	"unicode/utf8"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

func (p *Parser) parseAsyncRoutine() *ast.FunctionDecl {
	t := p.cursor.Peek(1)
	if t.Type != lexer.PROCEDURE && t.Type != lexer.FUNCTION {
		p.recordStop(NewParserError(t.Pos, t.Length(), "Procedure or function expected", ErrUnexpectedToken))
		return nil
	}
	p.cursor = p.cursor.Advance()
	fn := p.parseFunctionDeclaration()
	if fn != nil {
		fn.IsAsync = true
	}
	return fn
}

// The lexer supplies one token so that lookahead never treats JS as
// Pascal. Rebuild only the host references as ordinary expression nodes.
func (p *Parser) parseJavaScript() ast.Statement {
	t := p.cursor.Current()
	stmt := &ast.JavaScriptStatement{BaseNode: ast.BaseNode{Token: t, EndPos: t.End()}}
	source := t.Literal[3:]
	pos := t.Pos
	pos.Offset += 3
	pos.Column += 3
	cursor := 0
	advance := func(to int) {
		for _, r := range source[cursor:to] {
			if r == '\n' {
				pos.Line++
				pos.Column = 1
			} else {
				pos.Column++
			}
		}
		pos.Offset += to - cursor
		cursor = to
	}
	stop, ok := lexer.ScanJavaScript(source, func(start, end int) {
		stmt.Fragments = append(stmt.Fragments, source[cursor:start])
		advance(start + 1)
		var expr ast.Expression
		for _, name := range strings.Split(source[cursor:end], ".") {
			if name == "" || len(name) > 0 && name[0] >= '0' && name[0] <= '9' {
				p.recordStop(NewParserError(pos, 1, "Name expected", ErrInvalidSyntax))
				return
			}
			tok := lexer.NewToken(lexer.IDENT, name, pos)
			pos.Column += utf8.RuneCountInString(name)
			pos.Offset += len(name)
			cursor += len(name)
			base := ast.BaseNode{Token: tok, EndPos: pos}
			id := &ast.Identifier{BaseNode: base, Value: name}
			switch {
			case expr != nil:
				expr = &ast.MemberAccessExpression{BaseNode: base, Object: expr, Member: id}
			case ident.Equal(name, "Self"):
				expr = &ast.SelfExpression{BaseNode: base}
			default:
				expr = id
			}
			if cursor < end {
				advance(cursor + 1)
			}
		}
		stmt.Bindings = append(stmt.Bindings, expr)
	})
	if !ok {
		p.recordStop(NewParserError(t.End(), 1, "End of block expected", ErrMissingEnd))
		return nil
	}
	stmt.Fragments = append(stmt.Fragments, source[cursor:stop])
	return stmt
}
