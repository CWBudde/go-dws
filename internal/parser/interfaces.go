package parser

import (
	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// parseTypeDeclaration parses one or more type declarations in a type section.
// In DWScript, a single 'type' keyword can introduce multiple type declarations:
//
//	type
//	  TFirst = class ... end;
//	  TSecond = class ... end;
//	  TThird = Integer;
//
// This function handles multiple declarations and returns either a single statement
// or a BlockStatement containing multiple type declarations.
// PRE: cursor is TYPE
// POST: cursor is SEMICOLON of last type declaration

// PRE: cursor is TYPE
// POST: cursor is SEMICOLON of last type declaration
func (p *Parser) parseTypeDeclaration() ast.Statement {
	typeToken := p.cursor.Current() // Save the TYPE token
	statements := []ast.Statement{}

	// A single source declaration can desugar into several statements (e.g.
	// `type TSet = set of (A, B);` yields an implicit enum + the set decl,
	// wrapped in a BlockStatement). Flatten those into the type section so
	// every direct child stays a declaration — the analyzer only treats a
	// block as a shared type-declaration scope in that case.
	appendFlattened := func(stmt ast.Statement) {
		if block, ok := stmt.(*ast.BlockStatement); ok {
			statements = append(statements, block.Statements...)
			return
		}
		statements = append(statements, stmt)
	}

	// Parse first type declaration
	firstStmt := p.parseSingleTypeDeclaration(typeToken)
	if firstStmt == nil {
		return nil
	}
	appendFlattened(firstStmt)

	// Continue parsing additional type declarations without the 'type' keyword
	// As long as the next line looks like a type declaration
	for p.looksLikeTypeDeclaration() {
		p.cursor = p.cursor.Advance() // move to identifier
		typeStmt := p.parseSingleTypeDeclaration(typeToken)
		if typeStmt == nil {
			break
		}
		appendFlattened(typeStmt)
	}

	// If only one declaration, return it directly
	if len(statements) == 1 {
		return statements[0]
	}

	// Multiple declarations: wrap in a BlockStatement
	return &ast.BlockStatement{
		BaseNode:   ast.BaseNode{Token: typeToken},
		Statements: statements,
	}
}

// looksLikeTypeDeclaration checks if the current position looks like the start of
// a type declaration (without the 'type' keyword).
// Pattern: IDENT EQ (CLASS|INTERFACE|LPAREN|RECORD|SET|ARRAY|ENUM|FUNCTION|PROCEDURE|HELPER|...)
//
// This method uses lexer.Peek() to look ahead without modifying parser state.
// PRE: cursor is SEMICOLON (after previous type decl)
// POST: cursor is SEMICOLON (after previous type decl)

// looksLikeTypeDeclaration checks if the current position looks like the start of
// Pattern: IDENT EQ (CLASS|INTERFACE|LPAREN|RECORD|SET|ARRAY|ENUM|FUNCTION|PROCEDURE|HELPER|...)
// PRE: cursor is on SEMICOLON (after previous type decl)
// POST: cursor is on SEMICOLON (after previous type decl)
func (p *Parser) looksLikeTypeDeclaration() bool {
	// After a type declaration, we're typically at a semicolon
	// The next token should be an identifier (type name)
	nextToken := p.cursor.Peek(1)
	if nextToken.Type != lexer.IDENT {
		return false
	}

	// Look ahead to see if the token after the identifier is '=', or the start
	// of a generic parameter list (`TFoo<T> = ...`).
	tokenAfterIdent := p.cursor.Peek(2)
	return tokenAfterIdent.Type == lexer.EQ || tokenAfterIdent.Type == lexer.LESS
}

// parseSingleTypeDeclaration parses a single type declaration.
// This is the core logic extracted from the original parseTypeDeclaration.
// Assumes we're already positioned at the identifier (or TYPE token).
// PRE: cursor is TYPE or type name IDENT
// POST: cursor is SEMICOLON

// PRE: cursor is at TYPE or type name IDENT
// POST: cursor is at SEMICOLON
func (p *Parser) parseSingleTypeDeclaration(typeToken lexer.Token) ast.Statement {
	builder := p.StartNode()

	// Parse the type name identifier
	nameIdent := p.parseTypeNameIdentifier()
	if nameIdent == nil {
		return nil
	}

	// Optional generic type parameters: type TTest<A, B> = ...
	var typeParams []string
	if p.cursor.Peek(1).Type == lexer.LESS {
		typeParams = p.parseTypeParameters()
		if typeParams == nil {
			return nil
		}
	}

	// Expect '=' after type name
	if p.cursor.Peek(1).Type != lexer.EQ {
		p.addExpected(lexer.EQ)
		return nil
	}
	p.cursor = p.cursor.Advance() // move to '='

	// Check what kind of type declaration this is by peeking at the next token
	nextToken := p.cursor.Peek(1)

	// Subrange type: type TDigit = 0..9; or type TTemperature = -40..50;
	// Check if it starts with a number or minus (for negative ranges)
	if nextToken.Type == lexer.INT || nextToken.Type == lexer.MINUS {
		cursor := p.cursor
		cursor = cursor.Advance() // move past '='
		p.cursor = cursor

		// Parse the low bound expression
		lowBound := p.parseExpression(LOWEST)
		if lowBound == nil {
			p.addError("expected expression for subrange low bound", ErrUnexpectedToken)
			return nil
		}

		// Check for '..' operator
		if p.cursor.Peek(1).Type != lexer.DOTDOT {
			p.addExpected(lexer.DOTDOT)
			return nil
		}
		p.cursor = p.cursor.Advance() // move to DOTDOT
		p.cursor = p.cursor.Advance() // move past DOTDOT

		// Parse the high bound expression
		highBound := p.parseExpression(LOWEST)
		if highBound == nil {
			p.addError("expected expression for subrange high bound", ErrUnexpectedToken)
			return nil
		}

		// Expect semicolon
		if p.cursor.Peek(1).Type != lexer.SEMICOLON {
			p.addExpected(lexer.SEMICOLON)
			return nil
		}
		p.cursor = p.cursor.Advance() // move to SEMICOLON

		typeDecl := &ast.TypeDeclaration{
			BaseNode: ast.BaseNode{
				Token: typeToken,
			},
			Name:       nameIdent,
			IsSubrange: true,
			LowBound:   lowBound,
			HighBound:  highBound,
		}
		decl, _ := builder.Finish(typeDecl).(*ast.TypeDeclaration)
		return decl
	}

	// Type alias: type TUserID = Integer; or type TBase = System.TObject;
	if nextToken.Type == lexer.IDENT {
		cursor := p.cursor
		cursor = cursor.Advance() // move past '=' to type name
		p.cursor = cursor
		aliasedType := p.parseTypeExpression()

		// Expect semicolon
		if p.cursor.Current().Type == lexer.SEMICOLON {
			cursor = p.cursor
		} else if p.cursor.Peek(1).Type != lexer.SEMICOLON {
			p.addExpected(lexer.SEMICOLON)
			return nil
		} else {
			cursor = p.cursor.Advance() // move to SEMICOLON
		}
		p.cursor = cursor

		typeDecl := &ast.TypeDeclaration{
			BaseNode: ast.BaseNode{
				Token: typeToken,
			},
			Name:        nameIdent,
			IsAlias:     true,
			AliasedType: aliasedType,
			TypeParams:  typeParams,
		}
		decl, _ := builder.Finish(typeDecl).(*ast.TypeDeclaration)
		return decl
	}

	// For other type declarations (class, interface, enum, etc.), handle each type
	result := p.parseTypeKind(nameIdent, typeToken, nextToken)
	if isNilDecl(result) {
		// A failed body parse returns a typed-nil pointer, which is a non-nil
		// ast.Statement. Collapse it to a true nil so it never reaches the
		// statement list, where later phases would dereference it.
		return nil
	}
	attachTypeParams(result, typeParams)
	return result
}

// isNilDecl reports whether stmt is nil or a typed-nil declaration pointer.
func isNilDecl(stmt ast.Statement) bool {
	switch d := stmt.(type) {
	case nil:
		return true
	case *ast.ClassDecl:
		return d == nil
	case *ast.RecordDecl:
		return d == nil
	case *ast.InterfaceDecl:
		return d == nil
	case *ast.ArrayDecl:
		return d == nil
	case *ast.TypeDeclaration:
		return d == nil
	case *ast.EnumDecl:
		return d == nil
	case *ast.SetDecl:
		return d == nil
	case *ast.HelperDecl:
		return d == nil
	}
	return false
}

// attachTypeParams records generic type-parameter names on a parsed type
// declaration. Class, record, interface, alias and array declarations can all
// be generic; every other kind silently keeps no type parameters.
//
// A failed body parse returns a typed-nil declaration, which is a non-nil
// ast.Statement, so every case guards against a nil pointer.
func attachTypeParams(stmt ast.Statement, params []string) {
	if len(params) == 0 {
		return
	}
	switch d := stmt.(type) {
	case *ast.ClassDecl:
		if d != nil {
			d.TypeParams = params
		}
	case *ast.RecordDecl:
		if d != nil {
			d.TypeParams = params
		}
	case *ast.InterfaceDecl:
		if d != nil {
			d.TypeParams = params
		}
	case *ast.ArrayDecl:
		if d != nil {
			d.TypeParams = params
		}
	case *ast.TypeDeclaration:
		if d != nil {
			d.TypeParams = params
		}
	}
}

// parseTypeParameters parses a generic type-parameter list `<T1, T2, ...>` in a
// type declaration. Optional constraints (`<T: constraint>`) are parsed and
// ignored — constraint checking is not yet implemented.
//
// PRE:  p.cursor.Peek(1) is LESS ('<').
// POST: p.cursor is at the closing GREATER ('>').
//
// Returns nil (and records an error) on malformed input.
func (p *Parser) parseTypeParameters() []string {
	p.cursor = p.cursor.Advance() // move to '<'

	var params []string
	for {
		if !p.isIdentifierToken(p.cursor.Peek(1).Type) {
			p.addExpectedStop(lexer.IDENT)
			return nil
		}
		p.cursor = p.cursor.Advance() // move to parameter identifier
		params = append(params, p.cursor.Current().Literal)

		// Optional constraint: `<T: SomeConstraint>`. Consume the constraint
		// tokens up to the next ',' or '>' and ignore them.
		if p.cursor.Peek(1).Type == lexer.COLON {
			p.cursor = p.cursor.Advance() // consume ':'
			if !p.canStartTypeExpression(p.cursor.Peek(1).Type) {
				// "Type expected" at the token found, which stays where it is
				// so the ">" check then sees the same token
				// (declaration_params_error1).
				p.addTypeExpectedAt(p.cursor.Peek(1))
			} else {
				// A constraint that did start is read to the next ',' or '>'
				// and dropped. Only its first token has to begin a type: the
				// rest may be qualified or otherwise compound
				// (`X: MyUnit.TBase`).
				for {
					nt := p.cursor.Peek(1).Type
					if nt == lexer.COMMA || nt == lexer.GREATER || nt == lexer.EOF {
						break
					}
					p.cursor = p.cursor.Advance()
				}
			}
		}

		switch p.cursor.Peek(1).Type {
		case lexer.COMMA:
			p.cursor = p.cursor.Advance() // consume ','
		case lexer.GREATER:
			p.cursor = p.cursor.Advance() // consume '>'
			return params
		default:
			// An ordinary error upstream (declaration_params_error1): the
			// declaration is read on from the token found.
			p.addExpected(lexer.GREATER)
			return params
		}
	}
}

// parseTypeNameIdentifier parses the identifier for a type name in a type declaration.
// This helper function reduces the statement count of parseSingleTypeDeclaration.
//
// PRE: cursor is at TYPE token or identifier
// POST: cursor is at the identifier token
func (p *Parser) parseTypeNameIdentifier() *ast.Identifier {
	cursor := p.cursor

	// Check if we're already at the identifier (type section continuation)
	// or if we need to advance to it (after 'type' keyword)
	if cursor.Current().Type == lexer.TYPE {
		// After 'type' keyword, expect identifier next
		if !p.isIdentifierToken(cursor.Peek(1).Type) {
			p.addExpected(lexer.IDENT)
			return nil
		}
		cursor = cursor.Advance() // move to identifier
		p.cursor = cursor
	} else if !p.isIdentifierToken(cursor.Current().Type) {
		// Should already be at an identifier
		p.addExpectedCurrent(lexer.IDENT)
		return nil
	}

	return &ast.Identifier{
		BaseNode: ast.BaseNode{
			Token: cursor.Current(),
		},
		Value: cursor.Current().Literal,
	}
}

// parseClassTypeKind parses class-related type declarations.
// This helper function reduces the complexity of parseTypeKind.
//
// PRE: cursor is at CLASS token
// POST: cursor is at SEMICOLON (or appropriate end position)
func (p *Parser) parseClassTypeKind(nameIdent *ast.Identifier, typeToken lexer.Token) ast.Statement {
	cursor := p.cursor

	// Check if this is a metaclass type alias: type TBaseClass = class of TBase;
	// or a class declaration: type TMyClass = class ... end;
	if cursor.Peek(1).Type == lexer.OF {
		// Metaclass type alias: type TBaseClass = class of TBase;
		// Parse as type expression (class of ...)
		classOfType := p.parseClassOfType()
		if classOfType == nil {
			return nil
		}

		// Expect semicolon
		if p.cursor.Peek(1).Type != lexer.SEMICOLON {
			p.addExpected(lexer.SEMICOLON)
			return nil
		}
		p.cursor = p.cursor.Advance() // move to SEMICOLON

		// Create a type declaration with the metaclass type as an inline type
		builder := p.StartNode()
		typeDecl := &ast.TypeDeclaration{
			BaseNode: ast.BaseNode{
				Token: typeToken,
			},
			Name:        nameIdent,
			IsAlias:     true,
			AliasedType: classOfType,
		}
		decl, _ := builder.Finish(typeDecl).(*ast.TypeDeclaration)
		return decl
	}
	// Check if followed by 'partial': type TMyClass = class partial ... end;
	if cursor.Peek(1).Type == lexer.PARTIAL {
		p.cursor = p.cursor.Advance() // move to PARTIAL
		classDecl := p.parseClassDeclarationBody(nameIdent)
		if classDecl != nil {
			classDecl.IsPartial = true
		}
		return classDecl
	}
	if cursor.Peek(1).Type == lexer.STATIC {
		classDecl := p.parseClassDeclarationBody(nameIdent)
		if classDecl != nil {
			classDecl.IsStaticClass = true
		}
		return classDecl
	}
	// Regular class declaration: type TMyClass = class ... end;
	return p.parseClassDeclarationBody(nameIdent)
}

// parseTypeKind parses the specific type kind based on the token after '='.
// This helper function reduces the complexity of parseSingleTypeDeclaration.
//
// PRE: cursor is at '='
// POST: cursor is at SEMICOLON (or appropriate end position)
func (p *Parser) parseTypeKind(nameIdent *ast.Identifier, typeToken lexer.Token, nextToken lexer.Token) ast.Statement {
	cursor := p.cursor

	switch nextToken.Type {
	case lexer.INTERFACE:
		// Interface declaration: type IMyInterface = interface ... end;
		cursor = cursor.Advance() // move to INTERFACE
		p.cursor = cursor
		return p.parseInterfaceDeclarationBody(nameIdent)
	case lexer.PARTIAL:
		// Partial class declaration: type TMyClass = partial class ... end;
		cursor = cursor.Advance() // move to PARTIAL
		p.cursor = cursor

		// Expect CLASS after PARTIAL
		if cursor.Peek(1).Type != lexer.CLASS {
			p.addExpectedStop(lexer.CLASS)
			return nil
		}
		cursor = cursor.Advance() // move to CLASS
		p.cursor = cursor

		classDecl := p.parseClassDeclarationBody(nameIdent)
		if classDecl != nil {
			classDecl.IsPartial = true
		}
		return classDecl
	case lexer.STATIC:
		// Static class declaration: type TMyClass = static class ... end;
		cursor = cursor.Advance() // move to STATIC
		p.cursor = cursor

		if cursor.Peek(1).Type != lexer.CLASS {
			p.addExpectedStop(lexer.CLASS)
			return nil
		}
		cursor = cursor.Advance() // move to CLASS
		p.cursor = cursor

		classDecl := p.parseClassTypeKind(nameIdent, typeToken)
		if classDecl, ok := classDecl.(*ast.ClassDecl); ok {
			classDecl.IsStaticClass = true
			return classDecl
		}
		return classDecl
	case lexer.CLASS:
		if p.cursor.Peek(2).Type == lexer.HELPER {
			cursor = cursor.Advance() // move to CLASS
			cursor = cursor.Advance() // move to HELPER
			p.cursor = cursor
			return p.parseHelperDeclarationWithOptions(nameIdent, false, true, false)
		}
		cursor = cursor.Advance() // move to CLASS
		p.cursor = cursor
		return p.parseClassTypeKind(nameIdent, typeToken)
	case lexer.STRICT:
		if p.cursor.Peek(2).Type == lexer.HELPER {
			cursor = cursor.Advance() // move to STRICT
			cursor = cursor.Advance() // move to HELPER
			p.cursor = cursor
			return p.parseHelperDeclarationWithOptions(nameIdent, false, false, true)
		}
	case lexer.RECORD:
		// Could be either:
		//   - Record declaration: type TPoint = record X, Y: Integer; end;
		//   - Record helper: type THelper = record helper for TypeName ... end;
		cursor = cursor.Advance() // move to RECORD
		p.cursor = cursor
		return p.parseRecordOrHelperDeclaration(nameIdent, typeToken)
	case lexer.SET:
		// Set declaration: type TDays = set of TWeekday;
		cursor = cursor.Advance() // move to SET
		p.cursor = cursor
		return p.parseSetDeclaration(nameIdent, typeToken)
	case lexer.ARRAY:
		// Array declaration: type TMyArray = array[1..10] of Integer;
		cursor = cursor.Advance() // move to ARRAY
		p.cursor = cursor
		return p.parseArrayDeclaration(nameIdent, typeToken)
	case lexer.LPAREN:
		// Enum declaration: type TColor = (Red, Green, Blue);
		// Do NOT advance past '=' - parseEnumDeclaration expects cursor on '=', will peek ahead for LPAREN
		return p.parseEnumDeclaration(nameIdent, typeToken, false, false)
	case lexer.ENUM:
		// Scoped enum: type TEnum = enum (One, Two);
		cursor = cursor.Advance() // move to ENUM
		p.cursor = cursor
		return p.parseEnumDeclaration(nameIdent, typeToken, true, false)
	case lexer.FLAGS:
		// Flags enum: type TFlags = flags (a, b, c);
		cursor = cursor.Advance() // move to FLAGS
		p.cursor = cursor
		return p.parseEnumDeclaration(nameIdent, typeToken, true, true)
	case lexer.FUNCTION, lexer.PROCEDURE:
		// Function pointer: type TFunc = function(x: Integer): Boolean;
		// Procedure pointer: type TProc = procedure(msg: String);
		// Method pointer: type TEvent = procedure(Sender: TObject) of object;
		cursor = cursor.Advance() // move to FUNCTION or PROCEDURE
		p.cursor = cursor
		return p.parseFunctionPointerTypeDeclaration(nameIdent, typeToken)
	case lexer.HELPER:
		// Helper declaration (without "record" keyword):
		// type THelper = helper for TypeName ... end;
		cursor = cursor.Advance() // move to HELPER
		p.cursor = cursor
		return p.parseHelperDeclaration(nameIdent, false)
	}

	// Nothing that can start a type: "Type expected" at the token found, and the
	// declaration still wants its ";" (class_error8).
	p.addTypeExpectedAt(cursor.Peek(1))
	if cursor.Peek(1).Type != lexer.SEMICOLON {
		p.addExpected(lexer.SEMICOLON)
	}
	return nil
}

// parseFunctionPointerTypeDeclaration parses a function or procedure pointer type declaration.
// Called after 'type Name = function' or 'type Name = procedure' has been parsed.
// Current token should be FUNCTION or PROCEDURE.
//
// Examples:
//   - type TFunc = function(x: Integer): Boolean;
//   - type TProc = procedure(msg: String);
//   - type TCallback = procedure;
//   - type TEvent = procedure(Sender: TObject) of object;
//
// PRE: cursor is FUNCTION or PROCEDURE
// POST: cursor is SEMICOLON
func (p *Parser) parseFunctionPointerTypeDeclaration(nameIdent *ast.Identifier, typeToken lexer.Token) ast.Statement {
	builder := p.StartNode()

	funcOrProcToken := p.cursor.Current()

	// Current token is FUNCTION or PROCEDURE
	isFunction := funcOrProcToken.Type == lexer.FUNCTION

	// Create the function pointer type node
	funcPtrType := &ast.FunctionPointerTypeNode{
		Token:      funcOrProcToken,
		Parameters: []*ast.Parameter{},
		OfObject:   false,
	}

	// Check if parameter list is present (optional in DWScript)
	// Function pointer types can be:
	//   procedure - no parameters, no parentheses
	//   procedure() - no parameters, with parentheses
	//   procedure(x: Integer) - with parameters
	//   function : Integer - no parameters, no parentheses
	//   function() : Integer - no parameters, with parentheses
	//   function(x: Integer) : Integer - with parameters
	hasParentheses := p.peekTokenIs(lexer.LPAREN)

	// Track the last token for EndPos calculation
	var endToken = funcOrProcToken

	if hasParentheses {
		// Advance to opening parenthesis
		p.nextToken() // move to LPAREN

		// Check if there are parameters (not just empty parens)
		if !p.peekTokenIs(lexer.RPAREN) {
			// Detect syntax type: full (with names) vs shorthand (types only)
			// We need to determine if we have:
			//   Full syntax: "name: Type" or "name1, name2: Type"
			//   Shorthand: "Type" or "Type1, Type2"
			//
			// Strategy: Use simple lookahead WITHOUT advancing parser state.
			// After we detect, advance once and parse accordingly.

			isFullSyntax := p.detectFunctionPointerFullSyntax()

			// Now advance to first parameter/type token
			p.nextToken()

			if isFullSyntax {
				// Full syntax with parameter names
				funcPtrType.Parameters = p.parseParameterListAtToken()
			} else {
				// Shorthand syntax with only types
				funcPtrType.Parameters = p.parseTypeOnlyParameterListAtToken()
			}

			if funcPtrType.Parameters == nil {
				return nil
			}
		} else {
			// Empty parameter list
			p.nextToken() // move to RPAREN
		}

		// Expect closing parenthesis
		if !p.curTokenIs(lexer.RPAREN) {
			p.addExpectedStop(lexer.RPAREN)
			return nil
		}

		endToken = p.cursor.Current()
	}

	// Parse return type for functions (not procedures)
	if isFunction {
		// Expect colon and return type
		if !p.expectPeek(lexer.COLON) {
			return nil
		}

		// Use the same recursive type reader as inline signatures. A nested
		// callable owns its own "of object" suffix and complete source span.
		p.nextToken()
		funcPtrType.ReturnType = p.parseTypeExpression()
		if funcPtrType.ReturnType == nil {
			return nil
		}
		endToken = p.cursor.Current()
	}

	// Check for "of object" clause (method pointers)
	if p.peekTokenIs(lexer.OF) {
		p.nextToken() // move to OF
		if !p.expectPeek(lexer.OBJECT) {
			return nil
		}
		funcPtrType.OfObject = true

		endToken = p.cursor.Current()

		// EndPos is after "object" token
		funcPtrType.EndPos = p.endPosFromToken(endToken)
	} else {
		// EndPos is after the last significant token (return type, RPAREN, or function/procedure keyword)
		funcPtrType.EndPos = p.endPosFromToken(endToken)
	}

	// Expect semicolon
	if !p.expectPeek(lexer.SEMICOLON) {
		return nil
	}

	// Return the complete type declaration with function pointer type
	typeDecl := &ast.TypeDeclaration{
		BaseNode: ast.BaseNode{
			Token: typeToken,
		},
		Name:                nameIdent,
		FunctionPointerType: funcPtrType,
		IsFunctionPointer:   true,
	}
	decl, _ := builder.Finish(typeDecl).(*ast.TypeDeclaration)
	return decl
}

// Called after 'type Name = interface' has already been parsed.
//

// Called after 'type Name = interface' has already been parsed.
// Current token should be 'interface'.
// PRE: cursor is INTERFACE
// POST: cursor is SEMICOLON
//
//nolint:gocyclo // Interface body parser handling multiple member types
func (p *Parser) parseInterfaceDeclarationBody(nameIdent *ast.Identifier) *ast.InterfaceDecl {
	builder := p.StartNode()
	cursor := p.cursor

	interfaceDecl := &ast.InterfaceDecl{
		BaseNode: ast.BaseNode{
			Token: cursor.Current(), // 'interface' token
		},
		Name:      nameIdent,
		HeaderPos: p.anchorFor(cursor.Peek(1)).Pos,
		IsForward: cursor.Peek(1).Type == lexer.SEMICOLON,
		// Initialize slices to avoid nil checks downstream
		Properties: []*ast.PropertyDecl{},
	}

	// Check for optional parent interface (IDerived = interface(IBase))
	if cursor.Peek(1).Type == lexer.LPAREN {
		cursor = cursor.Advance() // move to '('
		p.cursor = cursor

		if cursor.Peek(1).Type != lexer.IDENT {
			// As for classes: the missing name is an error, the offending token is
			// skipped, and the closing parenthesis is then a compiler stop
			// (partial_declaration2).
			p.addExpected(lexer.IDENT)
			if cursor.Peek(1).Type != lexer.EOF {
				cursor = cursor.Advance()
				p.cursor = cursor
			}
			if cursor.Peek(1).Type != lexer.RPAREN {
				p.addExpectedStop(lexer.RPAREN)
			}
			return nil
		}
		cursor = cursor.Advance() // move to IDENT
		p.cursor = cursor
		parentToken := cursor.Current()

		interfaceDecl.Parent = &ast.Identifier{
			BaseNode: ast.BaseNode{
				Token: parentToken,
			},
			Value: parentToken.Literal,
		}

		// Generic instantiation as the parent: interface (IBase<T>). Value stays
		// the base name; the monomorphizer replaces it with the mangled
		// specialization name and clears TypeArgs, as for class inheritance.
		if cursor.Peek(1).Type == lexer.LESS {
			p.cursor = cursor
			args := p.parseTypeArguments()
			if args == nil {
				return nil // parseTypeArguments already recorded the error
			}
			interfaceDecl.Parent.TypeArgs = args
			cursor = p.cursor
		}

		if cursor.Peek(1).Type != lexer.RPAREN {
			// DWScript anchors the stop at the ancestor's name, the hot position
			// it took before reading it (partial_declaration3, class_error4).
			p.addExpectedStopAt(parentToken, lexer.RPAREN)
			return nil
		}
		cursor = cursor.Advance() // move to ')'
		p.cursor = cursor
	}

	// Check for 'external' keyword
	if cursor.Peek(1).Type == lexer.EXTERNAL {
		cursor = cursor.Advance() // move to 'external'
		p.cursor = cursor
		interfaceDecl.IsExternal = true

		// Check for optional external name string
		if cursor.Peek(1).Type == lexer.STRING {
			cursor = cursor.Advance() // move to string
			p.cursor = cursor
			interfaceDecl.ExternalName = cursor.Current().Literal
		}
	}

	// Check for forward declaration: type IForward = interface;
	if cursor.Peek(1).Type == lexer.SEMICOLON {
		cursor = cursor.Advance() // move to semicolon
		p.cursor = cursor
		decl, _ := builder.Finish(interfaceDecl).(*ast.InterfaceDecl)
		return decl
	}

	// Parse interface body (method declarations) until 'end'
	cursor = cursor.Advance() // move past 'interface' or ')' or external name
	p.cursor = cursor

	interfaceDecl.Methods = []*ast.InterfaceMethodDecl{}

	for cursor.Current().Type != lexer.END && cursor.Current().Type != lexer.EOF {
		// Skip semicolons
		if cursor.Current().Type == lexer.SEMICOLON {
			cursor = cursor.Advance()
			p.cursor = cursor
			continue
		}

		switch cursor.Current().Type {
		case lexer.PROCEDURE, lexer.FUNCTION, lexer.METHOD:
			// Parse method declaration (procedure or function)
			method := p.parseInterfaceMethodDecl()
			if method != nil {
				interfaceDecl.Methods = append(interfaceDecl.Methods, method)
			}
			cursor = p.cursor
		case lexer.PROPERTY:
			// Parse property declaration
			property := p.parsePropertyWithAutoField(false)
			if property != nil {
				interfaceDecl.Properties = append(interfaceDecl.Properties, property)
			}
			cursor = p.cursor
		case lexer.LBRACK:
			// GUID: ['...']. Upstream wants a string, then the closing bracket
			// (interface_guid); the GUID itself is not checked.
			cursor = cursor.Advance() // move to the GUID
			p.cursor = cursor
			if cursor.Current().Type != lexer.STRING {
				p.recordError(NewParserError(cursor.Current().Pos, cursor.Current().Length(), "String expected", ErrUnexpectedToken))
			}
			if cursor.Peek(1).Type != lexer.RBRACK {
				p.addExpected(lexer.RBRACK)
				// The GUID value was read; leave its following token for the
				// enclosing member/END reader rather than visiting it again.
				cursor = cursor.Advance()
				p.cursor = cursor
				continue
			}
			cursor = cursor.Advance() // move to ']'
			p.cursor = cursor
		default:
			// Interface methods have no directive phase. The enclosing reader
			// requires END at the first token it cannot read as a member.
			p.addExpectedStopAt(cursor.Current(), lexer.END)
			builder.Finish(interfaceDecl)
			return interfaceDecl
		}

		if p.stopped() {
			builder.Finish(interfaceDecl)
			return interfaceDecl
		}
		cursor = cursor.Advance()
		p.cursor = cursor
	}

	// Expect 'end'
	if cursor.Current().Type != lexer.END {
		p.addExpectedStopAt(cursor.Current(), lexer.END)
		builder.Finish(interfaceDecl)
		return interfaceDecl
	}

	// Expect terminating semicolon
	if cursor.Peek(1).Type != lexer.SEMICOLON {
		p.addExpected(lexer.SEMICOLON)
		return nil
	}
	cursor = cursor.Advance() // move to SEMICOLON
	p.cursor = cursor

	decl, _ := builder.Finish(interfaceDecl).(*ast.InterfaceDecl)

	return decl
}

// Syntax: procedure MethodName(params); or function MethodName(params): ReturnType;
//

// Syntax: procedure MethodName(params);
//
//	function MethodName(params): ReturnType;
//
// PRE: cursor is PROCEDURE or FUNCTION
// POST: cursor is SEMICOLON
func (p *Parser) parseInterfaceMethodDecl() *ast.InterfaceMethodDecl {
	cursor := p.cursor

	methodDecl := &ast.InterfaceMethodDecl{
		BaseNode: ast.BaseNode{
			Token: cursor.Current(),
		},
	}

	// Determine if this is a procedure or function
	isProcedure := cursor.Current().Type == lexer.PROCEDURE
	isMethod := cursor.Current().Type == lexer.METHOD

	// Expect method name identifier
	if cursor.Peek(1).Type != lexer.IDENT {
		p.addExpected(lexer.IDENT)
		return nil
	}
	cursor = cursor.Advance() // move to IDENT
	p.cursor = cursor

	methodDecl.Name = &ast.Identifier{
		BaseNode: ast.BaseNode{
			Token: cursor.Current(),
		},
		Value: cursor.Current().Literal,
	}

	// Parse parameter list if present
	methodDecl.Parameters = []*ast.Parameter{}
	if cursor.Peek(1).Type == lexer.LPAREN {
		cursor = cursor.Advance() // move to '('
		p.cursor = cursor
		methodDecl.Parameters = p.parseParameterList()
		cursor = p.cursor
	}

	// Parse return type for functions
	if !isProcedure && (!isMethod || cursor.Peek(1).Type == lexer.COLON) {
		// Expect ':' for return type
		if cursor.Peek(1).Type != lexer.COLON {
			p.addExpected(lexer.COLON)
			return nil
		}
		cursor = cursor.Advance() // move to ':'
		p.cursor = cursor

		// Expect type identifier
		if cursor.Peek(1).Type != lexer.IDENT {
			p.addError("expected type identifier for return type", ErrExpectedIdent)
			return nil
		}
		cursor = cursor.Advance() // move to type IDENT
		p.cursor = cursor

		methodDecl.ReturnType = &ast.TypeAnnotation{
			Token: cursor.Current(),
			Name:  cursor.Current().Literal,
		}
	}

	// Expect semicolon (interface methods have no body)
	if cursor.Peek(1).Type != lexer.SEMICOLON {
		p.addExpected(lexer.SEMICOLON)
		return nil
	}
	cursor = cursor.Advance() // move to SEMICOLON
	p.cursor = cursor

	// Error if body is present (interfaces are abstract)
	// If we see 'begin' next, it's an error
	if cursor.Peek(1).Type == lexer.BEGIN {
		p.addError("interface methods cannot have a body", ErrInvalidSyntax)
		return nil
	}

	return methodDecl
}
