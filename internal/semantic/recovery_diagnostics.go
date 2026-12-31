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

// ReadPropertyWriteExpr consumes the operator, diagnoses the target and
// returns without reading the value. Only the enclosing statement list can
// decide what the untouched token means. Value.Pos may point at an operator
// or a nested expression, so use the parser's original token.
func (a *Analyzer) reportReadOnlyWrite(pos token.Position, name string) {
	stmt, ok := a.currentStatement.(*ast.AssignmentStatement)
	err := NewReadOnlyPropertyError(pos, name)
	if ok && stmt.ValueStart.Pos.IsValid() {
		err.Cursor = stmt.Token.Pos
	}
	a.addStructuredError(err)
	if !ok {
		return
	}
	if a.inPropertyExpr && stmt.Token.Type == token.LPAREN {
		// A synthetic setter has no instruction left after its target fails.
		a.warnNullPropertyWriter(stmt)
		return
	}
	first := stmt.ValueStart
	if !first.Pos.IsValid() {
		return
	}
	switch first.Type {
	case token.SEMICOLON:
		return
	case token.END:
		if a.statementClosers != "" {
			return
		}
	case token.EOF:
		if a.statementClosers != "" {
			a.addPunctuationStop(stmt.Token.Pos, a.statementClosers+" expected")
		}
		return
	}
	a.stopAtUnconsumedValue(first)
}
