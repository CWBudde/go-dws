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
