package lexer

import (
	"maps"
	"slices"

	"github.com/cwbudde/go-dws/pkg/ident"
)

// Keep a pending declaration until its terminating semicolon. Publishing a
// value earlier would make a prefix such as the 1 in 1+1 visible to $IF.
type constTracker struct {
	values       map[string]ifValue
	pending      []Token
	active       bool
	continuation bool
}

func (c constTracker) clone() constTracker {
	c.values = maps.Clone(c.values)
	c.pending = slices.Clone(c.pending)
	return c
}

// trackConst receives each active token once, including during lookahead.
func (l *Lexer) trackConst(tok Token) {
	c := &l.constants
	if tok.Type == CONST {
		c.active, c.continuation, c.pending = true, false, nil
		return
	}
	if !c.active || tok.Type == COMMENT {
		return
	}
	// Match the parser's declaration headers. After the first declaration,
	// NAME := value is a statement and ends the section.
	switch len(c.pending) {
	case 0:
		if tok.Type != IDENT {
			c.active = false
			return
		}
	case 1:
		if tok.Type != EQ && tok.Type != COLON && (tok.Type != ASSIGN || c.continuation) {
			c.active, c.pending = false, nil
			return
		}
	}
	if tok.Type != SEMICOLON {
		c.pending = append(c.pending, tok)
		return
	}
	decl := c.pending
	c.pending, c.continuation = nil, true
	assign := slices.IndexFunc(decl, func(t Token) bool { return t.Type == EQ || t.Type == ASSIGN })
	if assign < 0 {
		c.active = false
		return
	}
	if c.values == nil {
		c.values = make(map[string]ifValue)
	}
	// Leave unsupported declarations available to Declared. Report an
	// error only when an active condition actually needs their value.
	expr := conditionalExpr{lexer: l, tokens: trimDeprecated(decl[assign+1:])}
	c.values[ident.Normalize(decl[0].Literal)] = expr.evaluate()
}

// trimDeprecated drops the optional `deprecated ['message']` suffix, which
// follows the value of a constant declaration but is not part of it.
func trimDeprecated(value []Token) []Token {
	n := len(value)
	if n > 1 && value[n-1].Type == STRING && value[n-2].Type == DEPRECATED {
		return value[:n-2]
	}
	if n > 0 && value[n-1].Type == DEPRECATED {
		return value[:n-1]
	}
	return value
}
