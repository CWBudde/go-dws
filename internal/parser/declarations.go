package parser

import (
	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// parseConstDeclaration parses one or more constant declarations in a const block.
// Syntax: const NAME = VALUE; or const NAME := VALUE; or const NAME: TYPE = VALUE;
// DWScript allows block syntax: const C1 = 1; C2 = 2; (one const keyword, multiple declarations)
// This function returns a BlockStatement containing all const declarations in the block.
// PRE: cursor is CONST
// POST: cursor is last token of value expression in last declaration

// PRE: cursor is CONST
// POST: cursor is last token of value expression in last declaration

// parseProgramDeclaration parses an optional program declaration at the start of a file.
// Syntax: program ProgramName;
// The program declaration is optional in DWScript and doesn't affect execution.
// It is parsed and then discarded (not added to the AST).
// PRE: cursor is PROGRAM
// POST: cursor is SEMICOLON

// PRE: cursor is PROGRAM
// POST: cursor is SEMICOLON
func (p *Parser) parseProgramDeclaration() {
	// We're on the PROGRAM token
	currentToken := p.cursor.Current()
	if currentToken.Type != lexer.PROGRAM {
		return
	}

	// Expect identifier (program name). A missing name is an error, not a stop:
	// the header's ";" is still checked (program.pas reports both).
	nextToken := p.cursor.Peek(1)
	if nextToken.Type != lexer.IDENT {
		p.addExpected(lexer.IDENT)
	} else {
		p.cursor = p.cursor.Advance() // move to program name
	}

	// Note: We could store the program name if needed, but DWScript ignores it
	// programName := p.cursor.Current().Literal

	// Expect semicolon
	nextToken = p.cursor.Peek(1)
	if nextToken.Type != lexer.SEMICOLON {
		p.addExpected(lexer.SEMICOLON)
		return
	}
	p.cursor = p.cursor.Advance() // move to semicolon

	// Successfully parsed program declaration
	// The program name is not stored in the AST as it doesn't affect execution
}

// ============================================================================
// ============================================================================

// Syntax: const NAME = VALUE; or const NAME := VALUE; or const NAME: TYPE = VALUE;
// DWScript allows block syntax: const C1 = 1; C2 = 2; (one const keyword, multiple declarations)
// This function returns a BlockStatement containing all const declarations in the block.
// PRE: cursor is on CONST token
// POST: cursor is on last token of last declaration
func (p *Parser) parseConstDeclaration() ast.Statement {
	blockToken := p.cursor.Current() // Save the initial CONST token for the block
	statements := []ast.Statement{}

	// A `resourcestring` section marks every declaration in the block, not just
	// the first — subsequent entries are parsed starting from an IDENT token, so
	// the flag must be carried from the section-introducing keyword.
	isResourceStringSection := blockToken.Type == lexer.RESOURCESTRING

	// Parse first const declaration
	firstStmt := p.parseSingleConstDeclaration(isResourceStringSection)
	if firstStmt == nil {
		return nil
	}
	statements = append(statements, firstStmt)

	// Continue parsing additional const declarations without the 'const' keyword
	// As long as the next line looks like a const declaration (not just any identifier)
	for p.looksLikeConstDeclaration(p.cursor) {
		p.cursor = p.cursor.Advance() // move to identifier
		constStmt := p.parseSingleConstDeclaration(isResourceStringSection)
		if constStmt == nil {
			break
		}
		statements = append(statements, constStmt)
	}

	// If only one declaration, return it directly
	if len(statements) == 1 {
		return statements[0]
	}

	// Multiple declarations: wrap in a BlockStatement
	return &ast.BlockStatement{
		BaseNode:   ast.BaseNode{Token: blockToken},
		Statements: statements,
	}
}

// Assumes we're already positioned at the identifier (or just before it).
// PRE: cursor is on CONST or IDENT token
// POST: cursor is on last token of value expression or SEMICOLON
func (p *Parser) parseSingleConstDeclaration(isResourceStringSection bool) *ast.ConstDecl {
	builder := p.StartNode()

	// If we're at CONST (or RESOURCESTRING) token, advance to identifier.
	// isResourceStringSection propagates the marker to later declarations in a
	// `resourcestring` block, which start from an IDENT rather than the keyword.
	currentToken := p.cursor.Current()
	isResourceString := isResourceStringSection || currentToken.Type == lexer.RESOURCESTRING
	if currentToken.Type == lexer.CONST || currentToken.Type == lexer.RESOURCESTRING {
		p.cursor = p.cursor.Advance() // move to identifier
		currentToken = p.cursor.Current()
	}

	// We should now be at the identifier
	if !p.isIdentifierToken(currentToken.Type) {
		if isResourceString {
			// ReadResourceStringDecl stops before the orphaned initializer.
			p.addExpectedStopCurrent(lexer.IDENT)
		} else {
			p.addExpectedCurrent(lexer.IDENT)
		}
		return nil
	}

	stmt := &ast.ConstDecl{
		BaseNode: ast.BaseNode{
			Token: currentToken,
		},
		IsResourceString: isResourceString,
	}
	stmt.Name = &ast.Identifier{
		BaseNode: ast.BaseNode{
			Token: currentToken,
		},
		Value: currentToken.Literal,
	}

	// Check for optional type annotation (: Type)
	nextToken := p.cursor.Peek(1)
	if nextToken.Type == lexer.COLON {
		p.cursor = p.cursor.Advance() // move to ':'

		// Parse type expression (can be simple type, function pointer, or array type)
		p.cursor = p.cursor.Advance() // move to type expression

		typeExpr := p.parseTypeExpression()

		if isInvalidTypeExpression(typeExpr) {
			// Use structured error
			currentToken = p.cursor.Current()
			err := NewStructuredError(ErrKindMissing).
				WithCode(ErrExpectedType).
				WithMessage("expected type expression after ':' in const declaration").
				WithPosition(currentToken.Pos, currentToken.Length()).
				WithExpectedString("type name").
				WithSuggestion("specify the constant type, like 'Integer' or 'String'").
				WithParsePhase("constant declaration type").
				Build()
			p.addStructuredError(err)
			return stmt
		}

		// Directly assign the type expression without creating synthetic wrappers
		stmt.Type = typeExpr
	}

	// Expect '=' or ':=' token
	nextToken = p.cursor.Peek(1)
	if nextToken.Type != lexer.EQ && nextToken.Type != lexer.ASSIGN {
		// A compiler stop upstream (const_array2): the declaration never exists.
		p.addExpectedStop(lexer.EQ)
		return nil
	}
	p.cursor = p.cursor.Advance() // move to '=' or ':='
	stmt.ValueSeparatorPos = p.cursor.Current().Pos

	// Parse value expression
	p.cursor = p.cursor.Advance() // move to value expression
	stmt.ValueStartPos = p.anchorFor(p.cursor.Current()).Pos
	stmt.ValueStartsWithParen = p.cursor.Current().Type == lexer.LPAREN
	stmt.Value = p.parseExpression(ASSIGN)
	if p.stopped() {
		// A typed initializer without '(' may be a record constant. Keep only
		// its syntax for the analyzer to choose the punctuation diagnostic;
		// no interrupted expression is analyzed or registered as a constant.
		if stmt.Type != nil && !stmt.ValueStartsWithParen {
			stmt.Value = nil
			return stmt
		}
		// An interrupted record literal still owns the diagnostics of the
		// fields read before the stop. Never register the partial constant.
		if lit, ok := stmt.Value.(*ast.RecordLiteralExpression); ok && lit.Truncated && stmt.Type != nil {
			return stmt
		}
		return nil
	}

	if stmt.IsResourceString {
		stmt.ResourceStringCheckPos = p.foundToken().Pos
	}

	// Check for optional 'deprecated' keyword
	nextToken = p.cursor.Peek(1)
	if nextToken.Type == lexer.DEPRECATED {
		p.cursor = p.cursor.Advance() // move to 'deprecated'
		stmt.IsDeprecated = true

		// Check for optional deprecation message string
		nextToken = p.cursor.Peek(1)
		if nextToken.Type == lexer.STRING {
			p.cursor = p.cursor.Advance() // move to string
			stmt.DeprecatedMessage = p.cursor.Current().Literal
		}
	}

	// Expect semicolon
	nextToken = p.cursor.Peek(1)
	if nextToken.Type == lexer.SEMICOLON {
		p.cursor = p.cursor.Advance() // move to semicolon
		// End position is at the semicolon
		decl := builder.Finish(stmt).(*ast.ConstDecl)
		return decl
	} else if stmt.Value != nil {
		// No semicolon - end position is after the value expression
		decl := builder.FinishWithNode(stmt, stmt.Value).(*ast.ConstDecl)
		return decl
	} else {
		// Fallback - use current token
		decl := builder.Finish(stmt).(*ast.ConstDecl)
		return decl
	}
}
