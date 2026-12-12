package parser

import (
	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// parseRaiseStatement parses a raise statement.
// Syntax:
//   - raise <expression>;  (raise new exception)
//   - raise;               (re-raise current exception, only valid in except block)
//
// Examples:
//
//	raise Exception.Create('error');
//	raise new EMyException('custom error');
//	raise;  // re-raise
//
// PRE: cursor is RAISE
// POST: cursor is last token of exception expression (or RAISE for bare raise)

// parseTryStatement parses a try...except...finally...end statement.
// Syntax:
//   - try <statements> except <handlers> end;
//   - try <statements> finally <statements> end;
//   - try <statements> except <handlers> finally <statements> end;
//
// Examples:
//
//	try
//	  DoSomething();
//	except
//	  on E: Exception do
//	    PrintLn(E.Message);
//	end;
//
//	try
//	  DoSomething();
//	finally
//	  Cleanup();
//	end;
//
// PRE: cursor is TRY
// POST: cursor is END

// parseBlockStatementForTry parses statements until 'except', 'finally', or 'end'
// PRE: cursor is first statement token
// POST: cursor is EXCEPT, FINALLY, or END

// parseExceptClause parses an except clause.
// Syntax:
//   - except <handlers> end
//   - except <handlers> else <statements> end
//
// Examples:
//
//	except
//	  on E: Exception do
//	    PrintLn(E.Message);
//	end
//
//	except
//	  PrintLn('error');  // bare except
//	end
//
// PRE: cursor is EXCEPT
// POST: cursor is last token before FINALLY or END

// parseExceptionHandler parses an exception handler.
// Syntax: on <variable>: <type> do <statement>
//
// Examples:
//
//	on E: Exception do
//	  PrintLn(E.Message);
//
//	on E: EMyException do begin
//	  HandleMyException(E);
//	end;
//
// PRE: cursor is ON
// POST: cursor is last token after statement

// parseFinallyClause parses a finally clause.
// Syntax: finally <statements> end
//
// Example:
//
//	finally
//	  Cleanup();
//	end
//
// PRE: cursor is FINALLY
// POST: cursor is END (before END of try)

// ============================================================================
// ============================================================================

// Syntax:
//   - raise <expression>;  (raise new exception)
//   - raise;               (re-raise current exception, only valid in except block)
//
// PRE: cursor is on RAISE token
// POST: cursor is on last token of exception expression (or RAISE for bare raise)
func (p *Parser) parseRaiseStatement() *ast.RaiseStatement {
	builder := p.StartNode()
	raiseToken := p.cursor.Current()
	stmt := &ast.RaiseStatement{
		BaseNode: ast.BaseNode{Token: raiseToken},
	}

	// Check if this is a bare raise (no expression)
	// A bare raise can be terminated by semicolon or implicit terminators (else, end, etc.)
	nextToken := p.cursor.Peek(1)
	if nextToken.Type == lexer.SEMICOLON || isImplicitSemicolon(nextToken.Type) {
		stmt.ValidationPos = nextToken.Pos
		if nextToken.Type == lexer.EOF {
			stmt.ValidationPos = raiseToken.Pos
		}
		// Bare raise - re-raise current exception
		stmt := builder.FinishWithToken(stmt, raiseToken).(*ast.RaiseStatement)
		return stmt
	}

	// Parse the exception expression
	p.cursor = p.cursor.Advance() // move past 'raise'
	stmt.Exception = p.parseExpression(LOWEST)

	if stmt.Exception == nil {
		// Use structured error
		currentToken := p.cursor.Current()
		err := NewStructuredError(ErrKindInvalid).
			WithCode(ErrInvalidExpression).
			WithMessage("expected exception expression after 'raise'").
			WithPosition(currentToken.Pos, currentToken.Length()).
			WithSuggestion("provide an exception object to raise").
			WithParsePhase("raise statement").
			Build()
		p.addStructuredError(err)
		return nil
	}

	// End position is after the exception expression
	stmt.ValidationPos = p.cursor.Peek(1).Pos
	if p.cursor.Peek(1).Type == lexer.EOF {
		stmt.ValidationPos = p.cursor.Current().Pos
	}
	stmt = builder.FinishWithNode(stmt, stmt.Exception).(*ast.RaiseStatement)
	return stmt
}

// Syntax:
//   - try <statements> except <handlers> end;
//   - try <statements> finally <statements> end;
//   - try <statements> except <handlers> finally <statements> end;
//
// PRE: cursor is on TRY token
// POST: cursor is on END token
func (p *Parser) parseTryStatement() *ast.TryStatement {
	builder := p.StartNode()
	tryToken := p.cursor.Current()
	stmt := &ast.TryStatement{
		BaseNode: ast.BaseNode{Token: tryToken},
	}

	// Track block context for better error messages
	p.pushBlockContext("try", tryToken.Pos)
	defer p.popBlockContext()

	// Parse try block
	p.cursor = p.cursor.Advance() // move past 'try'
	stmt.TryBlock = p.parseBlockStatementForTry(tryToken)
	if p.stopped() {
		builder.FinishWithToken(stmt, p.cursor.Current())
		return stmt
	}

	if stmt.TryBlock == nil {
		// Use structured error
		currentToken := p.cursor.Current()
		err := NewStructuredError(ErrKindInvalid).
			WithCode(ErrInvalidSyntax).
			WithMessage("expected statements after 'try'").
			WithPosition(currentToken.Pos, currentToken.Length()).
			WithSuggestion("add statements to execute in the try block").
			WithParsePhase("try statement").
			Build()
		p.addStructuredError(err)
		return nil
	}

	// Check for except clause
	currentToken := p.cursor.Current()
	if currentToken.Type == lexer.EXCEPT {
		stmt.ExceptClause = p.parseExceptClause()
		if stmt.ExceptClause == nil {
			return nil
		}
		if p.stopped() {
			builder.FinishWithToken(stmt, p.cursor.Current())
			return stmt
		}
	}

	// Check for finally clause
	currentToken = p.cursor.Current()
	if currentToken.Type == lexer.FINALLY {
		stmt.FinallyClause = p.parseFinallyClause()
		if stmt.FinallyClause == nil {
			return nil
		}
		if p.stopped() {
			builder.FinishWithToken(stmt, p.cursor.Current())
			return stmt
		}
	}

	// Validate that at least one of except or finally is present
	if stmt.ExceptClause == nil && stmt.FinallyClause == nil {
		// Use structured error
		currentToken = p.cursor.Current()
		err := NewStructuredError(ErrKindMissing).
			WithCode(ErrUnexpectedToken).
			WithMessage("expected 'except' or 'finally' after 'try' block").
			WithPosition(currentToken.Pos, currentToken.Length()).
			WithExpectedString("'except' or 'finally'").
			WithActual(currentToken.Type, currentToken.Literal).
			WithSuggestion("add an 'except' clause to handle exceptions or a 'finally' clause for cleanup").
			WithParsePhase("try statement").
			Build()
		p.addStructuredError(err)
		return nil
	}

	// Expect 'end' keyword
	currentToken = p.cursor.Current()
	if currentToken.Type != lexer.END {
		// Use structured error
		p.addExpectedStopAt(currentToken, lexer.END)
		builder.FinishWithToken(stmt, currentToken)
		return stmt
	}

	// End position is at the 'end' keyword
	stmt = builder.FinishWithToken(stmt, currentToken).(*ast.TryStatement)
	return stmt
}

// PRE: cursor is on first statement token
// POST: cursor is on EXCEPT, FINALLY, or END
// Anchor at TRY so a body containing only a var declaration does not
// masquerade as a declaration section sharing the enclosing scope.
func (p *Parser) parseBlockStatementForTry(startToken lexer.Token) *ast.BlockStatement {
	block := &ast.BlockStatement{
		BaseNode: ast.BaseNode{Token: startToken},
	}
	block.Statements = []ast.Statement{}

	for !p.stopped() {
		currentToken := p.cursor.Current()

		// Termination conditions
		if currentToken.Type == lexer.EXCEPT ||
			currentToken.Type == lexer.FINALLY ||
			currentToken.Type == lexer.END ||
			currentToken.Type == lexer.EOF {
			break
		}

		// Skip semicolons at statement level
		if currentToken.Type == lexer.SEMICOLON {
			p.cursor = p.cursor.Advance()
			continue
		}

		stmt := p.parseStatement()
		if stmt != nil {
			block.Statements = append(block.Statements, stmt)
		}
		if p.stopped() {
			break
		}

		// Advance to next token
		p.cursor = p.cursor.Advance()

		// Skip any semicolons after the statement
		for p.cursor.Current().Type == lexer.SEMICOLON {
			p.cursor = p.cursor.Advance()
		}
	}

	block.Truncated = p.stopped() || p.cursor.Current().Type == lexer.EOF
	return block
}

// Syntax:
//   - except <handlers> end
//   - except <handlers> else <statements> end
//
// PRE: cursor is on EXCEPT token
// POST: cursor is on token before FINALLY or END
//
//nolint:gocyclo // Exception handler parser with multiple clauses
func (p *Parser) parseExceptClause() *ast.ExceptClause {
	builder := p.StartNode()
	exceptToken := p.cursor.Current() // Save 'except' token before moving past it
	clause := &ast.ExceptClause{
		Token: exceptToken, // 'except' keyword token
	}
	clause.Handlers = []*ast.ExceptionHandler{}
	hadHandlerError := false

	p.cursor = p.cursor.Advance() // move past 'except'

	// Parse exception handlers or bare except
	for !p.stopped() && p.cursor.Current().Type == lexer.ON {
		handler := p.parseExceptionHandler()
		if handler == nil {
			hadHandlerError = true
			p.synchronize([]lexer.TokenType{lexer.END, lexer.FINALLY, lexer.ELSE})
			break
		}
		clause.Handlers = append(clause.Handlers, handler)
		if p.stopped() {
			break
		}

		// Skip semicolons between handlers
		for p.cursor.Current().Type == lexer.SEMICOLON {
			p.cursor = p.cursor.Advance()
		}
	}

	if p.stopped() {
		builder.FinishWithToken(clause, p.cursor.Current())
		return clause
	}
	if hadHandlerError {
		for p.cursor.Current().Type != lexer.END && p.cursor.Current().Type != lexer.EOF {
			p.cursor = p.cursor.Advance()
		}
		if len(clause.Handlers) > 0 {
			lastHandler := clause.Handlers[len(clause.Handlers)-1]
			result := builder.FinishWithNode(clause, lastHandler).(*ast.ExceptClause)
			return result
		}
		return builder.FinishWithToken(clause, p.cursor.Current()).(*ast.ExceptClause)
	}

	// If no handlers, this is a bare except - parse statements until finally or end
	if len(clause.Handlers) == 0 {
		// Parse bare except statements into a block
		bareBlock := &ast.BlockStatement{
			BaseNode: ast.BaseNode{Token: p.cursor.Current()},
		}
		bareBlock.Statements = []ast.Statement{}

		for !p.stopped() {
			currentToken := p.cursor.Current()

			// Termination conditions
			if currentToken.Type == lexer.FINALLY ||
				currentToken.Type == lexer.END ||
				currentToken.Type == lexer.ELSE ||
				currentToken.Type == lexer.EOF {
				break
			}

			// Skip semicolons
			if currentToken.Type == lexer.SEMICOLON {
				p.cursor = p.cursor.Advance()
				continue
			}

			// Parse statement
			stmt := p.parseStatement()
			if stmt != nil {
				bareBlock.Statements = append(bareBlock.Statements, stmt)
			}
			if p.stopped() {
				break
			}
			p.cursor = p.cursor.Advance()

			// Skip semicolons after statement
			for p.cursor.Current().Type == lexer.SEMICOLON {
				p.cursor = p.cursor.Advance()
			}
		}

		bareBlock.Truncated = p.stopped() || p.cursor.Current().Type == lexer.EOF
		// Create a synthetic handler for bare except (catches all)
		if len(bareBlock.Statements) > 0 {
			handlerBuilder := p.StartNode()
			bareHandler := &ast.ExceptionHandler{
				Token:         exceptToken, // Use the 'except' token for synthetic handler
				Variable:      nil,         // No exception variable
				ExceptionType: nil,         // Catches all exception types
				Statement:     bareBlock,
			}
			bareHandler = handlerBuilder.FinishWithNode(bareHandler, bareBlock).(*ast.ExceptionHandler)
			clause.Handlers = append(clause.Handlers, bareHandler)
		}
	}

	// Check for optional else block
	if !p.stopped() && p.cursor.Current().Type == lexer.ELSE {
		p.cursor = p.cursor.Advance() // move past 'else'

		// Parse else block statements until finally or end
		elseBlock := &ast.BlockStatement{
			BaseNode: ast.BaseNode{Token: p.cursor.Current()},
		}
		elseBlock.Statements = []ast.Statement{}

		for !p.stopped() {
			currentToken := p.cursor.Current()

			// Termination conditions
			if currentToken.Type == lexer.FINALLY ||
				currentToken.Type == lexer.END ||
				currentToken.Type == lexer.EOF {
				break
			}

			// Skip semicolons
			if currentToken.Type == lexer.SEMICOLON {
				p.cursor = p.cursor.Advance()
				continue
			}

			// Parse statement
			stmt := p.parseStatement()
			if stmt != nil {
				elseBlock.Statements = append(elseBlock.Statements, stmt)
			}
			if p.stopped() {
				break
			}

			p.cursor = p.cursor.Advance()

			// Skip semicolons after statement
			for p.cursor.Current().Type == lexer.SEMICOLON {
				p.cursor = p.cursor.Advance()
			}
		}

		elseBlock.Truncated = p.stopped() || p.cursor.Current().Type == lexer.EOF
		clause.ElseBlock = elseBlock
	}

	// Set EndPos based on what was parsed last
	if clause.ElseBlock != nil {
		result := builder.FinishWithNode(clause, clause.ElseBlock).(*ast.ExceptClause)
		return result
	} else if len(clause.Handlers) > 0 {
		lastHandler := clause.Handlers[len(clause.Handlers)-1]
		result := builder.FinishWithNode(clause, lastHandler).(*ast.ExceptClause)
		return result
	} else {
		// No handlers or else block - use current position
		result := builder.FinishWithToken(clause, p.cursor.Current()).(*ast.ExceptClause)
		return result
	}
}

// Syntax: on <variable>: <type> do <statement>
//
// PRE: cursor is on ON token
// POST: cursor is on last token of handler statement
func (p *Parser) parseExceptionHandler() *ast.ExceptionHandler {
	builder := p.StartNode()
	onToken := p.cursor.Current() // Save 'on' token before moving past it
	handler := &ast.ExceptionHandler{
		Token: onToken, // 'on' keyword token
	}

	// Expect 'on' keyword (already checked by caller)
	p.cursor = p.cursor.Advance() // move past 'on'

	// Parse variable name
	currentToken := p.cursor.Current()
	if currentToken.Type != lexer.IDENT {
		// Use structured error
		p.addExpectedAt(currentToken, lexer.IDENT)
		p.synchronize([]lexer.TokenType{lexer.SEMICOLON, lexer.END, lexer.FINALLY, lexer.ELSE})
		return nil
	}

	handler.Variable = &ast.Identifier{
		BaseNode: ast.BaseNode{
			Token: currentToken,
		},
		Value: currentToken.Literal,
	}

	// Expect ':' token
	nextToken := p.cursor.Peek(1)
	if nextToken.Type != lexer.COLON {
		// Use structured error
		p.addExpectedAt(nextToken, lexer.COLON)
		p.synchronize([]lexer.TokenType{lexer.SEMICOLON, lexer.END, lexer.FINALLY, lexer.ELSE})
		return nil
	}
	p.cursor = p.cursor.Advance() // move to ':'

	// Parse exception type
	p.cursor = p.cursor.Advance() // move past ':'
	currentToken = p.cursor.Current()
	if currentToken.Type != lexer.IDENT {
		// Use structured error
		err := NewStructuredError(ErrKindMissing).
			WithCode(ErrExpectedType).
			WithMessage("expected exception type after ':'").
			WithPosition(currentToken.Pos, currentToken.Length()).
			WithExpectedString("exception type name").
			WithActual(currentToken.Type, currentToken.Literal).
			WithSuggestion("specify the exception type, like 'Exception' or 'EMyException'").
			WithParsePhase("exception handler").
			Build()
		p.addStructuredError(err)
		p.synchronize([]lexer.TokenType{lexer.SEMICOLON, lexer.END, lexer.FINALLY, lexer.ELSE})
		return nil
	}

	handler.ExceptionType = &ast.TypeAnnotation{
		Token: currentToken,
		Name:  currentToken.Literal,
	}

	// Expect 'do' keyword
	nextToken = p.cursor.Peek(1)
	if nextToken.Type != lexer.DO {
		// Use structured error
		// ReadExcept checks the reached type before stopping at a missing DO.
		p.addExpectedStopAt(nextToken, lexer.DO)
		builder.FinishWithToken(handler, currentToken)
		return handler
	}
	p.cursor = p.cursor.Advance() // move to 'do'

	// Parse handler statement
	p.cursor = p.cursor.Advance() // move past 'do'
	handler.Statement = p.parseStatement()
	if p.stopped() {
		// Keep the reached type and any retained statement prefix. Later
		// handlers and the enclosing try's closer were never read.
		builder.FinishWithToken(handler, p.cursor.Current())
		return handler
	}

	if handler.Statement == nil {
		// Use structured error
		currentToken = p.cursor.Current()
		err := NewStructuredError(ErrKindInvalid).
			WithCode(ErrInvalidSyntax).
			WithMessage("expected statement after 'do'").
			WithPosition(currentToken.Pos, currentToken.Length()).
			WithSuggestion("add a statement to handle the exception").
			WithParsePhase("exception handler").
			Build()
		p.addStructuredError(err)
		return nil
	}

	// After parsing the statement, advance to the next token
	// This handles both block statements (begin...end) and single statements
	p.cursor = p.cursor.Advance()

	// Set EndPos to the end of the statement
	result := builder.FinishWithNode(handler, handler.Statement).(*ast.ExceptionHandler)
	return result
}

// Syntax: finally <statements> end
//
// PRE: cursor is on FINALLY token
// POST: cursor is on END token (before END of try)
func (p *Parser) parseFinallyClause() *ast.FinallyClause {
	finallyToken := p.cursor.Current()
	clause := &ast.FinallyClause{
		BaseNode: ast.BaseNode{Token: finallyToken},
	}

	p.cursor = p.cursor.Advance() // move past 'finally'

	// Parse finally block statements until 'end'
	block := &ast.BlockStatement{
		BaseNode: ast.BaseNode{Token: p.cursor.Current()},
	}
	block.Statements = []ast.Statement{}

	for !p.stopped() {
		currentToken := p.cursor.Current()

		// Termination conditions
		if currentToken.Type == lexer.END || currentToken.Type == lexer.EOF {
			break
		}

		// Skip semicolons
		if currentToken.Type == lexer.SEMICOLON {
			p.cursor = p.cursor.Advance()
			continue
		}

		// Parse statement
		stmt := p.parseStatement()
		if stmt != nil {
			block.Statements = append(block.Statements, stmt)
		}
		if p.stopped() {
			break
		}

		p.cursor = p.cursor.Advance()

		// Skip any semicolons after the statement
		for p.cursor.Current().Type == lexer.SEMICOLON {
			p.cursor = p.cursor.Advance()
		}
	}

	block.Truncated = p.stopped() || p.cursor.Current().Type == lexer.EOF
	clause.Block = block

	return clause
}
