package parser

import (
	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Query words are ordinary, unescaped identifiers everywhere in the lexer.
func queryWord(t lexer.Token, word string) bool {
	return t.Type == lexer.IDENT && ident.Equal(t.Literal, word) && t.End().Offset-t.Pos.Offset == len(t.Literal)
}

// A clause starter can also name a field or variable. Only treat it as
// a missing operand when the following token rules out a name at this point.
func queryClauseInsteadOfName(t, next lexer.Token) bool {
	switch {
	case queryWord(t, "order"), queryWord(t, "group"):
		return queryWord(next, "by")
	case queryWord(t, "into"):
		return next.Type == lexer.AT
	case queryWord(t, "where"), queryWord(t, "select"):
		return next.Type == lexer.IDENT && !ident.Contains([]string{"where", "group", "order", "select", "into", "asc", "desc"}, next.Literal)
	}
	return false
}

// In "to from step 2" the loop owns STEP. It can also name a source,
// e.g. "to from step[0] into @Count step 2". Prefer the ordinary loop
// only if what follows STEP really is a complete stride before DO.
func (p *Parser) querySourceFollows() bool {
	source := p.cursor.Peek(1)
	if source.Type != lexer.STEP || !p.ctx.Flags().ParsingForBound {
		return p.isIdentifierToken(source.Type)
	}
	if _, ok := p.prefixParseFns[p.cursor.Peek(2).Type]; !ok {
		return true
	}
	state := p.saveState()
	defer p.restoreState(state)
	flags := p.ctx.Flags()
	flags.ParsingForBound = false
	p.ctx.SetFlags(flags)
	p.cursor = p.cursor.AdvanceN(2)
	p.parseExpression(LOWEST)
	return len(p.errors) != len(state.errors) || !p.peekTokenIs(lexer.DO)
}

// The caller has seen "from" followed by a name. Leave the cursor on
// the last query token so a containing call or statement owns its delimiter.
func (p *Parser) parseJSONQuery() ast.Expression {
	q := &ast.JSONQueryExpression{BaseNode: ast.BaseNode{Token: p.cursor.Current()}}
	if queryClauseInsteadOfName(p.cursor.Peek(1), p.cursor.Peek(2)) {
		p.queryError("JSON query source expected")
		return &ast.InvalidExpression{BaseNode: q.BaseNode, Reason: "missing query source"}
	}
	// Names within a query (including the source) may themselves be "from".
	p.jsonQueries = false
	defer func() { p.jsonQueries = true }()
	p.nextToken()
	q.Source = p.parseExpression(PREFIX)
	if !p.stopped() {
		p.parseQueryClauses(q)
	}
	q.EndPos = p.endPosFromToken(p.cursor.Current())
	return q
}

func (p *Parser) parseQueryClauses(q *ast.JSONQueryExpression) {
	if queryWord(p.cursor.Peek(1), "where") {
		p.nextToken()
		q.WhereKeyword = p.cursor.Current().Literal
		if _, ok := p.prefixParseFns[p.cursor.Peek(1).Type]; !ok {
			p.queryError("Expression expected")
			return
		}
		p.nextToken()
		q.Where = p.parseExpression(ASSIGN)
		if queryClauseInsteadOfName(p.cursor.Current(), p.cursor.Peek(1)) {
			p.recordStop(p.errorAtToken(p.cursor.Current(), "Expression expected", ErrInvalidExpression))
			return
		}
	}
	if queryWord(p.cursor.Peek(1), "group") {
		q.GroupByKeyword = p.queryBy()
		if q.GroupByKeyword == "" {
			return
		}
		q.GroupBy = p.queryFields()
	}
	if queryWord(p.cursor.Peek(1), "order") {
		q.OrderByKeyword = p.queryBy()
		if q.OrderByKeyword == "" {
			return
		}
		q.OrderBy = p.queryOrder()
	}
	if queryWord(p.cursor.Peek(1), "select") {
		p.nextToken()
		q.SelectKeyword = p.cursor.Current().Literal
		q.Select = p.queryFields()
	}
	if queryWord(p.cursor.Peek(1), "into") {
		p.nextToken()
		q.IntoKeyword = p.cursor.Current().Literal
		if !p.peekTokenIs(lexer.AT) {
			p.queryError("Function reference expected after into")
			return
		}
		p.nextToken()
		q.Into = p.parseAddressOfExpression()
	}
	if p.peekTokenIs(lexer.IDENT) {
		p.queryError("Invalid JSON query clause")
	}
}

func (p *Parser) queryBy() string {
	p.nextToken()
	word := p.cursor.Current().Literal
	if !queryWord(p.cursor.Peek(1), "by") {
		p.queryError(`"by" expected after ` + word)
		return ""
	}
	p.nextToken()
	return word + " " + p.cursor.Current().Literal
}

func (p *Parser) queryError(message string) {
	p.recordStop(p.errorAtToken(p.cursor.Peek(1), message, ErrInvalidExpression))
}

func (p *Parser) queryField() *ast.Identifier {
	t := p.cursor.Peek(1)
	if !p.isIdentifierToken(t.Type) || queryClauseInsteadOfName(t, p.cursor.Peek(2)) {
		p.queryError("Field name expected")
		return nil
	}
	p.nextToken()
	return &ast.Identifier{BaseNode: ast.BaseNode{Token: t, EndPos: p.endPosFromToken(t)}, Value: t.Literal}
}

func (p *Parser) queryFields() []*ast.Identifier {
	var fields []*ast.Identifier
	for {
		field := p.queryField()
		if field == nil {
			return fields
		}
		fields = append(fields, field)
		if !p.peekTokenIs(lexer.COMMA) {
			return fields
		}
		p.nextToken()
	}
}

func (p *Parser) queryOrder() []*ast.JSONOrderNode {
	var keys []*ast.JSONOrderNode
	for {
		field := p.queryField()
		if field == nil {
			return keys
		}
		key := &ast.JSONOrderNode{BaseNode: field.BaseNode, Field: field}
		if t := p.cursor.Peek(1); queryWord(t, "asc") || queryWord(t, "desc") {
			p.nextToken()
			key.Direction = t
			key.EndPos = p.endPosFromToken(t)
		}
		keys = append(keys, key)
		if !p.peekTokenIs(lexer.COMMA) {
			return keys
		}
		p.nextToken()
	}
}
