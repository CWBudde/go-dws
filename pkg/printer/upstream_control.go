package printer

import (
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

func (s *sourceLayout) statement(node ast.Node) {
	switch n := node.(type) {
	case *ast.IfStatement:
		s.body(token.THEN, n.Consequence)
		if at := s.beforeBody(token.ELSE, n.Alternative); at >= 0 {
			if s.kind(at-1) == token.END {
				s.join(at)
			} else {
				s.breakBefore(at, 1)
			}
			s.join(at + 1)
		}
	case *ast.ForStatement:
		s.body(token.DO, n.Body)
	case *ast.ForInStatement:
		s.body(token.DO, n.Body)
	case *ast.WhileStatement:
		s.body(token.DO, n.Body)
	case *ast.RepeatStatement:
		first, until := s.index(n.Pos())+1, s.index(n.UntilPos)
		if first > 0 && until >= first {
			s.breakBefore(first, 1)
			s.breakBefore(until, 1)
			s.indentRange(first, until)
		}
	}
}

// An assignment's Pos is the operator. Look back across its target for the
// keyword, jumping over selectors whose index can have its own condition.
func (s *sourceLayout) beforeBody(kind token.TokenType, body ast.Statement) int {
	if body == nil {
		return -1
	}
	for i := s.index(body.Pos()) - 1; i >= 0; i-- {
		if s.kind(i) == kind {
			return i
		}
		if s.kind(i) == token.SEMICOLON {
			break
		}
		if j := s.parts[i].mate; j >= 0 && j < i {
			i = j
		}
	}
	return -1
}

func (s *sourceLayout) body(keyword token.TokenType, body ast.Statement) {
	at := s.beforeBody(keyword, body)
	if at < 0 {
		return
	}
	first := at + 1
	if s.kind(first) == token.BEGIN {
		s.join(first)
		return
	}
	s.breakBefore(first, 1)
	s.indentRange(first, s.last(body.End())+1)
}
