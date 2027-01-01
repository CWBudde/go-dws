package codedom

import (
	"slices"

	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

// The reader groups physical tokens for display. Only the language parser
// decides whether a program is well formed.
type reader struct {
	literalEnd, routineEnd map[int]int
	classHeaders           map[int]bool
	tokens, tail           []*node
}

func newReader(s *source) *reader {
	r := &reader{
		literalEnd:   make(map[int]int),
		routineEnd:   make(map[int]int),
		classHeaders: make(map[int]bool),
	}
	if len(s.messages) == 0 {
		ast.Inspect(s.program, func(n ast.Node) bool {
			switch item := n.(type) {
			case *ast.StringLiteral:
				r.literalEnd[item.Pos().Offset] = item.End().Offset
			case *ast.ClassDecl:
				r.classHeaders[item.Pos().Offset] = true
			case *ast.FunctionDecl:
				if item.Body != nil {
					r.routineEnd[item.Pos().Offset] = item.End().Offset
				}
			}
			return true
		})
	}
	var previous *node
	for i := 0; i < len(s.parts); i++ {
		p := &s.parts[i]
		var trivia *node
		switch p.kind {
		case token.COMMENT:
			trivia = group("Comment", leaf(p))
		case token.SWITCH:
			trivia = group("Switch", leaf(p))
			for i+1 < len(s.parts) {
				i++
				trivia.add(leaf(&s.parts[i]))
				if s.parts[i].kind == token.RBRACE {
					break
				}
			}
		default:
			previous = leaf(p)
			previous.before, r.tail = r.tail, nil
			r.tokens = append(r.tokens, previous)
			continue
		}
		if previous != nil && p.pos.Line == previous.token.end.Line {
			previous.children = append(previous.children, trivia)
		} else {
			r.tail = append(r.tail, trivia)
		}
	}
	return r
}

func (r *reader) kind(ahead int) token.TokenType {
	if ahead >= len(r.tokens) {
		return token.EOF
	}
	return r.tokens[ahead].token.kind
}

func (r *reader) at(kinds ...token.TokenType) bool {
	return slices.Contains(kinds, r.kind(0))
}

func (r *reader) take() *node {
	if len(r.tokens) == 0 {
		return nil
	}
	n := r.tokens[0]
	r.tokens = r.tokens[1:]
	return n
}

func (r *reader) match(kinds ...token.TokenType) *node {
	if !r.at(kinds...) {
		return nil
	}
	return r.take()
}

// Lists with no separator and a single element disappear from the outline.
func list(label string, children []*node) *node {
	switch len(children) {
	case 0:
		return nil
	case 1:
		return children[0]
	default:
		return group(label, children...)
	}
}
