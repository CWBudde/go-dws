package printer

import (
	"github.com/cwbudde/go-dws/internal/parser"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// Match the Pratt parser's precedence for the operator we actually emit.
// Constructed ASTs need not carry an operator token.
func binaryPrecedence(op string) int {
	switch ident.Normalize(op) {
	case ":=":
		return parser.ASSIGN
	case "??":
		return parser.COALESCE
	case "implies":
		return parser.IMPLIES
	case "or", "xor":
		return parser.OR
	case "and":
		return parser.AND
	case "=", "<>", "==", "===", "!=", "++", "--", "in", "is", "as", "implements", "not in", "not is", "not as":
		return parser.EQUALS
	case "<", ">", "<=", ">=":
		return parser.LESSGREATER
	case "+", "-":
		return parser.SUM
	case "shl", "shr", "sar", "<<", ">>":
		return parser.SHIFT
	case "*", "/", "div", "mod":
		return parser.PRODUCT
	default:
		return parser.LOWEST
	}
}

// parseNotInIsAs wraps the comparison in a UnaryExpression. Only recover
// the infix spelling when the source places "not" after the left operand.
// A synthesized prefix negation instead needs a grouped comparison.
func infixNot(u *ast.UnaryExpression) (left ast.Expression, op string, right ast.Node) {
	if u.Token.Type != token.NOT || !ident.Equal(u.Operator, "not") {
		return nil, "", nil
	}
	switch e := u.Right.(type) {
	case *ast.BinaryExpression:
		if ident.Equal(e.Operator, "in") {
			left, op, right = e.Left, "not in", e.Right
		}
	case *ast.IsExpression:
		left, op, right = e.Left, "not is", comparisonTarget(e.TargetType, e.Right)
	case *ast.AsExpression:
		left, op, right = e.Left, "not as", comparisonTarget(e.TargetType, e.Right)
	}
	if left == nil || left.Pos().Offset >= u.Token.Pos.Offset {
		return nil, "", nil
	}
	return left, op, right
}

func comparisonTarget(target ast.TypeExpression, value ast.Expression) ast.Node {
	// A qualified name can populate both fields. Only the value retains
	// any following operations, as in "true is obj.value > 0".
	if value != nil {
		return value
	}
	return target
}

// A final if branch consumes the full expression, including any operator
// that follows it. Protect that branch only when another operator follows.
func endsInConditional(node ast.Node) bool {
	for {
		switch e := node.(type) {
		case *ast.IfExpression:
			return true
		case *ast.BinaryExpression:
			node = e.Right
		case *ast.UnaryExpression:
			node = e.Right
		case *ast.IsExpression:
			node = e.Right
		case *ast.AsExpression:
			node = e.Right
		case *ast.ImplementsExpression:
			node = e.Right
		default:
			return false
		}
	}
}

// After "is" a bare leading identifier would be read as a type name,
// leaving the rest of the comparison outside the "is". A following "<"
// makes the parser try type arguments and fall back to a value expression.
func ambiguousIsValue(node ast.Node) bool {
	for {
		e, ok := node.(*ast.BinaryExpression)
		if !ok {
			return false
		}
		if _, ok := e.Left.(*ast.Identifier); ok {
			return e.Operator != "<"
		}
		node = e.Left
	}
}

func expressionPrecedence(node ast.Node) int {
	switch e := node.(type) {
	case *ast.BinaryExpression:
		return binaryPrecedence(e.Operator)
	case *ast.IsExpression, *ast.AsExpression, *ast.ImplementsExpression:
		return parser.EQUALS
	case *ast.UnaryExpression:
		if _, op, _ := infixNot(e); op != "" {
			return parser.EQUALS
		}
		return parser.PREFIX
	case *ast.AddressOfExpression:
		return parser.PREFIX
	default:
		// Explicit groups, primary expressions and postfix chains bind
		// tightly enough for any operand position.
		return parser.CALL
	}
}
