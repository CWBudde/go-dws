package codedom

import "github.com/cwbudde/go-dws/pkg/token"

// CodeDOM has three binary levels. It groups equal-precedence operators
// from the right, independently of evaluation order in the language AST.
// PRE: first operand. POST: first token outside the expression.
func (r *reader) expression() *node { return r.binary(1) }

func (r *reader) binary(level int) *node {
	if level > 3 {
		return r.composite()
	}
	left := r.binary(level + 1)
	if left == nil || precedence(r.kind(0)) != level {
		return left
	}
	op := r.take()
	if op.token.kind == token.NOT {
		op.add(r.match(token.IN))
	}
	return group("BinaryOperator", left, op, r.binary(level))
}

func precedence(kind token.TokenType) int {
	switch kind {
	case token.EQ, token.NOT_EQ, token.EQ_EQ, token.EXCL_EQ, token.EQ_EQ_EQ,
		token.LESS, token.LESS_EQ, token.GREATER, token.GREATER_EQ, token.IN,
		token.IS, token.IMPLEMENTS, token.IMPLIES, token.INC, token.DEC:
		return 1
	case token.PLUS, token.MINUS, token.OR, token.XOR, token.NOT:
		return 2
	case token.ASTERISK, token.SLASH, token.MOD, token.DIV, token.AND,
		token.CARET, token.AS, token.LESS_LESS, token.GREATER_GREATER,
		token.QUESTION_QUESTION, token.SHL, token.SHR, token.SAR:
		return 3
	}
	return 0
}

// A dotted name is a single reference. After a call or subscript, the
// right hand side of a dot is itself a possibly indexed/called composite.
// PRE: first term. POST: first token after its last suffix.
func (r *reader) composite() *node {
	n := r.primary()
	for n != nil {
		switch r.kind(0) {
		case token.LPAREN:
			n = group("Call", n, r.delimited("Parameters", token.RPAREN))
		case token.LBRACK:
			n = group("Index", n, r.delimited("Indexes", token.RBRACK))
		case token.DOT:
			if !word(r.kind(1)) {
				return n
			}
			return group("Field", n, r.take(), r.composite())
		default:
			return n
		}
	}
	return nil
}

func (r *reader) primary() *node {
	switch r.kind(0) {
	case token.LPAREN:
		return r.delimited("Parenthesis", token.RPAREN)
	case token.LBRACK:
		return r.delimited("Brackets", token.RBRACK)
	case token.INT, token.FLOAT, token.TRUE, token.FALSE, token.NIL:
		return r.take()
	case token.STRING, token.CHAR:
		return r.literal()
	case token.MINUS, token.PLUS, token.AT, token.NOT, token.OLD, token.INC, token.DEC:
		op := r.take()
		return group("UnaryOperator "+op.token.caption(), op, r.expression())
	case token.NEW:
		return group("New", r.take(), r.expression())
	case token.IF:
		return group("IfThenElseExpr", r.take(), r.expression(), r.match(token.THEN), r.expression(), r.match(token.ELSE), r.expression())
	default:
		return r.reference()
	}
}

// A string expression's physical parser span can enclose several raw
// literals, even when their decoded values have different byte lengths.
func (r *reader) literal() *node {
	first := r.take()
	end := r.literalEnd[first.token.pos.Offset]
	parts := []*node{first}
	for r.at(token.CHAR, token.STRING) && r.tokens[0].token.pos.Offset < end {
		parts = append(parts, r.take())
	}
	return list("LiteralStr", parts)
}

func word(k token.TokenType) bool { return k == token.IDENT || k.IsKeyword() }

func (r *reader) reference() *node {
	if !word(r.kind(0)) {
		return nil
	}
	n := group("Reference", r.take())
	for r.at(token.DOT) && word(r.kind(1)) {
		n.add(r.take(), r.take())
	}
	return n
}

// PRE: opening ( or [. POST: first token after its matching delimiter.
func (r *reader) delimited(label string, closeKind token.TokenType) *node {
	n := group(label, r.take())
	if label == "Parenthesis" && word(r.kind(0)) && r.kind(1) == token.COLON {
		tuple := group("NamedTuple")
		for word(r.kind(0)) && r.kind(1) == token.COLON {
			tuple.add(r.take(), r.take(), r.expression())
			if !r.at(token.SEMICOLON) {
				break
			}
			tuple.add(r.take())
		}
		n.add(tuple)
	} else if !r.at(closeKind) {
		args := r.expressionList()
		if label == "Parenthesis" {
			n.add(group("Tuple", args...))
		} else {
			n.add(args...)
		}
	}
	n.add(r.match(closeKind))
	return n
}

func (r *reader) expressionList() []*node {
	var items []*node
	for {
		value := r.expression()
		if value == nil {
			return items
		}
		if r.at(token.DOTDOT) {
			value = group("Range", value, r.take(), r.expression())
		}
		items = append(items, value)
		if !r.at(token.COMMA) {
			return items
		}
		items = append(items, r.take())
	}
}
