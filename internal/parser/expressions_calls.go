package parser

import (
	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// parseCallExpression parses a function call expression.
// Also handles typed record literals: TypeName(field: value)
// PRE: cursor is LPAREN
// POST: cursor is RPAREN
func (p *Parser) parseCallExpression(function ast.Expression) ast.Expression {
	// Check if this might be a typed record literal
	// Pattern: Identifier(Identifier:Expression, ...)
	if ident, ok := function.(*ast.Identifier); ok {
		open, first := p.cursor.Current(), p.cursor.Peek(1)
		// A bare name in a routine may be an implicit Self property.
		if p.routineName != "" {
			if boundary := p.callBoundary(first); boundary != nil {
				return &ast.CallExpression{
					BaseNode: ast.BaseNode{Token: open, EndPos: open.End()},
					Function: ident, ParenPos: open.Pos, Interruption: boundary, Truncated: true,
				}
			}
		}
		expr := p.parseCallOrRecordLiteral(ident)
		if call, ok := expr.(*ast.CallExpression); ok && p.routineName != "" && first.Type != lexer.RPAREN {
			call.ParenPos = open.Pos
			call.Interruption = p.propertyPunctuation(first)
		}
		return expr
	}

	// Normal function call (non-identifier function)
	builder := p.StartNode()
	lparenToken := p.cursor.Current()

	exp := &ast.CallExpression{
		BaseNode: ast.BaseNode{Token: lparenToken},
		Function: function,
	}

	nextToken := p.cursor.Peek(1)
	if nextToken.Type == lexer.RPAREN {
		// Empty-argument call on a non-identifier callee (a[i](), f()()).
		// Consume '(' so the cursor lands on ')', matching a normal call — else
		// the postfix loop re-reads '(' and fails ("Expression expected").
		p.cursor = p.cursor.Advance()
		return builder.Finish(exp).(ast.Expression)
	}
	if nextToken.Type == lexer.SEMICOLON || nextToken.Type == lexer.END ||
		nextToken.Type == lexer.EOF {
		return builder.Finish(exp).(ast.Expression)
	}

	exp.Arguments, exp.Truncated, exp.ArgumentCommas = p.parseCallArguments()
	return builder.Finish(exp).(ast.Expression) // cursor is now at RPAREN
}

// A reintroduced property accepts only an immediate ')'. A later closer
// can finish an ordinary call but cannot consume this token for a property.
func (p *Parser) propertyPunctuation(first lexer.Token) *ast.CallInterruption {
	return &ast.CallInterruption{First: first, UnclosedGroup: p.insideParentheses}
}

// callBoundary leaves a statement boundary immediately after '('
// unread. A reintroduced property can recover at this point and continue.
// Other calls use the provisional stop at the same token. A fatal directive
// owns the synthetic end of input and must not produce another stop.
func (p *Parser) callBoundary(first lexer.Token) *ast.CallInterruption {
	if first.Type != lexer.SEMICOLON && first.Type != lexer.END && first.Type != lexer.EOF {
		return nil
	}
	if p.l != nil && p.l.StoppedByFatal() && p.atTruncatedEnd() {
		return &ast.CallInterruption{First: first, ByDirective: true}
	}
	p.deferExpressionStop(first)
	return p.propertyPunctuation(first)
}

// parseCallOrRecordLiteral parses either a function call or a typed record literal.
// They have the same syntax initially: Identifier(...)
// The difference is whether the arguments are field initializers (name: value) or expressions.
// PRE: cursor is LPAREN
// POST: cursor is RPAREN
func (p *Parser) parseCallOrRecordLiteral(typeName *ast.Identifier) ast.Expression {
	// Empty parentheses -> function call
	nextToken := p.cursor.Peek(1)
	if nextToken.Type == lexer.RPAREN {
		return p.parseEmptyCall(typeName)
	}

	// Non-identifier first element -> must be function call
	if nextToken.Type != lexer.IDENT {
		return p.parseCallWithExpressionList(typeName)
	}

	// We have: TypeName(IDENT ...
	// Parse arguments/fields and determine type based on whether ALL have colons
	items, allHaveColons, commas := p.parseArgumentsOrFields(lexer.RPAREN)
	if p.stopped() {
		// The list was cut short by a compiler stop. A partial record literal
		// is not retained; a call keeps its completed positional arguments.
		if allHaveColons {
			return nil
		}
		call := p.buildTruncatedCallFromFields(typeName, items)
		call.ArgumentCommas = commas
		return call
	}

	if allHaveColons {
		// All items were field initializers -> record literal
		return p.buildRecordLiteral(typeName, items)
	}

	// Some or no items had colons -> function call
	call := p.buildCallExpressionFromFields(typeName, items)
	call.ArgumentCommas = commas
	return call
}

// parseEmptyCall creates a call expression with no arguments.
// PRE: cursor.Peek(1) is RPAREN
// POST: cursor is at RPAREN
func (p *Parser) parseEmptyCall(typeName *ast.Identifier) *ast.CallExpression {
	builder := p.StartNode()
	lparenPos := p.cursor.Current().Pos
	// Advance to RPAREN
	p.cursor = p.cursor.Advance()
	rparenToken := p.cursor.Current()

	exp := &ast.CallExpression{
		BaseNode: ast.BaseNode{
			Token: rparenToken,
		},
		ParenPos:  lparenPos,
		Function:  typeName,
		Arguments: []ast.Expression{},
	}
	expr, _ := builder.Finish(exp).(*ast.CallExpression)
	return expr
}

// parseCallWithExpressionList parses a function call using the expression list parser.
// PRE: cursor is at LPAREN, cursor.Peek(1) is not RPAREN
// POST: cursor is at RPAREN
func (p *Parser) parseCallWithExpressionList(typeName *ast.Identifier) *ast.CallExpression {
	builder := p.StartNode()
	lparenToken := p.cursor.Current()

	exp := &ast.CallExpression{
		BaseNode: ast.BaseNode{
			Token: lparenToken,
		},
		Function: typeName,
	}

	exp.Arguments, exp.Truncated, exp.ArgumentCommas = p.parseCallArguments()

	// Set end position to RPAREN
	expr, _ := builder.Finish(exp).(*ast.CallExpression)
	return expr
}

// buildRecordLiteral creates a record literal expression from field initializers.
func (p *Parser) buildRecordLiteral(typeName *ast.Identifier, fields []*ast.FieldInitializer) *ast.RecordLiteralExpression {
	return &ast.RecordLiteralExpression{
		BaseNode: ast.BaseNode{Token: p.cursor.Current()},
		TypeName: typeName,
		Fields:   fields,
	}
}

// buildCallExpressionFromFields creates a call expression by extracting arguments from field initializers.
// Handles the case where some items might have names (which shouldn't happen, but we're defensive).
func (p *Parser) buildCallExpressionFromFields(typeName *ast.Identifier, items []*ast.FieldInitializer) *ast.CallExpression {
	args := make([]ast.Expression, len(items))
	for i, item := range items {
		if item.Name != nil {
			// Shouldn't happen if allHaveColons is false, but handle defensively
			args[i] = item.Name
		} else {
			args[i] = item.Value
		}
	}

	return &ast.CallExpression{
		BaseNode:  ast.BaseNode{Token: p.cursor.Current()},
		Function:  typeName,
		Arguments: args,
	}
}

// buildTruncatedCallFromFields creates a call cut short by a compiler stop from
// the completed positional items (see parseCallArguments).
func (p *Parser) buildTruncatedCallFromFields(typeName *ast.Identifier, items []*ast.FieldInitializer) *ast.CallExpression {
	args := make([]ast.Expression, 0, len(items))
	for _, item := range items {
		if item.Name == nil {
			args = append(args, item.Value)
		}
	}
	return &ast.CallExpression{
		BaseNode:  ast.BaseNode{Token: p.cursor.Current()},
		Function:  typeName,
		Arguments: args,
		Truncated: true,
	}
}

// parseArgumentsOrFields parses a list that could be either function arguments or record fields.
// Returns the parsed items and whether ALL of them were colon-based fields.
// PRE: cursor is on LPAREN
// POST: cursor is on end token
func (p *Parser) parseArgumentsOrFields(end lexer.TokenType) ([]*ast.FieldInitializer, bool, []lexer.Position) {
	defer p.enterParentheses()()
	var commas []lexer.Position
	var items []*ast.FieldInitializer
	allHaveColons := true

	// Check for empty list
	nextToken := p.cursor.Peek(1)
	if nextToken.Type == end {
		p.cursor = p.cursor.Advance() // consume end token
		return items, true, commas    // empty list
	}

	// Move to first element
	p.cursor = p.cursor.Advance()

	for {
		// Parse either a field initializer (name: value) or plain expression
		mark := len(p.errors)
		item, hasColon := p.parseSingleArgumentOrField()
		if item == nil {
			return items, false, commas
		}
		keep, stop := p.finishArgument(item.Value, mark)
		if !keep {
			return items, false, commas
		}
		if !hasColon {
			allHaveColons = false
		}
		items = append(items, item)
		if stop {
			return items, allHaveColons, commas
		}

		recoveredOnBoundary := isInvalidExpression(item.Value) &&
			(p.cursor.Current().Type == end || p.cursor.Current().Type == lexer.COMMA || p.cursor.Current().Type == lexer.SEMICOLON)
		if recoveredOnBoundary {
			if p.cursor.Current().Type == end {
				break
			}
			if p.cursor.Peek(1).Type == end {
				p.cursor = p.cursor.Advance()
				break
			}
			p.cursor = p.cursor.Advance()
			continue
		}

		// Only a field initializer is separated by ';'. After a positional
		// argument, ReadArguments' missing closer is an AddCompilerStop upstream
		// (`TMyObject(m;`, FailureScripts/class_cast).
		if !hasColon && p.cursor.Peek(1).Type == lexer.SEMICOLON {
			p.addExpectedStop(end)
			return items, false, commas
		}

		if next := p.cursor.Peek(1); next.Type == lexer.COMMA {
			commas = append(commas, next.Pos)
		}
		// Check if we should continue to next item
		shouldContinue, ok := p.advanceToNextItem(end, allHaveColons)
		if !ok {
			return items, false, commas
		}
		if !shouldContinue {
			break
		}
	}

	return items, allHaveColons, commas
}

// parseNamedFieldInitializer parses a field initializer: name : value
// PRE: cursor is at IDENT, cursor.Peek(1) is COLON
// POST: cursor is at value expression
func (p *Parser) parseNamedFieldInitializer() *ast.FieldInitializer {
	identToken := p.cursor.Current()

	fieldName := &ast.Identifier{
		BaseNode: ast.BaseNode{
			Token:  identToken,
			EndPos: p.endPosFromToken(identToken),
		},
		Value: identToken.Literal,
	}

	// Advance to COLON
	p.cursor = p.cursor.Advance()

	// Advance to value
	p.cursor = p.cursor.Advance()

	value := p.parseExpression(LOWEST)
	if value == nil {
		return nil
	}

	return &ast.FieldInitializer{
		BaseNode: ast.BaseNode{
			Token:  fieldName.Token,
			EndPos: value.End(),
		},
		Name:  fieldName,
		Value: value,
	}
}

// parseArgumentAsFieldInitializer parses a plain expression as a field initializer (without name).
// Used to represent function arguments in the same data structure as record fields.
// PRE: cursor is at start of expression
// POST: cursor is at end of expression
func (p *Parser) parseArgumentAsFieldInitializer() *ast.FieldInitializer {
	exprStart := p.cursor.Current()

	expr := p.parseExpression(LOWEST)
	if expr == nil {
		return nil
	}

	return &ast.FieldInitializer{
		BaseNode: ast.BaseNode{
			Token:  exprStart,
			EndPos: expr.End(),
		},
		Name:  nil, // no name means regular argument
		Value: expr,
	}
}

// parseSingleArgumentOrField parses either a field initializer (name: value) or plain expression.
// Returns the item and whether it had a colon (i.e., was a field initializer).
// PRE: cursor is at start of argument/field
// POST: cursor is at end of argument/field
func (p *Parser) parseSingleArgumentOrField() (*ast.FieldInitializer, bool) {
	currentToken := p.cursor.Current()
	nextToken := p.cursor.Peek(1)

	// Check for field initializer pattern: IDENT COLON
	if currentToken.Type == lexer.IDENT && nextToken.Type == lexer.COLON {
		return p.parseNamedFieldInitializer(), true
	}

	// Otherwise, parse as plain argument
	return p.parseArgumentAsFieldInitializer(), false
}

// advanceToNextItem handles separator logic and advances to next item if needed.
// Returns (shouldContinue, ok) where:
// - shouldContinue: true if there's another item to parse
// - ok: true if no error occurred
// PRE: cursor is at current item
// POST: cursor is at next item (if shouldContinue), or at terminator (if !shouldContinue)
func (p *Parser) advanceToNextItem(end lexer.TokenType, allowTrailingSeparator bool) (bool, bool) {
	nextToken := p.cursor.Peek(1)

	// Check for separator (comma or semicolon)
	if nextToken.Type == lexer.COMMA || nextToken.Type == lexer.SEMICOLON {
		p.cursor = p.cursor.Advance() // consume separator

		// Record fields allow a trailing separator. Positional calls must
		// parse the next argument even when the next token is a closer.
		if allowTrailingSeparator && p.cursor.Peek(1).Type == end {
			p.cursor = p.cursor.Advance() // consume terminator
			return false, true
		}

		// Advance to next item
		p.cursor = p.cursor.Advance()
		return true, true
	}

	// Check if we're at terminator
	if nextToken.Type == end {
		p.cursor = p.cursor.Advance() // consume terminator
		return false, true
	}
	// Unexpected token: ReadArguments' missing closer is an AddCompilerStop upstream.
	p.addExpectedStop(end)
	return false, false
}
