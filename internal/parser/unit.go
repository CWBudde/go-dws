package parser

import (
	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// parseUnit parses a complete unit declaration.
// Syntax:
//
//	unit UnitName;
//	interface
//	  uses ...;
//	  // declarations
//	implementation
//	  uses ...;
//	  // implementations
//	initialization
//	  // init code
//	finalization
//	  // cleanup code
//	end.
//
// PRE: cursor is UNIT
// POST: cursor is DOT

// PRE: cursor is UNIT
// POST: cursor is DOT
func (p *Parser) parseUnit() *ast.UnitDeclaration {
	builder := p.StartNode()
	unitDecl := &ast.UnitDeclaration{
		BaseNode: ast.BaseNode{Token: p.cursor.Current()}, // 'unit' token
	}

	if p.cursor.Peek(1).Type == lexer.NAMESPACE {
		p.nextToken()
		unitDecl.IsNamespace = true
	}

	// Expect unit name
	if p.cursor.Peek(1).Type == lexer.DEFAULT {
		p.nextToken()
	} else if !p.expectIdentifier() {
		return nil
	}
	unitName := p.parseUnitName()
	unitDecl.Name = unitName
	if unitDecl.Name == nil {
		return nil
	}

	p.parseUnitHeaderEnd(unitDecl)

	// Parse interface section (optional but common)
	if p.curTokenIs(lexer.INTERFACE) {
		unitDecl.InterfaceSection = p.parseInterfaceSection()
	} else if p.curTokenIs(lexer.USES) {
		// Recovery: some failure fixtures jump straight into a uses clause after the unit header.
		unitDecl.InterfaceSection = &ast.BlockStatement{
			BaseNode:   ast.BaseNode{Token: p.cursor.Current()},
			Statements: []ast.Statement{},
		}
		if usesClause := p.parseUsesClause(); usesClause != nil {
			unitDecl.InterfaceSection.Statements = append(unitDecl.InterfaceSection.Statements, usesClause)
		}
		p.nextToken()
	}

	// Parse implementation section (optional but common)
	if p.curTokenIs(lexer.IMPLEMENTATION) {
		unitDecl.ImplementationSection = p.parseImplementationSection()
	} else if !p.curTokenIsUnitSectionEnd() {
		// A unit may omit the section keywords entirely and simply list its
		// declarations after the header. Everything up to the unit's end is
		// then both its interface and its implementation, so parse it as an
		// implicit implementation section; symbol export is unaffected because
		// a section-less unit publishes all of its declarations.
		//
		// parseInterfaceSection leaves the cursor on `implementation` or on a
		// section end, so reaching here with neither means the header was
		// followed directly by declarations — with or without the leading uses
		// clause the branch above already consumed.
		unitDecl.ImplementationSection = p.parseImplicitUnitSection()
	}

	// Parse initialization section (optional)
	if p.curTokenIs(lexer.INITIALIZATION) {
		unitDecl.InitSection = p.parseInitializationSection()
	}

	// Parse finalization section (optional)
	if p.curTokenIs(lexer.FINALIZATION) {
		unitDecl.FinalSection = p.parseFinalizationSection()
	}

	// Expect 'end.' to close the unit. DWScript tolerates a unit source that
	// simply ends after its sections (no trailing "end."), so EOF is accepted.
	if !p.curTokenIs(lexer.END) {
		if p.curTokenIs(lexer.EOF) {
			decl, _ := builder.Finish(unitDecl).(*ast.UnitDeclaration)
			return decl
		}
		p.addError("expected 'end' to close unit declaration", ErrMissingEnd)
		return nil
	}

	// DWScript treats a missing dot after lifecycle code as a warning
	// (DelegateLib/factory.pas). END in the implementation still needs it.
	lifecycle := unitDecl.InitSection != nil || unitDecl.FinalSection != nil
	if lifecycle && p.peekTokenIs(lexer.SEMICOLON) && p.cursor.Peek(2).Type == lexer.EOF {
		p.nextToken()
		if p.l.WarningsEnabled() {
			t := p.cursor.Current()
			p.warnings = append(p.warnings, NewParserError(t.Pos, t.Length(), expectedSentence(lexer.DOT), "W_MISSING_UNIT_DOT"))
		}
	} else if !p.expectPeek(lexer.DOT) {
		return nil
	}

	decl, _ := builder.Finish(unitDecl).(*ast.UnitDeclaration)

	return decl
}

// parseUnitHeaderEnd accepts deprecated on either side of the header semicolon.
// A missing semicolon is recoverable so the following sections can still be read.
func (p *Parser) parseUnitHeaderEnd(unit *ast.UnitDeclaration) {
	if p.cursor.Peek(1).Type != lexer.DEPRECATED {
		p.expectPeek(lexer.SEMICOLON)
	}
	if p.cursor.Peek(1).Type == lexer.DEPRECATED {
		p.nextToken()
		unit.IsDeprecated = true
		if p.cursor.Peek(1).Type == lexer.STRING {
			p.nextToken()
			unit.DeprecatedMessage = p.cursor.Current().Literal
		}
		p.expectPeek(lexer.SEMICOLON)
	}
	p.nextToken()
}

// parseUsesClause parses a uses statement.
// Syntax: uses Unit1, Unit2, Unit3;
// PRE: cursor is USES
// POST: cursor is SEMICOLON

// Syntax: uses Unit1, Unit2, Unit3;
// PRE: cursor is USES
// POST: cursor is SEMICOLON
func (p *Parser) parseUsesClause() *ast.UsesClause {
	builder := p.StartNode()
	currentToken := p.cursor.Current() // Store USES token

	usesClause := &ast.UsesClause{
		BaseNode: ast.BaseNode{Token: currentToken}, // 'uses' token
		Units:    []*ast.Identifier{},
	}

	// Expect at least one unit name
	nextToken := p.cursor.Peek(1)
	if nextToken.Type != lexer.DEFAULT && !p.isIdentifierToken(nextToken.Type) {
		p.addExpectedAt(nextToken, lexer.IDENT)
		return nil
	}
	p.cursor = p.cursor.Advance() // move to first unit name
	currentToken = p.cursor.Current()

	firstUnit := p.parseUnitName()
	if firstUnit == nil {
		return nil
	}
	usesClause.Units = append(usesClause.Units, firstUnit)

	// Parse remaining units (comma-separated)
	for {
		nextToken = p.cursor.Peek(1)
		if nextToken.Type != lexer.COMMA {
			break
		}

		p.cursor = p.cursor.Advance() // move to comma
		p.cursor = p.cursor.Advance() // move to next unit name
		currentToken = p.cursor.Current()

		if currentToken.Type != lexer.DEFAULT && !p.isIdentifierToken(currentToken.Type) {
			p.addExpectedAt(currentToken, lexer.IDENT)
			return nil
		}

		unitName := p.parseUnitName()
		if unitName == nil {
			return nil
		}
		usesClause.Units = append(usesClause.Units, unitName)
	}

	// Expect semicolon
	nextToken = p.cursor.Peek(1)
	if nextToken.Type != lexer.SEMICOLON {
		p.addExpectedAt(nextToken, lexer.SEMICOLON)
		return nil
	}
	p.cursor = p.cursor.Advance() // move to semicolon

	// Cursor is now on semicolon as expected by POST condition
	result, _ := builder.Finish(usesClause).(*ast.UsesClause)
	return result
}

// parseInterfaceSection parses the interface section of a unit.
// The interface section contains public declarations.
// PRE: cursor is INTERFACE
// POST: cursor is IMPLEMENTATION, INITIALIZATION, FINALIZATION, or END
func (p *Parser) parseInterfaceSection() *ast.BlockStatement {
	p.inUnitInterface, p.inUnitDeclarations = true, true
	defer func() { p.inUnitInterface, p.inUnitDeclarations = false, false }()
	block := &ast.BlockStatement{
		BaseNode:   ast.BaseNode{Token: p.cursor.Current()}, // 'interface' token
		Statements: []ast.Statement{},
	}

	p.nextToken() // move past 'interface'

	// Parse uses clause if present
	if p.curTokenIs(lexer.USES) {
		usesClause := p.parseUsesClause()
		if usesClause != nil {
			block.Statements = append(block.Statements, usesClause)
		}
	}

	// Parse declarations until we hit implementation, initialization, finalization, or end
	for !p.curTokenIs(lexer.IMPLEMENTATION) &&
		!p.curTokenIs(lexer.INITIALIZATION) &&
		!p.curTokenIs(lexer.FINALIZATION) &&
		!p.curTokenIs(lexer.END) &&
		!p.curTokenIs(lexer.EOF) {

		// Skip semicolons
		if p.curTokenIs(lexer.SEMICOLON) {
			p.nextToken()
			continue
		}

		stmt := p.parseStatementInContext(unitInterfaceRoutineDeclaration, true)
		if stmt != nil {
			// Interface-section function declarations have no body: they are
			// forward declarations implemented in the implementation section
			// (an external routine is implemented by the host instead).
			if fn, ok := stmt.(*ast.FunctionDecl); ok && fn.Body == nil && !fn.IsExternal {
				fn.IsForward = true
			}
			block.Statements = append(block.Statements, stmt)
		}
		p.nextToken()
	}

	return block
}

// curTokenIsUnitSectionEnd reports whether the cursor sits on a token that ends
// the declaration part of a unit.
func (p *Parser) curTokenIsUnitSectionEnd() bool {
	return p.curTokenIs(lexer.INITIALIZATION) ||
		p.curTokenIs(lexer.FINALIZATION) ||
		p.curTokenIs(lexer.END) ||
		p.curTokenIs(lexer.EOF)
}

// parseImplicitUnitSection parses the declarations of a unit written without
// `interface`/`implementation` keywords. The cursor already sits on the first
// declaration, so unlike parseImplementationSection there is no section keyword
// to step over.
func (p *Parser) parseImplicitUnitSection() *ast.BlockStatement {
	block := &ast.BlockStatement{
		BaseNode:   ast.BaseNode{Token: p.cursor.Current()},
		Statements: []ast.Statement{},
	}

	if p.curTokenIs(lexer.USES) {
		if usesClause := p.parseUsesClause(); usesClause != nil {
			block.Statements = append(block.Statements, usesClause)
		}
		p.nextToken()
	}

	for !p.curTokenIsUnitSectionEnd() {
		if p.curTokenIs(lexer.SEMICOLON) {
			p.nextToken()
			continue
		}
		if stmt := p.parseStatement(); stmt != nil {
			block.Statements = append(block.Statements, stmt)
		}
		p.nextToken()
	}

	return block
}

// parseImplementationSection parses the implementation section of a unit.
// The implementation section contains private declarations and function implementations.
// PRE: cursor is IMPLEMENTATION
// POST: cursor is INITIALIZATION, FINALIZATION, or END
func (p *Parser) parseImplementationSection() *ast.BlockStatement {
	p.inUnitImplementation, p.inUnitDeclarations = true, true
	defer func() { p.inUnitImplementation, p.inUnitDeclarations = false, false }()

	block := &ast.BlockStatement{
		BaseNode:   ast.BaseNode{Token: p.cursor.Current()}, // 'implementation' token
		Statements: []ast.Statement{},
	}

	p.nextToken() // move past 'implementation'

	// Parse uses clause if present
	if p.curTokenIs(lexer.USES) {
		usesClause := p.parseUsesClause()
		if usesClause != nil {
			block.Statements = append(block.Statements, usesClause)
		}
	}

	// Parse declarations and implementations until we hit initialization, finalization, or end
	for !p.curTokenIs(lexer.INITIALIZATION) &&
		!p.curTokenIs(lexer.FINALIZATION) &&
		!p.curTokenIs(lexer.END) &&
		!p.curTokenIs(lexer.EOF) {

		// Skip semicolons
		if p.curTokenIs(lexer.SEMICOLON) {
			p.nextToken()
			continue
		}

		if p.curTokenIs(lexer.IMPLEMENTATION) {
			p.addError(`Unexpected section declaration "implementation"`, ErrUnitSection)
			p.nextToken()
			continue
		}

		stmt := p.parseStatement()
		if stmt != nil {
			block.Statements = append(block.Statements, stmt)
		}
		p.nextToken()
	}

	return block
}

// parseInitializationSection parses the initialization section of a unit.
// The initialization section contains code that runs when the unit is loaded.
// PRE: cursor is INITIALIZATION
// POST: cursor is FINALIZATION or END
func (p *Parser) parseInitializationSection() *ast.BlockStatement {
	block := &ast.BlockStatement{
		BaseNode:   ast.BaseNode{Token: p.cursor.Current()}, // 'initialization' token
		Statements: []ast.Statement{},
	}

	p.nextToken() // move past 'initialization'

	// Parse statements until we hit finalization or end
	for !p.curTokenIs(lexer.FINALIZATION) &&
		!p.curTokenIs(lexer.END) &&
		!p.curTokenIs(lexer.EOF) {

		// Skip semicolons
		if p.curTokenIs(lexer.SEMICOLON) {
			p.nextToken()
			continue
		}

		if p.refuseStatementStart(closersFinalizationEnd) {
			break
		}

		errorsBefore := len(p.errors)
		stmt := p.parseStatement()
		if stmt != nil {
			block.Statements = append(block.Statements, stmt)
		}
		lastToken := p.cursor.Current()
		p.nextToken()

		if p.refuseStatementTail(closersFinalizationEnd, lastToken, errorsBefore) {
			break
		}
	}

	return block
}

// parseFinalizationSection parses the finalization section of a unit.
// The finalization section contains cleanup code that runs when the program exits.
// PRE: cursor is FINALIZATION
// POST: cursor is END
func (p *Parser) parseFinalizationSection() *ast.BlockStatement {
	block := &ast.BlockStatement{
		BaseNode:   ast.BaseNode{Token: p.cursor.Current()}, // 'finalization' token
		Statements: []ast.Statement{},
	}

	p.nextToken() // move past 'finalization'

	// Parse statements until we hit end
	for !p.curTokenIs(lexer.END) && !p.curTokenIs(lexer.EOF) {
		// Skip semicolons
		if p.curTokenIs(lexer.SEMICOLON) {
			p.nextToken()
			continue
		}

		if p.refuseStatementStart(closersEnd) {
			break
		}

		errorsBefore := len(p.errors)
		stmt := p.parseStatement()
		if stmt != nil {
			block.Statements = append(block.Statements, stmt)
		}
		lastToken := p.cursor.Current()
		p.nextToken()

		if p.refuseStatementTail(closersEnd, lastToken, errorsBefore) {
			break
		}
	}

	return block
}
