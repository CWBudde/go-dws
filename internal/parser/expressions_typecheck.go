package parser

import (
	"strings"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// parseIsExpression parses the 'is' operator which can be used for:
// 1. Type checking: obj is TMyClass
// 2. Boolean value comparison: boolExpr is True, boolExpr is False
// This creates an IsExpression AST node that will be evaluated at runtime.
// Example: obj is TClass  -> Boolean
// PRE: cursor is on IS token
// POST: cursor is on last token of type/expression
func (p *Parser) parseIsExpression(left ast.Expression) ast.Expression {
	builder := p.StartNode()
	isToken := p.cursor.Current()
	expression := &ast.IsExpression{
		BaseNode: ast.BaseNode{Token: isToken},
		Left:     left,
	}

	p.cursor = p.cursor.Advance()

	// Try to parse as type expression first (speculatively)
	// Save full parser state including errors for clean backtracking
	state := p.saveState()
	expression.TargetType = p.parseTypeExpression()
	if !isInvalidTypeExpression(expression.TargetType) && !p.peekTokenIs(lexer.LPAREN) && !p.peekTokenIs(lexer.LBRACK) {
		if annotation, ok := expression.TargetType.(*ast.TypeAnnotation); ok && strings.Contains(annotation.Name, ".") {
			// A qualified spelling can denote either a type or a value member.
			// Keep the original expression tokens for lexical classification.
			p.restoreState(state)
			expression.Right = p.parseExpression(EQUALS)
			builder.FinishWithNode(expression, expression.Right)
			return expression
		}
		builder.FinishWithNode(expression, expression.TargetType)
		return expression
	}

	// If type parsing failed, restore full state (errors + cursor) and try as boolean expression
	// Note: cursor is already positioned at the token after IS from the saved state
	p.restoreState(state)
	expression.TargetType = nil

	// Parse as value expression (boolean comparison)
	// Use EQUALS precedence to prevent consuming following logical operators
	expression.Right = p.parseExpression(EQUALS)
	if expression.Right == nil {
		p.addError("expected expression after 'is' operator", ErrInvalidExpression)
		return expression
	}
	builder.FinishWithNode(expression, expression.Right)
	return expression
}

// parseAsExpression parses the 'as' type casting operator.
// Example: obj as IMyInterface
// This creates an AsExpression AST node that will be evaluated at runtime
// to wrap an object instance in an InterfaceInstance.
// PRE: cursor is on AS token
// POST: cursor is on last token of target type
func (p *Parser) parseAsExpression(left ast.Expression) ast.Expression {
	builder := p.StartNode()
	asToken := p.cursor.Current()
	expression := &ast.AsExpression{
		BaseNode: ast.BaseNode{Token: asToken},
		Left:     left,
	}

	p.cursor = p.cursor.Advance()

	state := p.saveState()
	expression.TargetType = p.parseTypeExpression()
	if !isInvalidTypeExpression(expression.TargetType) && !p.peekTokenIs(lexer.LPAREN) && !p.peekTokenIs(lexer.LBRACK) {
		if annotation, ok := expression.TargetType.(*ast.TypeAnnotation); ok && strings.Contains(annotation.Name, ".") {
			// A qualified spelling can denote either a type or a value member.
			// Keep the original expression tokens for lexical classification.
			p.restoreState(state)
			expression.Right = p.parseExpression(PRODUCT)
			builder.FinishWithNode(expression, expression.Right)
			return expression
		}
		builder.FinishWithNode(expression, expression.TargetType)
		return expression
	}
	p.restoreState(state)
	expression.TargetType = nil
	// AS consumes one term; postfix calls and members remain part of that term.
	expression.Right = p.parseExpression(PRODUCT)
	if expression.Right == nil {
		return expression
	}
	builder.FinishWithNode(expression, expression.Right)
	return expression
}

// parseImplementsExpression parses the 'implements' operator.
// Example: obj implements IMyInterface  -> Boolean
// This creates an ImplementsExpression AST node that will be evaluated
// to check whether the object's class implements the interface.
// PRE: cursor is on IMPLEMENTS token
// POST: cursor is on last token of target operand
func (p *Parser) parseImplementsExpression(left ast.Expression) ast.Expression {
	builder := p.StartNode()
	implementsToken := p.cursor.Current()
	expression := &ast.ImplementsExpression{
		BaseNode: ast.BaseNode{Token: implementsToken},
		Left:     left,
	}

	p.cursor = p.cursor.Advance()

	// Keep named and generic interfaces as types. DWScript's ReadExprAdd
	// also permits a value operand, including a call or an additive expression.
	if p.cursor.Current().Type == lexer.IDENT {
		state := p.saveState()
		target := p.parseTypeExpression()
		if !isInvalidTypeExpression(target) && getPrecedence(p.cursor.Peek(1).Type) <= LESSGREATER {
			expression.TargetType = target
			builder.FinishWithNode(expression, target)
			return expression
		}
		p.restoreState(state)
	}
	expression.Right = p.parseExpression(LESSGREATER)
	if expression.Right != nil {
		builder.FinishWithNode(expression, expression.Right)
	}
	return expression
}
