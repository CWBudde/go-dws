package parser

import (
	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// parseAttribute reads one bracketed constructor. Like ReadNew,
// parseNewExpression starts immediately before the constructor name.
// The opening bracket takes the place of the new token and anchors errors.
func (p *Parser) parseAttribute() ast.Expression {
	open := p.cursor.Current()
	expr := p.parseNewExpression()
	if expr == nil || p.stopped() {
		return nil
	}
	if !p.peekTokenIs(lexer.RBRACK) {
		p.addExpectedStopAt(open, lexer.RBRACK)
		return nil
	}
	p.nextToken()
	return expr
}

// attributeTarget recognizes the declarations whose names can own a
// constructor list. In particular, "N = 1" in a class declares a constant.
func attributeTarget(cursor *TokenCursor) bool {
	switch cursor.Current().Type {
	case lexer.IDENT, lexer.INVARIANTS:
		switch cursor.Peek(1).Type {
		case lexer.COLON, lexer.COMMA, lexer.ASSIGN:
			return true
		}
	case lexer.CLASS:
		switch cursor.Peek(1).Type {
		case lexer.FUNCTION, lexer.PROCEDURE, lexer.METHOD, lexer.PROPERTY, lexer.VAR:
			return true
		}
	case lexer.FUNCTION, lexer.PROCEDURE, lexer.METHOD, lexer.PROPERTY, lexer.CONSTRUCTOR, lexer.DESTRUCTOR:
		return true
	}
	return false
}
