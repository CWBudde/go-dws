package printer

import (
	"strings"

	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

func (s *sourceLayout) markExpression(node ast.Node) {
	switch n := node.(type) {
	case *ast.UnaryExpression:
		if i := s.index(n.Pos()); s.kind(i) == token.PLUS || s.kind(i) == token.MINUS {
			s.parts[i].unarySign = true
		}
	case *ast.ArrayLiteralExpression:
		if i := s.index(n.Pos()); s.kind(i) == token.LBRACK {
			s.parts[i].array = true
		}
	case *ast.IfExpression:
		if i := s.index(n.Pos()); s.kind(i) == token.IF {
			s.conditions[i] = n
		}
	case *ast.TypeAnnotation:
		s.typeArguments(n.TypeArgs)
	case *ast.Identifier:
		s.typeArguments(n.TypeArgs)
	case *ast.NewExpression:
		s.typeArguments(n.TypeArgs)
	case *ast.GenericTypeRef:
		s.typeArguments(n.TypeArgs)
	}
}

func (s *sourceLayout) typeArguments(args []ast.TypeExpression) {
	if len(args) > 0 && args[0] != nil {
		s.markAngles(s.index(args[0].Pos()) - 1)
	}
}

// Only start an angle group at a type declaration or parsed specialization.
// A single >> can close two nested types. Keep that raw token intact and
// skip the entire group when looking for argument separators.
func (s *sourceLayout) markAngles(open int) {
	if s.kind(open) != token.LESS || s.parts[open].mate >= 0 {
		return
	}
	stack := []int{open}
	for i := open + 1; i < len(s.parts); i++ {
		switch s.kind(i) {
		case token.LESS:
			stack = append(stack, i)
		case token.GREATER, token.GREATER_GREATER:
			for range min(len(s.parts[i].text), len(stack)) {
				s.pair(stack[len(stack)-1], i)
				stack = stack[:len(stack)-1]
			}
			if len(stack) == 0 {
				return
			}
		}
	}
}

// Indent a value continued on the line after its assignment operator.
// If a binary chain starts on a new line with leading operators, the first
// operand lines up with the operands following those operators.
func (s *sourceLayout) initializer(node ast.Node) {
	var op int
	var value ast.Expression
	switch n := node.(type) {
	case *ast.AssignmentStatement:
		op, value = s.index(n.Pos()), n.Value
	case *ast.VarDeclStatement:
		if n.Value == nil {
			return
		}
		op, value = s.next(s.index(n.Pos()), s.last(n.End())+1, token.ASSIGN), n.Value
	case *ast.ConstDecl:
		op, value = s.next(s.index(n.Pos()), s.last(n.End())+1, token.EQ), n.Value
	default:
		return
	}
	if op < 0 || op+1 >= len(s.parts) || value == nil {
		return
	}
	first, end := op+1, s.last(value.End())+1
	operator := s.firstBrokenOperator(value)
	if s.parts[first].lines > 0 || strings.Contains(s.parts[first].gap, "\n") {
		s.indentRange(first, end)
		if operator > first {
			s.parts[first].padding = columns(s.parts[operator].text) + 1
		}
	} else if operator > first {
		s.indentRange(operator, end)
	}
}

func (s *sourceLayout) firstBrokenOperator(value ast.Expression) int {
	// The root of a left-associative chain is its last operator.
	first := -1
	for {
		bin, ok := value.(*ast.BinaryExpression)
		if !ok {
			return first
		}
		if i := s.index(bin.Pos()); i >= 0 && s.parts[i].lines > 0 {
			first = i
		}
		value = bin.Left
	}
}

// Break a conditional as a unit at the actual column where its IF was
// emitted. An ELSE IF chain shares one continuation indent.
func (s *sourceLayout) conditional(i, col int, n *ast.IfExpression) {
	end := s.last(n.End()) + 1
	if s.fits(i+1, end, col) {
		return
	}
	if s.parts[i].lines == 0 {
		s.indentRange(i+1, end)
	}
	for n != nil {
		then := s.last(n.Condition.End()) + 1
		if s.kind(then) != token.THEN {
			return
		}
		after := s.last(n.Consequence.End()) + 1
		s.breakBefore(then+1, 1)
		s.indentRange(then+1, after)
		if n.Alternative == nil || s.kind(after) != token.ELSE {
			return
		}
		s.breakBefore(after, 1)
		s.join(after + 1)
		n = s.conditions[after+1]
		delete(s.conditions, after+1)
	}
}

// Preserve explicit rows. Otherwise pack complete array elements, reserving
// a comma and keeping the last occupied column below the wrapping threshold
// (UAutoFormatTests.BreakupArrayConst). Never split a literal.
func (s *sourceLayout) arrayRows(first, closing, depth int) {
	for i := first; i < closing; i++ {
		if s.parts[i].lines > 0 || strings.Contains(s.parts[i].gap, "\n") {
			return
		}
	}
	indent := depth * columns(s.indent)
	row := first
	for item := first; item < closing; {
		next := s.next(item, closing, token.COMMA)
		if next < 0 {
			next = closing
		}
		if item > row && !s.fits(row+1, next, indent+columns(s.parts[row].text)+2) {
			s.breakBefore(item, 1)
			row = item
		}
		item = next + 1
	}
}
