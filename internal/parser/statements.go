package parser

import (
	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// PRE: cursor is on first token of statement
// POST: cursor is on last token of statement
// parseDefaultStatementCase handles the complex default case logic for statement parsing.
func (p *Parser) parseDefaultStatementCase(currentToken lexer.Token) ast.Statement {
	// A grouped receiver can still lead to an assignable member or index.
	// Validate the full target after parsing the postfix chain.
	switch currentToken.Type {
	case lexer.SELF, lexer.INHERITED, lexer.LPAREN:
		return p.parseAssignmentOrExpression()
	}

	if p.isIdentifierToken(currentToken.Type) {
		// Could be:
		// 1. x := value (assignment)
		// 2. obj.field := value (member assignment)
		// 3. x: Type; (var declaration without 'var' keyword - part of var section)

		// Check if this is a var declaration (IDENT COLON pattern)
		nextToken := p.cursor.Peek(1)
		if nextToken.Type == lexer.COLON {
			// This is a var declaration in a var section
			// Treat it like "var x: Type;"
			return p.parseVarDeclaration(false)
		}

		return p.parseAssignmentOrExpression()
	}

	return p.parseExpressionStatement()
}

func (p *Parser) parseClassStatement() ast.Statement {
	nextToken := p.cursor.Peek(1)
	if nextToken.Type == lexer.FUNCTION || nextToken.Type == lexer.PROCEDURE || nextToken.Type == lexer.METHOD {
		p.cursor = p.cursor.Advance() // move to function/procedure/method token
		fn := p.parseFunctionDeclarationInContext(memberRoutineDeclaration, nil)
		if fn != nil {
			fn.IsClassMethod = true
		}
		return fn
	}
	p.addProcedureOrFunctionStop(nextToken)
	return nil
}

func (p *Parser) parseConstructorStatement() ast.Statement {
	method := p.parseFunctionDeclaration()
	if method != nil {
		method.IsConstructor = true
	}
	return method
}

func (p *Parser) parseDestructorStatement() ast.Statement {
	method := p.parseFunctionDeclaration()
	if method != nil {
		method.IsDestructor = true
	}
	return method
}

// parseStatement parses one statement and hoists any type declaration the
// statement's own type expressions had to synthesize.
//
// An anonymous enum written inline in a type position (`var s : set of (a, b)`)
// has no declaration site of its own, so parseSetType desugars it into an
// implicit EnumDecl and queues it here. Draining the queue around the statement
// yields the same shape parseSetDeclaration already produces for the named form
// (`type TMy = set of (a, b)`): a BlockStatement with the enum first. Block
// statements are scope-transparent for declarations, so the enum's members stay
// visible to everything that follows.
func (p *Parser) parseStatement() ast.Statement {
	return p.parseStatementInContext(ordinaryRoutineDeclaration, p.inUnitDeclarations)
}

func isDeclarationStart(kind lexer.TokenType) bool {
	switch kind {
	case lexer.TYPE, lexer.PROCEDURE, lexer.FUNCTION, lexer.METHOD, lexer.CLASS,
		lexer.CONSTRUCTOR, lexer.DESTRUCTOR, lexer.USES, lexer.VAR, lexer.CONST,
		lexer.RESOURCESTRING, lexer.OPERATOR:
		return true
	}
	return false
}

// parseStatementInContext supplies a routine declaration context while retaining
// the common compiler-stop, nil normalization and implicit-type hoisting boundary.
func (p *Parser) parseStatementInContext(context routineDeclarationContext, declarationSection bool) ast.Statement {
	// After a compiler stop upstream has abandoned the compilation: nothing that
	// follows is read, so nothing that follows is built.
	if p.stopped() {
		return nil
	}

	outerPending := p.pendingTypeDecls
	p.pendingTypeDecls = nil
	startToken := p.cursor.Current()

	// ReadStatement diagnoses each executable statement at unit level,
	// including statements inside a misplaced BEGIN block. Routine bodies
	// and declaration initializers have their own execution context.
	if p.inUnitDeclarations {
		if isDeclarationStart(startToken.Type) {
			p.inUnitDeclarations = false
			defer func() { p.inUnitDeclarations = true }()
		} else if startToken.Type != lexer.SEMICOLON {
			p.addError("Unexpected statement", ErrUnitSection)
		}
	}

	var stmt ast.Statement
	if context == unitInterfaceRoutineDeclaration &&
		(startToken.Type == lexer.FUNCTION || startToken.Type == lexer.PROCEDURE) {
		stmt = p.parseFunctionDeclarationInContext(context, nil)
	} else {
		stmt = p.parseStatementInner(declarationSection)
	}

	// Most statement parsers return a concrete node pointer rather than the
	// ast.Statement interface, so a nil one arrives here as a *typed nil*:
	// non-nil as an interface, faulting on any field access. Callers guard with
	// `stmt != nil` — ParseProgram's own loop included — and would let it
	// through. Normalizing at this single boundary covers every parser that
	// routes through here, including the ones that convert to the interface
	// internally (`class function`, constructors, destructors, `for ... in`),
	// which is why it is done here rather than per dispatch case.
	if isNilStatement(stmt) {
		stmt = nil
	}

	hoisted := p.pendingTypeDecls
	p.pendingTypeDecls = outerPending

	if len(hoisted) == 0 || stmt == nil {
		return stmt
	}

	return &ast.BlockStatement{
		BaseNode:             ast.BaseNode{Token: startToken},
		Statements:           append(hoisted, stmt),
		SharesEnclosingScope: true,
	}
}

// CodeDOM's asm rule matches arbitrary tokens up to END, even in an
// inactive branch. Keep the span without interpreting the body or enabling
// JavaScript bindings. A string or comment containing "end" is not a token
// of type END.
// PRE: ASM. POST: END, or the final token if END is missing.
func (p *Parser) parseOutlineAsm() *ast.BlockStatement {
	builder := p.StartNode()
	block := &ast.BlockStatement{BaseNode: ast.BaseNode{Token: p.cursor.Current()}}
	for !p.peekTokenIs(lexer.END) && !p.peekTokenIs(lexer.EOF) {
		p.nextToken()
	}
	p.expectPeek(lexer.END)
	builder.Finish(block)
	return block
}

//nolint:gocyclo // Statement dispatcher with many statement types
func (p *Parser) parseStatementInner(declarationSection bool) ast.Statement {
	// As we implement each statement cursor handler, they'll be added here

	currentToken := p.cursor.Current()
	if p.outline && currentToken.Type == lexer.ASM {
		return p.parseOutlineAsm()
	}
	if p.filterScript {
		switch currentToken.Type {
		case lexer.ASM:
			return p.parseJavaScript()
		case lexer.ASYNC:
			return p.parseAsyncRoutine()
		}
	}

	switch currentToken.Type {
	case lexer.EOF:
		// A statement was required (e.g. after DO), but no body follows.
		anchor := p.anchorFor(currentToken)
		p.recordStop(NewParserError(anchor.Pos, anchor.Length(), "End of block expected", ErrMissingEnd))
		return nil

	case lexer.EXCLAMATION:
		p.recordStop(NewParserError(currentToken.Pos, currentToken.Length(), `Unknown name "!"`, ErrUnexpectedToken))
		return nil

	case lexer.BEGIN:
		block := p.parseBlockStatement()
		block.HasLocalBindings = hasBlockBindings(block)
		return block

	case lexer.SEMICOLON:
		return &ast.EmptyStatement{BaseNode: ast.BaseNode{Token: currentToken}}

	case lexer.VAR:
		return p.parseVarDeclaration(declarationSection)

	case lexer.CONST:
		return p.parseConstDeclaration()

	case lexer.RESOURCESTRING:
		// A resourcestring declaration is a string constant; parse it like const.
		return p.parseConstDeclaration()

	case lexer.IF:
		return p.parseIfStatement()

	case lexer.WHILE:
		return p.parseWhileStatement()

	case lexer.WITH:
		return p.parseWithStatement()

	case lexer.REPEAT:
		return p.parseRepeatStatement()

	case lexer.FOR:
		return p.parseForStatement()

	case lexer.CASE:
		return p.parseCaseStatement()

	case lexer.BREAK:
		return p.parseBreakStatement()

	case lexer.CONTINUE:
		return p.parseContinueStatement()

	case lexer.EXIT:
		return p.parseExitStatement()

	case lexer.TRY:
		return p.parseTryStatement()

	case lexer.RAISE:
		return p.parseRaiseStatement()

	case lexer.FUNCTION, lexer.PROCEDURE, lexer.METHOD:
		return p.parseFunctionDeclaration()

	case lexer.OPERATOR:
		return p.parseOperatorDeclaration()

	case lexer.CLASS:
		return p.parseClassStatement()

	case lexer.CONSTRUCTOR:
		return p.parseConstructorStatement()

	case lexer.DESTRUCTOR:
		return p.parseDestructorStatement()

	case lexer.TYPE:
		return p.parseTypeDeclaration()

	case lexer.USES:
		return p.parseUsesClause()

	default:
		return p.parseDefaultStatementCase(currentToken)
	}
}

// parseBlockStatement parses a begin...end block.
// PRE: cursor is BEGIN
// POST: cursor is END

// parseExpressionStatement parses an expression statement.
// PRE: cursor is first token of expression
// POST: cursor is SEMICOLON if present, otherwise last token of expression

// parseVarDeclaration parses a variable declaration statement.
// Can be called in two contexts:
//  1. After 'var' keyword: var x: Integer;
//  2. In a var section without 'var': x: Integer; (curToken is already the IDENT)
//
// PRE: cursor is VAR or IDENT
// POST: cursor is SEMICOLON of last var declaration

// isAssignmentOperator checks if the given token type is an assignment operator.
func isAssignmentOperator(t lexer.TokenType) bool {
	return t == lexer.ASSIGN ||
		t == lexer.PLUS_ASSIGN ||
		t == lexer.MINUS_ASSIGN ||
		t == lexer.TIMES_ASSIGN ||
		t == lexer.DIVIDE_ASSIGN
}

// parseAssignmentOrExpression determines if we have an assignment or expression statement.
// This handles both simple assignments (x := value), compound assignments (x += value),
// and member assignments (obj.field := value).

// looksLikeConstDeclaration performs lookahead to check if the next tokens form a const declaration.
// A const declaration pattern is: IDENT followed by either:
// - COLON (for typed const: C : Integer = 5)
// - EQ (for untyped const: C = value)
// This prevents mis-parsing other statements as const declarations.
// NOTE: We accept EQ but not ASSIGN here. While both can be used for consts,
//
//	ASSIGN is more commonly used for var declarations and assignments.

// ============================================================================
// ============================================================================

// PRE: cursor is on first token of expression
// POST: cursor is on last token of statement (possibly SEMICOLON)
func (p *Parser) parseExpressionStatement() *ast.ExpressionStatement {
	builder := p.StartNode()

	startToken := p.cursor.Current()
	stmt := &ast.ExpressionStatement{
		BaseNode: ast.BaseNode{Token: startToken},
	}

	stmt.Expression = p.parseExpression(LOWEST)

	// Optional semicolon
	nextToken := p.cursor.Peek(1)
	if nextToken.Type == lexer.SEMICOLON {
		p.cursor = p.cursor.Advance()
		expr, _ := builder.FinishWithToken(stmt, p.cursor.Current()).(*ast.ExpressionStatement)
		return expr
	}

	// End at expression or current token
	if stmt.Expression != nil {
		expr, _ := builder.FinishWithNode(stmt, stmt.Expression).(*ast.ExpressionStatement)
		return expr
	}
	expr, _ := builder.FinishWithToken(stmt, startToken).(*ast.ExpressionStatement)
	return expr
}

func (p *Parser) parseAssignmentStatement(builder *NodeBuilder, left ast.Expression) ast.Statement {
	p.cursor = p.cursor.Advance() // Move to assignment operator
	assignOp := p.cursor.Current().Type

	if isAssignmentTarget(left) {
		// Valid assignment targets
		stmt := &ast.AssignmentStatement{
			BaseNode: ast.BaseNode{Token: p.cursor.Current()},
			Target:   left,
			Operator: assignOp,
		}

		// A read-only property leaves the boundary for the statement list.
		// Keep END unread so the enclosing block can still close.
		first := p.cursor.Peek(1)
		if first.Type == lexer.SEMICOLON || first.Type == lexer.END || first.Type == lexer.EOF {
			anchor := p.anchorFor(first)
			missing := &ast.InvalidExpression{BaseNode: ast.BaseNode{Token: anchor}, Reason: "expression expected"}
			if first.Type != lexer.EOF || p.l == nil || !p.l.StoppedByFatal() {
				stmt.ValueStart = first
				p.deferExpressionStop(first)
				missing.DeferredAssignment = true
			}
			stmt.Value = missing
			if first.Type == lexer.SEMICOLON {
				p.cursor = p.cursor.Advance()
			}
			builder.FinishWithToken(stmt, p.cursor.Current())
			return stmt
		}

		p.cursor = p.cursor.Advance()
		stmt.ValueStart = first

		// Parse value expression
		stmt.Value = p.parseExpression(ASSIGN)

		// Optional semicolon
		nextToken := p.cursor.Peek(1)
		if nextToken.Type == lexer.SEMICOLON {
			p.cursor = p.cursor.Advance()
			stmt, _ := builder.FinishWithToken(stmt, p.cursor.Current()).(*ast.AssignmentStatement)
			return stmt
		}

		// End at value expression or current token
		if stmt.Value != nil {
			stmt, _ := builder.FinishWithNode(stmt, stmt.Value).(*ast.AssignmentStatement)
			return stmt
		}
		stmt, _ = builder.FinishWithToken(stmt, p.cursor.Current()).(*ast.AssignmentStatement)
		return stmt
	}

	// Invalid assignment target - use structured error
	err := NewStructuredError(ErrKindInvalid).
		WithCode(ErrInvalidSyntax).
		WithMessage("invalid assignment target").
		WithPosition(p.cursor.Current().Pos, p.cursor.Current().Length()).
		WithSuggestion("assignment target must be a variable, field access, or array element").
		WithNote("Valid: x := 10, obj.field := 20, arr[i] := 30").
		WithParsePhase("assignment statement").
		Build()
	p.addStructuredError(err)
	return nil
}

// Only name lookup can tell an empty compatibility pair from a method
// call. Keep the original node and both punctuation positions for it.
func isAssignmentTarget(expr ast.Expression) bool {
	switch target := expr.(type) {
	case *ast.Identifier, *ast.MemberAccessExpression, *ast.IndexExpression, *ast.SelfExpression:
		return true
	case *ast.MethodCallExpression:
		return !target.Truncated && target.FirstArgumentToken.Type == lexer.RPAREN
	case *ast.CallExpression:
		_, named := target.Function.(*ast.Identifier)
		return named && !target.Truncated && len(target.Arguments) == 0 && target.ParenPos.IsValid()
	case *ast.InheritedExpression:
		return target.Method != nil && !target.Truncated && len(target.Arguments) == 0
	}
	return false
}

func (p *Parser) parseExpressionStatementFromExpression(builder *NodeBuilder, startToken lexer.Token, expr ast.Expression) ast.Statement {
	stmt := &ast.ExpressionStatement{
		BaseNode:   ast.BaseNode{Token: startToken},
		Expression: expr,
	}

	// Optional semicolon
	nextToken := p.cursor.Peek(1)
	if nextToken.Type == lexer.SEMICOLON {
		p.cursor = p.cursor.Advance()
		result, _ := builder.FinishWithToken(stmt, p.cursor.Current()).(*ast.ExpressionStatement)
		return result
	}

	// End at expression or start token
	if expr != nil {
		result, _ := builder.FinishWithNode(stmt, expr).(*ast.ExpressionStatement)
		return result
	}
	result, _ := builder.FinishWithToken(stmt, startToken).(*ast.ExpressionStatement)
	return result
}

// parseAssignmentOrExpression determines if we have an assignment or expression statement.
// This handles both simple assignments (x := value), compound assignments (x += value),
// and member assignments (obj.field := value, arr[i] := value).
// PRE: cursor is on first token (typically an identifier or expression start)
// POST: cursor is on last token of statement (possibly SEMICOLON)
func (p *Parser) parseAssignmentOrExpression() ast.Statement {
	builder := p.StartNode()
	startToken := p.cursor.Current()

	// Parse the left side as an expression
	left := p.parseExpression(LOWEST)

	if isAssignmentOperator(p.cursor.Peek(1).Type) {
		return p.parseAssignmentStatement(builder, left)
	}

	return p.parseExpressionStatementFromExpression(builder, startToken, left)
}

// ============================================================================
// ============================================================================

// hasBlockBindings examines only the declarations owned by this block.
// Synthetic declaration groups share the enclosing scope. Nested source
// blocks and routine bodies manage their own bindings.
func hasBlockBindings(block *ast.BlockStatement) bool {
	for _, stmt := range block.Statements {
		switch decl := stmt.(type) {
		case *ast.VarDeclStatement, *ast.ConstDecl, *ast.FunctionDecl:
			return true
		case *ast.BlockStatement:
			if decl.SharesEnclosingScope || decl.Token.Type == lexer.VAR ||
				decl.Token.Type == lexer.CONST || decl.Token.Type == lexer.RESOURCESTRING {
				if hasBlockBindings(decl) {
					return true
				}
			}
		}
	}
	return false
}

// PRE: cursor is on BEGIN token
// POST: cursor is on END token
func (p *Parser) parseBlockStatement() *ast.BlockStatement {
	return p.parseBlockClosedBy(closersEnd)
}

// parseRoutineBodyBlock parses the begin...end block of a routine body, which
// DWScript closes with "ensure" or "end" and names both in its diagnostics.
func (p *Parser) parseRoutineBodyBlock() *ast.BlockStatement {
	return p.parseBlockClosedBy(closersEnsureEnd)
}

// parseBlockClosedBy parses a begin...end block whose closers are named in the
// `"end" expected but "else" found` diagnostic, a compiler stop upstream, raised
// for a token that cannot begin a statement and for a statement not followed by
// ";" or a closer.
func (p *Parser) parseBlockClosedBy(closers closerSet) *ast.BlockStatement {
	builder := p.StartNode()

	beginToken := p.cursor.Current()
	block := &ast.BlockStatement{
		BaseNode: ast.BaseNode{Token: beginToken},
	}
	block.Statements = []ast.Statement{}

	// Track block context for better error messages
	p.pushBlockContext("begin", beginToken.Pos)
	defer p.popBlockContext()

	// Advance past 'begin'
	p.cursor = p.cursor.Advance()

	// Parse statements until we hit END, EOF, or ENSURE
	for {
		currentToken := p.cursor.Current()

		// Termination conditions
		if currentToken.Type == lexer.END ||
			currentToken.Type == lexer.EOF ||
			currentToken.Type == lexer.ENSURE {
			break
		}

		// Skip semicolons at statement level
		if currentToken.Type == lexer.SEMICOLON {
			p.cursor = p.cursor.Advance()
			continue
		}

		if p.refuseStatementStart(closers) {
			break
		}

		errorsBefore := len(p.errors)
		stmt := p.parseStatement()
		if stmt != nil {
			block.Statements = append(block.Statements, stmt)
		}

		// Advance to next token
		lastToken := p.cursor.Current()
		p.cursor = p.cursor.Advance()

		if p.refuseStatementTail(closers, lastToken, errorsBefore) {
			break
		}

		// Skip any semicolons after the statement
		for p.cursor.Current().Type == lexer.SEMICOLON {
			p.cursor = p.cursor.Advance()
		}
	}

	// Check for proper block termination
	currentToken := p.cursor.Current()
	if p.stopped() {
		block.Truncated = true
		stmt, ok := builder.FinishWithToken(block, currentToken).(*ast.BlockStatement)
		if !ok {
			return block
		}
		return stmt
	}
	if currentToken.Type != lexer.END && currentToken.Type != lexer.ENSURE {
		// ReadBlocks stops at the last token on EOF. This preserves diagnostics
		// from completed statements and prevents enclosing blocks repeating it.
		block.Truncated = true
		p.recordStop(p.errorAtToken(currentToken, "expected 'end' to close block", ErrMissingEnd))
	}

	stmt, _ := builder.FinishWithToken(block, p.cursor.Current()).(*ast.BlockStatement)

	return stmt
}

// ============================================================================
// ============================================================================

// A typed continuation is unambiguous. In executable code an identifier
// followed by := or = starts a statement, regardless of whitespace.
func (p *Parser) looksLikeVarDeclaration(cursor *TokenCursor, allowInferred bool) bool {
	if !p.isIdentifierToken(cursor.Peek(1).Type) {
		return false
	}
	switch cursor.Peek(2).Type {
	case lexer.COLON, lexer.COMMA:
		return true
	case lexer.ASSIGN, lexer.EQ:
		return allowInferred
	default:
		return false
	}
}

// looksLikeConstDeclaration performs lookahead using cursor to check if
// the next tokens form a const declaration.
// A const declaration pattern is: IDENT followed by either:
// - COLON (for typed const: C : Integer = 5)
// - EQ (for untyped const: C = value)
// This prevents mis-parsing other statements as const declarations.
func (p *Parser) looksLikeConstDeclaration(cursor *TokenCursor) bool {
	nextToken := cursor.Peek(1)
	if !p.isIdentifierToken(nextToken.Type) {
		return false
	}

	// Check the token after the identifier
	tokenAfterIdent := cursor.Peek(2)

	// Const declaration patterns:
	// - NAME : Type = value  (typed const)
	// - NAME = value         (untyped const)
	return tokenAfterIdent.Type == lexer.COLON ||
		tokenAfterIdent.Type == lexer.EQ
}

// parseVarDeclaration parses one or more variable declarations in a var block.
// Syntax: var NAME : TYPE; or var NAME := VALUE; or var NAME : TYPE := VALUE;
// DWScript allows block syntax: var V1 : Integer; V2 : String; (one var keyword, multiple declarations)
// This function returns a BlockStatement containing all var declarations in the block.
// PRE: cursor is on VAR token
// POST: cursor is on last token of last declaration
func (p *Parser) parseVarDeclaration(allowInferredContinuation bool) ast.Statement {
	blockToken := p.cursor.Current() // Save the initial VAR token for the block
	statements := []ast.Statement{}

	// Parse first var declaration
	firstStmt := p.parseSingleVarDeclaration()
	if firstStmt == nil {
		return nil
	}
	statements = append(statements, firstStmt)

	// Continue parsing additional var declarations without the 'var' keyword
	// As long as the next line looks like a var declaration (not just any identifier)
	for p.looksLikeVarDeclaration(p.cursor, allowInferredContinuation) {
		p.cursor = p.cursor.Advance() // move to identifier
		varStmt := p.parseSingleVarDeclaration()
		if varStmt == nil {
			break
		}
		statements = append(statements, varStmt)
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

func (p *Parser) parseVarIdentifierList() ([]*ast.Identifier, bool) {
	var names []*ast.Identifier
	for {
		currentToken := p.cursor.Current()
		if !p.isIdentifierToken(currentToken.Type) {
			// Use structured error
			p.addExpectedAt(currentToken, lexer.IDENT)
			return nil, false
		}

		names = append(names, &ast.Identifier{
			BaseNode: ast.BaseNode{
				Token: currentToken,
			},
			Value:        currentToken.Literal,
			NextTokenPos: p.anchorFor(p.cursor.Peek(1)).Pos,
		})

		// Check if there are more names (comma-separated)
		nextToken := p.cursor.Peek(1)
		if nextToken.Type == lexer.COMMA {
			p.cursor = p.cursor.Advance() // move to ','
			p.cursor = p.cursor.Advance() // move to next identifier
			currentToken = p.cursor.Current()
			if !p.isIdentifierToken(currentToken.Type) {
				// Use structured error
				p.addExpectedAt(currentToken, lexer.IDENT)
				return nil, false
			}
			continue
		}

		// No more names, break to parse type
		break
	}
	return names, true
}

func (p *Parser) validateAndAdvanceVarToken(stmt *ast.VarDeclStatement) bool {
	currentToken := p.cursor.Current()
	if currentToken.Type == lexer.VAR {
		stmt.Token = currentToken
		// After 'var' keyword, expect identifier next
		p.cursor = p.cursor.Advance()
		currentToken = p.cursor.Current()
		if !p.isIdentifierToken(currentToken.Type) {
			// The malformed name is a compiler stop upstream (reserved_escape_*).
			p.addExpectedStopAt(currentToken, lexer.IDENT)
			return false
		}
	} else if !p.isIdentifierToken(currentToken.Type) {
		// Should already be at an identifier
		p.addExpectedAt(currentToken, lexer.IDENT)
		return false
	} else {
		stmt.Token = currentToken
	}
	return true
}

func (p *Parser) parseVarType(stmt *ast.VarDeclStatement) {
	if p.cursor.Peek(1).Type != lexer.COLON {
		return
	}
	p.cursor = p.cursor.Advance() // move to ':'
	p.cursor = p.cursor.Advance() // move to type expression

	errorCount := len(p.errors)
	typeExpr := p.parseTypeExpression()
	if isInvalidTypeExpression(typeExpr) {
		if len(p.errors) != errorCount {
			stmt.Type = typeExpr
			return
		}
		currentToken := p.cursor.Current()
		err := NewStructuredError(ErrKindMissing).
			WithCode(ErrExpectedType).
			WithMessage("expected type expression after ':' in var declaration").
			WithPosition(currentToken.Pos, currentToken.Length()).
			WithExpectedString("type name").
			WithSuggestion("specify the variable type, like 'Integer' or 'String'").
			WithParsePhase("variable declaration type").
			Build()
		p.addStructuredError(err)
		return
	}
	stmt.Type = typeExpr
}

func (p *Parser) parseVarValue(stmt *ast.VarDeclStatement) {
	nextToken := p.cursor.Peek(1)
	if nextToken.Type != lexer.ASSIGN && nextToken.Type != lexer.EQ {
		if stmt.Type == nil {
			// No type and no value, this is an error
			if nextToken.Type == lexer.SEMICOLON || nextToken.Type == lexer.EXTERNAL {
				err := NewStructuredError(ErrKindMissing).
					WithCode(ErrMissingColon).
					WithMessage(`Colon ":" expected`).
					WithPosition(nextToken.Pos, nextToken.Length()).
					WithExpectedString(":").
					WithActual(nextToken.Type, nextToken.Literal).
					WithSuggestion("add ':' and a type name after the variable name").
					WithParsePhase("variable declaration").
					Build()
				p.addStructuredError(err)
			} else {
				err := NewStructuredError(ErrKindMissing).
					WithCode(ErrMissingColon).
					WithMessage(`Colon ":" expected`).
					WithPosition(nextToken.Pos, nextToken.Length()).
					WithExpectedString(":").
					WithActual(nextToken.Type, nextToken.Literal).
					WithSuggestion("add ':' and a type name after the variable name").
					WithParsePhase("variable declaration").
					Build()
				p.addStructuredError(err)
			}
		}
		return // No value to parse
	}

	if len(stmt.Names) > 1 {
		if stmt.Type == nil {
			err := NewStructuredError(ErrKindMissing).
				WithCode(ErrMissingColon).
				WithMessage(`Colon ":" expected`).
				WithPosition(nextToken.Pos, nextToken.Length()).
				WithExpectedString(":").
				WithActual(nextToken.Type, nextToken.Literal).
				WithSuggestion("declare multiple variables with a shared type before using an initializer").
				WithParsePhase("variable declaration").
				Build()
			p.addStructuredError(err)
			p.cursor = p.cursor.Advance()
			return
		}
		err := NewStructuredError(ErrKindInvalid).
			WithCode(ErrInvalidSyntax).
			WithMessage("cannot use initializer with multiple variable names").
			WithPosition(nextToken.Pos, nextToken.Length()).
			WithSuggestion("declare variables separately or use the same value for all").
			WithNote("DWScript requires: var x, y: Integer (no initializer) or var x: Integer := 10").
			WithParsePhase("variable declaration").
			Build()
		p.addStructuredError(err)
		return
	}

	stmt.EqualsInitializer = nextToken.Type == lexer.EQ
	p.cursor = p.cursor.Advance() // move to assignment operator
	if stmt.Type == nil {
		stmt.Inferred = true
	}
	p.cursor = p.cursor.Advance() // move to value expression
	stmt.Value = p.parseExpression(ASSIGN)
}

func (p *Parser) parseVarExternalClause(stmt *ast.VarDeclStatement) {
	if p.cursor.Peek(1).Type == lexer.EXTERNAL {
		p.cursor = p.cursor.Advance() // move to 'external'
		stmt.IsExternal = true

		if p.cursor.Peek(1).Type == lexer.STRING {
			p.cursor = p.cursor.Advance() // move to string literal
			stmt.ExternalName = p.cursor.Current().Literal
		}
	}
}

// declarationEnd consumes a declaration's semicolon. In a CodeDOM fragment
// the last declaration can end at EOF. Never invent a token or relax the
// separator between declarations.
// PRE: last declaration token. POST: semicolon if present, otherwise unchanged.
func (p *Parser) declarationEnd() bool {
	return p.outline && p.peekTokenIs(lexer.EOF) || p.expectPeek(lexer.SEMICOLON)
}

// CodeDOM's TypeInnerDecl allows the last member to end just before END.
func (p *Parser) outlineMemberEnd() bool {
	return p.outline && p.peekTokenIs(lexer.END)
}

// Assumes we're already positioned at the identifier (or just before it).
// PRE: cursor is on VAR or variable name IDENT
// POST: cursor is on SEMICOLON
func (p *Parser) parseSingleVarDeclaration() *ast.VarDeclStatement {
	builder := p.StartNode()
	stmt := &ast.VarDeclStatement{}

	if !p.validateAndAdvanceVarToken(stmt) {
		return nil
	}

	var ok bool
	stmt.Names, ok = p.parseVarIdentifierList()
	if !ok {
		return nil
	}

	// JS variable aliases precede the annotation or inferred initializer.
	if p.filterScript {
		p.parseVarExternalClause(stmt)
	}
	p.parseVarType(stmt)
	if p.stopped() {
		// Keep a partial inline type so its earlier member diagnostics survive,
		// without parsing an initializer or further declaration clauses.
		builder.Finish(stmt)
		return stmt
	}
	p.parseVarValue(stmt)
	p.parseVarExternalClause(stmt)

	if !p.curTokenIs(lexer.SEMICOLON) && !p.declarationEnd() {
		return stmt
	}

	stmt, _ = builder.FinishWithToken(stmt, p.cursor.Current()).(*ast.VarDeclStatement)

	return stmt
}
