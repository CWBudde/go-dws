package parser

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// parseAnonymousFunction reads an unnamed routine in expression position.
// Its single closing END belongs to the routine, even inside another block.
func (p *Parser) parseAnonymousFunction() ast.Expression {
	builder := p.StartNode()
	expr := &ast.LambdaExpression{BaseNode: ast.BaseNode{Token: p.cursor.Current()}}
	if p.cursor.Peek(1).Type == lexer.LPAREN {
		p.cursor = p.cursor.Advance()
		expr.Parameters = p.parseParameterList()
		if p.cursor.Current().Type != lexer.RPAREN {
			p.addExpectedStop(lexer.RPAREN)
			return nil
		}
	}
	if expr.Token.Type == lexer.FUNCTION {
		if p.cursor.Peek(1).Type != lexer.COLON {
			p.addExpectedStop(lexer.COLON)
			return nil
		}
		p.cursor = p.cursor.Advance().Advance()
		expr.ReturnType = p.parseFunctionReturnType()
		if expr.ReturnType == nil {
			return nil
		}
	}
	if p.cursor.Peek(1).Type != lexer.BEGIN {
		p.addExpectedStop(lexer.BEGIN)
		return nil
	}
	p.cursor = p.cursor.Advance()
	expr.Body = p.parseRoutineBodyBlock()
	builder.FinishWithNode(expr, expr.Body)
	return expr
}

// parseLambdaExpression parses a lambda/anonymous function expression.
// Supports both full and shorthand syntax:
//   - Full: lambda(x: Integer): Integer begin Result := x * 2; end
//   - Shorthand: lambda(x) => x * 2
//
// PRE: cursor is on LAMBDA token
// POST: cursor is on last token of lambda body (END for full syntax, expression for shorthand)
func (p *Parser) parseLambdaExpression() ast.Expression {
	builder := p.StartNode()
	currentToken := p.cursor.Current()
	lambdaExpr := &ast.LambdaExpression{
		BaseNode: ast.BaseNode{Token: currentToken}, // The 'lambda' keyword,
	}

	// Check for opening parenthesis (optional for zero-parameter lambdas)
	nextToken := p.cursor.Peek(1)
	if nextToken.Type == lexer.LPAREN {
		p.cursor = p.cursor.Advance() // move to '('

		// Parse parameter list (may be empty)
		lambdaExpr.Parameters = p.parseLambdaParameterList()

		// Check for return type annotation (optional)
		nextToken = p.cursor.Peek(1)
		if nextToken.Type == lexer.COLON {
			p.cursor = p.cursor.Advance() // move to ':'

			// Parse return type
			nextToken = p.cursor.Peek(1)
			if nextToken.Type != lexer.IDENT {
				p.addError("expected return type after ':'", ErrExpectedType)
				return nil
			}
			p.cursor = p.cursor.Advance() // move to type
			typeToken := p.cursor.Current()

			lambdaExpr.ReturnType = &ast.TypeAnnotation{
				Token: typeToken,
				Name:  typeToken.Literal,
			}
		}
	} else {
		// No parentheses - zero-parameter lambda
		// Parameters remain empty (nil)
		lambdaExpr.Parameters = []*ast.Parameter{}
	}

	nextToken = p.cursor.Peek(1)
	if p.dwscriptCompatibility && nextToken.Type != lexer.FAT_ARROW {
		lambdaExpr.Body = p.parseDWScriptLambdaBody(currentToken)
		if p.stopped() {
			return nil
		}
		builder.Finish(lambdaExpr)
		return lambdaExpr
	}

	switch nextToken.Type {
	case lexer.FAT_ARROW:
		// Shorthand syntax: lambda(x) => expression
		p.cursor = p.cursor.Advance() // move to '=>'
		p.cursor = p.cursor.Advance() // move past '=>' to expression

		// Parse the expression
		expr := p.parseExpression(LOWEST)
		// A truncated operand cannot supply a return type for this lambda.
		if p.stopped() {
			return nil
		}
		if expr == nil {
			p.addError("expected expression after '=>'", ErrInvalidExpression)
			return nil
		}

		// Desugar shorthand to full syntax: wrap expression in return statement
		lambdaExpr.Body = &ast.BlockStatement{
			BaseNode: ast.BaseNode{Token: p.cursor.Current()}, // Use current token for position tracking
			Statements: []ast.Statement{
				&ast.ReturnStatement{
					BaseNode: ast.BaseNode{
						Token: p.cursor.Current(),
					},
					ReturnValue: expr,
				},
			},
		}
		lambdaExpr.IsShorthand = true

		// Set end position based on expression
		return builder.FinishWithNode(lambdaExpr, expr).(ast.Expression)

	case lexer.BEGIN:
		// Full syntax: lambda(x: Integer) begin ... end
		p.cursor = p.cursor.Advance() // move to 'begin'

		// Parse block statement (cursor ends on the block's closing 'end')
		lambdaExpr.Body = p.parseBlockStatement()
		lambdaExpr.IsShorthand = false

		// DWScript's statement-list lambda body is terminated by 'end'. When the
		// body is written as a single begin/end block, that block is followed by
		// the lambda's own closing 'end' (e.g. `lambda (a) begin ... end end`).
		// parseBlockStatement leaves the cursor on the block's closing 'end';
		// only then does a following 'end' belong to the lambda, so consume it.
		if p.cursor.Current().Type == lexer.END && p.cursor.Peek(1).Type == lexer.END {
			p.cursor = p.cursor.Advance() // move to the lambda's closing 'end'
		}

		// Set end position based on body block
		if lambdaExpr.Body != nil {
			return builder.FinishWithNode(lambdaExpr, lambdaExpr.Body).(ast.Expression)
		} else {
			return builder.Finish(lambdaExpr).(ast.Expression)
		}

	default:
		// Full syntax without 'begin': lambda result := value end
		// Parse statements until we hit 'end'
		p.cursor = p.cursor.Advance() // move to first token of body

		statements := []ast.Statement{}
		for p.cursor.Current().Type != lexer.END && p.cursor.Current().Type != lexer.EOF {
			stmt := p.parseStatement()
			if stmt != nil {
				statements = append(statements, stmt)
			}

			// Advance past the statement to the next token
			// (parseStatement leaves cursor on last token of statement)
			p.cursor = p.cursor.Advance()

			// Skip optional semicolons
			for p.cursor.Current().Type == lexer.SEMICOLON {
				p.cursor = p.cursor.Advance()
			}
		}

		if p.cursor.Current().Type != lexer.END {
			p.addError("expected 'end' to close lambda body", ErrUnexpectedToken)
			return nil
		}

		// Create block statement from parsed statements
		lambdaExpr.Body = &ast.BlockStatement{
			BaseNode:   ast.BaseNode{Token: currentToken},
			Statements: statements,
		}
		lambdaExpr.IsShorthand = false

		// Set end position to the 'end' keyword
		return builder.Finish(lambdaExpr).(ast.Expression)
	}
}

// parseDWScriptLambdaBody starts a statement list directly after the header,
// as in ReadProcBody. A leading begin/end is one nested statement and does
// not close that list. The cursor is just before the first statement.
func (p *Parser) parseDWScriptLambdaBody(header lexer.Token) *ast.BlockStatement {
	body := p.parseRoutineBodyBlock()
	// Keep the single-block representation used for result inference.
	if len(body.Statements) == 1 {
		if inner, ok := body.Statements[0].(*ast.BlockStatement); ok {
			return inner
		}
	}
	body.Token = header
	return body
}

// parseLambdaParameterList parses the parameter list for a lambda expression.
// Lambda parameters follow the same syntax as function parameters:
//   - Semicolon-separated groups: lambda(x: Integer; y: Integer)
//   - Comma-separated names with shared type: lambda(x, y: Integer)
//   - Mixed groups: lambda(x, y: Integer; z: String)
//   - Supports by-ref: lambda(var x: Integer; y: Integer)
//
// Note: Lambda parameters use semicolons between groups, matching DWScript function syntax.
// PRE: cursor is on LPAREN
// POST: cursor is on RPAREN
func (p *Parser) parseLambdaParameterList() []*ast.Parameter {
	params := []*ast.Parameter{}
	prevLambda := p.parsingLambdaParameters
	p.parsingLambdaParameters = true
	defer func() { p.parsingLambdaParameters = prevLambda }()

	// Check if empty parameter list
	nextToken := p.cursor.Peek(1)
	if nextToken.Type == lexer.RPAREN {
		p.cursor = p.cursor.Advance() // move to ')'
		return params
	}

	// Parse first parameter group
	p.cursor = p.cursor.Advance() // move past '(' to first parameter
	groupParams := p.parseParameterGroup()
	params = append(params, groupParams...)

	// Parse additional parameter groups separated by semicolons
	for {
		nextToken = p.cursor.Peek(1)
		if nextToken.Type == lexer.EOF {
			break
		}
		if nextToken.Type == lexer.SEMICOLON {
			p.cursor = p.cursor.Advance() // move to ';'
			p.cursor = p.cursor.Advance() // move past ';' to next parameter
			groupParams = p.parseParameterGroup()
			params = append(params, groupParams...)
		} else if nextToken.Type == lexer.RPAREN {
			p.cursor = p.cursor.Advance() // move to ')'
			break
		} else {
			p.addError(fmt.Sprintf("expected ';' or ')' in parameter list, got %s", nextToken.Literal), ErrUnexpectedToken)
			break
		}
	}

	return params
}
