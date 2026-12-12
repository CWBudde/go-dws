package semantic

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

func statementTarget(stmt ast.Statement) ast.Expression {
	switch s := stmt.(type) {
	case *ast.AssignmentStatement:
		return s.Target
	case *ast.ExpressionStatement:
		return s.Expression
	default:
		return nil
	}
}

// ReadPropertyWriteExpr rejects a property used as the entire instruction
// unless it can be called. Inner properties still supply values to the
// surrounding expression, including subsequent member and index accesses.
func (a *Analyzer) rejectUnusedProperty(expr ast.Expression, prop *types.PropertyInfo, pos token.Position, indices ...ast.Expression) bool {
	stmt, ok := a.currentStatement.(*ast.ExpressionStatement)
	if !ok || stmt.Expression != expr || isFunctionPointerType(prop.Type) {
		return false
	}
	// Upstream reads the index arguments before looking for an assignment.
	// A child stop prevents the unused-instruction diagnostic.
	if list, indexed := expr.(*ast.IndexExpression); indexed {
		a.warnDeprecatedPropertyUsage(prop, pos)
		if _, stopped := a.readPropertyIndexArguments(prop, indices, list); stopped {
			return true
		}
	}
	a.addStructuredError(NewInvalidInstructionError(pos))
	// The property declaration and its pending accessors are still intact.
	a.recoverableRoutineErrors++
	return true
}

// ReadPropertyWriteExpr requires a readable receiver before consuming the
// next dot or bracket. Only follow the statement's target, never arguments,
// index values or an assignment's right side.
func writeContinuation(target ast.Expression, member *ast.MemberAccessExpression) (token.Position, bool) {
	for {
		var receiver ast.Expression
		var pos token.Position
		switch n := target.(type) {
		case *ast.InvalidExpression:
			return n.Token.Pos, n.MemberReceiver == member
		case *ast.MemberAccessExpression:
			receiver, pos = n.Object, n.Token.Pos
		case *ast.MethodCallExpression:
			receiver, pos = n.Object, n.Token.Pos
		case *ast.IndexExpression:
			receiver, pos = n.Left, n.Token.Pos
		default:
			return token.Position{}, false
		}
		if receiver == member {
			return pos, true
		}
		target = receiver
	}
}

// containsParserRecovery reports whether expr holds an *ast.InvalidExpression, the
// placeholder the parser leaves where it reported "Expression expected", or a call
// carrying the parser's truncation marker (a stop cut its arguments short). DWScript stops
// compiling at that point, so no semantic diagnostic about the enclosing expression
// may follow it.
func containsParserRecovery(expr ast.Expression) bool {
	if expr == nil {
		return false
	}
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		// Inspect may visit later siblings after pruning a matched child.
		if found {
			return false
		}
		switch node := n.(type) {
		case *ast.InvalidExpression:
			found = true
		case *ast.CallExpression:
			found = node.Truncated
		case *ast.NewExpression:
			found = node.Truncated
		case *ast.MethodCallExpression:
			found = node.Truncated
		case *ast.InheritedExpression:
			found = node.Truncated
		}
		return !found
	})
	return found
}

// reportUnconsumedPropertyValue mirrors how DWScript recovers from assigning to a
// read-only property. Upstream consumes the assignment operator, reports the read-only
// property and ends the statement there, leaving the value unread. The main program's
// statement loop then finds that value where it expects a ';' and stops with
// `Unexpected "<token>"` at the value's first token.
//
// Only a top-level main-program statement gets the follow-up: inside a block the loop
// words it differently. The token is named in upstream's vocabulary only for the kinds
// recognisable from the AST; anything else gets no follow-up rather than a guessed one.
func (a *Analyzer) reportUnconsumedPropertyValue(stmt *ast.AssignmentStatement) {
	if stmt == nil || stmt.Value == nil || a.mainStatement != ast.Statement(stmt) {
		return
	}
	pos := stmt.Value.Pos()
	name := ""
	ast.Inspect(stmt.Value, func(n ast.Node) bool {
		if name != "" || n == nil {
			return false
		}
		if n.Pos() != pos {
			return true
		}
		switch lit := n.(type) {
		case *ast.IntegerLiteral:
			name = "Integer Literal"
		case *ast.FloatLiteral:
			name = "Float Literal"
		case *ast.StringLiteral:
			name = "UnicodeString Literal"
		case *ast.Identifier:
			name = "name"
		case *ast.BooleanLiteral:
			name = "False"
			if lit.Value {
				name = "True"
			}
		case *ast.NilLiteral:
			name = "nil"
		}
		return name == ""
	})
	if name == "" {
		return
	}
	a.addError("Syntax Error: Unexpected \"%s\" [line: %d, column: %d]", name, pos.Line, pos.Column)
}
