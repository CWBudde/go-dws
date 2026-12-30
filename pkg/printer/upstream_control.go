package printer

import (
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

func (s *sourceLayout) statement(node ast.Node) {
	switch n := node.(type) {
	case *ast.IfStatement:
		s.body(token.THEN, n.Consequence)
		s.body(token.ELSE, n.Alternative)
	case *ast.ForStatement:
		s.body(token.DO, n.Body)
	case *ast.ForInStatement:
		s.body(token.DO, n.Body)
	case *ast.WhileStatement:
		s.body(token.DO, n.Body)
	case *ast.RepeatStatement:
		s.clauses(s.index(n.Pos()), s.index(n.UntilPos))
	case *ast.CaseStatement:
		s.clauses(s.index(n.OfPos), s.last(n.End()), s.beforeBody(token.ELSE, n.Else))
		for _, branch := range n.Cases {
			s.breakBefore(s.index(branch.Pos()), 1)
		}
	case *ast.TryStatement:
		s.tryStatement(n)
	case *ast.ExceptionHandler:
		// The parser also represents a bare except body as a handler.
		if i := s.index(n.Pos()); s.kind(i) == token.ON {
			s.breakBefore(i, 1)
			s.body(token.DO, n.Statement)
		}
	}
}

func (s *sourceLayout) tryStatement(n *ast.TryStatement) {
	except, fallback, finally := -1, -1, -1
	if clause := n.ExceptClause; clause != nil {
		except = s.index(clause.Pos())
		if clause.ElseBlock != nil {
			fallback = s.beforeBody(token.ELSE, clause.ElseBlock)
		}
	}
	if n.FinallyClause != nil {
		finally = s.index(n.FinallyClause.Pos())
	}
	s.clauses(s.index(n.Pos()), s.last(n.End()), except, fallback, finally)
}

// Indent each body between its header and the next clause or terminator.
// The AST gives us the outer dividers even if a nested statement also has
// an ELSE of its own. Absent clauses have index -1.
func (s *sourceLayout) clauses(header, end int, dividers ...int) {
	if header < 0 || end <= header {
		return
	}
	for _, next := range append(dividers, end) {
		if next <= header || next > end {
			continue
		}
		s.breakBefore(header+1, 1)
		s.indentRange(header+1, next)
		s.breakBefore(next, 1)
		header = next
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
	if keyword == token.ELSE {
		if s.kind(at-1) == token.END {
			s.join(at)
		} else {
			s.breakBefore(at, 1)
		}
		if !s.trivia[first].breaksLine() {
			s.join(first)
			return
		}
	}
	if s.kind(first) == token.BEGIN || s.kind(first) == token.SEMICOLON {
		s.join(first)
		return
	}
	s.breakBefore(first, 1)
	s.indentRange(first, s.last(body.End())+1)
}
